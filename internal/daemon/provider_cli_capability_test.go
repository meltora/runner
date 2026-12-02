package daemon

import (
	"context"
	"log/slog"
	"reflect"
	"testing"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/config"
	"github.com/example/app-runner/internal/identity"
)

const verifiedClaudeImage = "ghcr.io/example/job@sha256:aaaa"

func TestDockerProviderCLIVersionsFollowTheJobImageGate(t *testing.T) {
	for name, test := range map[string]struct {
		verified map[providerCLIKey]string
		want     map[string]string
	}{
		"verified": {
			verified: map[providerCLIKey]string{{provider: "claude", image: verifiedClaudeImage}: "2.1.299 (Claude Code)"},
			want:     map[string]string{"claude": "2.1.299 (Claude Code)", "codex": "", "opencode": ""},
		},
		"not yet verified": {
			verified: nil,
			want:     map[string]string{"codex": "", "opencode": ""},
		},
		"verified for another image": {
			verified: map[providerCLIKey]string{{provider: "claude", image: "ghcr.io/example/other@sha256:bbbb"}: "2.1.299 (Claude Code)"},
			want:     map[string]string{"codex": "", "opencode": ""},
		},
	} {
		t.Run(name, func(t *testing.T) {
			d := &Daemon{cfg: config.Config{Isolation: "docker", JobImage: verifiedClaudeImage}, verifiedProviderCLIs: test.verified}
			if got := d.dockerProviderCLIVersions(); !reflect.DeepEqual(got, test.want) {
				t.Fatalf("versions = %#v, want %#v", got, test.want)
			}
		})
	}
}

func publishedClaudeCapability(t *testing.T, isolationMode string, verified map[providerCLIKey]string) v1.AgentCapability {
	t.Helper()
	stateDir := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PATH", t.TempDir())
	events := &capturedEvents{}
	cfg := config.Normalize(config.Config{StateDir: stateDir, ControlPlaneHTTPURL: "https://control.example.test"})
	cfg.Isolation = isolationMode
	cfg.JobImage = verifiedClaudeImage
	d := &Daemon{
		cfg: cfg, store: identity.NewStore(stateDir), runnerID: "runner-1", logger: slog.Default(),
		eventSink: events.sink, verifiedProviderCLIs: verified,
	}
	if _, err := d.store.EnsureKey(); err != nil {
		t.Fatal(err)
	}
	if err := d.publishCapability(context.Background()); err != nil {
		t.Fatal(err)
	}
	published := events.byKind("capability_manifest")
	if len(published) != 1 {
		t.Fatalf("events = %v", events.events)
	}
	manifest := published[0]["manifest"].(v1.CapabilityManifest)
	for _, agent := range manifest.Agents {
		if agent.Provider == "claude" {
			return agent
		}
	}
	t.Fatal("missing claude capability")
	return v1.AgentCapability{}
}

func TestPublishCapabilityReportsTheJobImageCLIUnderDockerIsolation(t *testing.T) {
	verified := map[providerCLIKey]string{{provider: "claude", image: verifiedClaudeImage}: "2.1.299 (Claude Code)"}
	if agent := publishedClaudeCapability(t, "docker", verified); !agent.Available || agent.Version != "2.1.299 (Claude Code)" {
		t.Fatalf("docker claude capability = %+v", agent)
	}
	if agent := publishedClaudeCapability(t, "docker", nil); agent.Available || agent.Version != "" {
		t.Fatalf("unverified docker claude capability = %+v", agent)
	}
	if agent := publishedClaudeCapability(t, "direct", verified); agent.Available {
		t.Fatalf("direct claude capability without a host CLI = %+v", agent)
	}
}
