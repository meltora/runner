package v1

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
)

func TestAgentCapabilityLoginVectorsMatchTheAppSigningOrder(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("testdata/agent-capability-login-vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Vectors []struct {
			Name   string          `json:"name"`
			Agent  json.RawMessage `json:"agent"`
			Signed string          `json:"signed"`
		} `json:"vectors"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Vectors) < 4 {
		t.Fatalf("only %d vectors", len(file.Vectors))
	}
	for _, vector := range file.Vectors {
		decoder := json.NewDecoder(bytes.NewReader(vector.Agent))
		decoder.DisallowUnknownFields()
		var agent AgentCapability
		if err := decoder.Decode(&agent); err != nil {
			t.Fatalf("%s: %v", vector.Name, err)
		}
		signed, err := json.Marshal(agent)
		if err != nil {
			t.Fatal(err)
		}
		if string(signed) != vector.Signed {
			t.Fatalf("%s:\n got  %s\n want %s", vector.Name, signed, vector.Signed)
		}
	}
}
