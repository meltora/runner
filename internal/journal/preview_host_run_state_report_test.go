package journal

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testRunStateReportPrefix = "preview-hosted-run-state-"

func testRunStateReport(suffix string) Record {
	return Record{
		ID: testRunStateReportPrefix + suffix, Kind: KindEvent,
		Payload: []byte(`{"version":1,"type":"event","id":"` + testRunStateReportPrefix + suffix + `"}`), CreatedAt: time.Now(),
	}
}

func deployedTestHost(t *testing.T, j *Journal, previewID, key string) PreviewHost {
	t.Helper()
	ctx := context.Background()
	host := testPreviewHost(previewID, key)
	if _, _, err := j.InsertPreviewHost(ctx, host); err != nil {
		t.Fatal(err)
	}
	if err := j.UpdatePreviewHost(ctx, PreviewHostUpdate{IdempotencyKey: key, State: PreviewHostDeployed}); err != nil {
		t.Fatal(err)
	}
	return host
}

func stoppedUpdate(key string) PreviewHostUpdate {
	return PreviewHostUpdate{IdempotencyKey: key, State: PreviewHostDeployed, RunState: PreviewHostStopped}
}

func TestRunStateReportCommitsWithTheRunStateAndSurvivesReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "journal.db")
	j, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	key := "preview-deploy-" + strings.Repeat("1", 64)
	deployedTestHost(t, j, "preview-1", key)
	report := testRunStateReport("a")
	if err := j.RecordPreviewHostRunStateReport(ctx, stoppedUpdate(key), report); err != nil {
		t.Fatal(err)
	}
	if err := j.Close(); err != nil {
		t.Fatal(err)
	}
	j, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = j.Close() })
	host, found, err := j.PreviewHostByIdempotencyKey(ctx, key)
	if err != nil || !found || host.RunState != PreviewHostStopped {
		t.Fatalf("host=%+v found=%v err=%v", host, found, err)
	}
	pending, err := j.UnackedEventsWithIDPrefix(ctx, testRunStateReportPrefix, 10)
	if err != nil || len(pending) != 1 || pending[0].ID != report.ID || string(pending[0].Payload) != string(report.Payload) {
		t.Fatalf("pending=%+v err=%v", pending, err)
	}
}

func TestRunStateReportWritesNothingWhenTheHostIsMissing(t *testing.T) {
	j := openTest(t)
	ctx := context.Background()
	err := j.RecordPreviewHostRunStateReport(ctx, stoppedUpdate("preview-deploy-"+strings.Repeat("2", 64)), testRunStateReport("b"))
	if !errors.Is(err, ErrPreviewHostNotFound) {
		t.Fatalf("err = %v", err)
	}
	if found, err := j.HasRecord(ctx, testRunStateReportPrefix+"b"); err != nil || found {
		t.Fatalf("found=%v err=%v", found, err)
	}
}

func TestRunStateReportWritesNeitherRowNorRecordWhenTheJournalIsFull(t *testing.T) {
	j := openTest(t)
	ctx := context.Background()
	key := "preview-deploy-" + strings.Repeat("3", 64)
	deployedTestHost(t, j, "preview-3", key)
	j.SetMaxBytes(1)
	if err := j.RecordPreviewHostRunStateReport(ctx, stoppedUpdate(key), testRunStateReport("c")); err == nil {
		t.Fatal("full journal accepted the report")
	}
	host, _, err := j.PreviewHostByIdempotencyKey(ctx, key)
	if err != nil || host.RunState != PreviewHostRunning {
		t.Fatalf("run_state=%q err=%v", host.RunState, err)
	}
	if found, err := j.HasRecord(ctx, testRunStateReportPrefix+"c"); err != nil || found {
		t.Fatalf("found=%v err=%v", found, err)
	}
}

func TestRunStateReportRejectsInvalidInputBeforeWriting(t *testing.T) {
	j := openTest(t)
	ctx := context.Background()
	key := "preview-deploy-" + strings.Repeat("4", 64)
	deployedTestHost(t, j, "preview-4", key)
	upload := testRunStateReport("d")
	upload.Kind = KindUpload
	empty := testRunStateReport("e")
	empty.Payload = nil
	unnamed := testRunStateReport("f")
	unnamed.ID = ""
	for name, attempt := range map[string]struct {
		update PreviewHostUpdate
		report Record
	}{
		"not an event":      {stoppedUpdate(key), upload},
		"empty payload":     {stoppedUpdate(key), empty},
		"missing id":        {stoppedUpdate(key), unnamed},
		"invalid update":    {PreviewHostUpdate{IdempotencyKey: key, State: "bogus"}, testRunStateReport("g")},
		"running run state": {PreviewHostUpdate{IdempotencyKey: key, State: PreviewHostDeployed, RunState: PreviewHostRunning}, testRunStateReport("h")},
	} {
		if err := j.RecordPreviewHostRunStateReport(ctx, attempt.update, attempt.report); err == nil {
			t.Fatalf("%s was accepted", name)
		}
	}
	host, _, err := j.PreviewHostByIdempotencyKey(ctx, key)
	if err != nil || host.RunState != PreviewHostRunning {
		t.Fatalf("run_state=%q err=%v", host.RunState, err)
	}
	if count, err := j.UnackedCount(ctx); err != nil || count != 0 {
		t.Fatalf("unacked=%d err=%v", count, err)
	}
}

func TestUnackedEventsWithIDPrefixSkipsAckedAndForeignRecords(t *testing.T) {
	j := openTest(t)
	ctx := context.Background()
	for _, record := range []Record{
		testRunStateReport("1"), testRunStateReport("2"), testRunStateReport("3"),
		{ID: "preview-hosted-destroyed-1", Kind: KindEvent, Payload: []byte("{}"), CreatedAt: time.Now()},
		{ID: testRunStateReportPrefix + "upload", Kind: KindUpload, Payload: []byte("{}"), CreatedAt: time.Now()},
	} {
		if err := j.Append(ctx, record); err != nil {
			t.Fatal(err)
		}
	}
	if err := j.AckKind(ctx, testRunStateReportPrefix+"2", KindEvent); err != nil {
		t.Fatal(err)
	}
	pending, err := j.UnackedEventsWithIDPrefix(ctx, testRunStateReportPrefix, 10)
	if err != nil || len(pending) != 2 || pending[0].ID != testRunStateReportPrefix+"1" || pending[1].ID != testRunStateReportPrefix+"3" {
		t.Fatalf("pending=%+v err=%v", pending, err)
	}
	limited, err := j.UnackedEventsWithIDPrefix(ctx, testRunStateReportPrefix, 1)
	if err != nil || len(limited) != 1 {
		t.Fatalf("limited=%+v err=%v", limited, err)
	}
	for _, bad := range []struct {
		prefix string
		limit  int
	}{{"", 1}, {testRunStateReportPrefix, 0}, {testRunStateReportPrefix, 10_001}} {
		if _, err := j.UnackedEventsWithIDPrefix(ctx, bad.prefix, bad.limit); err == nil {
			t.Fatalf("prefix=%q limit=%d accepted", bad.prefix, bad.limit)
		}
	}
}
