package main

import (
	"bytes"
	"strings"
	"testing"
)

const legacyCommandWarningLine = "our-runner is now meltora-runner; the our-runner name will be removed in the next minor release\n"

func TestRunEntryWarnsOnceWhenInvokedThroughTheLegacyName(t *testing.T) {
	for name, tc := range map[string]struct {
		argv  []string
		warns bool
	}{
		"compatibility link": {[]string{"/usr/bin/our-runner", "version"}, true},
		"bare legacy name":   {[]string{"our-runner", "version"}, true},
		"macOS legacy link":  {[]string{"/usr/local/bin/our-runner", "version"}, true},
		"new name":           {[]string{"/usr/bin/meltora-runner", "version"}, false},
		"updater name":       {[]string{"/usr/bin/our-runner-updater", "version"}, false},
		"legacy backup":      {[]string{"/usr/local/bin/our-runner.pre-meltora", "version"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			var warnings bytes.Buffer
			if code := runEntry(tc.argv, &warnings); code != 0 {
				t.Fatalf("exit = %d", code)
			}
			want := ""
			if tc.warns {
				want = legacyCommandWarningLine
			}
			if warnings.String() != want {
				t.Fatalf("warnings = %q, want %q", warnings.String(), want)
			}
		})
	}
}

func TestLegacyNameWarningSkipsCommandsSpawnedInsideJobs(t *testing.T) {
	for _, command := range []string{"mcp-serve", "hook-event", "plan-command-guard", "claude-login-exchange", "claude-login-refresh", "claude-setup-token"} {
		var warnings bytes.Buffer
		warnLegacyCommandName("/usr/local/bin/our-runner", []string{command}, &warnings)
		if warnings.Len() != 0 {
			t.Fatalf("%s warned: %q", command, warnings.String())
		}
	}
	var warnings bytes.Buffer
	warnLegacyCommandName("/usr/bin/our-runner", []string{"status", "--json"}, &warnings)
	if warnings.String() != legacyCommandWarningLine {
		t.Fatalf("status warning = %q", warnings.String())
	}
}

func TestUsageNamesTheMeltoraCommand(t *testing.T) {
	var output bytes.Buffer
	writeUsage(&output)
	text := output.String()
	if !strings.HasPrefix(text, "meltora-runner — ") || !strings.Contains(text, "\nusage: meltora-runner <command> [flags]\n") {
		t.Fatalf("usage = %q", text)
	}
	if strings.Contains(text, "our-runner") {
		t.Fatalf("usage still names the old command: %q", text)
	}
}
