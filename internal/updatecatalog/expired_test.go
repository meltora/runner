package updatecatalog

import (
	"errors"
	"testing"
	"time"
)

func TestExpiredManifestReportsWhenItExpired(t *testing.T) {
	key := newKey(t)
	policy := policyFor(key)
	manifest := validManifest()
	manifest.IssuedAt = policy.Now.Add(-2 * time.Hour)
	manifest.ExpiresAt = policy.Now.Add(-policy.ClockSkew - time.Second)
	_, err := ParseAndVerify(signWith(t, manifest, key), policy)
	var expired *ExpiredManifestError
	if !errors.As(err, &expired) || !errors.Is(err, ErrInvalidManifest) {
		t.Fatalf("got %v", err)
	}
	if !expired.ExpiresAt.Equal(manifest.ExpiresAt) {
		t.Fatalf("expires at %s, want %s", expired.ExpiresAt, manifest.ExpiresAt)
	}
	manifest.ExpiresAt = manifest.IssuedAt.Add(policy.MaxLifetime + time.Second)
	if _, err := ParseAndVerify(signWith(t, manifest, key), policy); errors.As(err, &expired) {
		t.Fatalf("lifetime violation reported as expiry: %v", err)
	}
}
