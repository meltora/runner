package capability

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/example/app-runner/internal/isolation"
)

func hostWithoutProviderCLIs(t *testing.T) *Detector {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	detector := New("r-1", "0.5.1", nil, nil)
	detector.LookPath = func(name string) (string, error) {
		if name == "git" {
			return "/usr/bin/git", nil
		}
		return "", errors.New("not found")
	}
	detector.RunVersion = func(context.Context, string, ...string) (string, error) {
		return "git version 2.0", nil
	}
	detector.RunProviderVersion = func(context.Context, []string, string, ...string) (string, error) {
		t.Fatal("docker isolation ran a provider CLI on the host")
		return "", nil
	}
	return detector
}

func providerStateDirectories(t *testing.T) (string, string, *Detector) {
	t.Helper()
	claudeDir := t.TempDir()
	codexDir := t.TempDir()
	detector := hostWithoutProviderCLIs(t).WithProviderEnvironment(map[string]map[string]string{
		"claude": {"CLAUDE_CONFIG_DIR": claudeDir},
		"codex":  {"CODEX_HOME": codexDir},
	})
	return claudeDir, codexDir, detector
}

func TestDockerIsolationReportsTheVerifiedJobImageCLIWithoutAHostCLI(t *testing.T) {
	_, _, detector := providerStateDirectories(t)
	manifest := detector.WithDockerProviderCLIs(map[string]string{"claude": "2.1.299 (Claude Code)"}).Collect(context.Background())
	for _, name := range []string{"claude", "claude-code"} {
		agent := providerCapability(t, manifest, name)
		if !agent.Available || agent.Version != "2.1.299 (Claude Code)" {
			t.Fatalf("%s capability = %+v", name, agent)
		}
	}
}

func TestDockerIsolationReportsAnUnverifiedProviderAsPendingVerification(t *testing.T) {
	claudeDir, _, detector := providerStateDirectories(t)
	if err := os.WriteFile(filepath.Join(claudeDir, ".credentials.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, versions := range map[string]map[string]string{"not yet verified": nil, "other provider verified": {"codex": "codex-cli 0.9"}} {
		t.Run(name, func(t *testing.T) {
			manifest := detector.WithDockerProviderCLIs(versions).Collect(context.Background())
			agent := providerCapability(t, manifest, "claude")
			if agent.Available || agent.Version != "" || agent.AuthReady || agent.SubscriptionConfigured {
				t.Fatalf("pending claude capability = %+v", agent)
			}
		})
	}
}

func TestDockerIsolationReadsTheLoginFromTheRunnerProviderState(t *testing.T) {
	claudeDir, codexDir, detector := providerStateDirectories(t)
	detector = detector.WithDockerProviderCLIs(map[string]string{"claude": "2.1.299 (Claude Code)", "codex": ""})
	manifest := detector.Collect(context.Background())
	for _, name := range []string{"claude", "codex"} {
		agent := providerCapability(t, manifest, name)
		if !agent.Available || agent.AuthReady || agent.SubscriptionConfigured {
			t.Fatalf("%s without a login = %+v", name, agent)
		}
	}
	if err := os.WriteFile(filepath.Join(claudeDir, ".credentials.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(codexDir, "auth.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	manifest = detector.Collect(context.Background())
	for _, name := range []string{"claude", "codex"} {
		agent := providerCapability(t, manifest, name)
		if !agent.Available || !agent.AuthReady || !agent.SubscriptionConfigured {
			t.Fatalf("%s with a login = %+v", name, agent)
		}
	}
}

func TestDockerProviderCLIConfigurationIsCopied(t *testing.T) {
	versions := map[string]string{"claude": "2.1.299 (Claude Code)"}
	detector := hostWithoutProviderCLIs(t).WithDockerProviderCLIs(versions)
	versions["claude"] = "changed"
	versions["opencode"] = "1.0"
	manifest := detector.Collect(context.Background())
	if agent := providerCapability(t, manifest, "claude"); agent.Version != "2.1.299 (Claude Code)" {
		t.Fatalf("claude capability = %+v", agent)
	}
	if agent := providerCapability(t, manifest, "opencode"); agent.Available {
		t.Fatalf("opencode capability = %+v", agent)
	}
}

func TestDirectIsolationStillRequiresTheHostCLI(t *testing.T) {
	_, _, detector := providerStateDirectories(t)
	manifest := detector.Collect(context.Background())
	for _, name := range []string{"codex", "claude", "opencode"} {
		if agent := providerCapability(t, manifest, name); agent.Available || agent.Version != "" {
			t.Fatalf("%s capability without a host CLI = %+v", name, agent)
		}
	}
}

func consultationReadyDetector(base *Detector) *Detector {
	detector := *base
	hostLookPath := base.LookPath
	detector.LookPath = func(name string) (string, error) {
		if name == "docker" {
			return "/usr/bin/docker", nil
		}
		return hostLookPath(name)
	}
	detector.ProbeDocker = func(context.Context) isolation.DockerInfo {
		return isolation.DockerInfo{Available: true, Rootless: true}
	}
	detector.WorkIntakeProposalAdapter, detector.WorkIntakeProposalModel = "claude", "model"
	detector.WorkIntakeProposalPromptTemplateDigest = strings.Repeat("a", 64)
	detector.WorkIntakeProposalPolicyDigest = strings.Repeat("b", 64)
	detector.WorkIntakeProposalModelExecutionConfigDigest = strings.Repeat("c", 64)
	detector.WorkIntakeProposalHardened, detector.WorkIntakeProposalRestrictedEgress = true, true
	return &detector
}

func TestDockerConsultationCapabilityUsesTheVerifiedJobImageCLI(t *testing.T) {
	claudeDir, _, detector := providerStateDirectories(t)
	if err := os.WriteFile(filepath.Join(claudeDir, ".credentials.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	detector = consultationReadyDetector(detector)
	if manifest := detector.WithDockerProviderCLIs(nil).Collect(context.Background()); manifest.WorkIntakeProposalAdapter != "" {
		t.Fatalf("pending job image CLI advertised consultation: %+v", manifest.WorkIntakeProposalAdapter)
	}
	manifest := detector.WithDockerProviderCLIs(map[string]string{"claude": "2.1.299 (Claude Code)"}).Collect(context.Background())
	if manifest.WorkIntakeProposalAdapter != "claude" || manifest.WorkIntakeProposalTransportVersion == 0 {
		t.Fatalf("verified job image CLI did not advertise consultation: %q", manifest.WorkIntakeProposalAdapter)
	}
}
