package updaterconfig

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/example/app-runner/internal/updater"
)

func trustDocument(t *testing.T, threshold int, windows ...[2]time.Time) []byte {
	t.Helper()
	keys := make([]map[string]any, 0, len(windows))
	for i, window := range windows {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
		if err != nil {
			t.Fatal(err)
		}
		keys = append(keys, map[string]any{"key_id": "release-" + string(rune('a'+i)), "public_key_b64": base64.StdEncoding.EncodeToString(der), "not_before": window[0], "not_after": window[1]})
	}
	raw, err := json.Marshal(map[string]any{"schema_version": 1, "signature_threshold": threshold, "keys": keys})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestCheckTrustCountsKeysValidAtTheGivenTime(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	current := [2]time.Time{now.Add(-time.Hour), now.Add(time.Hour)}
	expired := [2]time.Time{now.Add(-2 * time.Hour), now.Add(-time.Hour)}
	summary, err := CheckTrust(trustDocument(t, 1, current, expired), now)
	if err != nil || summary.Keys != 2 || summary.Threshold != 1 || summary.Valid != 1 {
		t.Fatalf("summary=%+v err=%v", summary, err)
	}
	if _, err := CheckTrust(trustDocument(t, 2, current, expired), now); err == nil || !strings.Contains(err.Error(), "currently valid") {
		t.Fatalf("below threshold got %v", err)
	}
	if _, err := CheckTrust([]byte(`{"schema_version":1,"signature_threshold":1,"keys":[]}`), now); !errors.Is(err, updater.ErrTrustEmpty) {
		t.Fatalf("empty trust got %v", err)
	}
	if _, err := CheckTrust([]byte(`{"schema_version":1}`), now); err == nil {
		t.Fatal("malformed trust accepted")
	}
}

func TestReadTrustRejectsWorldWritableFiles(t *testing.T) {
	now := time.Now().UTC()
	path := filepath.Join(t.TempDir(), "update-trust.json")
	if err := os.WriteFile(path, trustDocument(t, 1, [2]time.Time{now.Add(-time.Hour), now.Add(time.Hour)}), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := CheckTrustFile(path, now); err != nil {
		t.Fatalf("readable trust file: %v", err)
	}
	if err := os.Chmod(path, 0o666); err != nil {
		t.Fatal(err)
	}
	if _, err := CheckTrustFile(path, now); err == nil {
		t.Fatal("world-writable trust file accepted")
	}
}
