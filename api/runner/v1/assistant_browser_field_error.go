package v1

const (
	AssistantBrowserRuleJSON                     = "json"
	AssistantBrowserRuleType                     = "type"
	AssistantBrowserRuleRequired                 = "required"
	AssistantBrowserRuleUnknownField             = "unknown_field"
	AssistantBrowserRuleLiteral                  = "literal"
	AssistantBrowserRuleEnum                     = "enum"
	AssistantBrowserRulePattern                  = "pattern"
	AssistantBrowserRuleTooShort                 = "too_short"
	AssistantBrowserRuleTooLong                  = "too_long"
	AssistantBrowserRuleNul                      = "nul"
	AssistantBrowserRuleNotInteger               = "not_integer"
	AssistantBrowserRuleOutOfRange               = "out_of_range"
	AssistantBrowserRuleLength                   = "length"
	AssistantBrowserRuleTooFew                   = "too_few"
	AssistantBrowserRuleTooMany                  = "too_many"
	AssistantBrowserRuleDuplicate                = "duplicate"
	AssistantBrowserRuleDateTime                 = "date_time"
	AssistantBrowserRuleExactlyOne               = "exactly_one"
	AssistantBrowserRulePathScheme               = "path_scheme"
	AssistantBrowserRulePathLeadingSlash         = "path_leading_slash"
	AssistantBrowserRulePathProtocolRelative     = "path_protocol_relative"
	AssistantBrowserRulePathBackslash            = "path_backslash"
	AssistantBrowserRulePathControlCharacter     = "path_control_character"
	AssistantBrowserRulePathFragment             = "path_fragment"
	AssistantBrowserRulePathTooLong              = "path_too_long"
	AssistantBrowserRulePathQuery                = "path_query"
	AssistantBrowserRuleNavigationOriginMismatch = "navigation_origin_mismatch"
	AssistantBrowserRuleSignInControlCharacter   = "sign_in_control_character"
	AssistantBrowserRuleSignInLength             = "sign_in_length"
	AssistantBrowserRuleUsernameWhitespace       = "username_whitespace"
	AssistantBrowserRuleStateFields              = "state_fields"
	AssistantBrowserRuleFailureCodePresence      = "failure_code_presence"
	AssistantBrowserRuleTotalTooLarge            = "total_too_large"
	AssistantBrowserRuleBase64                   = "base64"
	AssistantBrowserRuleBase64DecodedTooLarge    = "base64_decoded_too_large"
	AssistantBrowserRuleResultTooLarge           = "result_too_large"
	AssistantBrowserRuleAllOrNone                = "all_or_none"
)

type AssistantBrowserFieldError struct {
	Path string
	Rule string
}

func (err *AssistantBrowserFieldError) Error() string {
	if err.Path == "" {
		return "assistant browser payload: " + err.Rule
	}
	return "assistant browser field " + err.Path + ": " + err.Rule
}

func assistantBrowserRefuse(path, rule string) error {
	return &AssistantBrowserFieldError{Path: path, Rule: rule}
}
