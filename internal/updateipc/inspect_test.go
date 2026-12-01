package updateipc

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"strings"
	"testing"
	"time"
)

func TestInspectRequestCarriesNoUpdateOrRunnerVersion(t *testing.T) {
	valid := `{"schema_version":1,"request_id":"request-1","action":"inspect","update_id":""}` + "\n"
	request, err := DecodeRequest(strings.NewReader(valid))
	if err != nil || request.Action != ActionInspect {
		t.Fatalf("request=%+v err=%v", request, err)
	}
	for _, raw := range []string{
		`{"schema_version":1,"request_id":"request-1","action":"inspect","update_id":"update-1"}` + "\n",
		`{"schema_version":1,"request_id":"request-1","action":"inspect","update_id":"","runner_version":"0.5.0"}` + "\n",
		`{"schema_version":1,"request_id":"request-1","action":"status","update_id":""}` + "\n",
	} {
		if _, err := DecodeRequest(strings.NewReader(raw)); err == nil {
			t.Fatalf("invalid request accepted: %s", raw)
		}
	}
}

func TestInspectResponseFieldsAreBounded(t *testing.T) {
	valid := Response{SchemaVersion: SchemaVersion, OK: true, Phase: "idle", Version: "0.5.0", FailedReleaseID: "rel-1", FailedVersion: "0.5.1", FailedAt: "2026-12-01T10:00:00Z", FailedReason: "health deadline expired"}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid inspect response: %v", err)
	}
	invalid := []Response{
		{SchemaVersion: SchemaVersion, OK: true, Version: "0.5.0/../x"},
		{SchemaVersion: SchemaVersion, OK: true, FailedVersion: strings.Repeat("1", 129)},
		{SchemaVersion: SchemaVersion, OK: true, FailedReleaseID: "bad id"},
		{SchemaVersion: SchemaVersion, OK: true, ReleaseID: "../rel"},
		{SchemaVersion: SchemaVersion, OK: true, FailedAt: "yesterday"},
		{SchemaVersion: SchemaVersion, OK: true, FailedReason: strings.Repeat("r", MaxFailedReasonBytes+1)},
		{SchemaVersion: SchemaVersion, OK: true, FailedReason: "line\nbreak"},
	}
	for _, response := range invalid {
		if err := response.Validate(); err == nil {
			t.Fatalf("invalid response accepted: %+v", response)
		}
	}
}

func TestClientInspectSendsTheFixedInspectRequest(t *testing.T) {
	socket := shortSocketPath(t)
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	received := make(chan Request, 1)
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			return
		}
		defer conn.Close()
		line, readErr := bufio.NewReader(conn).ReadBytes('\n')
		if readErr != nil {
			return
		}
		var request Request
		if json.Unmarshal(line, &request) != nil {
			return
		}
		received <- request
		_, _ = conn.Write([]byte(`{"schema_version":1,"ok":true,"phase":"idle","version":"0.5.0","release_id":"rel-0","sequence":7,"failed_release_id":"rel-1","failed_version":"0.5.1","failed_at":"2026-12-01T10:00:00Z","failed_reason":"health deadline expired"}` + "\n"))
	}()
	client := NewClient(socket)
	client.Timeout = time.Second
	response, err := client.Inspect(context.Background(), "request-1")
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	if response.Version != "0.5.0" || response.ReleaseID != "rel-0" || response.Sequence != 7 || response.FailedVersion != "0.5.1" || response.FailedReason != "health deadline expired" || response.FailedAt != "2026-12-01T10:00:00Z" {
		t.Fatalf("response=%+v", response)
	}
	request := <-received
	if request.Action != ActionInspect || request.UpdateID != "" || request.RunnerVersion != "" {
		t.Fatalf("request=%+v", request)
	}
}
