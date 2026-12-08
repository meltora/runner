package validation

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"unicode/utf8"

	v1 "github.com/example/app-runner/api/runner/v1"
)

var errPreviewBlueprintDraftCredential = errors.New("preview blueprint draft text looks like a live credential")

func previewBlueprintDraftObject(value any, field string, required []string, optional ...string) (map[string]any, error) {
	object, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s must be an object", field)
	}
	for _, key := range required {
		if _, present := object[key]; !present {
			return nil, fmt.Errorf("%s.%s is required", field, key)
		}
	}
	for key := range object {
		if !slices.Contains(required, key) && !slices.Contains(optional, key) {
			return nil, fmt.Errorf("%s has an unknown field", field)
		}
	}
	return object, nil
}

func previewBlueprintDraftString(value any, field string) (string, error) {
	text, ok := value.(string)
	if !ok {
		return "", fmt.Errorf("%s must be a string", field)
	}
	return text, nil
}

func previewBlueprintDraftInteger(value any, field string, minimum, maximum int64) (int64, error) {
	number, ok := value.(json.Number)
	if !ok {
		return 0, fmt.Errorf("%s must be a number", field)
	}
	parsed, err := strconv.ParseFloat(string(number), 64)
	if err != nil || math.IsInf(parsed, 0) || math.IsNaN(parsed) || parsed != math.Trunc(parsed) || math.Abs(parsed) > float64(maxJSONSafeInteger) {
		return 0, fmt.Errorf("%s must be a safe integer", field)
	}
	integer := int64(parsed)
	if integer < minimum || integer > maximum {
		return 0, fmt.Errorf("%s is out of range", field)
	}
	return integer, nil
}

func previewBlueprintDraftArray(value any, field string, maximum int) ([]any, error) {
	items, ok := value.([]any)
	if !ok {
		return nil, fmt.Errorf("%s must be an array", field)
	}
	if len(items) > maximum {
		return nil, fmt.Errorf("%s has more than %d items", field, maximum)
	}
	return items, nil
}

func previewBlueprintDraftUTF16Length(value string) int {
	length := 0
	for _, codePoint := range v1.PreviewBlueprintTextCodePoints(value) {
		length++
		if codePoint >= 0x10000 {
			length++
		}
	}
	return length
}

func previewBlueprintDraftPlainText(value string, field string, maximum int) error {
	length := previewBlueprintDraftUTF16Length(value)
	if length < 1 || length > maximum {
		return fmt.Errorf("%s must be 1-%d characters", field, maximum)
	}
	if previewBlueprintControlCharacter.MatchString(value) || !utf8.ValidString(value) {
		return fmt.Errorf("%s must be plain Unicode text", field)
	}
	if LooksLikePreviewBlueprintLiveCredential(value) {
		return errPreviewBlueprintDraftCredential
	}
	return nil
}

func previewBlueprintDraftChecked(check func(*previewBlueprintChecker)) error {
	checker := &previewBlueprintChecker{}
	check(checker)
	if len(checker.issues) > 0 {
		return &v1.PreviewBlueprintContentErrorV1{Issues: checker.issues}
	}
	return nil
}

func previewBlueprintDraftSweep(value any) error {
	switch typed := value.(type) {
	case string:
		if LooksLikePreviewBlueprintLiveCredential(typed) {
			return errPreviewBlueprintDraftCredential
		}
	case []any:
		for _, item := range typed {
			if err := previewBlueprintDraftSweep(item); err != nil {
				return err
			}
		}
	case map[string]any:
		for key, item := range typed {
			if LooksLikePreviewBlueprintLiveCredential(key) {
				return errPreviewBlueprintDraftCredential
			}
			if err := previewBlueprintDraftSweep(item); err != nil {
				return err
			}
		}
	}
	return nil
}

func previewBlueprintDraftReencode(value any) (any, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	return v1.DecodePreviewBlueprintDraftJSON(raw)
}
