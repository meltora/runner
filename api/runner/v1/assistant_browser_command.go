package v1

type AssistantBrowserSessionCloseOperation struct {
	SchemaVersion    int    `json:"schema_version"`
	BrowserSessionID string `json:"browser_session_id"`
	Reason           string `json:"reason"`
}

type AssistantBrowserCommand struct {
	Command      string                                 `json:"command"`
	SessionOpen  *AssistantBrowserSessionOpenOperation  `json:"assistant_browser_session_open,omitempty"`
	Action       *AssistantBrowserActionOperation       `json:"assistant_browser_action,omitempty"`
	SessionClose *AssistantBrowserSessionCloseOperation `json:"assistant_browser_session_close,omitempty"`
}

func ParseAssistantBrowserCommandPayload(raw []byte) (AssistantBrowserCommand, error) {
	value, err := abDecode(raw)
	if err != nil {
		return AssistantBrowserCommand{}, err
	}
	object, ok := value.(map[string]any)
	if !ok {
		return AssistantBrowserCommand{}, assistantBrowserRefuse("", AssistantBrowserRuleType)
	}
	rawCommand, present := object["command"]
	if !present {
		return AssistantBrowserCommand{}, assistantBrowserRefuse("command", AssistantBrowserRuleRequired)
	}
	command, err := abEnum(rawCommand, "command", assistantBrowserCommands)
	if err != nil {
		return AssistantBrowserCommand{}, err
	}
	fields, err := abObject(object, "", []string{"command", command}, nil)
	if err != nil {
		return AssistantBrowserCommand{}, err
	}
	parsed := AssistantBrowserCommand{Command: command}
	switch command {
	case CmdAssistantBrowserSessionOpen:
		parsed.SessionOpen, err = parseAssistantBrowserSessionOpen(fields[command], command)
	case CmdAssistantBrowserAction:
		parsed.Action, err = parseAssistantBrowserActionOperation(fields[command], command)
	case CmdAssistantBrowserSessionClose:
		parsed.SessionClose, err = parseAssistantBrowserSessionClose(fields[command], command)
	}
	if err != nil {
		return AssistantBrowserCommand{}, err
	}
	return parsed, nil
}

func parseAssistantBrowserSessionClose(value any, path string) (*AssistantBrowserSessionCloseOperation, error) {
	fields, err := abObject(value, path, []string{"schema_version", "browser_session_id", "reason"}, nil)
	if err != nil {
		return nil, err
	}
	operation := &AssistantBrowserSessionCloseOperation{}
	if operation.SchemaVersion, err = abLiteralNumber(fields["schema_version"], abPath(path, "schema_version"), AssistantBrowserSchemaVersion); err != nil {
		return nil, err
	}
	if operation.BrowserSessionID, err = abSessionID(fields["browser_session_id"], abPath(path, "browser_session_id")); err != nil {
		return nil, err
	}
	if operation.Reason, err = abEnum(fields["reason"], abPath(path, "reason"), assistantBrowserCloseReasons); err != nil {
		return nil, err
	}
	return operation, nil
}
