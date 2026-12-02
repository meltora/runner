package lease

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/validation"
)

type Lease struct {
	LeaseID          string
	JobID            string
	AttemptID        string
	FencingToken     uint64
	Kind             v1.JobKind
	ManifestID       string
	ManifestDigest   string
	WorkflowRevision int
	AcquiredAt       time.Time
	ExpiresAt        time.Time
}

func (l Lease) HasManifestAuthority() bool {
	if validation.ID("job_id", l.JobID) != nil || validation.ID("attempt_id", l.AttemptID) != nil || l.FencingToken == 0 {
		return false
	}
	return validation.ManifestAuthority(v1.ManifestAuthority{
		Kind: l.Kind, LeaseID: l.LeaseID, ManifestID: l.ManifestID,
		ManifestDigest: l.ManifestDigest, WorkflowRevision: l.WorkflowRevision,
	}) == nil
}

type Manager struct {
	mu     sync.Mutex
	leases map[string]Lease
	now    func() time.Time
}

func NewManager() *Manager { return &Manager{leases: map[string]Lease{}} }

func (m *Manager) SetClock(now func() time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.now = now
}

func (m *Manager) clock() time.Time {
	if m.now != nil {
		return m.now()
	}
	return time.Now()
}

func (m *Manager) Acquire(l Lease) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !l.HasManifestAuthority() {
		return fmt.Errorf("lease is missing immutable execution authority")
	}
	if existing, ok := m.leases[l.AttemptID]; ok && m.clock().Before(existing.ExpiresAt) && existing.FencingToken >= l.FencingToken {
		return fmt.Errorf("runner busy: active lease for attempt %s (fencing %d)", existing.AttemptID, existing.FencingToken)
	}
	if m.leases == nil {
		m.leases = map[string]Lease{}
	}
	m.leases[l.AttemptID] = l
	return nil
}

func (m *Manager) Get(attemptID string) *Lease {
	m.mu.Lock()
	defer m.mu.Unlock()
	current, ok := m.leases[attemptID]
	if !ok {
		return nil
	}
	return &current
}

func (m *Manager) All() []Lease {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Lease, 0, len(m.leases))
	for _, l := range m.leases {
		out = append(out, l)
	}
	slices.SortFunc(out, func(a, b Lease) int { return strings.Compare(a.AttemptID, b.AttemptID) })
	return out
}

func (m *Manager) Count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.leases)
}

func (m *Manager) Validate(attemptID string, fencing uint64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	current, ok := m.leases[attemptID]
	if !ok {
		return fmt.Errorf("attempt %s does not own a lease", attemptID)
	}
	if current.FencingToken != fencing {
		return fmt.Errorf("stale fencing token %d (current %d)", fencing, current.FencingToken)
	}
	if m.clock().After(current.ExpiresAt) {
		return fmt.Errorf("lease expired")
	}
	return nil
}

func (m *Manager) Renew(attemptID string, d time.Duration) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	current, ok := m.leases[attemptID]
	if !ok {
		return false
	}
	now := m.clock()
	current.AcquiredAt = now
	current.ExpiresAt = now.Add(d)
	m.leases[attemptID] = current
	return true
}

func (m *Manager) RenewUntil(attemptID string, fencing uint64, expiresAt time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	current, ok := m.leases[attemptID]
	if !ok {
		return fmt.Errorf("attempt %s does not own the lease", attemptID)
	}
	if current.FencingToken != fencing {
		return fmt.Errorf("stale fencing token %d", fencing)
	}
	now := m.clock()
	if !expiresAt.After(now) {
		return fmt.Errorf("renewed lease must expire in the future")
	}
	if !expiresAt.After(current.ExpiresAt) {
		if expiresAt.Equal(current.ExpiresAt) {
			return nil
		}
		return fmt.Errorf("renewed lease must extend the current expiration")
	}
	if expiresAt.After(now.Add(24 * time.Hour)) {
		return fmt.Errorf("renewed lease cannot exceed 24 hours")
	}
	current.AcquiredAt = now
	current.ExpiresAt = expiresAt
	m.leases[attemptID] = current
	return nil
}

func (m *Manager) Release(attemptID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.leases[attemptID]; !ok {
		return false
	}
	delete(m.leases, attemptID)
	return true
}
