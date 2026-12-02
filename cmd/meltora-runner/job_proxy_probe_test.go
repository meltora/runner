package main

import "testing"

func TestParseJobProxyProbeFlags(t *testing.T) {
	flags, err := parseJobProxyProbeFlags([]string{"--proxy", "10.9.0.2:3128", "--allowed", "api.anthropic.com", "--blocked", "registry.npmjs.org"})
	if err != nil {
		t.Fatal(err)
	}
	if flags.proxy != "10.9.0.2:3128" || flags.allowed != "api.anthropic.com" || flags.blocked != "registry.npmjs.org" {
		t.Fatalf("flags = %+v", flags)
	}
	for name, args := range map[string][]string{
		"no proxy":      {"--allowed", "a.example.com", "--blocked", "b.example.com"},
		"no allowed":    {"--proxy", "10.9.0.2:3128", "--blocked", "b.example.com"},
		"no blocked":    {"--proxy", "10.9.0.2:3128", "--allowed", "a.example.com"},
		"proxy no port": {"--proxy", "10.9.0.2", "--allowed", "a.example.com", "--blocked", "b.example.com"},
		"positional":    {"--proxy", "10.9.0.2:3128", "--allowed", "a.example.com", "--blocked", "b.example.com", "extra"},
	} {
		if _, err := parseJobProxyProbeFlags(args); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
}

func TestRunCLIDispatchesJobProxyProbe(t *testing.T) {
	if code := runCLI([]string{"job-proxy-probe"}); code == 0 {
		t.Fatal("job-proxy-probe without flags succeeded")
	}
}
