package v1

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
)

type heartbeatJobCapacityVectorFile struct {
	Valid []struct {
		Name      string          `json:"name"`
		Heartbeat json.RawMessage `json:"heartbeat"`
		Encoded   string          `json:"encoded"`
	} `json:"valid"`
	Invalid []struct {
		Name      string          `json:"name"`
		Heartbeat json.RawMessage `json:"heartbeat"`
	} `json:"invalid"`
}

func readHeartbeatJobCapacityVectors(t *testing.T) heartbeatJobCapacityVectorFile {
	t.Helper()
	raw, err := os.ReadFile("testdata/heartbeat-job-capacity-vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var file heartbeatJobCapacityVectorFile
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	return file
}

func decodeStrictHeartbeat(raw []byte) (HeartbeatPayload, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var heartbeat HeartbeatPayload
	if err := decoder.Decode(&heartbeat); err != nil {
		return HeartbeatPayload{}, err
	}
	if heartbeat.JobCapacity != nil {
		if err := heartbeat.JobCapacity.Validate(); err != nil {
			return HeartbeatPayload{}, err
		}
	}
	return heartbeat, nil
}

func TestHeartbeatJobCapacityVectorsMatchTheGoEncoder(t *testing.T) {
	t.Parallel()
	file := readHeartbeatJobCapacityVectors(t)
	if len(file.Valid) < 6 {
		t.Fatalf("only %d valid vectors", len(file.Valid))
	}
	for _, vector := range file.Valid {
		heartbeat, err := decodeStrictHeartbeat(vector.Heartbeat)
		if err != nil {
			t.Fatalf("%s: %v", vector.Name, err)
		}
		encoded, err := json.Marshal(heartbeat)
		if err != nil {
			t.Fatal(err)
		}
		if string(encoded) != vector.Encoded {
			t.Fatalf("%s:\n got  %s\n want %s", vector.Name, encoded, vector.Encoded)
		}
	}
}

func TestHeartbeatJobCapacityInvalidVectorsAreRejected(t *testing.T) {
	t.Parallel()
	file := readHeartbeatJobCapacityVectors(t)
	if len(file.Invalid) < 8 {
		t.Fatalf("only %d invalid vectors", len(file.Invalid))
	}
	for _, vector := range file.Invalid {
		if _, err := decodeStrictHeartbeat(vector.Heartbeat); err == nil {
			t.Fatalf("%s: accepted", vector.Name)
		}
	}
}

func TestJobCapacityEncodesEveryKeyInTheAgreedOrder(t *testing.T) {
	t.Parallel()
	capacity := JobCapacity{
		LimitedBy: JobCapacityLimitedByMemory, MemoryAvailableBytes: 1, MemoryPerJobBytes: 2,
		HostReserveBytes: 3, CPUs: 4, CPUsPerJobMilli: 1000,
	}
	encoded, err := json.Marshal(capacity)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"limited_by":"memory","memory_available_bytes":1,"memory_per_job_bytes":2,"host_reserve_bytes":3,"cpus":4,"cpus_per_job_milli":1000,"owner_cap":null}`
	if string(encoded) != want {
		t.Fatalf("got  %s\nwant %s", encoded, want)
	}
	heartbeat, err := json.Marshal(HeartbeatPayload{State: "idle"})
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(heartbeat, []byte("job_capacity")) {
		t.Fatalf("heartbeat without capacity carries the key: %s", heartbeat)
	}
}
