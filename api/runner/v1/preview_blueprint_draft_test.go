package v1

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

var previewBlueprintDraftPinnedFiles = map[string]string{
	"preview_blueprint_draft_v1_vectors.json":                                                        "260b67706f50fb190b13556dfb635d09dea522f7c8f21b7f4dfa6d092b715c17",
	"preview_blueprint_draft_v1/valid/command--preview-blueprint-draft.json":                         "6b2ff845d4f27b23a9ebe3d6d69aa5345711af77a030a89505a7ae7470304e2e",
	"preview_blueprint_draft_v1/valid/event--preview-blueprint-draft-result.json":                    "449bd5d885e1a8a987615a0cc6719e778820b0417e09acf59bc2abfcd42e9766",
	"preview_blueprint_draft_v1/valid/event--preview-blueprint-draft-result-failed.json":             "4eae0f53a9b6b1213e288438f99f7de203411ff1d9338880ecdc8c115bb0f100",
	"preview_blueprint_draft_v1/invalid/command--preview-blueprint-draft-digest-mismatch.json":       "47043366aed46144981f6dda2fd24800d4b0dfb84792505ac93206ddf381a877",
	"preview_blueprint_draft_v1/invalid/command--preview-blueprint-draft-limits-differ.json":         "f7778fb01737b0b1dffb4688d5479dd626441a56caa85a9c3c94ad76543acff1",
	"preview_blueprint_draft_v1/invalid/command--preview-blueprint-draft-unknown-field.json":         "9d50c428e76d93c21e1f6495af369a0ef0cda18a9e2d04a2328135242530a51e",
	"preview_blueprint_draft_v1/invalid/event--preview-blueprint-draft-result-after-deadline.json":   "9383dcf8591f5a86f4081cc95ce0bc0b1566bf227b3b917b15a87714fd14128a",
	"preview_blueprint_draft_v1/invalid/event--preview-blueprint-draft-result-draft-limits.json":     "99154e0d71ea671b54b97206312e3891f3c8a516ed19e963d58cefd88d354efb",
	"preview_blueprint_draft_v1/invalid/event--preview-blueprint-draft-result-finding-excerpt.json":  "7c96a9a03f6d0b51d6c7a97dcec456f1e648665f4978b8d45a48da718392987a",
	"preview_blueprint_draft_v1/invalid/event--preview-blueprint-draft-result-scope-differs.json":    "c056b0b0a10c18e03c513bfd7d57a669ed59f2fd0e9abe6230cc5dddcce473c4",
	"preview_blueprint_draft_v1/invalid/event--preview-blueprint-draft-result-unpinned-image.json":   "f0a4ffd4a61f3a2ff219f36f0a0e6b092f632bfc4e4ffb46f9779986be06aca1",
	"preview_blueprint_draft_v1/invalid/event--preview-blueprint-draft-result-wrong-message-id.json": "0ea26d7912f3f75bd200d094dbc62ec83e74c2ee041467bb00d8f547f6d0badd",
}

func TestPreviewBlueprintDraftVectorsAndFixturesArePinnedCopiesOfTheAppFiles(t *testing.T) {
	for name, want := range previewBlueprintDraftPinnedFiles {
		raw, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(raw)
		if got := hex.EncodeToString(sum[:]); got != want {
			t.Errorf("%s sha256 = %s, want %s; the app file changed, which is a contract change", name, got, want)
		}
	}
	for _, directory := range []string{"valid", "invalid"} {
		entries, err := os.ReadDir(filepath.Join("testdata", "preview_blueprint_draft_v1", directory))
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			if _, pinned := previewBlueprintDraftPinnedFiles[filepath.Join("preview_blueprint_draft_v1", directory, entry.Name())]; !pinned {
				t.Errorf("unpinned fixture %s/%s", directory, entry.Name())
			}
		}
	}
}

type previewBlueprintDraftDigestVector struct {
	Name           string `json:"name"`
	TupleJSON      string `json:"tuple_json"`
	CommandDigest  string `json:"command_digest"`
	AuthorityInput PreviewBlueprintDraftAuthority
}

func TestPreviewBlueprintDraftCommandDigestMatchesEveryVector(t *testing.T) {
	raw, err := os.ReadFile("testdata/preview_blueprint_draft_v1_vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Constants struct {
			ProtocolFeature        string                      `json:"protocol_feature"`
			AuthorityVersion       string                      `json:"authority_version"`
			Command                string                      `json:"command"`
			ResultEventKind        string                      `json:"result_event_kind"`
			CommandMessageIDPrefix string                      `json:"command_message_id_prefix"`
			Limits                 PreviewBlueprintDraftLimits `json:"limits"`
		} `json:"constants"`
		CommandDigests []json.RawMessage `json:"command_digests"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	constants := file.Constants
	if constants.ProtocolFeature != PreviewBlueprintDraftProtocolFeature || constants.AuthorityVersion != PreviewBlueprintDraftAuthorityVersion || constants.Command != CmdPreviewBlueprintDraft || constants.ResultEventKind != EventPreviewBlueprintDraftResult || constants.Limits != PreviewBlueprintDraftLimitsV1() {
		t.Fatalf("constants differ: %+v", constants)
	}
	if PreviewBlueprintDraftCommandMessageID("x") != constants.CommandMessageIDPrefix+"x" {
		t.Fatal("command message id prefix differs")
	}
	if len(file.CommandDigests) != 3 {
		t.Fatalf("digest vectors = %d", len(file.CommandDigests))
	}
	for _, entry := range file.CommandDigests {
		var vector previewBlueprintDraftDigestVector
		if err := json.Unmarshal(entry, &vector); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(entry, &vector.AuthorityInput); err != nil {
			t.Fatal(err)
		}
		t.Run(vector.Name, func(t *testing.T) {
			if got := string(PreviewBlueprintDraftCommandDigestTuple(vector.AuthorityInput)); got != vector.TupleJSON {
				t.Fatalf("tuple = %s, want %s", got, vector.TupleJSON)
			}
			if got := PreviewBlueprintDraftCommandDigest(vector.AuthorityInput); got != vector.CommandDigest {
				t.Fatalf("digest = %s, want %s", got, vector.CommandDigest)
			}
		})
	}
}

func TestPreviewBlueprintDraftIdentifiers(t *testing.T) {
	if got := PreviewBlueprintDraftResultEventID("r"); got != "preview-blueprint-draft-result-r" {
		t.Fatalf("result id = %s", got)
	}
}

func TestPreviewBlueprintDraftOutcomeWireShape(t *testing.T) {
	drafted, err := json.Marshal(PreviewBlueprintDraftOutcome{Kind: PreviewBlueprintDraftOutcomeDrafted, CommitSHA: "a", Draft: &PreviewBlueprintDraftV1{SchemaVersion: 1}, ReadStats: &PreviewBlueprintDraftReadStats{}})
	if err != nil {
		t.Fatal(err)
	}
	if string(drafted) != `{"kind":"drafted","commit_sha":"a","draft":{"schema_version":1},"findings":[],"read_stats":{"files_read":0,"bytes_read":0,"symlinks_skipped":0,"files_skipped":0}}` {
		t.Fatalf("drafted = %s", drafted)
	}
	failed, err := json.Marshal(PreviewBlueprintDraftOutcome{Kind: PreviewBlueprintDraftOutcomeFailed, Code: "stopped"})
	if err != nil {
		t.Fatal(err)
	}
	if string(failed) != `{"kind":"failed","code":"stopped"}` {
		t.Fatalf("failed = %s", failed)
	}
	if _, err := json.Marshal(PreviewBlueprintDraftOutcome{Kind: "other"}); err == nil {
		t.Fatal("unknown outcome kind marshalled")
	}
}

func TestPreviewBlueprintDraftJSONByteLengthUsesJavaScriptStringify(t *testing.T) {
	value, err := DecodePreviewBlueprintDraftJSON([]byte(`{"a":" <>&","b":[1.0,2e3,"\ud800"]}`))
	if err != nil {
		t.Fatal(err)
	}
	length, err := PreviewBlueprintDraftJSONByteLength(value)
	if err != nil {
		t.Fatal(err)
	}
	want := len(`{"a":"` + " " + `<>&","b":[1,2000,"\ud800"]}`)
	if length != want {
		t.Fatalf("length = %d, want %d", length, want)
	}
}
