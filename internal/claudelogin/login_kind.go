package claudelogin

import (
	"encoding/json"
	"errors"
	"slices"
	"time"
)

type LoginKind string

const (
	LoginKindRefreshing LoginKind = "refreshing"
	LoginKindLongLived  LoginKind = "long_lived"

	InferenceScope    = "user:inference"
	LongLivedLifetime = 365 * 24 * time.Hour

	minSetupTokenBytes = 20
	maxSetupTokenBytes = 4096
)

var ErrInvalidSetupToken = errors.New("the long-lived token is not valid")

func parseScopes(raw json.RawMessage) []string {
	if len(raw) == 0 {
		return nil
	}
	var scopes []string
	if err := json.Unmarshal(raw, &scopes); err != nil {
		return nil
	}
	return scopes
}

func Kind(login Login) LoginKind {
	if login.HasRefresh {
		return LoginKindRefreshing
	}
	return LoginKindLongLived
}

func LongLivedReady(login Login, now time.Time) bool {
	return login.OAuth != nil && login.ExpiresAt > now.UnixMilli() && slices.Contains(login.Scopes, InferenceScope)
}

func CheckSetupToken(token string) error {
	if len(token) < minSetupTokenBytes || len(token) > maxSetupTokenBytes {
		return ErrInvalidSetupToken
	}
	for index := 0; index < len(token); index++ {
		if token[index] <= ' ' || token[index] > '~' {
			return ErrInvalidSetupToken
		}
	}
	return nil
}

func LongLivedCredentials(token string, now time.Time) ([]byte, error) {
	if err := CheckSetupToken(token); err != nil {
		return nil, err
	}
	type oauth struct {
		AccessToken string   `json:"accessToken"`
		ExpiresAt   int64    `json:"expiresAt"`
		Scopes      []string `json:"scopes"`
	}
	return json.Marshal(struct {
		ClaudeAiOauth oauth `json:"claudeAiOauth"`
	}{oauth{AccessToken: token, ExpiresAt: now.Add(LongLivedLifetime).UnixMilli(), Scopes: []string{InferenceScope}}})
}
