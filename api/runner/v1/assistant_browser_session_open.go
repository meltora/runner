package v1

import (
	"log/slog"
	"slices"
)

type AssistantBrowserViewport struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

type AssistantBrowserPreview struct {
	Origin   string `json:"origin"`
	AuthPath string `json:"auth_path"`
}

type AssistantBrowserAccess struct {
	Token     string `json:"token"`
	ExpiresAt string `json:"expires_at"`
}

const assistantBrowserRedacted = "[redacted]"

func (access AssistantBrowserAccess) String() string {
	return "{token:" + assistantBrowserRedacted + " expires_at:" + access.ExpiresAt + "}"
}

func (access AssistantBrowserAccess) GoString() string {
	return "v1.AssistantBrowserAccess" + access.String()
}

func (access AssistantBrowserAccess) LogValue() slog.Value {
	return slog.GroupValue(slog.String("token", assistantBrowserRedacted), slog.String("expires_at", access.ExpiresAt))
}

type AssistantBrowserEgress struct {
	NavigationOrigins []string `json:"navigation_origins"`
	SubresourceHosts  []string `json:"subresource_hosts"`
}

type AssistantBrowserSessionLimits struct {
	DeadlineAt         string `json:"deadline_at"`
	MaxActions         int    `json:"max_actions"`
	MaxSnapshotBytes   int    `json:"max_snapshot_bytes"`
	MaxLogEntries      int    `json:"max_log_entries"`
	MaxLogBytes        int    `json:"max_log_bytes"`
	MaxScreenshotBytes int    `json:"max_screenshot_bytes"`
	MaxFullPageHeight  int    `json:"max_full_page_height"`
}

type AssistantBrowserSessionOpenOperation struct {
	SchemaVersion    int                           `json:"schema_version"`
	BrowserSessionID string                        `json:"browser_session_id"`
	Engine           string                        `json:"engine"`
	Profile          string                        `json:"profile"`
	Viewport         AssistantBrowserViewport      `json:"viewport"`
	Preview          AssistantBrowserPreview       `json:"preview"`
	Access           AssistantBrowserAccess        `json:"access"`
	Egress           AssistantBrowserEgress        `json:"egress"`
	Limits           AssistantBrowserSessionLimits `json:"limits"`
}

func parseAssistantBrowserSessionOpen(value any, path string) (*AssistantBrowserSessionOpenOperation, error) {
	fields, err := abObject(value, path, []string{"schema_version", "browser_session_id", "engine", "profile", "viewport", "preview", "access", "egress", "limits"}, nil)
	if err != nil {
		return nil, err
	}
	operation := &AssistantBrowserSessionOpenOperation{}
	steps := []func() error{
		func() (err error) {
			operation.SchemaVersion, err = abLiteralNumber(fields["schema_version"], abPath(path, "schema_version"), AssistantBrowserSchemaVersion)
			return err
		},
		func() (err error) {
			operation.BrowserSessionID, err = abSessionID(fields["browser_session_id"], abPath(path, "browser_session_id"))
			return err
		},
		func() (err error) {
			operation.Engine, err = abEnum(fields["engine"], abPath(path, "engine"), []string{AssistantBrowserEngineChromium})
			return err
		},
		func() (err error) {
			operation.Profile, err = abLiteralString(fields["profile"], abPath(path, "profile"), AssistantBrowserProfileEphemeral)
			return err
		},
		func() (err error) {
			operation.Viewport, err = parseAssistantBrowserViewport(fields["viewport"], abPath(path, "viewport"))
			return err
		},
		func() (err error) {
			operation.Preview, err = parseAssistantBrowserPreview(fields["preview"], abPath(path, "preview"))
			return err
		},
		func() (err error) {
			operation.Access, err = parseAssistantBrowserAccess(fields["access"], abPath(path, "access"))
			return err
		},
		func() (err error) {
			operation.Egress, err = parseAssistantBrowserEgress(fields["egress"], abPath(path, "egress"))
			return err
		},
		func() (err error) {
			operation.Limits, err = parseAssistantBrowserLimits(fields["limits"], abPath(path, "limits"))
			return err
		},
	}
	if err := abRun(steps); err != nil {
		return nil, err
	}
	if operation.Egress.NavigationOrigins[0] != operation.Preview.Origin {
		return nil, assistantBrowserRefuse(abPath(path, "egress.navigation_origins"), AssistantBrowserRuleNavigationOriginMismatch)
	}
	return operation, nil
}

func abRun(steps []func() error) error {
	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}

func parseAssistantBrowserViewport(value any, path string) (AssistantBrowserViewport, error) {
	fields, err := abObject(value, path, []string{"width", "height"}, nil)
	if err != nil {
		return AssistantBrowserViewport{}, err
	}
	width, err := abLiteralNumber(fields["width"], abPath(path, "width"), AssistantBrowserViewportWidth)
	if err != nil {
		return AssistantBrowserViewport{}, err
	}
	height, err := abLiteralNumber(fields["height"], abPath(path, "height"), AssistantBrowserViewportHeight)
	if err != nil {
		return AssistantBrowserViewport{}, err
	}
	return AssistantBrowserViewport{Width: width, Height: height}, nil
}

func parseAssistantBrowserPreview(value any, path string) (AssistantBrowserPreview, error) {
	fields, err := abObject(value, path, []string{"origin", "auth_path"}, nil)
	if err != nil {
		return AssistantBrowserPreview{}, err
	}
	origin, err := abOrigin(fields["origin"], abPath(path, "origin"))
	if err != nil {
		return AssistantBrowserPreview{}, err
	}
	authPath, err := abLiteralString(fields["auth_path"], abPath(path, "auth_path"), AssistantBrowserAuthPath)
	if err != nil {
		return AssistantBrowserPreview{}, err
	}
	return AssistantBrowserPreview{Origin: origin, AuthPath: authPath}, nil
}

func parseAssistantBrowserAccess(value any, path string) (AssistantBrowserAccess, error) {
	fields, err := abObject(value, path, []string{"token", "expires_at"}, nil)
	if err != nil {
		return AssistantBrowserAccess{}, err
	}
	token, err := abPattern(fields["token"], abPath(path, "token"), 0, AssistantBrowserMaxAccessTokenCharacters, assistantBrowserTokenPattern.MatchString)
	if err != nil {
		return AssistantBrowserAccess{}, err
	}
	expiresAt, err := abDateTime(fields["expires_at"], abPath(path, "expires_at"))
	if err != nil {
		return AssistantBrowserAccess{}, err
	}
	return AssistantBrowserAccess{Token: token, ExpiresAt: expiresAt}, nil
}

func parseAssistantBrowserEgress(value any, path string) (AssistantBrowserEgress, error) {
	fields, err := abObject(value, path, []string{"navigation_origins", "subresource_hosts"}, nil)
	if err != nil {
		return AssistantBrowserEgress{}, err
	}
	originsPath := abPath(path, "navigation_origins")
	rawOrigins, err := abArray(fields["navigation_origins"], originsPath)
	if err != nil {
		return AssistantBrowserEgress{}, err
	}
	origins := make([]string, 0, len(rawOrigins))
	for index, raw := range rawOrigins {
		origin, err := abOrigin(raw, abIndexPath(originsPath, index))
		if err != nil {
			return AssistantBrowserEgress{}, err
		}
		origins = append(origins, origin)
	}
	if len(origins) != 1 {
		return AssistantBrowserEgress{}, assistantBrowserRefuse(originsPath, AssistantBrowserRuleLength)
	}
	hostsPath := abPath(path, "subresource_hosts")
	rawHosts, err := abArray(fields["subresource_hosts"], hostsPath)
	if err != nil {
		return AssistantBrowserEgress{}, err
	}
	hosts := make([]string, 0, len(rawHosts))
	for index, raw := range rawHosts {
		host, err := abPattern(raw, abIndexPath(hostsPath, index), 0, AssistantBrowserMaxEgressHostCharacters, assistantBrowserEgressHostPattern.MatchString)
		if err != nil {
			return AssistantBrowserEgress{}, err
		}
		hosts = append(hosts, host)
	}
	if len(hosts) > AssistantBrowserMaxSubresourceHosts {
		return AssistantBrowserEgress{}, assistantBrowserRefuse(hostsPath, AssistantBrowserRuleTooMany)
	}
	sorted := slices.Clone(hosts)
	slices.Sort(sorted)
	if len(slices.Compact(sorted)) != len(hosts) {
		return AssistantBrowserEgress{}, assistantBrowserRefuse(hostsPath, AssistantBrowserRuleDuplicate)
	}
	return AssistantBrowserEgress{NavigationOrigins: origins, SubresourceHosts: hosts}, nil
}

func parseAssistantBrowserLimits(value any, path string) (AssistantBrowserSessionLimits, error) {
	fields, err := abObject(value, path, []string{"deadline_at", "max_actions", "max_snapshot_bytes", "max_log_entries", "max_log_bytes", "max_screenshot_bytes", "max_full_page_height"}, nil)
	if err != nil {
		return AssistantBrowserSessionLimits{}, err
	}
	limits := AssistantBrowserSessionLimits{}
	if limits.DeadlineAt, err = abDateTime(fields["deadline_at"], abPath(path, "deadline_at")); err != nil {
		return AssistantBrowserSessionLimits{}, err
	}
	counts := []struct {
		key     string
		maximum int
		target  *int
	}{
		{"max_actions", AssistantBrowserMaxActions, &limits.MaxActions},
		{"max_snapshot_bytes", AssistantBrowserMaxSnapshotBytes, &limits.MaxSnapshotBytes},
		{"max_log_entries", AssistantBrowserMaxLogEntries, &limits.MaxLogEntries},
		{"max_log_bytes", AssistantBrowserMaxLogBytes, &limits.MaxLogBytes},
		{"max_screenshot_bytes", AssistantBrowserMaxScreenshotBytes, &limits.MaxScreenshotBytes},
		{"max_full_page_height", AssistantBrowserMaxFullPageHeight, &limits.MaxFullPageHeight},
	}
	for _, count := range counts {
		if *count.target, err = abInteger(fields[count.key], abPath(path, count.key), 1, count.maximum); err != nil {
			return AssistantBrowserSessionLimits{}, err
		}
	}
	return limits, nil
}
