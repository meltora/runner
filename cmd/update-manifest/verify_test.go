package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/example/app-runner/internal/updatecatalog"
)

type verifyFixture struct {
	dir     string
	keys    map[string]*ecdsa.PrivateKey
	issued  time.Time
	channel string
}

func newVerifyFixture(t *testing.T) *verifyFixture {
	t.Helper()
	f := &verifyFixture{dir: t.TempDir(), keys: map[string]*ecdsa.PrivateKey{}, issued: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC), channel: "production"}
	for _, id := range []string{"meltora-update-a", "meltora-update-b", "stranger"} {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		f.keys[id] = key
	}
	return f
}

func (f *verifyFixture) trust(t *testing.T, threshold int, ids ...string) string {
	t.Helper()
	keys := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		der, err := x509.MarshalPKIXPublicKey(&f.keys[id].PublicKey)
		if err != nil {
			t.Fatal(err)
		}
		keys = append(keys, map[string]any{"key_id": id, "public_key_b64": base64.StdEncoding.EncodeToString(der), "not_before": "2026-11-01T00:00:00Z", "not_after": "2028-11-01T00:00:00Z"})
	}
	raw, err := json.Marshal(map[string]any{"schema_version": 1, "signature_threshold": threshold, "keys": keys})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(f.dir, "trust-"+strings.Join(ids, "+")+".json")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func (f *verifyFixture) manifest(t *testing.T, channel string, lifetime time.Duration, signers ...string) string {
	t.Helper()
	artifacts := []updatecatalog.Artifact{}
	for _, arch := range []string{"amd64", "arm64"} {
		artifacts = append(artifacts, updatecatalog.Artifact{OS: "linux", Arch: arch, Format: "tar.gz", URL: "https://updates.meltora.dev/updates/artifacts/v0.5.1/meltora-runner-update_0.5.1_linux_" + arch + ".tar.gz", SHA256: strings.Repeat("a", 64), Size: 1024})
	}
	manifest := updatecatalog.Manifest{Schema: updatecatalog.SchemaV2, Channel: channel, Sequence: 1795600000, ReleaseID: "v0.5.1-" + channel + "-1795600000", Version: "0.5.1", IssuedAt: f.issued, ExpiresAt: f.issued.Add(lifetime), MinRunner: "0.5.0", MinUpdater: "0.5.0", Artifacts: artifacts}
	list := make([]updatecatalog.Signer, 0, len(signers))
	for _, id := range signers {
		list = append(list, updatecatalog.Signer{KeyID: id, PrivateKey: f.keys[id]})
	}
	envelope, err := updatecatalog.Sign(manifest, list)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(f.dir, "manifest-"+channel+"-"+strings.Join(signers, "+")+lifetime.String()+".json")
	if err := os.WriteFile(path, envelope, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestVerifyPrintsTheVerifiedManifestFields(t *testing.T) {
	f := newVerifyFixture(t)
	trust := f.trust(t, 1, "meltora-update-a")
	manifest := f.manifest(t, "production", 46*time.Hour, "meltora-update-a")
	var out bytes.Buffer
	err := run([]string{"verify", "--trust", trust, "--channel", "production", "--manifest", manifest, "--now", "2026-12-01T11:00:00Z"}, &out)
	if err != nil {
		t.Fatal(err)
	}
	want := "channel: production\nversion: 0.5.1\nsequence: 1795600000\nissued_at: 2026-12-01T10:00:00Z\nexpires_at: 2026-12-03T08:00:00Z\nvalid_key_ids: meltora-update-a\n"
	if out.String() != want {
		t.Fatalf("output = %q, want %q", out.String(), want)
	}
}

func TestVerifyRefusesEveryInvalidManifest(t *testing.T) {
	f := newVerifyFixture(t)
	single := f.trust(t, 1, "meltora-update-a")
	pair := f.trust(t, 2, "meltora-update-a", "meltora-update-b")
	valid := f.manifest(t, "production", 46*time.Hour, "meltora-update-a")
	staging := f.manifest(t, "staging", 46*time.Hour, "meltora-update-a")
	untrusted := f.manifest(t, "production", 46*time.Hour, "stranger")
	tooLong := f.manifest(t, "production", 72*time.Hour, "meltora-update-a")
	malformed := filepath.Join(f.dir, "malformed.json")
	if err := os.WriteFile(malformed, []byte(`{"payload":"not base64","signatures":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		trust, channel, manifest, now, want string
	}{
		"wrong channel":       {single, "production", staging, "2026-12-01T11:00:00Z", "does not match"},
		"wrong channel flag":  {single, "staging", valid, "2026-12-01T11:00:00Z", "does not match"},
		"expired":             {single, "production", valid, "2026-12-04T00:00:00Z", "expired"},
		"issued in future":    {single, "production", valid, "2026-12-01T09:00:00Z", "future"},
		"lifetime over 48 h":  {single, "production", tooLong, "2026-12-01T11:00:00Z", "lifetime"},
		"untrusted key":       {single, "production", untrusted, "2026-12-01T11:00:00Z", "insufficient trusted signatures"},
		"threshold not met":   {pair, "production", valid, "2026-12-01T11:00:00Z", "got 1 valid signatures, require 2"},
		"malformed envelope":  {single, "production", malformed, "2026-12-01T11:00:00Z", "malformed"},
		"missing manifest":    {single, "production", filepath.Join(f.dir, "absent.json"), "2026-12-01T11:00:00Z", "read manifest"},
		"invalid now":         {single, "production", valid, "yesterday", "now must use"},
		"unknown channel":     {single, "stable", valid, "2026-12-01T11:00:00Z", "channel must be production, staging or develop"},
		"missing trust file":  {filepath.Join(f.dir, "absent-trust.json"), "production", valid, "2026-12-01T11:00:00Z", "read trust"},
		"trust is a manifest": {valid, "production", valid, "2026-12-01T11:00:00Z", "invalid update trust"},
	} {
		t.Run(name, func(t *testing.T) {
			var out bytes.Buffer
			err := run([]string{"verify", "--trust", tc.trust, "--channel", tc.channel, "--manifest", tc.manifest, "--now", tc.now}, &out)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
			if out.Len() != 0 {
				t.Fatalf("refusal printed %q", out.String())
			}
		})
	}
}

func TestVerifyAcceptsThresholdTwoWithBothSignatures(t *testing.T) {
	f := newVerifyFixture(t)
	pair := f.trust(t, 2, "meltora-update-a", "meltora-update-b")
	both := f.manifest(t, "production", 46*time.Hour, "meltora-update-a", "meltora-update-b")
	var out bytes.Buffer
	if err := run([]string{"verify", "--trust", pair, "--channel", "production", "--manifest", both, "--now", "2026-12-01T11:00:00Z"}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "valid_key_ids: meltora-update-a,meltora-update-b\n") {
		t.Fatalf("output = %q", out.String())
	}
}

func TestVerifyRequiresItsFlags(t *testing.T) {
	for _, args := range [][]string{
		{"verify"},
		{"verify", "--trust", "/x", "--channel", "production"},
		{"verify", "--trust", "/x", "--manifest", "/y"},
		{"verify", "--channel", "production", "--manifest", "/y"},
		{"verify", "--bogus"},
		{"verify", "--trust", "/x", "--channel", "production", "--manifest", "/y", "extra"},
	} {
		if err := run(args, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "usage: update-manifest verify") {
			t.Fatalf("args %v: err = %v", args, err)
		}
	}
}
