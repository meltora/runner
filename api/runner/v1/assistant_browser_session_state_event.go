package v1

import "encoding/json"

type AssistantBrowserSessionStateEvent struct {
	Kind             string `json:"kind"`
	SchemaVersion    int    `json:"schema_version"`
	BrowserSessionID string `json:"browser_session_id"`
	Sequence         int    `json:"sequence"`
	State            string `json:"state"`
	EngineVersion    string `json:"engine_version,omitempty"`
	ProfileFresh     bool   `json:"profile_fresh,omitempty"`
	FailureCode      string `json:"failure_code,omitempty"`
}

func ParseAssistantBrowserSessionStateEvent(raw []byte) (AssistantBrowserSessionStateEvent, error) {
	value, err := abDecode(raw)
	if err != nil {
		return AssistantBrowserSessionStateEvent{}, err
	}
	fields, err := abObject(value, "", []string{"kind", "schema_version", "browser_session_id", "sequence", "state"}, []string{"engine_version", "profile_fresh", "failure_code"})
	if err != nil {
		return AssistantBrowserSessionStateEvent{}, err
	}
	event := AssistantBrowserSessionStateEvent{}
	steps := []func() error{
		func() (err error) {
			event.Kind, err = abLiteralString(fields["kind"], "kind", AssistantBrowserSessionStateEventKind)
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
			event.Sequence, err = abInteger(fields["sequence"], "sequence", 1, AssistantBrowserMaxSequence)
			return err
		},
		func() (err error) {
			event.State, err = abEnum(fields["state"], "state", assistantBrowserSessionStates)
			return err
		},
		func() error {
			value, present := fields["engine_version"]
			if !present {
				return nil
			}
			text, err := abPattern(value, "engine_version", 1, AssistantBrowserMaxEngineVersionLength, assistantBrowserEngineVersionRegex.MatchString)
			event.EngineVersion = text
			return err
		},
		func() error {
			value, present := fields["profile_fresh"]
			if !present {
				return nil
			}
			flag, err := abBool(value, "profile_fresh")
			if err != nil {
				return err
			}
			if !flag {
				return assistantBrowserRefuse("profile_fresh", AssistantBrowserRuleLiteral)
			}
			event.ProfileFresh = true
			return nil
		},
		func() error {
			value, present := fields["failure_code"]
			if !present {
				return nil
			}
			code, err := abEnum(value, "failure_code", assistantBrowserSessionFailureCodes())
			event.FailureCode = code
			return err
		},
	}
	if err := abRun(steps); err != nil {
		return AssistantBrowserSessionStateEvent{}, err
	}
	opened := event.State == AssistantBrowserSessionOpened
	failed := event.State == AssistantBrowserSessionFailed
	for _, check := range []struct {
		key      string
		expected bool
	}{
		{"engine_version", opened},
		{"profile_fresh", opened},
		{"failure_code", failed},
	} {
		if _, present := fields[check.key]; present != check.expected {
			return AssistantBrowserSessionStateEvent{}, assistantBrowserRefuse(check.key, AssistantBrowserRuleStateFields)
		}
	}
	return event, nil
}

func ValidateAssistantBrowserSessionStateEvent(event AssistantBrowserSessionStateEvent) error {
	raw, err := json.Marshal(event)
	if err != nil {
		return assistantBrowserRefuse("", AssistantBrowserRuleJSON)
	}
	_, err = ParseAssistantBrowserSessionStateEvent(raw)
	return err
}
