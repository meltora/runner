package updaterconfig

import (
	"bytes"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	DefaultPath   = "/etc/meltora-runner/updater.yaml"
	TrustFile     = "/etc/meltora-runner/update-trust.json"
	RunnerUser    = "meltora-runner"
	SourceChannel = "source"
	maxConfigSize = 256 << 10
)

var releaseChannels = map[string]bool{"production": true, "staging": true, "develop": true}

var placeholderDomains = []string{"ourplatform.com", "example.com"}

type Duration struct{ time.Duration }

func (d *Duration) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind != yaml.ScalarNode {
		return fmt.Errorf("duration must be a string")
	}
	parsed, err := time.ParseDuration(n.Value)
	if err != nil || parsed <= 0 {
		return fmt.Errorf("invalid duration %q", n.Value)
	}
	d.Duration = parsed
	return nil
}

type Config struct {
	Enabled            bool     `yaml:"enabled"`
	ManifestURL        string   `yaml:"manifest_url"`
	Channel            string   `yaml:"channel"`
	TrustFile          string   `yaml:"trust_file"`
	AllowedOrigins     []string `yaml:"allowed_origins"`
	ExpectedRunnerUser string   `yaml:"expected_runner_user"`
	PrepareTimeout     Duration `yaml:"prepare_timeout"`
	PreflightTimeout   Duration `yaml:"preflight_timeout"`
	HealthTimeout      Duration `yaml:"health_timeout"`
	ServiceTimeout     Duration `yaml:"service_timeout"`
	MaxArchiveBytes    int64    `yaml:"max_archive_bytes"`
	MaxFileBytes       int64    `yaml:"max_file_bytes"`
	RetainVersions     int      `yaml:"retain_versions"`
}

type LoadOptions struct {
	RequireRoot  bool
	BuildChannel string
}

func Parse(raw []byte) (Config, error) {
	var cfg Config
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(&cfg); err != nil {
		return Config{}, err
	}
	var extra any
	if dec.Decode(&extra) != io.EOF {
		return Config{}, fmt.Errorf("config has trailing YAML documents")
	}
	return cfg, nil
}

func ReadRaw(path string, requireRoot bool) ([]byte, os.FileInfo, error) {
	if !filepath.IsAbs(path) {
		return nil, nil, fmt.Errorf("config path must be absolute")
	}
	// #nosec G703 -- the absolute path is lstat-checked for type, mode, size and owner before it is read.
	info, err := os.Lstat(path)
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Mode().Perm()&0o137 != 0 || info.Size() <= 0 || info.Size() > maxConfigSize {
		return nil, nil, fmt.Errorf("config must be a private bounded regular file")
	}
	if requireRoot && !RootOwned(info) {
		return nil, nil, fmt.Errorf("config must be owned by root")
	}
	// #nosec G304,G703 -- the absolute path was lstat-checked immediately above.
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	return raw, info, nil
}

func Load(path string, opts LoadOptions) (Config, error) {
	raw, _, err := ReadRaw(path, opts.RequireRoot)
	if err != nil {
		return Config{}, err
	}
	cfg, err := Parse(raw)
	if err != nil {
		return Config{}, err
	}
	if err := Validate(cfg, opts.BuildChannel); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func RootOwned(info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && st.Uid == 0
}

func Validate(c Config, buildChannel string) error {
	if !c.Enabled {
		return nil
	}
	if c.ManifestURL == "" || c.Channel == "" || c.TrustFile != TrustFile || c.ExpectedRunnerUser != RunnerUser || len(c.AllowedOrigins) == 0 {
		return fmt.Errorf("enabled updater requires manifest_url, channel, fixed trust_file, allowed_origins, and expected_runner_user")
	}
	if !releaseChannels[c.Channel] {
		return fmt.Errorf("channel %q must be production, staging or develop", c.Channel)
	}
	if buildChannel == "" || buildChannel == SourceChannel {
		return fmt.Errorf("this source build cannot install signed updates; set enabled: false")
	}
	if c.Channel != buildChannel {
		return fmt.Errorf("channel %q does not match this build's %s channel", c.Channel, buildChannel)
	}
	manifest, err := url.Parse(c.ManifestURL)
	if err != nil || manifest.Scheme != "https" || manifest.Host == "" || manifest.User != nil || manifest.RawQuery != "" || manifest.ForceQuery || manifest.Fragment != "" {
		return fmt.Errorf("manifest_url must be an HTTPS URL without user info, query or fragment")
	}
	allowed := map[string]bool{}
	for _, origin := range c.AllowedOrigins {
		u, err := url.Parse(origin)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
			return fmt.Errorf("allowed_origins must contain HTTPS origins")
		}
		if placeholderHost(u.Hostname()) {
			return fmt.Errorf("origin %s is a placeholder; use the real update origin", origin)
		}
		allowed[u.Scheme+"://"+strings.ToLower(u.Host)] = true
	}
	manifestOrigin := manifest.Scheme + "://" + strings.ToLower(manifest.Host)
	if !allowed[manifestOrigin] {
		return fmt.Errorf("manifest_url origin %s is not in allowed_origins", manifestOrigin)
	}
	if want := "/updates/" + c.Channel + "/manifest.json"; manifest.Path != want {
		return fmt.Errorf("manifest_url path must be %s", want)
	}
	if c.PrepareTimeout.Duration <= 0 || c.PreflightTimeout.Duration <= 0 || c.HealthTimeout.Duration <= 0 || c.ServiceTimeout.Duration <= 0 {
		return fmt.Errorf("all updater timeouts are required")
	}
	if c.MaxArchiveBytes <= 0 || c.MaxArchiveBytes > 1<<30 || c.MaxFileBytes <= 0 || c.MaxFileBytes > c.MaxArchiveBytes || c.RetainVersions < 2 || c.RetainVersions > 20 {
		return fmt.Errorf("invalid updater size or retention policy")
	}
	return nil
}

func ManifestOrigin(c Config) string {
	u, err := url.Parse(c.ManifestURL)
	if err != nil {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

func placeholderHost(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	for _, domain := range placeholderDomains {
		if host == domain || strings.HasSuffix(host, "."+domain) {
			return true
		}
	}
	return false
}

var enabledLine = regexp.MustCompile(`^enabled:([ \t]*)(true|false)([ \t]*(?:#.*)?)$`)

func SetEnabled(raw []byte, enabled bool) ([]byte, bool, error) {
	lines := strings.Split(string(raw), "\n")
	index := -1
	for i, line := range lines {
		if !strings.HasPrefix(line, "enabled:") {
			continue
		}
		if index >= 0 {
			return nil, false, fmt.Errorf("updater config has more than one enabled line")
		}
		index = i
	}
	if index < 0 {
		return nil, false, fmt.Errorf("updater config has no top-level enabled line")
	}
	match := enabledLine.FindStringSubmatch(lines[index])
	if match == nil {
		return nil, false, fmt.Errorf("updater config enabled value must be true or false")
	}
	want := "false"
	if enabled {
		want = "true"
	}
	if match[2] == want {
		return raw, false, nil
	}
	updated := append([]string(nil), lines...)
	updated[index] = "enabled:" + match[1] + want + match[3]
	return []byte(strings.Join(updated, "\n")), true, nil
}
