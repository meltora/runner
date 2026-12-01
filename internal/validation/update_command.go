package validation

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

const (
	maxTargetVersionLength = 32
	maxVersionPart         = 2147483647
)

var targetVersionPattern = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

func UpdateID(value string) error {
	return ID("update_id", value)
}

func TargetVersion(value string) error {
	if value == "" {
		return fmt.Errorf("target_version is required")
	}
	if len(value) > maxTargetVersionLength || !targetVersionPattern.MatchString(value) {
		return fmt.Errorf("target_version must be X.Y.Z with no prefix or suffix")
	}
	for _, part := range strings.Split(value, ".") {
		number, err := strconv.ParseUint(part, 10, 64)
		if err != nil || number > maxVersionPart {
			return fmt.Errorf("target_version parts must be at most %d", maxVersionPart)
		}
	}
	return nil
}
