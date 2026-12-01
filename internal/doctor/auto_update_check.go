package doctor

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/example/app-runner/internal/updatecatalog"
	"github.com/example/app-runner/internal/updateipc"
	"github.com/example/app-runner/internal/updater"
	"github.com/example/app-runner/internal/updaterconfig"
)

const (
	autoUpdateRow     = "auto-update"
	updateManifestRow = "update-manifest"
	updaterRow        = "updater"
	maxRefusalDetail  = 240
)

type AutoUpdateProbe struct {
	ConfigPath    string
	TrustPath     string
	BuildChannel  string
	RunnerVersion string
	Now           func() time.Time
	ReadConfig    func(string) ([]byte, error)
	LoadTrust     func(string) (updatecatalog.TrustPolicy, error)
	HTTPClient    *http.Client
	Inspect       func(context.Context) (updateipc.Response, error)
}

func SystemAutoUpdateProbe(buildChannel, runnerVersion string) *AutoUpdateProbe {
	return &AutoUpdateProbe{
		ConfigPath:    updaterconfig.DefaultPath,
		TrustPath:     updaterconfig.TrustFile,
		BuildChannel:  buildChannel,
		RunnerVersion: runnerVersion,
		Now:           time.Now,
		ReadConfig: func(path string) ([]byte, error) {
			raw, _, err := updaterconfig.ReadRaw(path, false)
			return raw, err
		},
		LoadTrust: func(path string) (updatecatalog.TrustPolicy, error) { return updater.LoadTrustFile(path, false) },
		Inspect: func(ctx context.Context) (updateipc.Response, error) {
			client := updateipc.NewClient(updateipc.DefaultSocketPath)
			client.ExpectedServerUID = 0
			return client.Inspect(ctx, fmt.Sprintf("doctor-%d", time.Now().UnixNano()))
		},
	}
}

func autoUpdateChecks(ctx context.Context, probe *AutoUpdateProbe) []Check {
	raw, err := probe.ReadConfig(probe.ConfigPath)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return []Check{{Name: autoUpdateRow, Status: Warn, Detail: "not available for this install (no system updater); upgrade by rerunning the installer"}}
	case errors.Is(err, fs.ErrPermission):
		return []Check{{Name: autoUpdateRow, Status: Warn, Detail: fmt.Sprintf("cannot read %s; run doctor as root or meltora-runner", probe.ConfigPath)}}
	case err != nil:
		return []Check{{Name: autoUpdateRow, Status: Fail, Detail: "config invalid: " + boundedDetail(err.Error())}}
	}
	cfg, err := updaterconfig.Parse(raw)
	if err == nil {
		err = updaterconfig.Validate(cfg, probe.BuildChannel)
	}
	if err != nil {
		return []Check{{Name: autoUpdateRow, Status: Fail, Detail: "config invalid: " + boundedDetail(err.Error())}}
	}
	if !cfg.Enabled {
		return []Check{{Name: autoUpdateRow, Status: Warn, Detail: "off on this host; turn on with: sudo meltora-runner auto-update on"}}
	}
	state, stateErr := probe.Inspect(ctx)
	return []Check{
		{Name: autoUpdateRow, Status: OK, Detail: fmt.Sprintf("on (%s, %s)", cfg.Channel, updaterconfig.ManifestOrigin(cfg))},
		manifestCheck(ctx, probe, cfg, state, stateErr),
		updaterCheck(state, stateErr),
	}
}

func manifestCheck(ctx context.Context, probe *AutoUpdateProbe, cfg updaterconfig.Config, state updateipc.Response, stateErr error) Check {
	trust, err := probe.LoadTrust(probe.TrustPath)
	if err != nil {
		return Check{Name: updateManifestRow, Status: Fail, Detail: "trust file: " + boundedDetail(err.Error())}
	}
	catalog := &updater.VerifiedCatalog{ManifestURL: cfg.ManifestURL, AllowedOrigins: cfg.AllowedOrigins, Trust: trust, Client: probe.HTTPClient, Clock: probeClock(probe.Now)}
	query := updater.CatalogQuery{Channel: probe.BuildChannel, OS: runtime.GOOS, Arch: runtime.GOARCH, RunnerVersion: probe.RunnerVersion, UpdaterVersion: probe.RunnerVersion}
	inspection, err := catalog.Inspect(ctx, query)
	var expired *updatecatalog.ExpiredManifestError
	switch {
	case errors.As(err, &expired):
		return Check{Name: updateManifestRow, Status: Warn, Detail: fmt.Sprintf("expired at %s; updates pause until the platform re-signs it", expired.ExpiresAt.UTC().Format(time.RFC3339))}
	case errors.Is(err, updater.ErrCatalogUnreachable):
		return Check{Name: updateManifestRow, Status: Warn, Detail: "unreachable: " + unreachableClass(err)}
	case errors.Is(err, updatecatalog.ErrInsufficientSignatures):
		return Check{Name: updateManifestRow, Status: Fail, Detail: "untrusted signature: " + boundedDetail(err.Error())}
	case err != nil:
		return Check{Name: updateManifestRow, Status: Fail, Detail: boundedDetail(err.Error())}
	}
	release := inspection.Release
	if stateErr == nil && state.OK && state.Sequence > 0 {
		if release.Sequence < state.Sequence {
			return Check{Name: updateManifestRow, Status: Fail, Detail: fmt.Sprintf("sequence %d is below the installed sequence %d (replayed manifest)", release.Sequence, state.Sequence)}
		}
		if release.Sequence == state.Sequence && state.ReleaseID != "" && release.ReleaseID != state.ReleaseID {
			return Check{Name: updateManifestRow, Status: Fail, Detail: fmt.Sprintf("sequence %d names a different release than the installed one", release.Sequence)}
		}
	}
	availability := "available"
	if release.Version == probe.RunnerVersion {
		availability = "current"
	}
	return Check{Name: updateManifestRow, Status: OK, Detail: fmt.Sprintf("v%s %s, signed by %s, valid until %s", release.Version, availability, strings.Join(inspection.SignerKeyIDs, ", "), inspection.ExpiresAt.UTC().Format(time.RFC3339))}
}

func updaterCheck(state updateipc.Response, err error) Check {
	if err != nil {
		return Check{Name: updaterRow, Status: Fail, Detail: "not answering on " + updateipc.DefaultSocketPath + ": " + boundedDetail(err.Error())}
	}
	if !state.OK {
		return Check{Name: updaterRow, Status: Fail, Detail: "updater reported " + state.ErrorCode}
	}
	if state.Phase != "idle" {
		return Check{Name: updaterRow, Status: OK, Detail: fmt.Sprintf("update in progress (phase %s)", state.Phase)}
	}
	if state.FailedAt != "" {
		detail := fmt.Sprintf("v%s rolled back at %s", state.FailedVersion, state.FailedAt)
		if state.FailedReason != "" {
			detail += ": " + state.FailedReason
		}
		return Check{Name: updaterRow, Status: Warn, Detail: detail}
	}
	detail := "idle"
	if state.Version != "" {
		detail += fmt.Sprintf(", v%s installed", state.Version)
	}
	return Check{Name: updaterRow, Status: OK, Detail: detail}
}

var manifestStatusPattern = regexp.MustCompile(`manifest status (\d{3})`)

func unreachableClass(err error) string {
	if match := manifestStatusPattern.FindStringSubmatch(err.Error()); match != nil {
		return "http status " + match[1]
	}
	var dnsErr *net.DNSError
	var netErr net.Error
	var certErr *tls.CertificateVerificationError
	var unknownAuthority x509.UnknownAuthorityError
	switch {
	case errors.As(err, &dnsErr):
		return "dns lookup failed"
	case errors.As(err, &certErr), errors.As(err, &unknownAuthority):
		return "tls certificate not trusted"
	case errors.As(err, &netErr) && netErr.Timeout():
		return "timeout"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	default:
		return "connection failed"
	}
}

func boundedDetail(detail string) string {
	detail = strings.Join(strings.Fields(detail), " ")
	if len(detail) > maxRefusalDetail {
		return detail[:maxRefusalDetail] + "..."
	}
	return detail
}

type probeClock func() time.Time

func (c probeClock) Now() time.Time { return c() }
