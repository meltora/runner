package daemon

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/apikey"
	"github.com/example/app-runner/internal/claudelogin"
	"github.com/example/app-runner/internal/config"
	"github.com/example/app-runner/internal/egresspolicy"
	"github.com/example/app-runner/internal/isolation"
	"github.com/example/app-runner/internal/supervisor"
)

const intakeFakeToken = "sk-ant-oat01-FAKEintakedaemon0123456789abcdefghijk"

var intakeNow = time.UnixMilli(1893456000000).Add(-10 * 24 * time.Hour)

var intakeContainerSwitches = []string{
	"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1",
	"CLAUDE_CODE_DISABLE_AUTO_MEMORY=1",
	"CLAUDE_CODE_DISABLE_CLAUDE_MDS=1",
}

func intakeLogin(expiresAt time.Time, refresh bool) string {
	refreshMember := ""
	if refresh {
		refreshMember = `,"refreshToken":"sk-ant-ort01-FAKErefreshdaemon0123456789abcdef"`
	}
	return fmt.Sprintf(`{"claudeAiOauth":{"accessToken":%q%s,"expiresAt":%d,"scopes":["user:inference"]}}`,
		intakeFakeToken, refreshMember, expiresAt.UnixMilli())
}

type intakeFixture struct {
	generator   *providerWorkIntakeProposalGenerator
	supervisor  *workIntakeTestSupervisor
	logs        *bytes.Buffer
	exchanges   *atomic.Int32
	refreshes   *atomic.Int32
	hostHome    string
	configDir   string
	credentials string
	stateDir    string
	attestation isolation.DockerNetworkAttestation
}

func newIntakeFixture(t *testing.T, adapter string, configured bool, login string) *intakeFixture {
	t.Helper()
	binDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(binDir, "docker"), []byte("#!/bin/sh\nexit 0\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir)
	t.Setenv("ANTHROPIC_API_KEY", "sk-ant-api03-FAKEapikey0123456789")
	f := &intakeFixture{hostHome: t.TempDir(), stateDir: t.TempDir(), logs: &bytes.Buffer{}, exchanges: &atomic.Int32{}, refreshes: &atomic.Int32{}}
	t.Setenv("HOME", f.hostHome)
	cfg := config.Default()
	cfg.StateDir = f.stateDir
	cfg.Isolation = "docker"
	cfg.JobImage = "registry.example.com/runner/job@sha256:" + strings.Repeat("b", 64)
	cfg.JobNetwork = "restricted"
	f.attestation = isolation.DockerNetworkAttestation{
		ID: strings.Repeat("a", 64), Name: "provider-egress", PolicyID: "consultation-v1", Driver: "bridge", Scope: "local",
	}
	cfg.JobNetworkName = f.attestation.Name
	cfg.EgressPolicyID = f.attestation.PolicyID
	cfg.WorkIntakeProposal = config.WorkIntakeProposalConfig{Enabled: true, Adapter: adapter, Model: "consultation-model"}
	f.configDir = filepath.Join(f.hostHome, ".claude")
	if configured {
		f.configDir = filepath.Join(t.TempDir(), "claude-login")
		cfg.ProviderEnvironment = map[string]map[string]string{"claude": {"CLAUDE_CONFIG_DIR": f.configDir}}
	}
	f.credentials = filepath.Join(f.configDir, ".credentials.json")
	if err := os.MkdirAll(f.configDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if login != "" {
		if err := os.WriteFile(f.credentials, []byte(login), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for path, content := range map[string]string{
		filepath.Join(f.hostHome, ".claude.json"):        `{"oauthAccount":{"accountUuid":"a"}}`,
		filepath.Join(f.configDir, ".claude.json"):       `{"oauthAccount":{"accountUuid":"a"}}`,
		filepath.Join(f.configDir, "settings.json"):      `{"hooks":{}}`,
		filepath.Join(f.configDir, "CLAUDE.md"):          "canary",
		filepath.Join(f.hostHome, ".codex", "auth.json"): `{"token":"codex"}`,
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	f.supervisor = &workIntakeTestSupervisor{process: &workIntakeTestProcess{}}
	sync := newClaudeLoginSync(
		func(context.Context, string, string, claudelogin.ExchangeRequest) (claudelogin.ExchangeResult, error) {
			f.exchanges.Add(1)
			return claudelogin.ExchangeResult{}, errors.New("unexpected exchange")
		},
		func(context.Context, string, []string) ([]byte, error) {
			f.refreshes.Add(1)
			return nil, errors.New("unexpected refresh")
		},
		slog.New(slog.NewTextHandler(f.logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
	)
	f.generator = &providerWorkIntakeProposalGenerator{
		cfg: cfg, runnerID: "runner-1", supervisor: f.supervisor,
		probeDocker: func(context.Context) isolation.DockerInfo {
			return isolation.DockerInfo{Available: true, Rootless: true, ServerVersion: "26.1.0"}
		},
		networkAttestation: f.attestation,
		attestNetwork:      func(context.Context, isolation.DockerNetworkAttestation) error { return nil },
		runVersion:         func(context.Context, string) (string, error) { return "2.1.326 (Claude Code)", nil },
		effectivePolicy: egresspolicy.Binding{
			NetworkID: f.attestation.ID, PolicyID: f.attestation.PolicyID, EnforcementID: "enforcer-1", RulesDigest: strings.Repeat("c", 64),
		},
		attestEffectivePolicy: func(context.Context, egresspolicy.Binding) error { return nil },
		acquireEffectivePolicy: func(context.Context, egresspolicy.Binding, time.Duration) (effectivePolicyLease, error) {
			return &workIntakeTestPolicyLease{failures: make(chan error, 1)}, nil
		},
		removeContainer: func(context.Context, string, string) error { return nil },
		userMapping:     testRootlessMapping,
		ownership:       &recordingOwnership{log: &orderLog{}},
		claudeLogins:    sync,
		now:             func() time.Time { return intakeNow },
	}
	return f
}

func (f *intakeFixture) operation(t *testing.T) v1.WorkIntakeProposalOperation {
	t.Helper()
	digest, err := f.generator.ModelExecutionConfigDigest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return v1.WorkIntakeProposalOperation{
		WorkIntakeProposalAuthority: v1.WorkIntakeProposalAuthority{
			WorkIntakeProposalRequestID: "request-1", WorkIntakeProposalEffectID: "effect-1",
			WorkIntakeProposalAttemptID: "attempt-1", Adapter: f.generator.cfg.WorkIntakeProposal.Adapter, Model: "consultation-model",
			ModelExecutionConfigDigest: digest,
		},
		Kind:           v1.WorkIntakeProposalQuestions,
		Intent:         v1.WorkIntakeProposalIntent{Problem: "Planning is inconsistent", AffectedUser: "Teams", DesiredOutcome: "A reviewable draft"},
		Clarifications: []v1.WorkIntakeProposalClarification{},
	}
}

func writeClaudeStdout(content string) func(supervisor.Spec) error {
	return func(spec supervisor.Spec) error {
		_, err := spec.Stdout.Write([]byte(content))
		return err
	}
}

const validClaudeIntakeStdout = `{"type":"result","structured_output":{"schema_version":1,"kind":"questions","questions":["Who is affected?"]}}`

func jobHomeFromDockerArgs(args []string) string {
	for index, argument := range args {
		if argument == "-v" && index+1 < len(args) && strings.HasSuffix(args[index+1], ":"+isolation.ContainerHome+":rw") {
			return strings.TrimSuffix(args[index+1], ":"+isolation.ContainerHome+":rw")
		}
	}
	return ""
}

func (f *intakeFixture) remainingHomes(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(f.stateDir, "job-homes"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func TestWorkIntakeLongLivedLoginRunsInsideTheClosedContainer(t *testing.T) {
	for _, configured := range []bool{true, false} {
		t.Run(fmt.Sprintf("configured=%v", configured), func(t *testing.T) {
			f := newIntakeFixture(t, "claude", configured, intakeLogin(intakeNow.Add(30*24*time.Hour), false))
			var homeDuringRun string
			var copied []byte
			f.supervisor.afterStart = func(spec supervisor.Spec) error {
				homeDuringRun = jobHomeFromDockerArgs(spec.Args)
				copied, _ = os.ReadFile(filepath.Join(homeDuringRun, ".claude", ".credentials.json"))
				return writeClaudeStdout(validClaudeIntakeStdout)(spec)
			}
			result := f.generator.Generate(context.Background(), f.operation(t))
			if !result.ProviderStarted || result.Outcome.Kind != v1.WorkIntakeProposalSucceeded {
				t.Fatalf("result = %+v", result)
			}
			if !bytes.Contains(copied, []byte(intakeFakeToken)) {
				t.Fatal("the long-lived login did not reach the job home")
			}
			spec := f.supervisor.spec
			if spec.Command != "docker" {
				t.Fatalf("command = %q", spec.Command)
			}
			args := spec.Args
			joined := strings.Join(args, " ")
			var mounts []string
			for index, argument := range args {
				if argument == "-v" {
					mounts = append(mounts, args[index+1])
				}
			}
			if len(mounts) != 2 || mounts[1] != homeDuringRun+":"+isolation.ContainerHome+":rw" ||
				!strings.HasPrefix(mounts[0], filepath.Join(f.stateDir, workIntakeProposalExecutionRootName)) {
				t.Fatalf("mounts = %q", mounts)
			}
			for _, want := range []string{"-e HOME=" + isolation.ContainerHome, "--read-only", "--log-driver none", "--network " + f.attestation.ID} {
				if !strings.Contains(joined, want) {
					t.Fatalf("docker args miss %q: %s", want, joined)
				}
			}
			for _, entry := range intakeContainerSwitches {
				if !slices.ContainsFunc(args, func(a string) bool { return a == entry }) || !strings.Contains(joined, "-e "+entry) {
					t.Fatalf("docker args miss -e %s: %s", entry, joined)
				}
			}
			for _, forbidden := range []string{f.configDir, filepath.Join(f.hostHome, ".claude"), filepath.Join(f.hostHome, ".claude.json"), "ANTHROPIC_API_KEY", "CLAUDE_CONFIG_DIR"} {
				if strings.Contains(joined, forbidden) {
					t.Fatalf("docker args name %q: %s", forbidden, joined)
				}
			}
			imageIndex := slices.Index(args, f.generator.cfg.JobImage)
			if imageIndex < 0 {
				t.Fatalf("image missing: %s", joined)
			}
			provider := args[imageIndex+2:]
			wantProvider := []string{"-p", "--input-format", "text", "--output-format", "json", "--json-schema", workIntakeProposalOutputSchema,
				"--tools", "", "--safe-mode", "--setting-sources", "", "--disable-slash-commands", "--no-session-persistence",
				"--model", "consultation-model", "--mcp-config"}
			if len(provider) != len(wantProvider)+2 || !slices.Equal(provider[:len(wantProvider)], wantProvider) ||
				!strings.HasSuffix(provider[len(wantProvider)], "/config/claude-empty-mcp.json") || provider[len(wantProvider)+1] != "--strict-mcp-config" {
				t.Fatalf("provider argv = %q", provider)
			}
		})
	}
}

func TestWorkIntakeWithoutDockerRestrictedFailsBeforeReadingTheLogin(t *testing.T) {
	for _, mutate := range []func(*config.Config){
		func(c *config.Config) { c.Isolation = "direct" },
		func(c *config.Config) { c.JobNetwork = "none" },
	} {
		f := newIntakeFixture(t, "claude", true, intakeLogin(intakeNow.Add(30*24*time.Hour), false))
		operation := f.operation(t)
		mutate(&f.generator.cfg)
		if err := os.WriteFile(f.credentials, []byte(`{"claudeAiOauth":`), 0o600); err != nil {
			t.Fatal(err)
		}
		result := f.generator.Generate(context.Background(), operation)
		if result.ProviderStarted || result.Outcome.Code != v1.WorkIntakeProposalProviderUnavailable || f.supervisor.starts != 0 {
			t.Fatalf("result = %+v", result)
		}
		if _, err := os.Stat(filepath.Join(f.stateDir, "job-homes")); !os.IsNotExist(err) {
			t.Fatalf("a job home was prepared: %v", err)
		}
	}
}

func TestWorkIntakeLoginModeDecision(t *testing.T) {
	expires := intakeNow.Add(30 * 24 * time.Hour)
	for _, tc := range []struct {
		name       string
		login      string
		withAPIKey bool
		want       bool
	}{
		{name: "long-lived", login: intakeLogin(expires, false), want: true},
		{name: "expires exactly now", login: intakeLogin(intakeNow, false)},
		{name: "expires one millisecond after now", login: intakeLogin(intakeNow.Add(time.Millisecond), false), want: true},
		{name: "refreshing", login: intakeLogin(expires, true)},
		{name: "no scope", login: strings.Replace(intakeLogin(expires, false), "user:inference", "user:profile", 1)},
		{name: "api key and long-lived", login: intakeLogin(expires, false), withAPIKey: true, want: true},
	} {
		for _, configured := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/configured=%v", tc.name, configured), func(t *testing.T) {
				f := newIntakeFixture(t, "claude", configured, tc.login)
				if tc.withAPIKey {
					f.generator.cfg.ProviderAPIKeys = map[string]apikey.Source{"claude": {Env: "ANTHROPIC_API_KEY"}}
				}
				f.supervisor.afterStart = writeClaudeStdout(validClaudeIntakeStdout)
				f.generator.Generate(context.Background(), f.operation(t))
				if f.supervisor.starts != 1 {
					t.Fatalf("starts = %d", f.supervisor.starts)
				}
				joined := strings.Join(f.supervisor.spec.Args, " ")
				if got := strings.Contains(joined, "--safe-mode") && !strings.Contains(joined, "--bare"); got != tc.want {
					t.Fatalf("long-lived = %v, want %v: %s", got, tc.want, joined)
				}
				if strings.Contains(joined, "CLAUDE_CODE_DISABLE_") != tc.want {
					t.Fatalf("container switches do not follow the mode: %s", joined)
				}
			})
		}
	}
}

func TestWorkIntakeUnparsableLoginFailsBeforeStartWithoutAHome(t *testing.T) {
	f := newIntakeFixture(t, "claude", true, intakeLogin(intakeNow.Add(30*24*time.Hour), false))
	operation := f.operation(t)
	if err := os.WriteFile(f.credentials, []byte(`{"claudeAiOauth":`), 0o600); err != nil {
		t.Fatal(err)
	}
	result := f.generator.Generate(context.Background(), operation)
	if result.ProviderStarted || result.Outcome.Code != v1.WorkIntakeProposalProviderUnavailable || f.supervisor.starts != 0 {
		t.Fatalf("result = %+v", result)
	}
	if homes := f.remainingHomes(t); len(homes) != 0 {
		t.Fatalf("homes = %q", homes)
	}
	if _, err := f.generator.ModelExecutionConfigDigest(context.Background()); err == nil || strings.Contains(err.Error(), "sk-ant-") {
		t.Fatalf("digest err = %v", err)
	}
}

func TestWorkIntakeOtherAdaptersNeverReadTheClaudeLogin(t *testing.T) {
	f := newIntakeFixture(t, "codex", true, `{"claudeAiOauth":`)
	f.generator.runVersion = func(context.Context, string) (string, error) { return "codex 1.2.3", nil }
	if _, err := f.generator.ModelExecutionConfigDigest(context.Background()); err != nil {
		t.Fatalf("codex digest read the Claude login: %v", err)
	}
	operation := f.operation(t)
	f.supervisor.afterStart = func(supervisor.Spec) error { return nil }
	f.generator.Generate(context.Background(), operation)
	if f.supervisor.starts != 1 {
		t.Fatalf("codex intake did not start: starts=%d", f.supervisor.starts)
	}
	if strings.Contains(strings.Join(f.supervisor.spec.Args, " "), "CLAUDE_CODE_DISABLE_") {
		t.Fatalf("codex args carry Claude switches: %q", f.supervisor.spec.Args)
	}
}

type hostLoginSnapshot struct {
	data  []byte
	mode  os.FileMode
	mtime time.Time
}

func snapshotHostLogin(t *testing.T, path string) hostLoginSnapshot {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return hostLoginSnapshot{data: data, mode: info.Mode(), mtime: info.ModTime()}
}

func TestWorkIntakeNeverWritesTheLoginBackAndAlwaysCleansUp(t *testing.T) {
	rewrite := func(spec supervisor.Spec) error {
		home := jobHomeFromDockerArgs(spec.Args)
		if home == "" {
			return errors.New("job home not mounted")
		}
		return os.WriteFile(filepath.Join(home, ".claude", ".credentials.json"),
			[]byte(`{"claudeAiOauth":{"accessToken":"sk-ant-oat01-FAKErotatedbythejob0123456789","expiresAt":1,"refreshToken":"r"}}`), 0o600)
	}
	paths := map[string]func(*testing.T, *intakeFixture) v1.WorkIntakeProposalOperation{
		"success": func(t *testing.T, f *intakeFixture) v1.WorkIntakeProposalOperation {
			f.supervisor.afterStart = func(spec supervisor.Spec) error {
				if err := rewrite(spec); err != nil {
					return err
				}
				return writeClaudeStdout(validClaudeIntakeStdout)(spec)
			}
			return f.operation(t)
		},
		"invalid output": func(t *testing.T, f *intakeFixture) v1.WorkIntakeProposalOperation {
			f.supervisor.afterStart = func(spec supervisor.Spec) error {
				if err := rewrite(spec); err != nil {
					return err
				}
				return writeClaudeStdout(`{"type":"result","result":"not a proposal"}`)(spec)
			}
			return f.operation(t)
		},
		"policy lease failure": func(t *testing.T, f *intakeFixture) v1.WorkIntakeProposalOperation {
			lease := &workIntakeTestPolicyLease{failures: make(chan error, 1)}
			f.supervisor.process = &workIntakeTestProcess{done: make(chan struct{})}
			f.generator.acquireEffectivePolicy = func(context.Context, egresspolicy.Binding, time.Duration) (effectivePolicyLease, error) {
				return lease, nil
			}
			f.supervisor.afterStart = func(spec supervisor.Spec) error {
				lease.failures <- errors.New("lease revoked")
				return rewrite(spec)
			}
			return f.operation(t)
		},
		"supervisor start error": func(t *testing.T, f *intakeFixture) v1.WorkIntakeProposalOperation {
			f.supervisor.afterStart = func(spec supervisor.Spec) error {
				_ = rewrite(spec)
				return errors.New("start failed")
			}
			return f.operation(t)
		},
		"digest mismatch": func(t *testing.T, f *intakeFixture) v1.WorkIntakeProposalOperation {
			operation := f.operation(t)
			operation.ModelExecutionConfigDigest = strings.Repeat("0", 64)
			return operation
		},
	}
	for name, prepare := range paths {
		t.Run(name, func(t *testing.T) {
			f := newIntakeFixture(t, "claude", true, intakeLogin(intakeNow.Add(30*24*time.Hour), false))
			old := intakeNow.Add(-time.Hour)
			if err := os.Chtimes(f.credentials, old, old); err != nil {
				t.Fatal(err)
			}
			before := snapshotHostLogin(t, f.credentials)
			operation := prepare(t, f)
			result := f.generator.Generate(context.Background(), operation)
			after := snapshotHostLogin(t, f.credentials)
			if !bytes.Equal(before.data, after.data) || before.mode != after.mode || !before.mtime.Equal(after.mtime) {
				t.Fatalf("host login changed: %s", after.data)
			}
			if homes := f.remainingHomes(t); len(homes) != 0 {
				t.Fatalf("job homes left behind: %q", homes)
			}
			f.generator.claudeLogins.mu.Lock()
			jobs := len(f.generator.claudeLogins.jobs)
			f.generator.claudeLogins.mu.Unlock()
			if jobs != 0 || f.exchanges.Load() != 0 || f.refreshes.Load() != 0 {
				t.Fatalf("login sync ran: jobs=%d exchanges=%d refreshes=%d", jobs, f.exchanges.Load(), f.refreshes.Load())
			}
			assertNoIntakeDisclosure(t, f, result)
		})
	}
}

func assertNoIntakeDisclosure(t *testing.T, f *intakeFixture, result workIntakeProposalGenerationResult) {
	t.Helper()
	material, err := f.generator.modelExecutionConfigMaterial(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	surfaces := map[string]string{
		"spec args":       strings.Join(f.supervisor.spec.Args, "\x00"),
		"spec env":        strings.Join(f.supervisor.spec.Env, "\x00"),
		"digest material": string(material),
		"result":          fmt.Sprintf("%+v", result),
		"logs":            f.logs.String(),
	}
	if result.Outcome.Proposal != nil {
		surfaces["proposal"] = fmt.Sprintf("%+v", *result.Outcome.Proposal)
	}
	for name, surface := range surfaces {
		if strings.Contains(surface, intakeFakeToken) || strings.Contains(surface, "sk-ant-") {
			t.Fatalf("%s discloses a credential", name)
		}
	}
}

func intakeHomeTree(t *testing.T, home string) []string {
	t.Helper()
	var tree []string
	err := filepath.WalkDir(home, func(path string, _ os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path != home {
			relative, err := filepath.Rel(home, path)
			if err != nil {
				return err
			}
			tree = append(tree, relative)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(tree)
	return tree
}

func TestWorkIntakeArgvModeFollowsTheHomeItRunsWith(t *testing.T) {
	expires := intakeNow.Add(time.Hour)
	before, after := intakeNow, expires.Add(time.Minute)
	longLivedTree := []string{".claude", filepath.Join(".claude", ".credentials.json")}
	for _, clock := range []struct {
		name          string
		first, later  time.Time
		wantLongLived bool
	}{
		{name: "valid at the home, ended afterwards", first: before, later: after, wantLongLived: true},
		{name: "ended at the home, valid afterwards", first: after, later: before, wantLongLived: false},
	} {
		for _, advertised := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/advertised long-lived=%v", clock.name, advertised), func(t *testing.T) {
				f := newIntakeFixture(t, "claude", true, intakeLogin(expires, false))
				f.generator.now = func() time.Time {
					if advertised {
						return before
					}
					return after
				}
				operation := f.operation(t)
				var calls atomic.Int32
				f.generator.now = func() time.Time {
					if calls.Add(1) == 1 {
						return clock.first
					}
					return clock.later
				}
				var tree []string
				f.supervisor.afterStart = func(spec supervisor.Spec) error {
					tree = intakeHomeTree(t, jobHomeFromDockerArgs(spec.Args))
					return writeClaudeStdout(validClaudeIntakeStdout)(spec)
				}
				result := f.generator.Generate(context.Background(), operation)
				if advertised != clock.wantLongLived {
					if result.ProviderStarted || f.supervisor.starts != 0 {
						t.Fatalf("a run started whose argv does not match the advertised digest: %q", f.supervisor.spec.Args)
					}
					return
				}
				if !result.ProviderStarted || f.supervisor.starts != 1 {
					t.Fatalf("result = %+v starts=%d", result, f.supervisor.starts)
				}
				joined := strings.Join(f.supervisor.spec.Args, " ")
				argvLongLived := strings.Contains(joined, "--safe-mode") && !strings.Contains(joined, "--bare")
				homeLongLived := slices.Equal(tree, longLivedTree)
				if argvLongLived != homeLongLived || argvLongLived != clock.wantLongLived {
					t.Fatalf("argv long-lived = %v, home long-lived = %v (tree %q), want %v", argvLongLived, homeLongLived, tree, clock.wantLongLived)
				}
				if !homeLongLived && !slices.Contains(tree, ".claude.json") {
					t.Fatalf("zero-mode home is not the PrepareHome home: %q", tree)
				}
			})
		}
	}
}

func TestWorkIntakeExecutionConfigDigestFollowsTheLoginKind(t *testing.T) {
	longLived := newIntakeFixture(t, "claude", true, intakeLogin(intakeNow.Add(30*24*time.Hour), false))
	longLivedDigest, err := longLived.generator.ModelExecutionConfigDigest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	longLived.supervisor.afterStart = writeClaudeStdout(validClaudeIntakeStdout)
	operation := longLived.operation(t)
	if operation.ModelExecutionConfigDigest != longLivedDigest {
		t.Fatal("digest is not deterministic")
	}
	if result := longLived.generator.Generate(context.Background(), operation); !result.ProviderStarted {
		t.Fatalf("long-lived run did not pass the digest comparison: %+v", result)
	}
	refreshing := newIntakeFixture(t, "claude", true, intakeLogin(intakeNow.Add(time.Hour), true))
	refreshingDigest, err := refreshing.generator.ModelExecutionConfigDigest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	none := newIntakeFixture(t, "claude", false, "")
	noneDigest, err := none.generator.ModelExecutionConfigDigest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if longLivedDigest == refreshingDigest || longLivedDigest == noneDigest {
		t.Fatal("the digest does not bind the login kind")
	}

	expiring := newIntakeFixture(t, "claude", true, intakeLogin(intakeNow.Add(time.Minute), false))
	operation = expiring.operation(t)
	expiring.generator.now = func() time.Time { return intakeNow.Add(2 * time.Minute) }
	result := expiring.generator.Generate(context.Background(), operation)
	if result.ProviderStarted || result.Outcome.Kind != v1.WorkIntakeProposalRetryableFailure ||
		result.Outcome.Code != v1.WorkIntakeProposalProviderUnavailable || expiring.supervisor.starts != 0 {
		t.Fatalf("expired login result = %+v starts=%d", result, expiring.supervisor.starts)
	}
	if homes := expiring.remainingHomes(t); len(homes) != 0 {
		t.Fatalf("homes = %q", homes)
	}
}
