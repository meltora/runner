package validation

import (
	"strings"
	"testing"
)

func TestUpdateIDMatchesTheAppRule(t *testing.T) {
	for _, valid := range []string{"runner-update-0f8c3a52-6d1e-4b7a-9c3e-1a2b3c4d5e6f", "update-2026-08-07", "a", "A.b_c-9", strings.Repeat("a", 128)} {
		if err := UpdateID(valid); err != nil {
			t.Fatalf("UpdateID(%q) = %v", valid, err)
		}
	}
	for _, invalid := range []string{"", ".", "..", "-update", ".update", "_update", "update/1", "update 1", "update\n1", "../update", "updaté", strings.Repeat("a", 129)} {
		if err := UpdateID(invalid); err == nil {
			t.Fatalf("UpdateID(%q) accepted", invalid)
		}
	}
}

func TestTargetVersionIsStrictXYZ(t *testing.T) {
	for _, valid := range []string{"0.0.0", "0.5.1", "1.2.3", "10.20.30", "2147483647.2147483647.2147483647"} {
		if err := TargetVersion(valid); err != nil {
			t.Fatalf("TargetVersion(%q) = %v", valid, err)
		}
	}
	for _, invalid := range []string{"", "v0.5.1", "0.5", "0.5.1.2", "01.2.3", "1.02.3", "1.2.03", "1.2.3-rc.1", "1.2.3+build", " 1.2.3", "1.2.3 ", "2147483648.0.0", "0.2147483648.0", "0.0.2147483648", "1.2.x", "１.2.3", strings.Repeat("1", 31) + ".0.0"} {
		if err := TargetVersion(invalid); err == nil {
			t.Fatalf("TargetVersion(%q) accepted", invalid)
		}
	}
}
