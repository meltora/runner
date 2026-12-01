package legacyenv

import (
	"bytes"
	"strings"
	"testing"
)

func TestLookupResolvesEachCase(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name        string
		env         map[string]string
		want        string
		wantWarning string
		wantErr     string
	}{
		{name: "new name only", env: map[string]string{"MELTORA_RUNNER_VERSION": "v0.5.0"}, want: "v0.5.0"},
		{name: "legacy name only", env: map[string]string{"OUR_RUNNER_VERSION": "v0.5.1"}, want: "v0.5.1", wantWarning: "OUR_RUNNER_VERSION is deprecated; use MELTORA_RUNNER_VERSION\n"},
		{name: "both equal", env: map[string]string{"MELTORA_RUNNER_VERSION": "v0.5.0", "OUR_RUNNER_VERSION": "v0.5.0"}, want: "v0.5.0"},
		{name: "both different", env: map[string]string{"MELTORA_RUNNER_VERSION": "v0.5.0", "OUR_RUNNER_VERSION": "v0.4.4"}, wantErr: "set only MELTORA_RUNNER_VERSION; OUR_RUNNER_VERSION is deprecated and differs"},
		{name: "neither", env: map[string]string{}, want: ""},
		{name: "empty values count as unset", env: map[string]string{"MELTORA_RUNNER_VERSION": "", "OUR_RUNNER_VERSION": ""}, want: ""},
		{name: "empty new name falls back to legacy", env: map[string]string{"MELTORA_RUNNER_VERSION": "", "OUR_RUNNER_VERSION": "v0.5.2"}, want: "v0.5.2", wantWarning: "OUR_RUNNER_VERSION is deprecated; use MELTORA_RUNNER_VERSION\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var warnings bytes.Buffer
			source := NewSource(func(key string) string { return tc.env[key] }, &warnings)
			got, err := source.Lookup("VERSION")
			if tc.wantErr != "" {
				if err == nil || err.Error() != tc.wantErr {
					t.Fatalf("Lookup error = %v, want %q", err, tc.wantErr)
				}
				if got != "" || warnings.Len() != 0 {
					t.Fatalf("conflict returned %q and warned %q", got, warnings.String())
				}
				return
			}
			if err != nil {
				t.Fatalf("Lookup: %v", err)
			}
			if got != tc.want {
				t.Fatalf("Lookup = %q, want %q", got, tc.want)
			}
			if warnings.String() != tc.wantWarning {
				t.Fatalf("warning = %q, want %q", warnings.String(), tc.wantWarning)
			}
		})
	}
}

func TestLookupWarnsOncePerVariable(t *testing.T) {
	t.Parallel()
	var warnings bytes.Buffer
	env := map[string]string{"OUR_RUNNER_VERSION": "v1", "OUR_RUNNER_CHANNEL": "develop"}
	source := NewSource(func(key string) string { return env[key] }, &warnings)
	for range 3 {
		if _, err := source.Lookup("VERSION"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := source.Lookup("CHANNEL"); err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(warnings.String(), "\n"); got != 2 {
		t.Fatalf("warnings = %q, want one line per variable", warnings.String())
	}
}

func TestNamesSpellBothPrefixes(t *testing.T) {
	t.Parallel()
	if Name("DEVELOPMENT_TRUST_ROOTS_FILE") != "MELTORA_RUNNER_DEVELOPMENT_TRUST_ROOTS_FILE" {
		t.Fatal(Name("DEVELOPMENT_TRUST_ROOTS_FILE"))
	}
	if LegacyName("DEVELOPMENT_TRUST_ROOTS_FILE") != "OUR_RUNNER_DEVELOPMENT_TRUST_ROOTS_FILE" {
		t.Fatal(LegacyName("DEVELOPMENT_TRUST_ROOTS_FILE"))
	}
}
