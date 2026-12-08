package daemon

import (
	"encoding/json"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
)

type assistantBrowserPayloadProbe struct {
	Command      string          `json:"command"`
	SessionOpen  json.RawMessage `json:"assistant_browser_session_open"`
	Action       json.RawMessage `json:"assistant_browser_action"`
	SessionClose json.RawMessage `json:"assistant_browser_session_close"`
}

func probeAssistantBrowserPayload(raw []byte) (command bool, carriesBrowserFields bool) {
	var probe assistantBrowserPayloadProbe
	_ = json.Unmarshal(raw, &probe)
	command = v1.IsAssistantBrowserCommand(probe.Command)
	carriesBrowserFields = probe.SessionOpen != nil || probe.Action != nil || probe.SessionClose != nil
	return command, carriesBrowserFields
}

func assistantBrowserCommandContentDigest(payload any) (string, bool, error) {
	return v1.AssistantBrowserCommandContentDigest(payload)
}

func assistantBrowserDurableCommandRecord(envelope v1.Envelope, contentDigest string) ([]byte, error) {
	routing, _ := v1.AssistantBrowserCommandRoutingFor(envelope.Payload)
	return json.Marshal(struct {
		Version  int                            `json:"version"`
		Type     v1.MessageType                 `json:"type"`
		ID       string                         `json:"id"`
		SentAt   time.Time                      `json:"sent_at"`
		RunnerID string                         `json:"runner_id,omitempty"`
		Receipt  assistantBrowserDurableReceipt `json:"assistant_browser_command_receipt"`
	}{
		Version: envelope.Version, Type: envelope.Type, ID: envelope.ID,
		SentAt: envelope.SentAt, RunnerID: envelope.RunnerID,
		Receipt: assistantBrowserDurableReceipt{Routing: routing, ContentDigest: contentDigest},
	})
}

type assistantBrowserDurableReceipt struct {
	Routing       v1.AssistantBrowserCommandRouting `json:"routing"`
	ContentDigest string                            `json:"content_digest"`
}

func decodeAssistantBrowserCommandPayload(raw []byte) (v1.CommandPayload, error) {
	parsed, err := v1.ParseAssistantBrowserCommandPayload(raw)
	if err != nil {
		return v1.CommandPayload{}, rejectCommand(v1.CommandAckReasonInvalidCommand, err)
	}
	return v1.CommandPayload{
		Command:                      parsed.Command,
		AssistantBrowserSessionOpen:  parsed.SessionOpen,
		AssistantBrowserAction:       parsed.Action,
		AssistantBrowserSessionClose: parsed.SessionClose,
	}, nil
}
