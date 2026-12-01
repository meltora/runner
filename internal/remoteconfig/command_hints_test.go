package remoteconfig

import (
	"strings"
	"testing"
)

func TestOperatorHintsNameTheMeltoraCommand(t *testing.T) {
	for name, err := range map[string]error{
		"not enrolled":            ErrNotEnrolled,
		"not configured":          ErrNotConfigured,
		"direct not acknowledged": ErrDirectNotAcknowledged,
	} {
		message := err.Error()
		if !strings.Contains(message, "run meltora-runner ") || strings.Contains(message, "our-runner") {
			t.Errorf("%s hint = %q", name, message)
		}
	}
}
