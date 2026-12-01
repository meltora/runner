package updaterconfig

import (
	"fmt"
	"time"

	"github.com/example/app-runner/internal/safeio"
	"github.com/example/app-runner/internal/updater"
)

const maxTrustBytes = 256 << 10

type TrustSummary struct {
	Keys      int
	Threshold int
	Valid     int
}

func CheckTrustFile(path string, now time.Time) (TrustSummary, error) {
	raw, err := safeio.ReadRegularFile(path, maxTrustBytes, 0o002)
	if err != nil {
		return TrustSummary{}, err
	}
	return CheckTrust(raw, now)
}

func CheckTrust(raw []byte, now time.Time) (TrustSummary, error) {
	trust, err := updater.ParseTrustDocument(raw)
	if err != nil {
		return TrustSummary{}, err
	}
	summary := TrustSummary{Keys: len(trust.Keys), Threshold: trust.Threshold}
	for _, key := range trust.Keys {
		if now.Before(key.NotBefore) || !now.Before(key.NotAfter) || (key.RevokedAt != nil && !now.Before(*key.RevokedAt)) {
			continue
		}
		summary.Valid++
	}
	if summary.Valid < summary.Threshold {
		return summary, fmt.Errorf("update trust has %d currently valid keys, fewer than the signature threshold %d", summary.Valid, summary.Threshold)
	}
	return summary, nil
}
