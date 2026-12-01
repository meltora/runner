package updater

import (
	"errors"
	"fmt"
	"regexp"
	"testing"
	"time"

	"github.com/example/app-runner/internal/updatecatalog"
)

var refusalErrorCodes = map[string]string{
	"unsigned envelope":                      "manifest_signature_invalid",
	"untrusted key":                          "manifest_signature_invalid",
	"foreign key under a trusted id":         "manifest_signature_invalid",
	"threshold two with one key":             "manifest_signature_invalid",
	"key outside its validity window":        "manifest_signature_invalid",
	"revoked key":                            "manifest_signature_invalid",
	"expired manifest":                       "manifest_expired",
	"lifetime over 48 hours":                 "manifest_expired",
	"issued in the future beyond skew":       "manifest_expired",
	"wrong channel":                          "manifest_channel_mismatch",
	"older than the running version":         "manifest_downgrade",
	"sequence lower than observed":           "manifest_downgrade",
	"same sequence with a different payload": "manifest_downgrade",
	"manifest origin not allowed":            "manifest_origin_not_allowed",
	"artifact origin not allowed":            "manifest_origin_not_allowed",
	"artifact redirect to another origin":    "manifest_origin_not_allowed",
	"artifact size mismatch":                 "artifact_integrity",
	"artifact digest mismatch":               "artifact_integrity",
	"archive with legacy binary names":       "artifact_integrity",
	"archive with an extra file":             "artifact_integrity",
	"archive missing the updater":            "artifact_integrity",
}

var eventErrorCodePattern = regexp.MustCompile(`^[a-z0-9_]{1,64}$`)

func TestEveryRefusalCaseHasAnEventSafeErrorCode(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	for _, tc := range refusalCases() {
		code, ok := refusalErrorCodes[tc.name]
		if !ok {
			t.Fatalf("refusal case %q has no expected error code", tc.name)
		}
		if !eventErrorCodePattern.MatchString(code) {
			t.Fatalf("code %q for %q is not a valid runner_update error_code", code, tc.name)
		}
		seen[tc.name] = true
	}
	if len(seen) != len(refusalErrorCodes) {
		t.Fatalf("error code table names %d cases, refusal cases cover %d", len(refusalErrorCodes), len(seen))
	}
}

func TestErrorCodeKeepsTheExistingCodesAndFallsBackToUpdateFailed(t *testing.T) {
	t.Parallel()
	cases := map[error]string{
		ErrAlreadyInstalled:    "already_installed",
		ErrEquivocation:        "equivocation",
		ErrTransactionMismatch: "transaction_mismatch",
		ErrNoPreparedUpdate:    "not_prepared",
		ErrSuppressed:          "release_suppressed",
		ErrRateLimited:         "rate_limited",
		fmt.Errorf("x: %w", ErrTargetVersionMismatch):              "target_version_mismatch",
		errors.New("disk full"):                                    "update_failed",
		fmt.Errorf("catalog: %w", ErrCatalogUnreachable):           "update_failed",
		fmt.Errorf("x: %w", updatecatalog.ErrMalformed):            "update_failed",
		fmt.Errorf("x: %w", updatecatalog.ErrVersionGate):          "update_failed",
		&updatecatalog.ExpiredManifestError{ExpiresAt: time.Now()}: "manifest_expired",
	}
	for err, want := range cases {
		if got := errorCode(err); got != want {
			t.Fatalf("errorCode(%v)=%q want %q", err, got, want)
		}
		if !eventErrorCodePattern.MatchString(errorCode(err)) {
			t.Fatalf("code %q is not event safe", errorCode(err))
		}
	}
}
