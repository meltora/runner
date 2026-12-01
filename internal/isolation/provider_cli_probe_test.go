package isolation

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const testProbeImage = "registry.example.test/job@sha256:abc"

func recordingProbeRun(output string, err error, calls *[][]string) func(context.Context, []string) ([]byte, error) {
	return func(_ context.Context, args []string) ([]byte, error) {
		*calls = append(*calls, append([]string(nil), args...))
		return []byte(output), err
	}
}

func TestProviderCLIProbeRunsOneHardenedContainerAsTheJobUser(t *testing.T) {
	var calls [][]string
	prober := ProviderCLIProber{Run: recordingProbeRun("2.1.299 (Claude Code)\n----\nUsage: claude\n  --restricted  x\n\n----end\n", nil, &calls)}
	result, err := prober.Probe(context.Background(), testProbeImage, "claude", "runner-1", testRootlessMapping)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"run", "--rm", "--user", "10001:10001", "--cap-drop", "ALL", "--security-opt", "no-new-privileges",
		"--network", "none", "--read-only", "--tmpfs", "/tmp:rw,nosuid,nodev,size=16m", "--log-driver", "none",
		"--pids-limit", "64", "--memory", "1g", "--label", "com.ourplatform.runner-id=runner-1", "--pull=never", testProbeImage,
		"sh", "-c", `"$0" --version && printf "%s\n" "----" && "$0" --help > "${TMPDIR:-/tmp}/provider-cli-help" && cat "${TMPDIR:-/tmp}/provider-cli-help" && printf "\n%s\n" "----end"`, "claude",
	}
	if len(calls) != 1 || !reflect.DeepEqual(calls[0], want) {
		t.Fatalf("docker calls = %q\nwant %q", calls, want)
	}
	if result.Version != "2.1.299 (Claude Code)" || result.Help != "Usage: claude\n  --restricted  x\n" {
		t.Fatalf("result = %+v", result)
	}
}

func TestProviderCLIProbePassesAnAbsoluteBinaryAsAPositionalArgument(t *testing.T) {
	var calls [][]string
	prober := ProviderCLIProber{Run: recordingProbeRun("1.0\n----\n\n----end\n", nil, &calls)}
	if _, err := prober.Probe(context.Background(), testProbeImage, "/opt/tools/claude", "doctor", testIdentityMapping); err != nil {
		t.Fatal(err)
	}
	args := calls[0]
	if args[len(args)-1] != "/opt/tools/claude" || strings.Contains(args[len(args)-2], "/opt/tools/claude") || args[3] != "1000:1000" {
		t.Fatalf("args = %q", args)
	}
}

func TestProviderCLIProbeRefusesInvalidInputsBeforeRunningDocker(t *testing.T) {
	for name, test := range map[string]struct {
		image, binary, runner string
		mapping               UserMapping
		want                  string
	}{
		"unresolved mapping":  {testProbeImage, "claude", "runner-1", UserMapping{}, "has not been resolved"},
		"invalid image":       {"-bad", "claude", "runner-1", testRootlessMapping, "valid job image reference"},
		"empty image":         {"", "claude", "runner-1", testRootlessMapping, "valid job image reference"},
		"invalid runner":      {testProbeImage, "claude", "runner 1", testRootlessMapping, "valid runner label"},
		"empty binary":        {testProbeImage, "", "runner-1", testRootlessMapping, "provider binary"},
		"option binary":       {testProbeImage, "--help", "runner-1", testRootlessMapping, "provider binary"},
		"whitespace binary":   {testProbeImage, "claude x", "runner-1", testRootlessMapping, "provider binary"},
		"tab binary":          {testProbeImage, "claude\t", "runner-1", testRootlessMapping, "provider binary"},
		"control binary":      {testProbeImage, "claude\x00", "runner-1", testRootlessMapping, "provider binary"},
		"newline binary":      {testProbeImage, "claude\n", "runner-1", testRootlessMapping, "provider binary"},
		"relative path":       {testProbeImage, "bin/claude", "runner-1", testRootlessMapping, "provider binary"},
		"dot relative path":   {testProbeImage, "./claude", "runner-1", testRootlessMapping, "provider binary"},
		"unicode space":       {testProbeImage, "claude ", "runner-1", testRootlessMapping, "provider binary"},
		"delete control char": {testProbeImage, "claude\x7f", "runner-1", testRootlessMapping, "provider binary"},
	} {
		t.Run(name, func(t *testing.T) {
			var calls [][]string
			prober := ProviderCLIProber{Run: recordingProbeRun("1\n----\n", nil, &calls)}
			_, err := prober.Probe(context.Background(), test.image, test.binary, test.runner, test.mapping)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("err = %v, want %q", err, test.want)
			}
			if len(calls) != 0 {
				t.Fatalf("docker ran: %q", calls)
			}
		})
	}
}

func TestProviderCLIProbeParsesAndBoundsTheVersionLine(t *testing.T) {
	long := strings.Repeat("é", 100)
	for name, test := range map[string]struct {
		output, version, help, err string
	}{
		"trimmed":            {"  2.1.299 (Claude Code)  \r\nextra\n----\nhelp\n----end\n", "2.1.299 (Claude Code)", "help", ""},
		"control characters": {"2.1\x1b[31m.299\x00\n----\n\n----end\n", "2.1[31m.299", "", ""},
		"rune boundary":      {long + "\n----\n\n----end\n", strings.Repeat("é", 64), "", ""},
		"missing separator":  {"2.1.299 (Claude Code)\nUsage", "", "", "malformed"},
		"missing end":        {"2.1.299 (Claude Code)\n----\nUsage\n", "", "", "incomplete"},
		"empty version":      {"\n----\nUsage\n----end\n", "", "", "no version"},
		"control only":       {"\x01\x02\n----\nUsage\n----end\n", "", "", "no version"},
	} {
		t.Run(name, func(t *testing.T) {
			var calls [][]string
			prober := ProviderCLIProber{Run: recordingProbeRun(test.output, nil, &calls)}
			result, err := prober.Probe(context.Background(), testProbeImage, "claude", "runner-1", testRootlessMapping)
			if test.err != "" {
				if err == nil || !strings.Contains(err.Error(), test.err) {
					t.Fatalf("err = %v, want %q", err, test.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if result.Version != test.version || result.Help != test.help {
				t.Fatalf("result = %+v", result)
			}
		})
	}
}

func pipeTruncatingProviderCLI(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	help := "Usage: claude [options]\n\nOptions:\n" + strings.Repeat("  --padding-option  "+strings.Repeat("x", 60)+"\n", 300) +
		"  --tools <tools...>  Specify the list of available tools\n  --verbose  Override verbose mode\n"
	if err := os.WriteFile(filepath.Join(dir, "help.txt"), []byte(help), 0o600); err != nil {
		t.Fatal(err)
	}
	cli := filepath.Join(dir, "claude")
	script := "#!/bin/sh\ncase \"$1\" in\n--version) printf '%s\\n' '2.1.299 (Claude Code)' ;;\n" +
		"--help) if [ -p /dev/stdout ]; then head -c 16384 \"" + filepath.Join(dir, "help.txt") + "\"; else cat \"" + filepath.Join(dir, "help.txt") + "\"; fi ;;\nesac\n"
	if err := os.WriteFile(cli, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return cli, help
}

func TestProviderCLIProbeReadsTheFullHelpFromACLIThatDropsOutputOnAFullPipe(t *testing.T) {
	cli, help := pipeTruncatingProviderCLI(t)
	tmp := t.TempDir()
	prober := ProviderCLIProber{Run: func(ctx context.Context, args []string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, "sh", "-c", args[len(args)-2], cli)
		cmd.Env = []string{"PATH=/usr/bin:/bin", "TMPDIR=" + tmp}
		return cmd.Output()
	}}
	result, err := prober.Probe(context.Background(), testProbeImage, "claude", "runner-1", testRootlessMapping)
	if err != nil {
		t.Fatal(err)
	}
	if result.Help != help {
		t.Fatalf("help has %d bytes, want %d; tail %q", len(result.Help), len(help), result.Help[max(0, len(result.Help)-80):])
	}
}

func TestProviderCLIProbeRefusesOutputThatLostItsTail(t *testing.T) {
	var calls [][]string
	prober := ProviderCLIProber{Run: recordingProbeRun("2.1.299 (Claude Code)\n----\nUsage: claude\n  --restricted  x\n  --str", nil, &calls)}
	_, err := prober.Probe(context.Background(), testProbeImage, "claude", "runner-1", testRootlessMapping)
	if err == nil || !strings.Contains(err.Error(), "incomplete") {
		t.Fatalf("err = %v", err)
	}
}

func TestProviderCLIProbeWrapsARunFailure(t *testing.T) {
	var calls [][]string
	prober := ProviderCLIProber{Run: recordingProbeRun("", errors.New("exit status 127: claude: not found"), &calls)}
	_, err := prober.Probe(context.Background(), testProbeImage, "claude", "runner-1", testRootlessMapping)
	if err == nil || !strings.Contains(err.Error(), "probe claude in the job image") || !strings.Contains(err.Error(), "claude: not found") {
		t.Fatalf("err = %v", err)
	}
}

func TestProviderCLIProbeDefaultRunnerCapsOutputAndReportsStderr(t *testing.T) {
	installFakeDocker(t, `
case "$*" in
  *runner-ok*) printf '2.1.299 (Claude Code)\n----\nUsage: claude\n\n----end\n' ;;
  *runner-big*) i=0; while [ $i -lt 70 ]; do head -c 1024 /dev/zero | tr '\0' 'x'; i=$((i+1)); done ;;
  *runner-err*) i=0; while [ $i -lt 40 ]; do head -c 1024 /dev/zero | tr '\0' 'e' >&2; i=$((i+1)); done; exit 3 ;;
esac`)
	t.Setenv("PATH", os.Getenv("PATH")+":/usr/bin:/bin")
	result, err := ProbeProviderCLI(context.Background(), testProbeImage, "claude", "runner-ok", testRootlessMapping)
	if err != nil || result.Version != "2.1.299 (Claude Code)" || result.Help != "Usage: claude\n" {
		t.Fatalf("result = %+v err = %v", result, err)
	}
	if _, err := ProbeProviderCLI(context.Background(), testProbeImage, "claude", "runner-big", testRootlessMapping); err == nil || !strings.Contains(err.Error(), "exceeds 64 KiB") {
		t.Fatalf("oversized output err = %v", err)
	}
	_, err = ProbeProviderCLI(context.Background(), testProbeImage, "claude", "runner-err", testRootlessMapping)
	if err == nil || !strings.Contains(err.Error(), "exit status 3") || !strings.Contains(err.Error(), "eeee") || len(err.Error()) > 33<<10 {
		t.Fatalf("stderr err length %d: %.200v", len(err.Error()), err)
	}
}
