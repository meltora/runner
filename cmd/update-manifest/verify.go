package main

import (
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/example/app-runner/internal/safeio"
	"github.com/example/app-runner/internal/updatecatalog"
	"github.com/example/app-runner/internal/updater"
)

const verifyUsage = "usage: update-manifest verify --trust FILE --channel production|staging|develop --manifest FILE [--now RFC3339]"

var verifyArchitectures = []string{"amd64", "arm64"}

func runVerify(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("verify", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	trustPath := flags.String("trust", "", "update trust file")
	channel := flags.String("channel", "", "release channel")
	manifestPath := flags.String("manifest", "", "signed manifest envelope")
	nowText := flags.String("now", "", "verification time")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 || *trustPath == "" || *channel == "" || *manifestPath == "" {
		return fmt.Errorf("%s", verifyUsage)
	}
	switch *channel {
	case "production", "staging", "develop":
	default:
		return fmt.Errorf("channel must be production, staging or develop")
	}
	now := time.Now().UTC().Truncate(time.Second)
	if *nowText != "" {
		parsed, err := time.Parse(time.RFC3339, *nowText)
		if err != nil {
			return fmt.Errorf("now must use RFC3339 form")
		}
		now = parsed.UTC()
	}
	rawTrust, err := safeio.ReadRegularFile(*trustPath, maxTrustBytes, 0o002)
	if err != nil {
		return fmt.Errorf("read trust: %w", err)
	}
	trust, err := updater.ParseTrustDocument(rawTrust)
	if err != nil {
		return err
	}
	envelope, err := safeio.ReadRegularFile(*manifestPath, maxInputBytes, 0o002)
	if err != nil {
		return fmt.Errorf("read manifest: %w", err)
	}
	minRunner, minUpdater := declaredMinimums(envelope)
	var verified updatecatalog.VerifiedRelease
	for _, arch := range verifyArchitectures {
		verified, err = updatecatalog.ParseAndVerify(envelope, updatecatalog.VerifyPolicy{
			Channel: *channel, OS: "linux", Arch: arch, RunnerVersion: minRunner, UpdaterVersion: minUpdater,
			Now: now, Trust: trust,
		})
		if err != nil {
			return err
		}
	}
	manifest := verified.Manifest
	_, _ = fmt.Fprintf(stdout, "channel: %s\nversion: %s\nsequence: %d\nissued_at: %s\nexpires_at: %s\nvalid_key_ids: %s\n",
		manifest.Channel, manifest.Version, manifest.Sequence,
		manifest.IssuedAt.UTC().Format(time.RFC3339), manifest.ExpiresAt.UTC().Format(time.RFC3339),
		strings.Join(verified.ValidKeyIDs, ","))
	return nil
}

func declaredMinimums(envelope []byte) (string, string) {
	var wire struct {
		Payload string `json:"payload"`
	}
	if json.Unmarshal(envelope, &wire) != nil {
		return "0.0.0", "0.0.0"
	}
	payload, err := base64.StdEncoding.DecodeString(wire.Payload)
	if err != nil {
		return "0.0.0", "0.0.0"
	}
	manifest, err := updatecatalog.ParsePayload(payload)
	if err != nil {
		return "0.0.0", "0.0.0"
	}
	return manifest.MinRunner, manifest.MinUpdater
}
