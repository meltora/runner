package isolation

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

const pullTestImage = "ghcr.io/meltora/runner-job@sha256:0cbebc3048c4674f78d14818b0a97db4fbcc12f707cf4644cbfa774597a5c2a0"

type recordedDockerCall struct {
	args     []string
	deadline time.Duration
}

func recordingDockerRun(calls *[]recordedDockerCall, results map[string]error) func(context.Context, []string) error {
	return func(ctx context.Context, args []string) error {
		call := recordedDockerCall{args: append([]string(nil), args...)}
		if deadline, ok := ctx.Deadline(); ok {
			call.deadline = time.Until(deadline)
		}
		*calls = append(*calls, call)
		return results[args[0]]
	}
}

func TestEnsureJobImageKeepsAnImageThatIsAlreadyLocal(t *testing.T) {
	var calls []recordedDockerCall
	var progress []string
	pulled, err := JobImagePuller{
		Run:      recordingDockerRun(&calls, nil),
		Progress: func(message string) { progress = append(progress, message) },
	}.Ensure(context.Background(), pullTestImage)
	if err != nil || pulled {
		t.Fatalf("pulled=%v err=%v", pulled, err)
	}
	if len(calls) != 1 || strings.Join(calls[0].args, " ") != "image inspect --format {{.Id}} -- "+pullTestImage {
		t.Fatalf("calls = %+v", calls)
	}
	if len(progress) != 0 {
		t.Fatalf("progress = %q for an image already on the host", progress)
	}
}

func TestEnsureJobImagePullsAMissingImageExplicitlyWithALongBoundedTimeout(t *testing.T) {
	var calls []recordedDockerCall
	var progress []string
	pulled, err := JobImagePuller{
		Run:      recordingDockerRun(&calls, map[string]error{"image": errors.New("No such image")}),
		Progress: func(message string) { progress = append(progress, message) },
	}.Ensure(context.Background(), pullTestImage)
	if err != nil || !pulled {
		t.Fatalf("pulled=%v err=%v", pulled, err)
	}
	if len(calls) != 2 || strings.Join(calls[1].args, " ") != "pull --quiet -- "+pullTestImage {
		t.Fatalf("calls = %+v", calls)
	}
	if calls[1].deadline > JobImagePullTimeout || calls[1].deadline < JobImagePullTimeout-time.Minute || JobImagePullTimeout < 20*time.Minute {
		t.Fatalf("pull deadline = %v, want the bounded %v", calls[1].deadline, JobImagePullTimeout)
	}
	if calls[0].deadline <= 0 || calls[0].deadline > time.Minute {
		t.Fatalf("inspect deadline = %v, want a short bound", calls[0].deadline)
	}
	if len(progress) != 2 || !strings.HasPrefix(progress[0], "pulling the job image "+pullTestImage) ||
		!strings.HasPrefix(progress[1], "pulled the job image "+pullTestImage) {
		t.Fatalf("progress = %q", progress)
	}
}

func TestEnsureJobImageNamesAFailedPull(t *testing.T) {
	var calls []recordedDockerCall
	_, err := JobImagePuller{Run: recordingDockerRun(&calls, map[string]error{
		"image": errors.New("No such image"), "pull": errors.New("denied: requested access to the resource is denied"),
	})}.Ensure(context.Background(), pullTestImage)
	if err == nil || !strings.Contains(err.Error(), "pull the job image "+pullTestImage) || !strings.Contains(err.Error(), "denied") {
		t.Fatalf("err = %v", err)
	}
}

func TestEnsureJobImageExplainsAPullThatRanOutOfTime(t *testing.T) {
	run := func(ctx context.Context, args []string) error {
		if args[0] == "image" {
			return errors.New("No such image")
		}
		<-ctx.Done()
		return errors.New("signal: killed")
	}
	_, err := JobImagePuller{Run: run, Timeout: time.Millisecond}.Ensure(context.Background(), pullTestImage)
	if err == nil || !strings.Contains(err.Error(), "did not finish within") {
		t.Fatalf("err = %v", err)
	}
}

func TestEnsureJobImageReportsACancelledPullAsTheCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	run := func(runCtx context.Context, args []string) error {
		if args[0] == "image" {
			return errors.New("No such image")
		}
		cancel()
		<-runCtx.Done()
		return errors.New("signal: killed")
	}
	_, err := JobImagePuller{Run: run}.Ensure(ctx, pullTestImage)
	if !errors.Is(err, context.Canceled) || strings.Contains(err.Error(), "did not finish within") {
		t.Fatalf("err = %v, want the cancellation", err)
	}
}

func TestEnsureJobImageRefusesAnInvalidReferenceBeforeDocker(t *testing.T) {
	var calls []recordedDockerCall
	for _, image := range []string{"", "-image", "bad image"} {
		if _, err := (JobImagePuller{Run: recordingDockerRun(&calls, nil)}).Ensure(context.Background(), image); err == nil {
			t.Fatalf("image %q accepted", image)
		}
	}
	if len(calls) != 0 {
		t.Fatalf("docker ran for an invalid reference: %+v", calls)
	}
}

func TestEnsureJobImageRunsTheRealDockerCommands(t *testing.T) {
	installFakeDocker(t, `
case "$*" in
  "image inspect --format {{.Id}} -- `+pullTestImage+`") exit 1 ;;
  "pull --quiet -- `+pullTestImage+`") exit 0 ;;
esac
exit 9`)
	pulled, err := EnsureJobImage(context.Background(), pullTestImage, nil)
	if err != nil || !pulled {
		t.Fatalf("pulled=%v err=%v", pulled, err)
	}
}
