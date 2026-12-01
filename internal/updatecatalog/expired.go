package updatecatalog

import "time"

type ExpiredManifestError struct {
	ExpiresAt time.Time
}

func (e *ExpiredManifestError) Error() string {
	return ErrInvalidManifest.Error() + ": manifest is expired"
}

func (e *ExpiredManifestError) Unwrap() []error {
	return []error{ErrInvalidManifest, ErrManifestTimeWindow}
}
