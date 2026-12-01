package doctor

import (
	"context"
	"net"
	"strings"
	"testing"

	"github.com/example/app-runner/internal/isolation"
)

const placeholderTestJobImage = "registry.example.com/meltora-runner/job@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func TestPlaceholderJobImageFailsWithTheFixCommand(t *testing.T) {
	for _, image := range []string{placeholderTestJobImage, "Registry.Example.COM/runner/job:latest", "registry.example.com/x"} {
		check, ok := checkPlaceholderJobImage(Options{Isolation: "docker", JobImage: image, ConfigPath: "/etc/meltora-runner/config.yaml"})
		if !ok || check.Name != "job-image" || check.Status != Fail {
			t.Fatalf("%s: row = %+v, reported = %v", image, check, ok)
		}
		for _, want := range []string{
			"job_image " + image + " is the registry.example.com placeholder",
			"set job_image in /etc/meltora-runner/config.yaml",
			"job-image.txt",
			"sudo sh packaging/install.sh --job-image <ref>",
			"MELTORA_RUNNER_JOB_IMAGE=<ref>",
			"sudo systemctl restart meltora-runner",
		} {
			if !strings.Contains(check.Detail, want) {
				t.Fatalf("%s: detail is missing %q: %s", image, want, check.Detail)
			}
		}
	}
	for _, image := range []string{
		"",
		"ghcr.io/meltora/wayfinder-runner-job@sha256:0cbebc3048c4674f78d14818b0a97db4fbcc12f707cf4644cbfa774597a5c2a0",
		"registry.example.test/job@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		"registry.example.com.mirror.test/job@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		"mirror.test/registry.example.com/job@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	} {
		if check, ok := checkPlaceholderJobImage(Options{Isolation: "docker", JobImage: image}); ok {
			t.Fatalf("%q was reported: %+v", image, check)
		}
	}
}

func TestPlaceholderJobImageIsReportedOnlyUnderDockerIsolation(t *testing.T) {
	for _, mode := range []string{"direct", ""} {
		if check, ok := checkPlaceholderJobImage(Options{Isolation: mode, JobImage: placeholderTestJobImage}); ok {
			t.Fatalf("isolation %q reported a job-image row: %+v", mode, check)
		}
	}
}

func TestPlaceholderJobImageWithoutAConfigFileNamesTheKey(t *testing.T) {
	check, ok := checkPlaceholderJobImage(Options{Isolation: "docker", JobImage: placeholderTestJobImage})
	if !ok || check.Status != Fail || !strings.Contains(check.Detail, "set job_image in the runner configuration") {
		t.Fatalf("row = %+v, reported = %v", check, ok)
	}
}

func TestDoctorRunFailsAPlaceholderJobImage(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	originalDocker := probeDocker
	originalSandbox := probeNestedSandbox
	t.Cleanup(func() {
		probeDocker = originalDocker
		probeNestedSandbox = originalSandbox
	})
	probeDocker = func(context.Context) isolation.DockerInfo {
		return isolation.DockerInfo{Available: true, Rootless: true, ServerVersion: "test"}
	}
	probeNestedSandbox = func(context.Context, string, string, isolation.UserMapping) error { return nil }
	withUserMapping(t, testRootlessMapping, nil)

	report := Run(context.Background(), Options{
		ControlPlaneURL: "wss://" + listener.Addr().String() + "/stream",
		StateDir:        t.TempDir(),
		Isolation:       "docker",
		JobImage:        placeholderTestJobImage,
		JobNetwork:      "none",
		ConfigPath:      "/etc/meltora-runner/config.yaml",
	})
	if report.ExitCode() != 1 {
		t.Fatalf("exit code = %d:\n%s", report.ExitCode(), Format(report))
	}
	formatted := Format(report)
	if !strings.Contains(formatted, "[FAIL] job-image: job_image "+placeholderTestJobImage+" is the registry.example.com placeholder") {
		t.Fatalf("no failing job-image row:\n%s", formatted)
	}
}
