package v1

import (
	"regexp"
	"strings"
)

var (
	assistantBrowserSessionIDPattern   = regexp.MustCompile(`^assistant_browser_[0-9a-f]{32}$`)
	assistantBrowserActionIDPattern    = regexp.MustCompile(`^assistant_browser_action_[0-9a-f]{32}$`)
	assistantBrowserRefPattern         = regexp.MustCompile(`^e[0-9]{1,6}$`)
	assistantBrowserAccountPattern     = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)
	assistantBrowserTokenPattern       = regexp.MustCompile(`^meltora-preview-browser-v1\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+$`)
	assistantBrowserOriginPattern      = regexp.MustCompile(`^https://[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)*$`)
	assistantBrowserEgressHostPattern  = regexp.MustCompile(`^(\*\.)?([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]{0,61}[a-z0-9]$`)
	assistantBrowserEngineVersionRegex = regexp.MustCompile(`^[0-9A-Za-z.+-]+$`)
	assistantBrowserMethodPattern      = regexp.MustCompile(`^[A-Z]{1,16}$`)
	assistantBrowserHostPattern        = regexp.MustCompile(`^[\x21-\x7e]+$`)
	assistantBrowserSHA256Pattern      = regexp.MustCompile(`^[0-9a-f]{64}$`)
	assistantBrowserBase64Pattern      = regexp.MustCompile(`^(?:[A-Za-z0-9+/]{4})*(?:[A-Za-z0-9+/]{2}==|[A-Za-z0-9+/]{3}=)?$`)
	assistantBrowserSchemePattern      = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)
	assistantBrowserDateTimePattern    = regexp.MustCompile(`^(?:(?:\d\d[2468][048]|\d\d[13579][26]|\d\d0[48]|[02468][048]00|[13579][26]00)-02-29|\d{4}-(?:(?:0[13578]|1[02])-(?:0[1-9]|[12]\d|3[01])|(?:0[469]|11)-(?:0[1-9]|[12]\d|30)|(?:02)-(?:0[1-9]|1\d|2[0-8])))T(?:[01]\d|2[0-3]):[0-5]\d:[0-5]\d(?:\.\d+)?(?:Z|([+-](?:[01]\d|2[0-3]):[0-5]\d))$`)
)

const (
	assistantBrowserMaxOriginCharacters = 261
	assistantBrowserMinBase64Characters = 4
)

func assistantBrowserHasControlCharacter(value string) bool {
	return strings.ContainsFunc(value, func(character rune) bool {
		return character <= 0x1f || character == 0x7f
	})
}

func assistantBrowserIsECMAScriptWhitespace(character rune) bool {
	switch {
	case character >= 0x09 && character <= 0x0d:
		return true
	case character >= 0x2000 && character <= 0x200a:
		return true
	}
	switch character {
	case 0x20, 0xa0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000, 0xfeff:
		return true
	}
	return false
}

func assistantBrowserIsTrimmed(value string) bool {
	codePoints := PreviewBlueprintTextCodePoints(value)
	if len(codePoints) == 0 {
		return true
	}
	return !assistantBrowserIsECMAScriptWhitespace(codePoints[0]) && !assistantBrowserIsECMAScriptWhitespace(codePoints[len(codePoints)-1])
}

func abPathRule(value any, path string, refuseQuery bool) (string, error) {
	text, err := abString(value, path)
	if err != nil {
		return "", err
	}
	rule := ""
	switch {
	case assistantBrowserSchemePattern.MatchString(text):
		rule = AssistantBrowserRulePathScheme
	case !strings.HasPrefix(text, "/"):
		rule = AssistantBrowserRulePathLeadingSlash
	case strings.HasPrefix(text, "//"):
		rule = AssistantBrowserRulePathProtocolRelative
	case strings.Contains(text, `\`):
		rule = AssistantBrowserRulePathBackslash
	case assistantBrowserHasControlCharacter(text):
		rule = AssistantBrowserRulePathControlCharacter
	case strings.Contains(text, "#"):
		rule = AssistantBrowserRulePathFragment
	case len(text) > AssistantBrowserMaxPathBytes:
		rule = AssistantBrowserRulePathTooLong
	case refuseQuery && strings.Contains(text, "?"):
		rule = AssistantBrowserRulePathQuery
	}
	if rule != "" {
		return "", assistantBrowserRefuse(path, rule)
	}
	return text, nil
}

func abBoundedText(value any, path string, maxBytes int) (string, error) {
	text, err := abString(value, path)
	if err != nil {
		return "", err
	}
	if strings.ContainsRune(text, 0) {
		return "", assistantBrowserRefuse(path, AssistantBrowserRuleNul)
	}
	if len(text) > maxBytes {
		return "", assistantBrowserRefuse(path, AssistantBrowserRuleTooLong)
	}
	return text, nil
}

func abDateTime(value any, path string) (string, error) {
	text, err := abString(value, path)
	if err != nil {
		return "", err
	}
	if !assistantBrowserDateTimePattern.MatchString(text) {
		return "", assistantBrowserRefuse(path, AssistantBrowserRuleDateTime)
	}
	return text, nil
}

func abSessionID(value any, path string) (string, error) {
	return abMatch(value, path, assistantBrowserSessionIDPattern)
}

func abActionID(value any, path string) (string, error) {
	return abMatch(value, path, assistantBrowserActionIDPattern)
}

func abMatch(value any, path string, pattern *regexp.Regexp) (string, error) {
	text, err := abString(value, path)
	if err != nil {
		return "", err
	}
	if !pattern.MatchString(text) {
		return "", assistantBrowserRefuse(path, AssistantBrowserRulePattern)
	}
	return text, nil
}

func abOrigin(value any, path string) (string, error) {
	return abPattern(value, path, 0, assistantBrowserMaxOriginCharacters, assistantBrowserOriginPattern.MatchString)
}
