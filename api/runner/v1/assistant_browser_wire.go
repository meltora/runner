package v1

import (
	"encoding/json"
	"math"
	"slices"
	"strconv"
	"unicode/utf8"
)

func abPath(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

func abIndexPath(path string, index int) string {
	return path + "[" + strconv.Itoa(index) + "]"
}

func abDecode(raw []byte) (any, error) {
	value, err := decodePreviewBlueprintJSON(raw)
	if err != nil {
		return nil, assistantBrowserRefuse("", AssistantBrowserRuleJSON)
	}
	return value, nil
}

func abObject(value any, path string, required, optional []string) (map[string]any, error) {
	object, ok := value.(map[string]any)
	if !ok {
		return nil, assistantBrowserRefuse(path, AssistantBrowserRuleType)
	}
	for _, key := range required {
		if _, present := object[key]; !present {
			return nil, assistantBrowserRefuse(abPath(path, key), AssistantBrowserRuleRequired)
		}
	}
	unknown := make([]string, 0)
	for key := range object {
		if !slices.Contains(required, key) && !slices.Contains(optional, key) {
			unknown = append(unknown, key)
		}
	}
	if len(unknown) > 0 {
		slices.Sort(unknown)
		return nil, assistantBrowserRefuse(abPath(path, unknown[0]), AssistantBrowserRuleUnknownField)
	}
	return object, nil
}

func abString(value any, path string) (string, error) {
	text, ok := value.(string)
	if !ok {
		return "", assistantBrowserRefuse(path, AssistantBrowserRuleType)
	}
	return text, nil
}

func abBool(value any, path string) (bool, error) {
	flag, ok := value.(bool)
	if !ok {
		return false, assistantBrowserRefuse(path, AssistantBrowserRuleType)
	}
	return flag, nil
}

func abArray(value any, path string) ([]any, error) {
	items, ok := value.([]any)
	if !ok {
		return nil, assistantBrowserRefuse(path, AssistantBrowserRuleType)
	}
	return items, nil
}

func abNumber(value any, path string) (float64, error) {
	number, ok := value.(json.Number)
	if !ok {
		return 0, assistantBrowserRefuse(path, AssistantBrowserRuleType)
	}
	parsed, err := previewBlueprintNumber(number)
	if err != nil {
		return 0, assistantBrowserRefuse(path, AssistantBrowserRuleType)
	}
	return parsed, nil
}

func abInteger(value any, path string, minimum, maximum int) (int, error) {
	number, err := abNumber(value, path)
	if err != nil {
		return 0, err
	}
	if math.Trunc(number) != number {
		return 0, assistantBrowserRefuse(path, AssistantBrowserRuleNotInteger)
	}
	if number < float64(minimum) || number > float64(maximum) {
		return 0, assistantBrowserRefuse(path, AssistantBrowserRuleOutOfRange)
	}
	return int(number), nil
}

func abLiteralNumber(value any, path string, want int) (int, error) {
	number, err := abNumber(value, path)
	if err != nil {
		return 0, err
	}
	if number != float64(want) {
		return 0, assistantBrowserRefuse(path, AssistantBrowserRuleLiteral)
	}
	return want, nil
}

func abLiteralString(value any, path, want string) (string, error) {
	text, err := abString(value, path)
	if err != nil {
		return "", err
	}
	if text != want {
		return "", assistantBrowserRefuse(path, AssistantBrowserRuleLiteral)
	}
	return text, nil
}

func abEnum(value any, path string, allowed []string) (string, error) {
	text, err := abString(value, path)
	if err != nil {
		return "", err
	}
	if !slices.Contains(allowed, text) {
		return "", assistantBrowserRefuse(path, AssistantBrowserRuleEnum)
	}
	return text, nil
}

func abBoundedCodePoints(value any, path string, minimum, maximum int) (string, error) {
	text, err := abString(value, path)
	if err != nil {
		return "", err
	}
	characters := utf8.RuneCountInString(text)
	if characters < minimum {
		return "", assistantBrowserRefuse(path, AssistantBrowserRuleTooShort)
	}
	if characters > maximum {
		return "", assistantBrowserRefuse(path, AssistantBrowserRuleTooLong)
	}
	return text, nil
}

func abPattern(value any, path string, minimum, maximum int, matches func(string) bool) (string, error) {
	text, err := abBoundedCodePoints(value, path, minimum, maximum)
	if err != nil {
		return "", err
	}
	if !matches(text) {
		return "", assistantBrowserRefuse(path, AssistantBrowserRulePattern)
	}
	return text, nil
}
