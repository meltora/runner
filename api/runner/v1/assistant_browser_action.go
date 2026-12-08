package v1

type AssistantBrowserAction struct {
	Kind        string                            `json:"kind"`
	Path        string                            `json:"path,omitempty"`
	Ref         string                            `json:"ref,omitempty"`
	Text        *string                           `json:"text,omitempty"`
	Submit      *bool                             `json:"submit,omitempty"`
	Values      []string                          `json:"values,omitempty"`
	TimeoutMS   int                               `json:"timeout_ms,omitempty"`
	LoadState   string                            `json:"load_state,omitempty"`
	FullPage    *bool                             `json:"full_page,omitempty"`
	AccountID   string                            `json:"account_id,omitempty"`
	UsernameRef string                            `json:"username_ref,omitempty"`
	PasswordRef string                            `json:"password_ref,omitempty"`
	Credential  *AssistantBrowserSignInCredential `json:"credential,omitempty"`
}

type AssistantBrowserActionOperation struct {
	SchemaVersion    int                    `json:"schema_version"`
	BrowserSessionID string                 `json:"browser_session_id"`
	ActionID         string                 `json:"action_id"`
	ActionIndex      int                    `json:"action_index"`
	DeadlineAt       string                 `json:"deadline_at"`
	Action           AssistantBrowserAction `json:"action"`
}

type assistantBrowserActionShape struct {
	required []string
	optional []string
}

var assistantBrowserActionShapes = map[string]assistantBrowserActionShape{
	"open":           {required: []string{"kind", "path"}},
	"click":          {required: []string{"kind", "ref"}},
	"type":           {required: []string{"kind", "ref", "text", "submit"}},
	"select":         {required: []string{"kind", "ref", "values"}},
	"wait_for":       {required: []string{"kind", "timeout_ms"}, optional: []string{"text", "ref", "load_state"}},
	"snapshot":       {required: []string{"kind"}},
	"screenshot":     {required: []string{"kind", "full_page"}},
	"console":        {required: []string{"kind"}},
	"network_errors": {required: []string{"kind"}},
	"sign_in":        {required: []string{"kind", "account_id", "password_ref", "submit", "credential"}, optional: []string{"username_ref"}},
}

func parseAssistantBrowserActionOperation(value any, path string) (*AssistantBrowserActionOperation, error) {
	fields, err := abObject(value, path, []string{"schema_version", "browser_session_id", "action_id", "action_index", "deadline_at", "action"}, nil)
	if err != nil {
		return nil, err
	}
	operation := &AssistantBrowserActionOperation{}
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
			operation.ActionID, err = abActionID(fields["action_id"], abPath(path, "action_id"))
			return err
		},
		func() (err error) {
			operation.ActionIndex, err = abInteger(fields["action_index"], abPath(path, "action_index"), 1, AssistantBrowserMaxActions)
			return err
		},
		func() (err error) {
			operation.DeadlineAt, err = abDateTime(fields["deadline_at"], abPath(path, "deadline_at"))
			return err
		},
		func() (err error) {
			operation.Action, err = parseAssistantBrowserAction(fields["action"], abPath(path, "action"))
			return err
		},
	}
	if err := abRun(steps); err != nil {
		return nil, err
	}
	return operation, nil
}

func parseAssistantBrowserAction(value any, path string) (AssistantBrowserAction, error) {
	object, ok := value.(map[string]any)
	if !ok {
		return AssistantBrowserAction{}, assistantBrowserRefuse(path, AssistantBrowserRuleType)
	}
	rawKind, present := object["kind"]
	if !present {
		return AssistantBrowserAction{}, assistantBrowserRefuse(abPath(path, "kind"), AssistantBrowserRuleRequired)
	}
	kind, err := abEnum(rawKind, abPath(path, "kind"), assistantBrowserActionKinds)
	if err != nil {
		return AssistantBrowserAction{}, err
	}
	shape := assistantBrowserActionShapes[kind]
	fields, err := abObject(object, path, shape.required, shape.optional)
	if err != nil {
		return AssistantBrowserAction{}, err
	}
	reader := assistantBrowserActionReader{fields: fields, path: path, action: AssistantBrowserAction{Kind: kind}}
	switch kind {
	case "open":
		reader.read("path", func(value any, at string) (err error) {
			reader.action.Path, err = abPathRule(value, at, true)
			return err
		})
	case "click":
		reader.ref("ref", &reader.action.Ref)
	case "type":
		reader.ref("ref", &reader.action.Ref)
		reader.read("text", func(value any, at string) error {
			text, err := abBoundedCodePoints(value, at, 0, AssistantBrowserMaxTypeTextCharacters)
			reader.action.Text = &text
			return err
		})
		reader.flag("submit", &reader.action.Submit)
	case "select":
		reader.ref("ref", &reader.action.Ref)
		reader.read("values", reader.values)
	case "wait_for":
		reader.waitFor()
	case "screenshot":
		reader.flag("full_page", &reader.action.FullPage)
	case "sign_in":
		reader.signIn()
	}
	if reader.err != nil {
		return AssistantBrowserAction{}, reader.err
	}
	return reader.action, nil
}

type assistantBrowserActionReader struct {
	fields map[string]any
	path   string
	action AssistantBrowserAction
	err    error
}

func (reader *assistantBrowserActionReader) read(key string, parse func(value any, at string) error) {
	if reader.err != nil {
		return
	}
	value, present := reader.fields[key]
	if !present {
		return
	}
	reader.err = parse(value, abPath(reader.path, key))
}

func (reader *assistantBrowserActionReader) ref(key string, target *string) {
	reader.read(key, func(value any, at string) (err error) {
		*target, err = abMatch(value, at, assistantBrowserRefPattern)
		return err
	})
}

func (reader *assistantBrowserActionReader) flag(key string, target **bool) {
	reader.read(key, func(value any, at string) error {
		flag, err := abBool(value, at)
		*target = &flag
		return err
	})
}

func (reader *assistantBrowserActionReader) values(value any, at string) error {
	items, err := abArray(value, at)
	if err != nil {
		return err
	}
	values := make([]string, 0, len(items))
	for index, item := range items {
		text, err := abBoundedCodePoints(item, abIndexPath(at, index), 1, AssistantBrowserMaxSelectValueCharacters)
		if err != nil {
			return err
		}
		values = append(values, text)
	}
	if len(values) < 1 {
		return assistantBrowserRefuse(at, AssistantBrowserRuleTooFew)
	}
	if len(values) > AssistantBrowserMaxSelectValues {
		return assistantBrowserRefuse(at, AssistantBrowserRuleTooMany)
	}
	reader.action.Values = values
	return nil
}

func (reader *assistantBrowserActionReader) waitFor() {
	reader.read("timeout_ms", func(value any, at string) (err error) {
		reader.action.TimeoutMS, err = abInteger(value, at, AssistantBrowserMinWaitTimeoutMS, AssistantBrowserMaxWaitTimeoutMS)
		return err
	})
	reader.read("text", func(value any, at string) error {
		text, err := abBoundedCodePoints(value, at, 1, AssistantBrowserMaxWaitTextCharacters)
		reader.action.Text = &text
		return err
	})
	reader.ref("ref", &reader.action.Ref)
	reader.read("load_state", func(value any, at string) (err error) {
		reader.action.LoadState, err = abEnum(value, at, assistantBrowserLoadStates)
		return err
	})
	if reader.err != nil {
		return
	}
	targets := 0
	for _, key := range []string{"text", "ref", "load_state"} {
		if _, present := reader.fields[key]; present {
			targets++
		}
	}
	if targets != 1 {
		reader.err = assistantBrowserRefuse(reader.path, AssistantBrowserRuleExactlyOne)
	}
}

func (reader *assistantBrowserActionReader) signIn() {
	reader.read("account_id", func(value any, at string) (err error) {
		reader.action.AccountID, err = abMatch(value, at, assistantBrowserAccountPattern)
		return err
	})
	reader.ref("username_ref", &reader.action.UsernameRef)
	reader.ref("password_ref", &reader.action.PasswordRef)
	reader.flag("submit", &reader.action.Submit)
	reader.read("credential", func(value any, at string) (err error) {
		reader.action.Credential, err = parseAssistantBrowserCredential(value, at)
		return err
	})
}
