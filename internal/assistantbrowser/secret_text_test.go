package assistantbrowser

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestSecretTextMarshalsToTheSameJSONStringValue(t *testing.T) {
	for _, value := range []string{"", "plain", `q"uote\back/slash`, "tab\tnew\nline\x01", "<a&b>", "ünïcödé   😀"} {
		raw, err := json.Marshal(map[string]any{"text": secretText(value)})
		if err != nil {
			t.Fatalf("%q: %v", value, err)
		}
		var decoded struct {
			Text string `json:"text"`
		}
		if err := json.Unmarshal(raw, &decoded); err != nil || decoded.Text != value {
			t.Fatalf("%q round trip: %q %v", value, decoded.Text, err)
		}
	}
}

func TestSecretTextNeverPrintsItsValue(t *testing.T) {
	secret := secretText("S3ntinel")
	for _, text := range []string{fmt.Sprint(secret), fmt.Sprintf("%v %s %q %+v %#v", secret, secret, secret, secret, secret)} {
		if strings.Contains(text, "S3ntinel") {
			t.Fatalf("printed %q", text)
		}
	}
}
