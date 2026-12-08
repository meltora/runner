package v1

import "encoding/json"

type AssistantBrowserPage struct {
	Origin     string `json:"origin"`
	Path       string `json:"path"`
	Title      string `json:"title"`
	StatusCode int    `json:"status_code,omitempty"`
}

type AssistantBrowserSnapshot struct {
	Text      string `json:"text"`
	Truncated bool   `json:"truncated"`
}

type AssistantBrowserScreenshot struct {
	MediaType  string `json:"media_type"`
	DataBase64 string `json:"data_base64"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	SHA256     string `json:"sha256"`
}

type AssistantBrowserConsoleEntry struct {
	Level string `json:"level"`
	Text  string `json:"text"`
	Path  string `json:"path"`
}

type AssistantBrowserConsole struct {
	Entries   []AssistantBrowserConsoleEntry `json:"entries"`
	Truncated bool                           `json:"truncated"`
}

type AssistantBrowserNetworkError struct {
	Method    string `json:"method"`
	Host      string `json:"host"`
	Path      string `json:"path"`
	Status    int    `json:"status,omitempty"`
	ErrorCode string `json:"error_code,omitempty"`
}

type AssistantBrowserNetworkErrors struct {
	Entries   []AssistantBrowserNetworkError `json:"entries"`
	Truncated bool                           `json:"truncated"`
}

type AssistantBrowserActionResultEvent struct {
	Kind             string                         `json:"kind"`
	SchemaVersion    int                            `json:"schema_version"`
	BrowserSessionID string                         `json:"browser_session_id"`
	ActionID         string                         `json:"action_id"`
	Sequence         int                            `json:"sequence"`
	Outcome          string                         `json:"outcome"`
	DurationMS       int                            `json:"duration_ms"`
	Page             *AssistantBrowserPage          `json:"page"`
	Snapshot         *AssistantBrowserSnapshot      `json:"snapshot,omitempty"`
	Screenshot       *AssistantBrowserScreenshot    `json:"screenshot,omitempty"`
	Console          *AssistantBrowserConsole       `json:"console,omitempty"`
	NetworkErrors    *AssistantBrowserNetworkErrors `json:"network_errors,omitempty"`
	FailureCode      string                         `json:"failure_code,omitempty"`
}

const (
	assistantBrowserHTTPStatusMinimum = 100
	assistantBrowserHTTPStatusMaximum = 599
	assistantBrowserPNGMediaType      = "image/png"
)

func ParseAssistantBrowserActionResultEvent(raw []byte) (AssistantBrowserActionResultEvent, error) {
	value, err := abDecode(raw)
	if err != nil {
		return AssistantBrowserActionResultEvent{}, err
	}
	fields, err := abObject(value, "", []string{"kind", "schema_version", "browser_session_id", "action_id", "sequence", "outcome", "duration_ms", "page"}, []string{"snapshot", "screenshot", "console", "network_errors", "failure_code"})
	if err != nil {
		return AssistantBrowserActionResultEvent{}, err
	}
	event := AssistantBrowserActionResultEvent{}
	optional := func(key string, parse func(value any) error) func() error {
		return func() error {
			value, present := fields[key]
			if !present {
				return nil
			}
			return parse(value)
		}
	}
	steps := []func() error{
		func() (err error) {
			event.Kind, err = abLiteralString(fields["kind"], "kind", AssistantBrowserActionResultEventKind)
			return err
		},
		func() (err error) {
			event.SchemaVersion, err = abLiteralNumber(fields["schema_version"], "schema_version", AssistantBrowserSchemaVersion)
			return err
		},
		func() (err error) {
			event.BrowserSessionID, err = abSessionID(fields["browser_session_id"], "browser_session_id")
			return err
		},
		func() (err error) {
			event.ActionID, err = abActionID(fields["action_id"], "action_id")
			return err
		},
		func() (err error) {
			event.Sequence, err = abInteger(fields["sequence"], "sequence", 1, AssistantBrowserMaxSequence)
			return err
		},
		func() (err error) {
			event.Outcome, err = abEnum(fields["outcome"], "outcome", assistantBrowserActionOutcomes)
			return err
		},
		func() (err error) {
			event.DurationMS, err = abInteger(fields["duration_ms"], "duration_ms", 0, AssistantBrowserMaxActionDurationMS)
			return err
		},
		func() (err error) {
			if fields["page"] == nil {
				return nil
			}
			event.Page, err = parseAssistantBrowserPage(fields["page"], "page")
			return err
		},
		optional("snapshot", func(value any) (err error) {
			event.Snapshot, err = parseAssistantBrowserSnapshot(value, "snapshot")
			return err
		}),
		optional("screenshot", func(value any) (err error) {
			event.Screenshot, err = parseAssistantBrowserScreenshot(value, "screenshot")
			return err
		}),
		optional("console", func(value any) (err error) {
			event.Console, err = parseAssistantBrowserConsole(value, "console")
			return err
		}),
		optional("network_errors", func(value any) (err error) {
			event.NetworkErrors, err = parseAssistantBrowserNetworkErrors(value, "network_errors")
			return err
		}),
		optional("failure_code", func(value any) (err error) {
			event.FailureCode, err = abEnum(value, "failure_code", assistantBrowserFailureCodes)
			return err
		}),
	}
	if err := abRun(steps); err != nil {
		return AssistantBrowserActionResultEvent{}, err
	}
	if _, present := fields["failure_code"]; present != (event.Outcome == AssistantBrowserActionFailed) {
		return AssistantBrowserActionResultEvent{}, assistantBrowserRefuse("failure_code", AssistantBrowserRuleFailureCodePresence)
	}
	size, err := PreviewBlueprintDraftJSONByteLength(value)
	if err != nil || size > AssistantBrowserMaxActionResultBytes {
		return AssistantBrowserActionResultEvent{}, assistantBrowserRefuse("", AssistantBrowserRuleResultTooLarge)
	}
	return event, nil
}

func ValidateAssistantBrowserActionResultEvent(event AssistantBrowserActionResultEvent) error {
	raw, err := json.Marshal(event)
	if err != nil {
		return assistantBrowserRefuse("", AssistantBrowserRuleJSON)
	}
	_, err = ParseAssistantBrowserActionResultEvent(raw)
	return err
}

func parseAssistantBrowserPage(value any, path string) (*AssistantBrowserPage, error) {
	fields, err := abObject(value, path, []string{"origin", "path", "title"}, []string{"status_code"})
	if err != nil {
		return nil, err
	}
	page := &AssistantBrowserPage{}
	if page.Origin, err = abOrigin(fields["origin"], abPath(path, "origin")); err != nil {
		return nil, err
	}
	if page.Path, err = abPathRule(fields["path"], abPath(path, "path"), false); err != nil {
		return nil, err
	}
	if page.Title, err = abBoundedText(fields["title"], abPath(path, "title"), AssistantBrowserMaxTitleBytes); err != nil {
		return nil, err
	}
	if status, present := fields["status_code"]; present {
		if page.StatusCode, err = abInteger(status, abPath(path, "status_code"), assistantBrowserHTTPStatusMinimum, assistantBrowserHTTPStatusMaximum); err != nil {
			return nil, err
		}
	}
	return page, nil
}

func parseAssistantBrowserSnapshot(value any, path string) (*AssistantBrowserSnapshot, error) {
	fields, err := abObject(value, path, []string{"text", "truncated"}, nil)
	if err != nil {
		return nil, err
	}
	snapshot := &AssistantBrowserSnapshot{}
	if snapshot.Text, err = abBoundedText(fields["text"], abPath(path, "text"), AssistantBrowserMaxSnapshotBytes); err != nil {
		return nil, err
	}
	if snapshot.Truncated, err = abBool(fields["truncated"], abPath(path, "truncated")); err != nil {
		return nil, err
	}
	return snapshot, nil
}

func parseAssistantBrowserScreenshot(value any, path string) (*AssistantBrowserScreenshot, error) {
	fields, err := abObject(value, path, []string{"media_type", "data_base64", "width", "height", "sha256"}, nil)
	if err != nil {
		return nil, err
	}
	screenshot := &AssistantBrowserScreenshot{}
	if screenshot.MediaType, err = abLiteralString(fields["media_type"], abPath(path, "media_type"), assistantBrowserPNGMediaType); err != nil {
		return nil, err
	}
	if screenshot.DataBase64, err = abScreenshotData(fields["data_base64"], abPath(path, "data_base64")); err != nil {
		return nil, err
	}
	if screenshot.Width, err = abInteger(fields["width"], abPath(path, "width"), 1, AssistantBrowserViewportWidth); err != nil {
		return nil, err
	}
	if screenshot.Height, err = abInteger(fields["height"], abPath(path, "height"), 1, AssistantBrowserMaxFullPageHeight); err != nil {
		return nil, err
	}
	if screenshot.SHA256, err = abMatch(fields["sha256"], abPath(path, "sha256"), assistantBrowserSHA256Pattern); err != nil {
		return nil, err
	}
	return screenshot, nil
}

func abScreenshotData(value any, path string) (string, error) {
	data, err := abBoundedCodePoints(value, path, assistantBrowserMinBase64Characters, assistantBrowserMaxScreenshotBase64)
	if err != nil {
		return "", err
	}
	if !assistantBrowserBase64Pattern.MatchString(data) {
		return "", assistantBrowserRefuse(path, AssistantBrowserRuleBase64)
	}
	padding := 0
	switch {
	case len(data) >= 2 && data[len(data)-2:] == "==":
		padding = 2
	case data[len(data)-1] == '=':
		padding = 1
	}
	if len(data)/4*3-padding > AssistantBrowserMaxScreenshotBytes {
		return "", assistantBrowserRefuse(path, AssistantBrowserRuleBase64DecodedTooLarge)
	}
	return data, nil
}

func parseAssistantBrowserConsole(value any, path string) (*AssistantBrowserConsole, error) {
	fields, err := abObject(value, path, []string{"entries", "truncated"}, nil)
	if err != nil {
		return nil, err
	}
	entriesPath := abPath(path, "entries")
	items, err := abArray(fields["entries"], entriesPath)
	if err != nil {
		return nil, err
	}
	entries := make([]AssistantBrowserConsoleEntry, 0, len(items))
	textBytes := 0
	for index, item := range items {
		entry, err := parseAssistantBrowserConsoleEntry(item, abIndexPath(entriesPath, index))
		if err != nil {
			return nil, err
		}
		textBytes += len(entry.Text)
		entries = append(entries, entry)
	}
	if len(entries) > AssistantBrowserMaxLogEntries {
		return nil, assistantBrowserRefuse(entriesPath, AssistantBrowserRuleTooMany)
	}
	truncated, err := abBool(fields["truncated"], abPath(path, "truncated"))
	if err != nil {
		return nil, err
	}
	if textBytes > AssistantBrowserMaxLogBytes {
		return nil, assistantBrowserRefuse(entriesPath, AssistantBrowserRuleTotalTooLarge)
	}
	return &AssistantBrowserConsole{Entries: entries, Truncated: truncated}, nil
}

func parseAssistantBrowserConsoleEntry(value any, path string) (AssistantBrowserConsoleEntry, error) {
	fields, err := abObject(value, path, []string{"level", "text", "path"}, nil)
	if err != nil {
		return AssistantBrowserConsoleEntry{}, err
	}
	entry := AssistantBrowserConsoleEntry{}
	if entry.Level, err = abEnum(fields["level"], abPath(path, "level"), assistantBrowserConsoleLevels); err != nil {
		return AssistantBrowserConsoleEntry{}, err
	}
	if entry.Text, err = abBoundedText(fields["text"], abPath(path, "text"), AssistantBrowserMaxLogEntryBytes); err != nil {
		return AssistantBrowserConsoleEntry{}, err
	}
	if entry.Path, err = abBoundedText(fields["path"], abPath(path, "path"), AssistantBrowserMaxPathBytes); err != nil {
		return AssistantBrowserConsoleEntry{}, err
	}
	return entry, nil
}

func parseAssistantBrowserNetworkErrors(value any, path string) (*AssistantBrowserNetworkErrors, error) {
	fields, err := abObject(value, path, []string{"entries", "truncated"}, nil)
	if err != nil {
		return nil, err
	}
	entriesPath := abPath(path, "entries")
	items, err := abArray(fields["entries"], entriesPath)
	if err != nil {
		return nil, err
	}
	entries := make([]AssistantBrowserNetworkError, 0, len(items))
	totalBytes := 0
	for index, item := range items {
		entry, err := parseAssistantBrowserNetworkError(item, abIndexPath(entriesPath, index))
		if err != nil {
			return nil, err
		}
		totalBytes += len(entry.Host) + len(entry.Path)
		entries = append(entries, entry)
	}
	if len(entries) > AssistantBrowserMaxLogEntries {
		return nil, assistantBrowserRefuse(entriesPath, AssistantBrowserRuleTooMany)
	}
	truncated, err := abBool(fields["truncated"], abPath(path, "truncated"))
	if err != nil {
		return nil, err
	}
	if totalBytes > AssistantBrowserMaxLogBytes {
		return nil, assistantBrowserRefuse(entriesPath, AssistantBrowserRuleTotalTooLarge)
	}
	return &AssistantBrowserNetworkErrors{Entries: entries, Truncated: truncated}, nil
}

func parseAssistantBrowserNetworkError(value any, path string) (AssistantBrowserNetworkError, error) {
	fields, err := abObject(value, path, []string{"method", "host", "path"}, []string{"status", "error_code"})
	if err != nil {
		return AssistantBrowserNetworkError{}, err
	}
	entry := AssistantBrowserNetworkError{}
	if entry.Method, err = abMatch(fields["method"], abPath(path, "method"), assistantBrowserMethodPattern); err != nil {
		return AssistantBrowserNetworkError{}, err
	}
	if entry.Host, err = abPattern(fields["host"], abPath(path, "host"), 1, AssistantBrowserMaxHostLength, assistantBrowserHostPattern.MatchString); err != nil {
		return AssistantBrowserNetworkError{}, err
	}
	if entry.Path, err = abBoundedText(fields["path"], abPath(path, "path"), AssistantBrowserMaxPathBytes); err != nil {
		return AssistantBrowserNetworkError{}, err
	}
	status, hasStatus := fields["status"]
	if hasStatus {
		if entry.Status, err = abInteger(status, abPath(path, "status"), assistantBrowserHTTPStatusMinimum, assistantBrowserHTTPStatusMaximum); err != nil {
			return AssistantBrowserNetworkError{}, err
		}
	}
	code, hasCode := fields["error_code"]
	if hasCode {
		if entry.ErrorCode, err = abEnum(code, abPath(path, "error_code"), assistantBrowserNetworkCodes); err != nil {
			return AssistantBrowserNetworkError{}, err
		}
	}
	if hasStatus == hasCode {
		return AssistantBrowserNetworkError{}, assistantBrowserRefuse(path, AssistantBrowserRuleExactlyOne)
	}
	return entry, nil
}
