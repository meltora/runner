package updaterconfig

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const productionRendering = `enabled: true
manifest_url: https://updates.meltora.dev/updates/production/manifest.json
channel: production
trust_file: /etc/meltora-runner/update-trust.json
allowed_origins:
  - https://updates.meltora.dev
expected_runner_user: meltora-runner
prepare_timeout: 2m
preflight_timeout: 1m
health_timeout: 2m
service_timeout: 1m
max_archive_bytes: 536870912
max_file_bytes: 268435456
retain_versions: 3
`

func validProduction() Config {
	return Config{Enabled: true, ManifestURL: "https://updates.meltora.dev/updates/production/manifest.json", Channel: "production", TrustFile: TrustFile, AllowedOrigins: []string{"https://updates.meltora.dev"}, ExpectedRunnerUser: RunnerUser, PrepareTimeout: Duration{2 * time.Minute}, PreflightTimeout: Duration{time.Minute}, HealthTimeout: Duration{2 * time.Minute}, ServiceTimeout: Duration{time.Minute}, MaxArchiveBytes: 1 << 29, MaxFileBytes: 1 << 28, RetainVersions: 3}
}

func TestShippedProductionRenderingPasses(t *testing.T) {
	t.Parallel()
	cfg, err := Parse([]byte(productionRendering))
	if err != nil {
		t.Fatal(err)
	}
	if err := Validate(cfg, "production"); err != nil {
		t.Fatalf("production rendering refused: %v", err)
	}
}

func TestShippedTemplateRendersAValidConfigForEveryChannel(t *testing.T) {
	t.Parallel()
	template, err := os.ReadFile(filepath.Join("..", "..", "packaging", "updater.yaml.tmpl"))
	if err != nil {
		t.Fatal(err)
	}
	for _, channel := range []string{"production", "staging", "develop"} {
		for _, enabled := range []string{"true", "false"} {
			rendered := strings.NewReplacer("__MELTORA_RUNNER_UPDATE_ENABLED__", enabled, "__MELTORA_RUNNER_UPDATE_ORIGIN__", "https://updates.meltora.dev", "__MELTORA_RUNNER_UPDATE_CHANNEL__", channel).Replace(string(template))
			cfg, err := Parse([]byte(rendered))
			if err != nil {
				t.Fatalf("%s/%s: %v", channel, enabled, err)
			}
			if err := Validate(cfg, channel); err != nil {
				t.Fatalf("%s/%s refused: %v", channel, enabled, err)
			}
			if cfg.Enabled != (enabled == "true") || cfg.Channel != channel {
				t.Fatalf("%s/%s rendered %+v", channel, enabled, cfg)
			}
		}
	}
	if rendered := strings.NewReplacer("__MELTORA_RUNNER_UPDATE_ENABLED__", "true", "__MELTORA_RUNNER_UPDATE_ORIGIN__", "https://updates.meltora.dev", "__MELTORA_RUNNER_UPDATE_CHANNEL__", "production").Replace(string(template)); rendered != productionRendering {
		t.Fatalf("production rendering drifted from the reference:\n%s", rendered)
	}
}

func TestDisabledConfigNeedsNoBuildChannel(t *testing.T) {
	t.Parallel()
	if err := Validate(Config{}, ""); err != nil {
		t.Fatal(err)
	}
	if err := Validate(Config{}, SourceChannel); err != nil {
		t.Fatal(err)
	}
}

func TestEnabledConfigRefusals(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		mutate       func(*Config)
		buildChannel string
		message      string
	}{
		"stable channel": {func(c *Config) {
			c.Channel = "stable"
			c.ManifestURL = "https://updates.meltora.dev/updates/stable/manifest.json"
		}, "production", `channel "stable" must be production, staging or develop`},
		"channel differs from build": {func(c *Config) {
			c.Channel = "staging"
			c.ManifestURL = "https://updates.meltora.dev/updates/staging/manifest.json"
		}, "production", `channel "staging" does not match this build's production channel`},
		"source build":        {func(*Config) {}, SourceChannel, "this source build cannot install signed updates; set enabled: false"},
		"empty build channel": {func(*Config) {}, "", "this source build cannot install signed updates; set enabled: false"},
		"origin not allowed":  {func(c *Config) { c.ManifestURL = "https://mirror.meltora.dev/updates/production/manifest.json" }, "production", "manifest_url origin https://mirror.meltora.dev is not in allowed_origins"},
		"wrong path":          {func(c *Config) { c.ManifestURL = "https://updates.meltora.dev/updates/production/latest.json" }, "production", "manifest_url path must be /updates/production/manifest.json"},
		"query":               {func(c *Config) { c.ManifestURL += "?x=1" }, "production", "manifest_url must be an HTTPS URL without user info, query or fragment"},
		"http manifest":       {func(c *Config) { c.ManifestURL = "http://updates.meltora.dev/updates/production/manifest.json" }, "production", "manifest_url must be an HTTPS URL without user info, query or fragment"},
		"placeholder origin": {func(c *Config) {
			c.AllowedOrigins = []string{"https://updates.ourplatform.com"}
			c.ManifestURL = "https://updates.ourplatform.com/updates/production/manifest.json"
		}, "production", "origin https://updates.ourplatform.com is a placeholder; use the real update origin"},
		"example origin":    {func(c *Config) { c.AllowedOrigins = []string{"https://example.com", "https://updates.meltora.dev"} }, "production", "origin https://example.com is a placeholder; use the real update origin"},
		"example subdomain": {func(c *Config) { c.AllowedOrigins = []string{"https://cdn.example.com", "https://updates.meltora.dev"} }, "production", "origin https://cdn.example.com is a placeholder; use the real update origin"},
		"http origin":       {func(c *Config) { c.AllowedOrigins = []string{"http://updates.meltora.dev"} }, "production", "allowed_origins must contain HTTPS origins"},
		"path origin":       {func(c *Config) { c.AllowedOrigins = []string{"https://updates.meltora.dev/updates"} }, "production", "allowed_origins must contain HTTPS origins"},
		"legacy trust file": {func(c *Config) { c.TrustFile = "/etc/our-runner/update-trust.json" }, "production", "enabled updater requires manifest_url, channel, fixed trust_file, allowed_origins, and expected_runner_user"},
		"legacy user":       {func(c *Config) { c.ExpectedRunnerUser = "our-runner" }, "production", "enabled updater requires manifest_url, channel, fixed trust_file, allowed_origins, and expected_runner_user"},
		"no timeouts":       {func(c *Config) { c.HealthTimeout = Duration{} }, "production", "all updater timeouts are required"},
		"sizes":             {func(c *Config) { c.MaxArchiveBytes = 0 }, "production", "invalid updater size or retention policy"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			cfg := validProduction()
			tc.mutate(&cfg)
			err := Validate(cfg, tc.buildChannel)
			if err == nil || err.Error() != tc.message {
				t.Fatalf("Validate() = %v, want %q", err, tc.message)
			}
		})
	}
}

func TestStagingAndDevelopValidateForTheirBuild(t *testing.T) {
	t.Parallel()
	for _, channel := range []string{"staging", "develop"} {
		cfg := validProduction()
		cfg.Channel = channel
		cfg.ManifestURL = "https://updates.meltora.dev/updates/" + channel + "/manifest.json"
		if err := Validate(cfg, channel); err != nil {
			t.Fatalf("%s: %v", channel, err)
		}
	}
}

func TestParseIsStrict(t *testing.T) {
	t.Parallel()
	if _, err := Parse([]byte(productionRendering + "unknown_field: true\n")); err == nil {
		t.Fatal("unknown field accepted")
	}
	if _, err := Parse([]byte("enabled: false\n---\nenabled: false\n")); err == nil {
		t.Fatal("trailing document accepted")
	}
	if _, err := Parse([]byte("prepare_timeout: bad\n")); err == nil {
		t.Fatal("bad duration accepted")
	}
	if _, err := Parse([]byte("prepare_timeout: {a: 1}\n")); err == nil {
		t.Fatal("mapping duration accepted")
	}
}

func TestLoadModes(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		mode os.FileMode
		ok   bool
	}{
		"0600": {0o600, true},
		"0640": {0o640, true},
		"0660": {0o660, false},
		"0644": {0o644, false},
		"0604": {0o604, false},
		"0700": {0o700, false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "updater.yaml")
			if err := os.WriteFile(path, []byte(productionRendering), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(path, tc.mode); err != nil {
				t.Fatal(err)
			}
			_, err := Load(path, LoadOptions{BuildChannel: "production"})
			if tc.ok && err != nil {
				t.Fatalf("mode %v refused: %v", tc.mode, err)
			}
			if !tc.ok && (err == nil || err.Error() != "config must be a private bounded regular file") {
				t.Fatalf("mode %v: err=%v", tc.mode, err)
			}
		})
	}
}

func TestLoadRefusesNonRootOwnerWhenRequired(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("running as root")
	}
	path := filepath.Join(t.TempDir(), "updater.yaml")
	if err := os.WriteFile(path, []byte(productionRendering), 0o640); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path, LoadOptions{RequireRoot: true, BuildChannel: "production"}); err == nil || err.Error() != "config must be owned by root" {
		t.Fatalf("err=%v", err)
	}
}

func TestLoadBoundaries(t *testing.T) {
	t.Parallel()
	if _, err := Load("relative.yaml", LoadOptions{}); err == nil {
		t.Fatal("relative path accepted")
	}
	dir := t.TempDir()
	if _, err := Load(filepath.Join(dir, "missing.yaml"), LoadOptions{}); !os.IsNotExist(err) {
		t.Fatalf("missing err=%v", err)
	}
	link := filepath.Join(dir, "link.yaml")
	target := filepath.Join(dir, "target.yaml")
	if err := os.WriteFile(target, []byte(productionRendering), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(link, LoadOptions{}); err == nil {
		t.Fatal("symlink accepted")
	}
	empty := filepath.Join(dir, "empty.yaml")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(empty, LoadOptions{}); err == nil {
		t.Fatal("empty accepted")
	}
	invalid := filepath.Join(dir, "invalid.yaml")
	if err := os.WriteFile(invalid, []byte(strings.Replace(productionRendering, "channel: production", "channel: stable", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(invalid, LoadOptions{BuildChannel: "production"}); err == nil {
		t.Fatal("invalid config accepted")
	}
}

func TestSetEnabledRewritesOnlyTheValue(t *testing.T) {
	t.Parallel()
	raw := []byte("# kept\nenabled: true   # inline\nchannel: production\n")
	off, changed, err := SetEnabled(raw, false)
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	if string(off) != "# kept\nenabled: false   # inline\nchannel: production\n" {
		t.Fatalf("off=%q", off)
	}
	again, changed, err := SetEnabled(off, false)
	if err != nil || changed || string(again) != string(off) {
		t.Fatalf("idempotent off changed=%v err=%v", changed, err)
	}
	on, changed, err := SetEnabled(off, true)
	if err != nil || !changed || string(on) != "# kept\nenabled: true   # inline\nchannel: production\n" {
		t.Fatalf("on=%q changed=%v err=%v", on, changed, err)
	}
	if _, _, err := SetEnabled([]byte("channel: production\n"), true); err == nil {
		t.Fatal("missing enabled line accepted")
	}
	if _, _, err := SetEnabled([]byte("enabled: true\nenabled: false\n"), true); err == nil {
		t.Fatal("duplicate enabled lines accepted")
	}
	if _, _, err := SetEnabled([]byte("enabled: yes\n"), true); err == nil {
		t.Fatal("non-boolean enabled accepted")
	}
}
