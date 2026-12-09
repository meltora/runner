package v1

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"
	"time"
)

const (
	hostedPreviewRunStateVectorsPath   = "testdata/hosted_preview_run_state_report_v1_vectors.json"
	hostedPreviewRunStateVectorsSHA256 = "829fa31498bda37968622d08201c6ad6e68721f38f94b610c8df00ba1bfb68c3"
)

type hostedPreviewRunStateEnvelopeVector struct {
	Envelope struct {
		Version  int             `json:"version"`
		Type     string          `json:"type"`
		ID       string          `json:"id"`
		SentAt   string          `json:"sent_at"`
		RunnerID string          `json:"runner_id"`
		Payload  json.RawMessage `json:"payload"`
	} `json:"envelope"`
	Expected struct {
		Schema          string `json:"schema"`
		Service         string `json:"service"`
		DeliveryID      string `json:"delivery_id"`
		PayloadChecksum string `json:"payload_checksum"`
	} `json:"expected"`
}

type hostedPreviewRunStateVectorFile struct {
	ReportStopped        hostedPreviewRunStateEnvelopeVector `json:"report-stopped"`
	DeliveryIDDerivation struct {
		Input struct {
			PreviewID      string `json:"preview_id"`
			IdempotencyKey string `json:"idempotency_key"`
			ObservedAt     string `json:"observed_at"`
		} `json:"input"`
		Expected struct {
			DeliveryID string `json:"delivery_id"`
		} `json:"expected"`
	} `json:"delivery-id-derivation"`
	InvalidRunStateRunning    hostedPreviewRunStateEnvelopeVector `json:"invalid-run-state-running"`
	InvalidRunStateMissing    hostedPreviewRunStateEnvelopeVector `json:"invalid-run-state-missing"`
	InvalidSchemaVersion2     hostedPreviewRunStateEnvelopeVector `json:"invalid-schema-version-2"`
	InvalidUnknownField       hostedPreviewRunStateEnvelopeVector `json:"invalid-unknown-field"`
	InvalidObservedAtSecond   hostedPreviewRunStateEnvelopeVector `json:"invalid-observed-at-second-precision"`
	InvalidEnvelopeIDMismatch hostedPreviewRunStateEnvelopeVector `json:"invalid-envelope-id-mismatch"`
}

func readHostedPreviewRunStateVectors(t *testing.T) (hostedPreviewRunStateVectorFile, []byte) {
	t.Helper()
	raw, err := os.ReadFile(hostedPreviewRunStateVectorsPath)
	if err != nil {
		t.Fatal(err)
	}
	var file hostedPreviewRunStateVectorFile
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	return file, raw
}

func compactJSON(t *testing.T, raw []byte) []byte {
	t.Helper()
	var buffer bytes.Buffer
	if err := json.Compact(&buffer, raw); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func runStateVectorSubject() PreviewHostedDestroyedSubject {
	return PreviewHostedDestroyedSubject{
		PreviewID:      "hosted-preview-run-state-vector",
		OrganizationID: "organization-run-state-vector",
		ProjectID:      "project-run-state-vector",
		PreviewKey:     "abcdefghijklmnopqrstuvwxyz",
		IdempotencyKey: "preview-deploy-7777777777777777777777777777777777777777777777777777777777777777",
	}
}

func TestHostedPreviewRunStateVectorsArePinnedByteForByte(t *testing.T) {
	_, raw := readHostedPreviewRunStateVectors(t)
	digest := sha256.Sum256(raw)
	if got := hex.EncodeToString(digest[:]); got != hostedPreviewRunStateVectorsSHA256 {
		t.Fatalf("vectors sha256 = %s, want %s; ask the app owner, never edit the copy", got, hostedPreviewRunStateVectorsSHA256)
	}
}

func TestHostedPreviewRunStateEncoderReproducesTheAcceptedVector(t *testing.T) {
	file, _ := readHostedPreviewRunStateVectors(t)
	vector := file.ReportStopped
	observedAt := time.Date(2030, 8, 14, 12, 40, 0, 250_999_999, time.FixedZone("plus-two", 2*3600)).Add(2 * time.Hour)
	event := NewPreviewHostedRunStateEvent(runStateVectorSubject(), observedAt)
	encoded, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	if want := compactJSON(t, vector.Envelope.Payload); !bytes.Equal(encoded, want) {
		t.Fatalf("payload = %s\nwant      %s", encoded, want)
	}
	id := PreviewHostedRunStateEventID(event.PreviewID, event.IdempotencyKey, event.ObservedAt)
	if id != vector.Expected.DeliveryID || id != vector.Envelope.ID {
		t.Fatalf("id = %s, want %s", id, vector.Expected.DeliveryID)
	}
	if vector.Envelope.Type != string(TypeEvent) || vector.Envelope.Version != ProtocolVersion {
		t.Fatalf("envelope header = %d %s", vector.Envelope.Version, vector.Envelope.Type)
	}
	var sorted map[string]any
	if err := json.Unmarshal(encoded, &sorted); err != nil {
		t.Fatal(err)
	}
	canonical, err := json.Marshal(sorted)
	if err != nil {
		t.Fatal(err)
	}
	checksum := sha256.Sum256(canonical)
	if got := hex.EncodeToString(checksum[:]); got != vector.Expected.PayloadChecksum {
		t.Fatalf("payload checksum = %s, want %s", got, vector.Expected.PayloadChecksum)
	}
}

func TestHostedPreviewRunStateIDHelperMatchesTheDerivationVector(t *testing.T) {
	file, _ := readHostedPreviewRunStateVectors(t)
	input := file.DeliveryIDDerivation.Input
	observedAt, err := time.Parse(time.RFC3339Nano, input.ObservedAt)
	if err != nil {
		t.Fatal(err)
	}
	if got := PreviewHostedRunStateEventID(input.PreviewID, input.IdempotencyKey, observedAt); got != file.DeliveryIDDerivation.Expected.DeliveryID {
		t.Fatalf("id = %s, want %s", got, file.DeliveryIDDerivation.Expected.DeliveryID)
	}
	if PreviewHostedRunStateEventID(input.PreviewID, input.IdempotencyKey, observedAt.Add(time.Millisecond)) == file.DeliveryIDDerivation.Expected.DeliveryID {
		t.Fatal("a different observed_at must derive a different id")
	}
}

func TestHostedPreviewRunStateDecodeRoundTripsTheAcceptedVector(t *testing.T) {
	file, _ := readHostedPreviewRunStateVectors(t)
	var event PreviewHostedRunStateEvent
	if err := json.Unmarshal(file.ReportStopped.Envelope.Payload, &event); err != nil {
		t.Fatal(err)
	}
	if event.RunState != PreviewHostedRunStateStopped || event.SchemaVersion != PreviewHostedRunStateSchemaVersion {
		t.Fatalf("decoded = %+v", event)
	}
	encoded, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(encoded, compactJSON(t, file.ReportStopped.Envelope.Payload)) {
		t.Fatalf("round trip = %s", encoded)
	}
}

func TestHostedPreviewRunStateDecodeRejectsUnknownFieldsAndSecondPrecision(t *testing.T) {
	file, _ := readHostedPreviewRunStateVectors(t)
	for name, vector := range map[string]hostedPreviewRunStateEnvelopeVector{
		"unknown field":    file.InvalidUnknownField,
		"second precision": file.InvalidObservedAtSecond,
	} {
		var event PreviewHostedRunStateEvent
		if err := json.Unmarshal(vector.Envelope.Payload, &event); err == nil {
			t.Fatalf("%s decoded: %+v", name, event)
		}
	}
}

func TestHostedPreviewRunStateEnvelopeIDMismatchVectorDiffersFromTheDerivedID(t *testing.T) {
	file, _ := readHostedPreviewRunStateVectors(t)
	vector := file.InvalidEnvelopeIDMismatch
	var event PreviewHostedRunStateEvent
	if err := json.Unmarshal(vector.Envelope.Payload, &event); err != nil {
		t.Fatal(err)
	}
	if PreviewHostedRunStateEventID(event.PreviewID, event.IdempotencyKey, event.ObservedAt) == vector.Envelope.ID {
		t.Fatal("mismatch vector must not match the derived id")
	}
	if vector.Expected.Service != "delivery_conflict" {
		t.Fatalf("service = %s", vector.Expected.Service)
	}
}
