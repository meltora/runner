package doctor

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestDockerIsolationSkipsTheHostRuntimeLookup(t *testing.T) {
	t.Parallel()
	for _, provider := range []string{"codex", "claude", "opencode"} {
		t.Run(provider, func(t *testing.T) {
			deps := setupDependencies()
			deps.LookPath = func(string) (string, error) {
				t.Error("doctor looked up the provider CLI on the host under docker isolation")
				return "", errors.New("not found")
			}
			report := RunWithDependencies(context.Background(), Options{ConfigurationLoaded: true, Provider: provider, Isolation: "docker"}, deps)
			check := findCheck(t, report, "runtime-"+provider)
			if check.Status != Skip || !strings.Contains(check.Detail, "job image") || !strings.Contains(check.Detail, "job-image-provider-cli") {
				t.Fatalf("runtime row = %+v", check)
			}
			if report.ExitCode() != 0 {
				t.Fatalf("a docker host without a host %s CLI failed doctor:\n%s", provider, Format(report))
			}
		})
	}
}

func TestDockerIsolationStillFailsAnUnsupportedProvider(t *testing.T) {
	t.Parallel()
	report := RunWithDependencies(context.Background(), Options{ConfigurationLoaded: true, Provider: "unknown-runtime", Isolation: "docker"}, setupDependencies())
	if check := findCheck(t, report, "selected-runtime"); check.Status != Fail {
		t.Fatalf("unsupported provider row = %+v", check)
	}
}

func TestDirectIsolationKeepsTheHostRuntimeLookup(t *testing.T) {
	t.Parallel()
	for _, isolation := range []string{"direct", ""} {
		t.Run("isolation="+isolation, func(t *testing.T) {
			deps := setupDependencies()
			looked := false
			deps.LookPath = func(string) (string, error) {
				looked = true
				return "", errors.New("not found")
			}
			report := RunWithDependencies(context.Background(), Options{ConfigurationLoaded: true, Provider: "codex", Isolation: isolation}, deps)
			if check := findCheck(t, report, "runtime-codex"); !looked || check.Status != Fail || report.ExitCode() != 1 {
				t.Fatalf("looked=%v runtime row = %+v", looked, check)
			}
		})
	}
}
