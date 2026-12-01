package doctor

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/example/app-runner/internal/isolation"
)

const pullCheckImage = "ghcr.io/meltora/runner-job@sha256:0cbebc3048c4674f78d14818b0a97db4fbcc12f707cf4644cbfa774597a5c2a0"

func withEnsureJobImage(t *testing.T, ensure func(context.Context, string, func(string)) (bool, error)) {
	t.Helper()
	original := ensureJobImage
	ensureJobImage = ensure
	t.Cleanup(func() { ensureJobImage = original })
}

func TestJobImagePullCheckPullsAMissingImageAndReportsProgress(t *testing.T) {
	var asked string
	withEnsureJobImage(t, func(_ context.Context, image string, progress func(string)) (bool, error) {
		asked = image
		progress("pulling the job image " + image)
		return true, nil
	})
	var progress bytes.Buffer
	check, err := checkJobImagePull(context.Background(), Options{Isolation: "docker", JobImage: pullCheckImage, Progress: &progress})
	if err != nil || check.Name != "job-image-pull" || check.Status != OK || asked != pullCheckImage {
		t.Fatalf("check=%+v err=%v asked=%q", check, err, asked)
	}
	if !strings.Contains(check.Detail, "pulled") || !strings.Contains(progress.String(), "pulling the job image "+pullCheckImage+"\n") {
		t.Fatalf("detail=%q progress=%q", check.Detail, progress.String())
	}
}

func TestJobImagePullCheckKeepsAnImageAlreadyOnTheHost(t *testing.T) {
	withEnsureJobImage(t, func(context.Context, string, func(string)) (bool, error) { return false, nil })
	check, err := checkJobImagePull(context.Background(), Options{Isolation: "docker", JobImage: pullCheckImage})
	if err != nil || check.Status != OK || !strings.Contains(check.Detail, "already on this host") {
		t.Fatalf("check=%+v err=%v", check, err)
	}
}

func TestJobImagePullCheckFailsWithThePullReason(t *testing.T) {
	withEnsureJobImage(t, func(context.Context, string, func(string)) (bool, error) {
		return false, errors.New("pull the job image x: denied")
	})
	check, err := checkJobImagePull(context.Background(), Options{Isolation: "docker", JobImage: pullCheckImage})
	if err == nil || check.Status != Fail || !strings.Contains(check.Detail, "denied") {
		t.Fatalf("check=%+v err=%v", check, err)
	}
}

func TestJobImagePullCheckSkipsWithoutADockerJobImage(t *testing.T) {
	withEnsureJobImage(t, func(context.Context, string, func(string)) (bool, error) {
		t.Fatal("pulled without a docker job image")
		return false, nil
	})
	for _, opts := range []Options{
		{},
		{Isolation: "direct", JobImage: pullCheckImage},
		{Isolation: "docker"},
		{Isolation: "docker", JobImage: "registry.example.com/meltora/runner-job@sha256:abc"},
	} {
		check, err := checkJobImagePull(context.Background(), opts)
		if err != nil || check.Name != "job-image-pull" || check.Status != Skip {
			t.Fatalf("opts=%+v check=%+v err=%v", opts, check, err)
		}
	}
}

func TestSystemChecksPullTheJobImageBeforeAnyProbeContainer(t *testing.T) {
	original := probeDocker
	t.Cleanup(func() { probeDocker = original })
	probeDocker = func(context.Context) isolation.DockerInfo {
		return isolation.DockerInfo{Available: true, Rootless: true, ServerVersion: "test"}
	}
	var order []string
	withEnsureJobImage(t, func(context.Context, string, func(string)) (bool, error) {
		order = append(order, "pull")
		return false, errors.New("pull the job image x: denied")
	})
	resolveOriginal := resolveUserMapping
	t.Cleanup(func() { resolveUserMapping = resolveOriginal })
	resolveUserMapping = func(context.Context, string, string) (isolation.UserMapping, error) {
		order = append(order, "mapping")
		return testRootlessMapping, nil
	}
	report := runSystemChecks(context.Background(), Options{
		StateDir: t.TempDir(), Isolation: "docker", JobImage: pullCheckImage, JobNetwork: "none",
	})
	if strings.Join(order, " ") != "pull" {
		t.Fatalf("order = %q, want the pull and no probe container after a failed pull", order)
	}
	byName := map[string]Check{}
	for _, check := range report.Checks {
		byName[check.Name] = check
	}
	if byName["job-image-pull"].Status != Fail || byName["docker-user-mapping"].Status != Fail ||
		!strings.Contains(byName["docker-user-mapping"].Detail, "job image") {
		t.Fatalf("checks = %+v", report.Checks)
	}
}
