package daemon

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	pnpmDefaultRegistryHost = "registry.npmjs.org"
	pnpmMaxRegistryHosts    = 4
)

var (
	pnpmSupportedLockfileVersion = regexp.MustCompile(`^9\.[0-9]+$`)
	pnpmIntegrity                = regexp.MustCompile(`^sha512-[A-Za-z0-9+/]{86}==$`)
	pnpmRegistryHostName         = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)
	pnpmPackageManager           = regexp.MustCompile(`^pnpm@[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?(\+sha(1|224|256|384|512)\.[0-9a-f]+)?$`)
)

type pnpmLockfile struct {
	LockfileVersion string                     `yaml:"lockfileVersion"`
	Packages        map[string]pnpmLockPackage `yaml:"packages"`
}

type pnpmLockPackage struct {
	Resolution map[string]any `yaml:"resolution"`
}

func pnpmRegistryHosts(lockfile []byte) ([]string, error) {
	var parsed pnpmLockfile
	if err := yaml.Unmarshal(lockfile, &parsed); err != nil {
		return nil, errors.New("pnpm-lock.yaml is not valid YAML")
	}
	if !pnpmSupportedLockfileVersion.MatchString(parsed.LockfileVersion) {
		return nil, fmt.Errorf("pnpm-lock.yaml lockfileVersion %q is not supported; it must be 9.x", parsed.LockfileVersion)
	}
	hosts := []string{}
	for name, entry := range parsed.Packages {
		host, err := pnpmResolutionHost(entry.Resolution)
		if err != nil {
			return nil, fmt.Errorf("pnpm-lock.yaml package %s: %w", name, err)
		}
		if !slices.Contains(hosts, host) {
			hosts = append(hosts, host)
		}
		if len(hosts) > pnpmMaxRegistryHosts {
			return nil, fmt.Errorf("pnpm-lock.yaml resolves packages from more than %d registry hosts", pnpmMaxRegistryHosts)
		}
	}
	slices.Sort(hosts)
	return hosts, nil
}

func pnpmResolutionHost(resolution map[string]any) (string, error) {
	for key := range resolution {
		if key != "integrity" && key != "tarball" {
			return "", fmt.Errorf("resolution field %q is not allowed; only registry packages with an integrity hash are installed", key)
		}
	}
	integrity, _ := resolution["integrity"].(string)
	if !pnpmIntegrity.MatchString(integrity) {
		return "", errors.New("resolution has no sha512 integrity hash")
	}
	tarball, present := resolution["tarball"]
	if !present {
		return pnpmDefaultRegistryHost, nil
	}
	raw, _ := tarball.(string)
	return pnpmTarballHost(raw)
}

func pnpmTarballHost(raw string) (string, error) {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "https" || parsed.User != nil || parsed.Opaque != "" {
		return "", errors.New("tarball must be an https URL without credentials")
	}
	if port := parsed.Port(); port != "" && port != "443" {
		return "", errors.New("tarball must use port 443")
	}
	host := strings.ToLower(parsed.Hostname())
	if _, err := netip.ParseAddr(host); err == nil || net.ParseIP(host) != nil {
		return "", errors.New("tarball host must be a DNS name")
	}
	if len(host) > 253 || !pnpmRegistryHostName.MatchString(host) {
		return "", errors.New("tarball host is not a valid DNS name")
	}
	return host, nil
}
