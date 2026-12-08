package validation

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	v1 "github.com/example/app-runner/api/runner/v1"
)

const previewBlueprintDraftTestdata = "../../api/runner/v1/testdata"

var errPreviewBlueprintDraftTestRefused = errors.New("refused")

type previewBlueprintDraftVectorCase struct {
	Name   string          `json:"name"`
	Expect string          `json:"expect"`
	Rule   string          `json:"rule"`
	Value  json.RawMessage `json:"value"`
}

type previewBlueprintDraftVectorFile struct {
	Commands           []previewBlueprintDraftVectorCase `json:"commands"`
	Results            []previewBlueprintDraftVectorCase `json:"results"`
	Drafts             []previewBlueprintDraftVectorCase `json:"drafts"`
	Findings           []previewBlueprintDraftVectorCase `json:"findings"`
	CommandGrammar     []previewBlueprintDraftVectorCase `json:"command_grammar"`
	CredentialDetector []previewBlueprintDraftVectorCase `json:"credential_detector"`
}

func loadPreviewBlueprintDraftVectors(t *testing.T) previewBlueprintDraftVectorFile {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(previewBlueprintDraftTestdata, "preview_blueprint_draft_v1_vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	var file previewBlueprintDraftVectorFile
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{"commands": len(file.Commands), "results": len(file.Results), "drafts": len(file.Drafts), "findings": len(file.Findings), "command_grammar": len(file.CommandGrammar), "credential_detector": len(file.CredentialDetector)}
	want := map[string]int{"commands": 12, "results": 35, "drafts": 39, "findings": 40, "command_grammar": 29, "credential_detector": 54}
	for section, count := range want {
		if counts[section] != count {
			t.Fatalf("%s has %d vectors, want %d", section, counts[section], count)
		}
	}
	return file
}

func runPreviewBlueprintDraftVectors(t *testing.T, cases []previewBlueprintDraftVectorCase, validate func(json.RawMessage) error) {
	t.Helper()
	for _, vector := range cases {
		t.Run(vector.Name, func(t *testing.T) {
			err := validate(vector.Value)
			switch vector.Expect {
			case "ok":
				if err != nil {
					t.Fatalf("rule %q: unexpected error %v", vector.Rule, err)
				}
			case "invalid":
				if err == nil {
					t.Fatalf("rule %q: accepted", vector.Rule)
				}
				t.Logf("rule %q: %v", vector.Rule, err)
			default:
				t.Fatalf("unknown expectation %q", vector.Expect)
			}
		})
	}
}

func TestPreviewBlueprintDraftCommandVectors(t *testing.T) {
	file := loadPreviewBlueprintDraftVectors(t)
	runPreviewBlueprintDraftVectors(t, file.Commands, func(raw json.RawMessage) error {
		_, err := PreviewBlueprintDraftCommandPayload(raw)
		return err
	})
}

func TestPreviewBlueprintDraftResultVectors(t *testing.T) {
	file := loadPreviewBlueprintDraftVectors(t)
	runPreviewBlueprintDraftVectors(t, file.Results, func(raw json.RawMessage) error {
		_, err := ParsePreviewBlueprintDraftResultEvent(raw)
		return err
	})
}

func TestPreviewBlueprintDraftDraftVectors(t *testing.T) {
	file := loadPreviewBlueprintDraftVectors(t)
	runPreviewBlueprintDraftVectors(t, file.Drafts, func(raw json.RawMessage) error {
		_, err := ParsePreviewBlueprintDraft(raw)
		return err
	})
}

func TestPreviewBlueprintDraftFindingVectors(t *testing.T) {
	file := loadPreviewBlueprintDraftVectors(t)
	runPreviewBlueprintDraftVectors(t, file.Findings, func(raw json.RawMessage) error {
		_, err := ParsePreviewBlueprintDraftFinding(raw)
		return err
	})
}

func TestPreviewBlueprintDraftCommandGrammarVectors(t *testing.T) {
	file := loadPreviewBlueprintDraftVectors(t)
	runPreviewBlueprintDraftVectors(t, file.CommandGrammar, func(raw json.RawMessage) error {
		var value string
		if err := json.Unmarshal(raw, &value); err != nil {
			t.Fatal(err)
		}
		return PreviewBlueprintDraftCommandLine(value)
	})
}

func TestPreviewBlueprintDraftCredentialDetectorVectors(t *testing.T) {
	file := loadPreviewBlueprintDraftVectors(t)
	runPreviewBlueprintDraftVectors(t, file.CredentialDetector, func(raw json.RawMessage) error {
		value, err := v1.DecodePreviewBlueprintDraftJSON(raw)
		if err != nil {
			t.Fatal(err)
		}
		if LooksLikePreviewBlueprintLiveCredential(value.(string)) {
			return errPreviewBlueprintDraftTestRefused
		}
		return nil
	})
}

func TestPreviewBlueprintDraftDetectorKeepsTheJavaScriptWhitespaceClass(t *testing.T) {
	for _, space := range []rune{0xA0, 0x2028, 0xFEFF} {
		ws := string(space)
		for _, testCase := range []struct {
			value string
			want  bool
		}{
			{"postgres://user:pa" + ws + "ss@db", false},
			{"postgres://user:" + ws + "pass@db", false},
			{"postgres://user:pass@db" + ws + "x", true},
			{"https://h/x?password=" + ws + "abc", false},
			{"https://h/x?password=a" + ws + "b", true},
			{"password=" + ws + "abc", false},
		} {
			if got := LooksLikePreviewBlueprintLiveCredential(testCase.value); got != testCase.want {
				t.Errorf("detector(%q) = %v, want %v", testCase.value, got, testCase.want)
			}
		}
	}
}

func TestPreviewBlueprintDraftFixtures(t *testing.T) {
	for _, directory := range []string{"valid", "invalid"} {
		entries, err := os.ReadDir(filepath.Join(previewBlueprintDraftTestdata, "preview_blueprint_draft_v1", directory))
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			t.Run(directory+"/"+entry.Name(), func(t *testing.T) {
				raw, err := os.ReadFile(filepath.Join(previewBlueprintDraftTestdata, "preview_blueprint_draft_v1", directory, entry.Name()))
				if err != nil {
					t.Fatal(err)
				}
				var envelope struct {
					Type    string          `json:"type"`
					ID      string          `json:"id"`
					Payload json.RawMessage `json:"payload"`
				}
				if err := json.Unmarshal(raw, &envelope); err != nil {
					t.Fatal(err)
				}
				err = previewBlueprintDraftFixtureError(envelope.Type, envelope.ID, envelope.Payload)
				if directory == "valid" && err != nil {
					t.Fatalf("valid fixture refused: %v", err)
				}
				if directory == "invalid" && err == nil {
					t.Fatal("invalid fixture accepted")
				}
			})
		}
	}
}

func previewBlueprintDraftFixtureError(kind, id string, payload json.RawMessage) error {
	if kind == "command" {
		authority, err := PreviewBlueprintDraftCommandPayload(payload)
		if err == nil && id != v1.PreviewBlueprintDraftCommandMessageID(authority.RequestID) {
			return errPreviewBlueprintDraftTestRefused
		}
		return err
	}
	event, err := ParsePreviewBlueprintDraftResultEvent(payload)
	if err == nil && id != v1.PreviewBlueprintDraftResultEventID(event.RequestID) {
		return errPreviewBlueprintDraftTestRefused
	}
	return err
}

func TestPreviewBlueprintDraftResultRoundTripsThroughTheTypedEvent(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(previewBlueprintDraftTestdata, "preview_blueprint_draft_v1", "valid", "event--preview-blueprint-draft-result.json"))
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		Payload json.RawMessage `json:"payload"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		t.Fatal(err)
	}
	event, err := ParsePreviewBlueprintDraftResultEvent(envelope.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if err := PreviewBlueprintDraftResultEvent(event); err != nil {
		t.Fatal(err)
	}
	if event.Outcome.Draft.App.Port != 3000 || len(event.Outcome.Findings) != 4 || event.Outcome.ReadStats.FilesRead != 4 {
		t.Fatalf("typed event lost data: %+v", event.Outcome)
	}
	event.Outcome.Findings = append(event.Outcome.Findings, v1.PreviewBlueprintDraftFinding{Field: "/app/limits", Kind: "detected"})
	if err := PreviewBlueprintDraftResultEvent(event); err == nil {
		t.Fatal("typed event with a foreign finding accepted")
	}
}

func TestPreviewBlueprintDraftCommandPayloadRejectsMalformedInput(t *testing.T) {
	for _, raw := range []string{
		`[]`,
		`{"command":"preview_blueprint_draft"}`,
		`{"command":"agent_config_scan","preview_blueprint_draft":{}}`,
		`{"command":"preview_blueprint_draft","preview_blueprint_draft":null}`,
	} {
		if _, err := PreviewBlueprintDraftCommandPayload([]byte(raw)); err == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
}

func TestPreviewBlueprintDraftOutputConsistency(t *testing.T) {
	draft := v1.PreviewBlueprintDraftV1{SchemaVersion: 1, Services: []v1.PreviewBlueprintDraftService{{Name: "db", Role: "database"}}, App: &v1.PreviewBlueprintDraftApp{Port: 3000, Env: map[string]v1.PreviewBlueprintDraftEnvValue{"DATABASE_URL": {Kind: "generated", Generator: "postgres_url"}, "API_KEY": {Kind: "secret"}}}}
	cases := []struct {
		name    string
		finding v1.PreviewBlueprintDraftFinding
		ok      bool
	}{
		{"detected_present", v1.PreviewBlueprintDraftFinding{Field: "/app/port", Kind: "detected", SourcePath: "Dockerfile"}, true},
		{"detected_absent", v1.PreviewBlueprintDraftFinding{Field: "/app/start", Kind: "detected"}, false},
		{"needs_human_absent", v1.PreviewBlueprintDraftFinding{Field: "/app/image", Kind: "needs_human"}, true},
		{"needs_human_present", v1.PreviewBlueprintDraftFinding{Field: "/app/port", Kind: "needs_human"}, false},
		{"unpinned_absent", v1.PreviewBlueprintDraftFinding{Field: "/services/0/image", Kind: "unpinned_image", Reference: "postgres:16"}, true},
		{"service_index_out_of_range", v1.PreviewBlueprintDraftFinding{Field: "/services/1/image", Kind: "needs_human"}, false},
		{"secret_present", v1.PreviewBlueprintDraftFinding{Field: "/app/env/API_KEY", Kind: "secret_value_not_copied", SourcePath: ".env.example"}, true},
		{"secret_absent", v1.PreviewBlueprintDraftFinding{Field: "/app/env/OTHER", Kind: "secret_value_not_copied"}, false},
		{"generator_matches", v1.PreviewBlueprintDraftFinding{Field: "/app/env/DATABASE_URL", Kind: "detected", Generator: "postgres_url"}, true},
		{"generator_differs", v1.PreviewBlueprintDraftFinding{Field: "/app/env/DATABASE_URL", Kind: "detected", Generator: "redis_url"}, false},
		{"generator_on_secret", v1.PreviewBlueprintDraftFinding{Field: "/app/env/API_KEY", Kind: "detected", Generator: "random_secret"}, false},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			err := PreviewBlueprintDraftOutputConsistency(draft, []v1.PreviewBlueprintDraftFinding{testCase.finding})
			if (err == nil) != testCase.ok {
				t.Fatalf("consistency error = %v, want ok %v", err, testCase.ok)
			}
		})
	}
	appless := v1.PreviewBlueprintDraftV1{SchemaVersion: 1, Services: draft.Services}
	if err := PreviewBlueprintDraftOutputConsistency(appless, []v1.PreviewBlueprintDraftFinding{{Field: "/app/working_directory", Kind: "needs_human"}}); err != nil {
		t.Fatalf("absent app refused: %v", err)
	}
}

func TestPreviewBlueprintDraftOkResultVectorsAreConsistent(t *testing.T) {
	file := loadPreviewBlueprintDraftVectors(t)
	for _, vector := range file.Results {
		if vector.Expect != "ok" {
			continue
		}
		event, err := ParsePreviewBlueprintDraftResultEvent(vector.Value)
		if err != nil {
			t.Fatalf("%s: %v", vector.Name, err)
		}
		if event.Outcome.Kind != v1.PreviewBlueprintDraftOutcomeDrafted {
			continue
		}
		if err := PreviewBlueprintDraftOutputConsistency(*event.Outcome.Draft, event.Outcome.Findings); err != nil && !strings.Contains(vector.Name, "fallback") {
			t.Fatalf("%s: %v", vector.Name, err)
		}
	}
}

func TestPreviewBlueprintDraftPinnedImageHelper(t *testing.T) {
	digest := "@sha256:" + strings.Repeat("a", 64)
	for image, ok := range map[string]bool{
		"postgres" + digest:                   true,
		"ghcr.io/acme/app" + digest:           true,
		"postgres:16":                         false,
		"registry.corp/app" + digest:          false,
		"localhost:5000/app" + digest:         false,
		"Acme/App" + digest:                   false,
		"sk_live_x/app" + digest:              false,
		strings.Repeat("a", 512) + digest:     false,
		"registry.internal/app" + digest:      false,
		"docker.io/library/postgres" + digest: true,
	} {
		if err := PreviewBlueprintDraftPinnedImage(image); (err == nil) != ok {
			t.Errorf("%s: err %v want ok %v", image, err, ok)
		}
	}
}

func TestPreviewBlueprintDraftFindingsHelper(t *testing.T) {
	if err := PreviewBlueprintDraftFindings(nil); err != nil {
		t.Fatal(err)
	}
	finding := v1.PreviewBlueprintDraftFinding{Field: "/app/port", Kind: "needs_human"}
	if err := PreviewBlueprintDraftFindings([]v1.PreviewBlueprintDraftFinding{finding}); err != nil {
		t.Fatal(err)
	}
	if err := PreviewBlueprintDraftFindings(slices.Repeat([]v1.PreviewBlueprintDraftFinding{finding}, 65)); err == nil {
		t.Fatal("65 findings accepted")
	}
	if err := PreviewBlueprintDraftFindings([]v1.PreviewBlueprintDraftFinding{{Field: "/app/image", Kind: "unpinned_image"}}); err == nil {
		t.Fatal("unpinned_image without reference accepted")
	}
}
