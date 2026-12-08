package v1

import "log/slog"

type AssistantBrowserSignInCredential struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (credential AssistantBrowserSignInCredential) String() string {
	return "{username:" + assistantBrowserRedacted + " password:" + assistantBrowserRedacted + "}"
}

func (credential AssistantBrowserSignInCredential) GoString() string {
	return "v1.AssistantBrowserSignInCredential" + credential.String()
}

func (credential AssistantBrowserSignInCredential) LogValue() slog.Value {
	return slog.GroupValue(slog.String("username", assistantBrowserRedacted), slog.String("password", assistantBrowserRedacted))
}

func parseAssistantBrowserCredential(value any, path string) (*AssistantBrowserSignInCredential, error) {
	fields, err := abObject(value, path, []string{"username", "password"}, nil)
	if err != nil {
		return nil, err
	}
	usernamePath := abPath(path, "username")
	username, err := abCredentialText(fields["username"], usernamePath, AssistantBrowserMinUsernameCharacters, AssistantBrowserMaxUsernameCharacters)
	if err != nil {
		return nil, err
	}
	if !assistantBrowserIsTrimmed(username) {
		return nil, assistantBrowserRefuse(usernamePath, AssistantBrowserRuleUsernameWhitespace)
	}
	password, err := abCredentialText(fields["password"], abPath(path, "password"), AssistantBrowserMinPasswordCharacters, AssistantBrowserMaxPasswordCharacters)
	if err != nil {
		return nil, err
	}
	return &AssistantBrowserSignInCredential{Username: username, Password: password}, nil
}

func abCredentialText(value any, path string, minimum, maximum int) (string, error) {
	text, err := abString(value, path)
	if err != nil {
		return "", err
	}
	if assistantBrowserHasControlCharacter(text) {
		return "", assistantBrowserRefuse(path, AssistantBrowserRuleSignInControlCharacter)
	}
	characters := len(PreviewBlueprintTextCodePoints(text))
	if characters < minimum || characters > maximum {
		return "", assistantBrowserRefuse(path, AssistantBrowserRuleSignInLength)
	}
	return text, nil
}
