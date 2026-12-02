package lease

import (
	"strings"
	"sync"
	"testing"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
)

func testLease(token uint64) Lease {
	return Lease{
		LeaseID: "lease-1", JobID: "j1", AttemptID: "a1", Kind: v1.JobKindBuild,
		ManifestID: "manifest-1", ManifestDigest: strings.Repeat("a", 64), WorkflowRevision: 1,
		FencingToken: token, ExpiresAt: time.Now().Add(time.Hour),
	}
}

func otherLease(token uint64) Lease {
	l := testLease(token)
	l.JobID, l.AttemptID, l.LeaseID, l.ManifestID = "j2", "a2", "lease-2", "manifest-2"
	return l
}

func TestAcquireValidates(t *testing.T) {
	m := NewManager()
	if err := m.Acquire(testLease(1)); err != nil {
		t.Fatalf("Acquire: %v", err)
	}
	if err := m.Validate("a1", 1); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if err := m.Validate("a1", 2); err == nil {
		t.Fatal("stale fencing should fail")
	}
	if err := m.Validate("other", 1); err == nil {
		t.Fatal("wrong attempt should fail")
	}
}

func TestAcquireAcceptsAnotherAttemptAlongsideTheFirst(t *testing.T) {
	m := NewManager()
	if err := m.Acquire(testLease(2)); err != nil {
		t.Fatal(err)
	}
	if err := m.Acquire(otherLease(1)); err != nil {
		t.Fatalf("a lease for another attempt must be accepted: %v", err)
	}
	if err := m.Validate("a1", 2); err != nil {
		t.Fatalf("attempt a1 lost its lease because a2 exists: %v", err)
	}
	if err := m.Validate("a2", 1); err != nil {
		t.Fatalf("Validate a2: %v", err)
	}
	all := m.All()
	if len(all) != 2 || all[0].AttemptID != "a1" || all[1].AttemptID != "a2" || m.Count() != 2 {
		t.Fatalf("All = %+v", all)
	}
	if !m.Release("a1") || m.Get("a1") != nil || m.Get("a2") == nil {
		t.Fatal("releasing a1 must leave a2")
	}
	if err := m.Validate("a2", 1); err != nil {
		t.Fatalf("Validate a2 after releasing a1: %v", err)
	}
}

func TestAcquireForTheSameAttemptNeedsAHigherFencingToken(t *testing.T) {
	m := NewManager()
	if err := m.Acquire(testLease(2)); err != nil {
		t.Fatal(err)
	}
	for _, token := range []uint64{1, 2} {
		if err := m.Acquire(testLease(token)); err == nil {
			t.Fatalf("fencing token %d replaced an active lease of the same attempt", token)
		}
	}
	fresher := testLease(3)
	fresher.LeaseID = "lease-3"
	if err := m.Acquire(fresher); err != nil {
		t.Fatalf("higher fencing token should preempt: %v", err)
	}
	if got := m.Get("a1"); got == nil || got.LeaseID != "lease-3" || m.Count() != 1 {
		t.Fatalf("lease = %+v", got)
	}
}

func TestRelease(t *testing.T) {
	m := NewManager()
	if err := m.Acquire(testLease(1)); err != nil {
		t.Fatal(err)
	}
	if m.Release("other") {
		t.Fatal("release by wrong attempt should fail")
	}
	if !m.Release("a1") {
		t.Fatal("release failed")
	}
	if err := m.Validate("a1", 1); err == nil {
		t.Fatal("validate after release should fail")
	}
	if m.Count() != 0 || len(m.All()) != 0 {
		t.Fatal("released lease is still listed")
	}
}

func TestExpiredLease(t *testing.T) {
	m := NewManager()
	expired := testLease(1)
	expired.ExpiresAt = time.Now().Add(-time.Minute)
	if err := m.Acquire(expired); err != nil {
		t.Fatal(err)
	}
	if err := m.Validate("a1", 1); err == nil {
		t.Fatal("expired lease should fail validation")
	}
}

func TestAcquireRejectsLeaseWithoutManifestAuthority(t *testing.T) {
	m := NewManager()
	if err := m.Acquire(Lease{JobID: "j1", AttemptID: "a1", FencingToken: 1, ExpiresAt: time.Now().Add(time.Hour)}); err == nil {
		t.Fatal("lease without immutable manifest authority was accepted")
	}
}

func TestRenewUntilRequiresOwnerAndFencingToken(t *testing.T) {
	m := NewManager()
	if err := m.Acquire(testLease(7)); err != nil {
		t.Fatal(err)
	}
	if err := m.Acquire(otherLease(9)); err != nil {
		t.Fatal(err)
	}
	newExpiry := time.Now().Add(2 * time.Hour)
	if err := m.RenewUntil("other", 7, newExpiry); err == nil {
		t.Fatal("wrong attempt renewed lease")
	}
	if err := m.RenewUntil("a1", 9, newExpiry); err == nil {
		t.Fatal("another attempt's fencing token renewed lease")
	}
	if err := m.RenewUntil("a1", 6, newExpiry); err == nil {
		t.Fatal("stale fencing token renewed lease")
	}
	if err := m.RenewUntil("a1", 7, time.Now().Add(-time.Second)); err == nil {
		t.Fatal("past expiration renewed lease")
	}
	current := m.Get("a1")
	if err := m.RenewUntil("a1", 7, current.ExpiresAt.Add(-time.Second)); err == nil {
		t.Fatal("decreasing expiration renewed lease")
	}
	if err := m.RenewUntil("a1", 7, current.ExpiresAt); err != nil {
		t.Fatalf("exact renewal replay was not idempotent: %v", err)
	}
	if got := m.Get("a1"); !got.AcquiredAt.Equal(current.AcquiredAt) {
		t.Fatalf("exact renewal replay changed its window: before=%+v after=%+v", current, got)
	}
	beforeWindow := time.Now()
	otherBefore := m.Get("a2").ExpiresAt
	if err := m.RenewUntil("a1", 7, newExpiry); err != nil {
		t.Fatalf("RenewUntil: %v", err)
	}
	if got := m.Get("a1"); got == nil || !got.ExpiresAt.Equal(newExpiry) {
		t.Fatalf("renewed lease = %+v, want expiry %v", got, newExpiry)
	}
	if got := m.Get("a1"); got.AcquiredAt.Before(beforeWindow) || got.AcquiredAt.After(time.Now()) {
		t.Fatalf("renewal window did not advance: %+v", got)
	}
	if !m.Get("a2").ExpiresAt.Equal(otherBefore) {
		t.Fatal("renewing a1 changed a2")
	}
}

func TestGetAndAllReturnCopies(t *testing.T) {
	m := NewManager()
	if err := m.Acquire(testLease(1)); err != nil {
		t.Fatal(err)
	}
	current := m.Get("a1")
	current.AttemptID = "tampered"
	all := m.All()
	all[0].AttemptID = "tampered"
	if got := m.Get("a1").AttemptID; got != "a1" {
		t.Fatalf("Get exposed mutable state: %q", got)
	}
	if m.Get("missing") != nil {
		t.Fatal("missing attempt returned a lease")
	}
}

func TestRenewDurationAndMaximumExpiry(t *testing.T) {
	m := NewManager()
	if m.Renew("a1", time.Minute) {
		t.Fatal("missing lease renewed")
	}
	if err := m.Acquire(testLease(1)); err != nil {
		t.Fatal(err)
	}
	before := m.Get("a1").ExpiresAt
	if !m.Renew("a1", 2*time.Hour) || !m.Get("a1").ExpiresAt.After(before) {
		t.Fatal("duration renewal failed")
	}
	if m.Renew("a2", time.Hour) {
		t.Fatal("renewal of another attempt succeeded")
	}
	if err := m.RenewUntil("a1", 1, time.Now().Add(25*time.Hour)); err == nil {
		t.Fatal("renewal beyond 24 hours accepted")
	}
}

func TestManagerUsesInjectedClock(t *testing.T) {
	start := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	now := start
	m := NewManager()
	m.SetClock(func() time.Time { return now })
	l := testLease(1)
	l.ExpiresAt = start.Add(time.Minute)
	if err := m.Acquire(l); err != nil {
		t.Fatalf("Acquire: %v", err)
	}
	if err := m.Validate("a1", 1); err != nil {
		t.Fatalf("Validate before injected expiry: %v", err)
	}
	if err := m.Acquire(testLease(1)); err == nil {
		t.Fatal("equal fencing token displaced a lease that is active on the injected clock")
	}
	if err := m.RenewUntil("a1", 1, start.Add(-time.Second)); err == nil {
		t.Fatal("renewal into the injected past accepted")
	}
	if err := m.RenewUntil("a1", 1, start.Add(25*time.Hour)); err == nil {
		t.Fatal("renewal beyond 24 hours of the injected clock accepted")
	}
	now = start.Add(30 * time.Second)
	if err := m.RenewUntil("a1", 1, start.Add(2*time.Minute)); err != nil {
		t.Fatalf("RenewUntil: %v", err)
	}
	if current := m.Get("a1"); !current.AcquiredAt.Equal(now) || !current.ExpiresAt.Equal(start.Add(2*time.Minute)) {
		t.Fatalf("renewed lease = %+v", current)
	}
	now = start.Add(90 * time.Second)
	if err := m.Validate("a1", 1); err != nil {
		t.Fatalf("Validate after the original expiry but before the renewed one: %v", err)
	}
	now = start.Add(3 * time.Minute)
	if err := m.Validate("a1", 1); err == nil {
		t.Fatal("lease valid after the renewed expiry on the injected clock")
	}
	if err := m.Acquire(testLease(1)); err != nil {
		t.Fatalf("Acquire after injected expiry: %v", err)
	}
	now = start
	if !m.Renew("a1", time.Minute) {
		t.Fatal("Renew failed")
	}
	if current := m.Get("a1"); !current.AcquiredAt.Equal(start) || !current.ExpiresAt.Equal(start.Add(time.Minute)) {
		t.Fatalf("Renew used the wall clock: %+v", current)
	}
}

func TestManagerIsSafeForConcurrentAttempts(t *testing.T) {
	m := NewManager()
	var group sync.WaitGroup
	for index := range 16 {
		group.Add(1)
		go func() {
			defer group.Done()
			l := testLease(1)
			l.AttemptID = "a" + string(rune('A'+index))
			l.JobID = "j" + string(rune('A'+index))
			if err := m.Acquire(l); err != nil {
				t.Error(err)
				return
			}
			if err := m.Validate(l.AttemptID, 1); err != nil {
				t.Error(err)
			}
			_ = m.All()
			m.Release(l.AttemptID)
		}()
	}
	group.Wait()
	if m.Count() != 0 {
		t.Fatalf("leases left = %d", m.Count())
	}
}
