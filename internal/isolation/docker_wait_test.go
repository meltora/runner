package isolation

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"
)

type fakeDockerClock struct {
	now    time.Time
	sleeps []time.Duration
}

func (c *fakeDockerClock) Now() time.Time { return c.now }

func (c *fakeDockerClock) Sleep(ctx context.Context, d time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c.sleeps = append(c.sleeps, d)
	c.now = c.now.Add(d)
	return nil
}

func scriptedDockerProbe(clock *fakeDockerClock, answers []DockerInfo, probeCost time.Duration) (func(context.Context) DockerInfo, *int) {
	calls := 0
	return func(context.Context) DockerInfo {
		calls++
		clock.now = clock.now.Add(probeCost)
		if calls <= len(answers) {
			return answers[calls-1]
		}
		return answers[len(answers)-1]
	}, &calls
}

func TestWaitForDockerRetriesWithBackoffUntilTheDaemonAnswers(t *testing.T) {
	clock := &fakeDockerClock{now: time.Unix(1000, 0)}
	ready := DockerInfo{Available: true, Rootless: true, ServerVersion: "29.1"}
	probe, calls := scriptedDockerProbe(clock, []DockerInfo{{}, {}, {}, ready}, 0)
	var retries []time.Duration
	info := DockerWaiter{Probe: probe, Now: clock.Now, Sleep: clock.Sleep, OnRetry: func(d time.Duration) { retries = append(retries, d) }}.Wait(context.Background())
	if info != ready {
		t.Fatalf("info = %+v, want %+v", info, ready)
	}
	if *calls != 4 {
		t.Fatalf("probed %d times, want 4", *calls)
	}
	want := []time.Duration{500 * time.Millisecond, time.Second, 2 * time.Second}
	if !reflect.DeepEqual(clock.sleeps, want) || !reflect.DeepEqual(retries, want) {
		t.Fatalf("sleeps = %v retries = %v, want %v", clock.sleeps, retries, want)
	}
}

func TestWaitForDockerReturnsAtOnceWhenTheDaemonAnswersFirst(t *testing.T) {
	clock := &fakeDockerClock{now: time.Unix(1000, 0)}
	rootful := DockerInfo{Available: true}
	probe, calls := scriptedDockerProbe(clock, []DockerInfo{rootful}, 0)
	if info := (DockerWaiter{Probe: probe, Now: clock.Now, Sleep: clock.Sleep}).Wait(context.Background()); info != rootful {
		t.Fatalf("info = %+v", info)
	}
	if *calls != 1 || len(clock.sleeps) != 0 {
		t.Fatalf("calls = %d sleeps = %v; an answering daemon must not be retried even when it is rootful", *calls, clock.sleeps)
	}
}

func TestWaitForDockerGivesUpAfterTheBoundedWindow(t *testing.T) {
	clock := &fakeDockerClock{now: time.Unix(1000, 0)}
	start := clock.now
	probe, calls := scriptedDockerProbe(clock, []DockerInfo{{}}, 0)
	info := DockerWaiter{Probe: probe, Now: clock.Now, Sleep: clock.Sleep}.Wait(context.Background())
	if info.Available {
		t.Fatalf("info = %+v", info)
	}
	elapsed := clock.now.Sub(start)
	if elapsed != DockerStartupWindow {
		t.Fatalf("waited %v, want exactly the %v window", elapsed, DockerStartupWindow)
	}
	for _, d := range clock.sleeps {
		if d > 8*time.Second {
			t.Fatalf("sleep %v exceeds the 8s backoff cap: %v", d, clock.sleeps)
		}
	}
	if *calls < 8 || *calls > 12 {
		t.Fatalf("probed %d times in the window: sleeps %v", *calls, clock.sleeps)
	}
}

func TestWaitForDockerCountsSlowProbesAgainstTheWindow(t *testing.T) {
	clock := &fakeDockerClock{now: time.Unix(1000, 0)}
	start := clock.now
	probe, calls := scriptedDockerProbe(clock, []DockerInfo{{}}, 10*time.Second)
	DockerWaiter{Probe: probe, Now: clock.Now, Sleep: clock.Sleep}.Wait(context.Background())
	if elapsed := clock.now.Sub(start); elapsed > DockerStartupWindow+10*time.Second {
		t.Fatalf("waited %v with 10s probes; the window must bound the total", elapsed)
	}
	if *calls > 6 {
		t.Fatalf("probed %d times with 10s probes in a 60s window", *calls)
	}
}

func TestWaitForDockerStopsWhenTheContextEnds(t *testing.T) {
	clock := &fakeDockerClock{now: time.Unix(1000, 0)}
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	probe := func(context.Context) DockerInfo {
		calls++
		if calls == 2 {
			cancel()
		}
		return DockerInfo{}
	}
	sleep := func(ctx context.Context, d time.Duration) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return clock.Sleep(ctx, d)
	}
	DockerWaiter{Probe: probe, Now: clock.Now, Sleep: sleep}.Wait(ctx)
	if calls != 2 {
		t.Fatalf("probed %d times after the context was cancelled", calls)
	}
}

func TestSleepContextReturnsTheContextError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := sleepContext(ctx, time.Hour); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if err := sleepContext(context.Background(), time.Millisecond); err != nil {
		t.Fatalf("err = %v", err)
	}
}
