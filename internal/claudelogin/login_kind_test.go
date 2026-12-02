package claudelogin

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"
)

const fakeLongLivedToken = "sk-ant-oat01-FAKE0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJ_-0123456789KLMNOPQRSTUVWXYZ0123456789abcdef"

func TestParseCredentialsKeepsScopes(t *testing.T) {
	t.Parallel()
	login, err := ParseCredentials([]byte(`{"claudeAiOauth":{"accessToken":"a","expiresAt":5,"scopes":["user:inference","user:profile"]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(login.Scopes, []string{"user:inference", "user:profile"}) {
		t.Fatalf("scopes = %v", login.Scopes)
	}
	login, err = ParseCredentials([]byte(`{"claudeAiOauth":{"accessToken":"a","refreshToken":"r","expiresAt":5,"scopes":"user:inference"}}`))
	if err != nil {
		t.Fatalf("a malformed scopes field must not make a refreshing login unparsable: %v", err)
	}
	if login.Scopes != nil || !login.HasRefresh {
		t.Fatalf("login = %+v", login)
	}
}

func TestKind(t *testing.T) {
	t.Parallel()
	refreshing, err := ParseCredentials([]byte(`{"claudeAiOauth":{"accessToken":"a","refreshToken":"r","expiresAt":5}}`))
	if err != nil {
		t.Fatal(err)
	}
	longLived, err := ParseCredentials([]byte(`{"claudeAiOauth":{"accessToken":"a","expiresAt":5,"scopes":["user:inference"]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if Kind(refreshing) != LoginKindRefreshing || Kind(longLived) != LoginKindLongLived {
		t.Fatalf("kinds = %q %q", Kind(refreshing), Kind(longLived))
	}
	if LoginKindRefreshing != "refreshing" || LoginKindLongLived != "long_lived" {
		t.Fatal("wire values changed")
	}
}

func TestLongLivedReady(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	for name, test := range map[string]struct {
		oauth string
		want  bool
	}{
		"future with inference":     {longLivedJSON(now.Add(time.Millisecond).UnixMilli(), `["user:inference"]`), true},
		"inference among others":    {longLivedJSON(now.Add(time.Hour).UnixMilli(), `["user:profile","user:inference"]`), true},
		"expires exactly now":       {longLivedJSON(now.UnixMilli(), `["user:inference"]`), false},
		"expired":                   {longLivedJSON(now.Add(-time.Second).UnixMilli(), `["user:inference"]`), false},
		"no inference scope":        {longLivedJSON(now.Add(time.Hour).UnixMilli(), `["user:profile"]`), false},
		"no scopes":                 {longLivedJSON(now.Add(time.Hour).UnixMilli(), `null`), false},
		"inference with other case": {longLivedJSON(now.Add(time.Hour).UnixMilli(), `["USER:INFERENCE"]`), false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			login, err := ParseCredentials([]byte(test.oauth))
			if err != nil {
				t.Fatal(err)
			}
			if got := LongLivedReady(login, now); got != test.want {
				t.Fatalf("LongLivedReady = %v, want %v", got, test.want)
			}
		})
	}
	if LongLivedReady(Login{}, now) {
		t.Fatal("an empty login is ready")
	}
	if _, err := ParseCredentials([]byte(`{"claudeAiOauth":{"expiresAt":99999999999999,"scopes":["user:inference"]}}`)); err == nil {
		t.Fatal("a login without an access token parsed")
	}
}

func longLivedJSON(expiresAt int64, scopes string) string {
	return `{"claudeAiOauth":{"accessToken":"a","expiresAt":` + jsonNumber(expiresAt) + `,"scopes":` + scopes + `}}`
}

func jsonNumber(value int64) string {
	raw, _ := json.Marshal(value)
	return string(raw)
}

func TestLongLivedCredentials(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	data, err := LongLivedCredentials(fakeLongLivedToken, now)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"claudeAiOauth":{"accessToken":"` + fakeLongLivedToken + `","expiresAt":` + jsonNumber(now.Add(365*24*time.Hour).UnixMilli()) + `,"scopes":["user:inference"]}}`
	if string(data) != want {
		t.Fatalf("credentials =\n%s\nwant\n%s", data, want)
	}
	login, err := ParseCredentials(data)
	if err != nil || login.HasRefresh || !LongLivedReady(login, now) || Kind(login) != LoginKindLongLived {
		t.Fatalf("login = %+v, err = %v", login, err)
	}
	for _, bad := range []string{"", "short", "has space " + fakeLongLivedToken, fakeLongLivedToken + "\n", strings.Repeat("a", 4097), "sk-ant-oat01-FAKE\x00abcdefghijklmnop", "sk-ant-oat01-FAKEé-abcdefghijklmnop"} {
		if _, err := LongLivedCredentials(bad, now); err == nil {
			t.Fatalf("LongLivedCredentials accepted %q", bad)
		} else if strings.Contains(err.Error(), bad) && bad != "" {
			t.Fatalf("error echoes the value: %v", err)
		}
	}
	if _, err := LongLivedCredentials(strings.Repeat("a", 4096), now); err != nil {
		t.Fatalf("4096 bytes refused: %v", err)
	}
	if _, err := LongLivedCredentials(strings.Repeat("a", 20), now); err != nil {
		t.Fatalf("20 bytes refused: %v", err)
	}
	if _, err := LongLivedCredentials(strings.Repeat("a", 19), now); err == nil {
		t.Fatal("19 bytes accepted")
	}
}
