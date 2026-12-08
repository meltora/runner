package v1

import (
	"bytes"
	"encoding/json"
	"slices"
)

type AssistantBrowserCommandRouting struct {
	Command          string `json:"command,omitempty"`
	BrowserSessionID string `json:"browser_session_id,omitempty"`
	ActionID         string `json:"action_id,omitempty"`
	Kind             string `json:"kind,omitempty"`
}

func assistantBrowserGenericCommand(payload any) (map[string]any, string, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, "", err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, "", err
	}
	object, ok := value.(map[string]any)
	if !ok {
		return nil, "", nil
	}
	command, _ := object["command"].(string)
	if !IsAssistantBrowserCommand(command) {
		return nil, "", nil
	}
	return object, command, nil
}

func AssistantBrowserCommandContentDigest(payload any) (string, bool, error) {
	object, command, err := assistantBrowserGenericCommand(payload)
	if err != nil || object == nil {
		return "", false, err
	}
	if operation, ok := object[command].(map[string]any); ok {
		switch command {
		case CmdAssistantBrowserSessionOpen:
			delete(operation, "access")
		case CmdAssistantBrowserAction:
			if action, ok := operation["action"].(map[string]any); ok {
				delete(action, "credential")
				delete(action, "text")
			}
		}
	}
	digest, err := CommandContentDigest(object)
	if err != nil {
		return "", true, err
	}
	return digest, true, nil
}

func AssistantBrowserCommandRoutingFor(payload any) (AssistantBrowserCommandRouting, bool) {
	object, command, err := assistantBrowserGenericCommand(payload)
	if err != nil || object == nil {
		return AssistantBrowserCommandRouting{}, false
	}
	routing := AssistantBrowserCommandRouting{Command: command}
	operation, ok := object[command].(map[string]any)
	if !ok {
		return routing, true
	}
	if id, ok := operation["browser_session_id"].(string); ok && assistantBrowserSessionIDPattern.MatchString(id) {
		routing.BrowserSessionID = id
	}
	if command != CmdAssistantBrowserAction {
		return routing, true
	}
	if id, ok := operation["action_id"].(string); ok && assistantBrowserActionIDPattern.MatchString(id) {
		routing.ActionID = id
	}
	if action, ok := operation["action"].(map[string]any); ok {
		if kind, ok := action["kind"].(string); ok && slices.Contains(assistantBrowserActionKinds, kind) {
			routing.Kind = kind
		}
	}
	return routing, true
}
