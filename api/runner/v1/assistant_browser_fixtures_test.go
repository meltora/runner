package v1

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const assistantBrowserFixtureDirectory = "assistant_browser_v1"

var assistantBrowserPinnedFixtures = map[string]string{
	"valid/capability-manifest--assistant-browser.json":                                "8f27a100f520ab605878aadee9aa88029c5aa1fbb33a9c89c592428339a6cc25",
	"valid/command--assistant-browser-session-open.json":                               "06d25e64cf7ef2bee5a0e05b2f9dd0f3bde5ac7d203edce96116e2aede2fdd93",
	"valid/command--assistant-browser-session-close.json":                              "5dd97aa0392ee4e049b97551e5939d0e0fa6913d501c448c1e1d2a9c044f0396",
	"valid/command--assistant-browser-action-open.json":                                "fe5d365a4c0572b0d2835175ae5135a2fee33b699b35fe46faeaf446159892cc",
	"valid/command--assistant-browser-action-click.json":                               "1ad170518d99fd464e3ec1493b79ff9d136ef0e93ab8fb368f6deb642e47a10d",
	"valid/command--assistant-browser-action-type.json":                                "16c13d7c6c43925aeff29bd1f536ebe293e761e2e3b65184456afdadfe2f3a0c",
	"valid/command--assistant-browser-action-select.json":                              "ca7631ad69216774e4f82f141beb8db11092edd757f52fe2d3a2b39ceae0ff99",
	"valid/command--assistant-browser-action-wait-for.json":                            "738b24f0074a07ec7595175e6a6e89e823761fca8bb3d3b195e3e97930802659",
	"valid/command--assistant-browser-action-snapshot.json":                            "a8fda3e18c1ddf7f243e815a3f0faea8626d91f5fc40036a96784a2ce867952a",
	"valid/command--assistant-browser-action-screenshot.json":                          "8fafca9f819c2cdea45859e1d6bfb4334ef8bbae91e7d520d65804cb36b0c23a",
	"valid/command--assistant-browser-action-console.json":                             "af95b54dfbcd0dc264894fbf6d4fc1baa920eeec61b33e4a584cf7815ab496a2",
	"valid/command--assistant-browser-action-network-errors.json":                      "4ee766b294f60e35819755a9be416ddf3e0ebe91fcf95484704c0d6d8020ec1a",
	"valid/command--assistant-browser-action-sign-in.json":                             "75c87966e205b9e8fc99e322f3d9cdb7d31fdd47c645319a8014b55e13adb318",
	"valid/event--assistant-browser-session-state-opened.json":                         "c200945e8693f617958698bc195cb5cc96ccd629d7d06b7515da4974159f7772",
	"valid/event--assistant-browser-session-state-closed.json":                         "67c6b77775945bacf53bece7c244985dbee4329b91b1e3a6e15141c458c21f9b",
	"valid/event--assistant-browser-session-state-failed.json":                         "36e6dd0441c03763e6794d676f7307fb02ab963585bc969c6216690584a68c88",
	"valid/event--assistant-browser-action-result-completed.json":                      "a7640de86d514760f3947502753ffff0dbbaf32e2698bbeda3e0648104607009",
	"valid/event--assistant-browser-action-result-screenshot.json":                     "a829c8bc2ce2e819a6a21f3d8cb88a9b02a2a65160143aba3d3acad862b7aebf",
	"valid/event--assistant-browser-action-result-failed.json":                         "f6b5f8fc755b74d643878f90c90e36f9e7fd514bb5b7ec60fa71944116a1c79c",
	"valid/event--assistant-browser-action-result-sign-in-completed.json":              "dc9aef7d64e8e1fdf64725db8b7bbfd18b979a2a7f19b531b386c1ffdb8acfb3",
	"valid/event--assistant-browser-action-result-sign-in-field-invalid.json":          "3225d86b915b3a8977941186b69b1460ac8513390fb61980736848ae65b33045",
	"invalid/capability-manifest--assistant-browser-partial.json":                      "7a1ad748fd67447ecf723370ded6d20a8a263ffcdeeb513d590d786af06a9369",
	"invalid/command--assistant-browser-action-open-absolute-url.json":                 "3aecb161de2cc18374e991eecd187d4e5ab1d4286ef6c2dfac9b905dbc90ef88",
	"invalid/command--assistant-browser-action-open-backslash.json":                    "5e65c997ce72fd1cd75ed2196e26da8dfffcae53e8d1bcf17c8491c28efb8a5d",
	"invalid/command--assistant-browser-action-open-missing-leading-slash.json":        "c37e3880bce1023dca2a0b9b5c9b4f6147d1d7152ea420154e3da1c32389cb73",
	"invalid/command--assistant-browser-action-open-nul.json":                          "bc2c00916afc97fc0eb4238bc0562daf8d4bb4a8e880ea107d12f7a3c77aa35d",
	"invalid/command--assistant-browser-action-open-path-too-long.json":                "cd7705240cfe4ee5c1b8a9868ab53e90f5347ca183c13e077357884e7ef8f6d6",
	"invalid/command--assistant-browser-action-open-protocol-relative.json":            "1d6aa1893d5e76193ecc3524b907aa082aceb97234fb0791be87a814f518955e",
	"invalid/command--assistant-browser-action-open-scheme.json":                       "b5cc06ae19a3405aab1ac2456854f448bbc393dddbd063ec34e6919f2827cba0",
	"invalid/command--assistant-browser-action-sign-in-malformed-password-ref.json":    "131323aeff6081ae271a5ec4a766ff457e4b899eef4e3700ef84656295e57d1e",
	"invalid/command--assistant-browser-action-sign-in-password-too-long.json":         "76d31e9c020e3d2494492e1ed0fa0deaa5f93e003b0240422caa0ef84a183fc8",
	"invalid/command--assistant-browser-action-sign-in-unknown-key.json":               "87176aa49770c0329052e4905af1526c5493c5504674ea71cc94f36f06c3ab14",
	"invalid/command--assistant-browser-action-sign-in-without-credential.json":        "fd2c61ce519a0f86d6e649aceb5ba1f669d1dbadac6e3f77770d3e0153975290",
	"invalid/command--assistant-browser-action-sign-in-without-password-ref.json":      "be387ca024a28d1521a1ea975f0b2f4aab96662d51ad283b117afdc4ea282142",
	"invalid/command--assistant-browser-action-unknown-kind.json":                      "d6852b2ef74e1709a7ffbcbfa2ee55958c3571cb5188fab8704e0e4bd174c308",
	"invalid/command--assistant-browser-session-open-foreign-navigation-origin.json":   "27d19818285c345ef3ae37cb99451007a7d0c60eac65a2cb4bf6e1b514e32ef7",
	"invalid/event--assistant-browser-action-result-console-too-many-entries.json":     "97f4cf409cc9a3e972e6fd2b9eb28aea55906b31eefff3ff62190fd741af1aa2",
	"invalid/event--assistant-browser-action-result-failed-without-code.json":          "b1c233c4cb627855a511c2fde3091577811f0591d67bce335acbad5cd420b970",
	"invalid/event--assistant-browser-action-result-free-text.json":                    "496b0a9b1e6731cf88ac2346df46ca354f94be50818ebf163a7e7d1aba33f8ce",
	"invalid/event--assistant-browser-action-result-network-errors-too-large.json":     "b9092c811bc2881f8ee3de8f37e4ce5aeb30c4aea8dfbcf8a1c973e676a4c4bf",
	"invalid/event--assistant-browser-action-result-screenshot-too-large.json":         "76ef016d709c70e00a1e9610ad6fe2ba67a4ae0fb152f19e6b61c5f8e4e7c615",
	"invalid/event--assistant-browser-action-result-snapshot-too-large.json":           "5bb3d16aa63c2e694ca11f85b5164bd75714a5d3149873ab82c0c099e3c00834",
	"invalid/event--assistant-browser-session-state-opened-without-profile-fresh.json": "b051f0dbe62e6379a8d93aa347fbe6a153ee26f211ce53b1b918c9ff4ba4532f",
}

type assistantBrowserExpectedRefusal struct {
	path string
	rule string
}

var assistantBrowserInvalidFixtureRules = map[string]assistantBrowserExpectedRefusal{
	"command--assistant-browser-action-open-absolute-url.json":                 {"assistant_browser_action.action.path", AssistantBrowserRulePathScheme},
	"command--assistant-browser-action-open-backslash.json":                    {"assistant_browser_action.action.path", AssistantBrowserRulePathBackslash},
	"command--assistant-browser-action-open-missing-leading-slash.json":        {"assistant_browser_action.action.path", AssistantBrowserRulePathLeadingSlash},
	"command--assistant-browser-action-open-nul.json":                          {"assistant_browser_action.action.path", AssistantBrowserRulePathControlCharacter},
	"command--assistant-browser-action-open-path-too-long.json":                {"assistant_browser_action.action.path", AssistantBrowserRulePathTooLong},
	"command--assistant-browser-action-open-protocol-relative.json":            {"assistant_browser_action.action.path", AssistantBrowserRulePathProtocolRelative},
	"command--assistant-browser-action-open-scheme.json":                       {"assistant_browser_action.action.path", AssistantBrowserRulePathScheme},
	"command--assistant-browser-action-sign-in-malformed-password-ref.json":    {"assistant_browser_action.action.password_ref", AssistantBrowserRulePattern},
	"command--assistant-browser-action-sign-in-password-too-long.json":         {"assistant_browser_action.action.credential.password", AssistantBrowserRuleSignInLength},
	"command--assistant-browser-action-sign-in-unknown-key.json":               {"assistant_browser_action.action.login_path", AssistantBrowserRuleUnknownField},
	"command--assistant-browser-action-sign-in-without-credential.json":        {"assistant_browser_action.action.credential", AssistantBrowserRuleRequired},
	"command--assistant-browser-action-sign-in-without-password-ref.json":      {"assistant_browser_action.action.password_ref", AssistantBrowserRuleRequired},
	"command--assistant-browser-action-unknown-kind.json":                      {"assistant_browser_action.action.kind", AssistantBrowserRuleEnum},
	"command--assistant-browser-session-open-foreign-navigation-origin.json":   {"assistant_browser_session_open.egress.navigation_origins", AssistantBrowserRuleNavigationOriginMismatch},
	"event--assistant-browser-action-result-console-too-many-entries.json":     {"console.entries", AssistantBrowserRuleTooMany},
	"event--assistant-browser-action-result-failed-without-code.json":          {"failure_code", AssistantBrowserRuleFailureCodePresence},
	"event--assistant-browser-action-result-free-text.json":                    {"message", AssistantBrowserRuleUnknownField},
	"event--assistant-browser-action-result-network-errors-too-large.json":     {"network_errors.entries", AssistantBrowserRuleTotalTooLarge},
	"event--assistant-browser-action-result-screenshot-too-large.json":         {"screenshot.data_base64", AssistantBrowserRuleTooLong},
	"event--assistant-browser-action-result-snapshot-too-large.json":           {"snapshot.text", AssistantBrowserRuleTooLong},
	"event--assistant-browser-session-state-opened-without-profile-fresh.json": {"profile_fresh", AssistantBrowserRuleStateFields},
}

func TestAssistantBrowserFixturesArePinnedCopiesOfTheAppFiles(t *testing.T) {
	for name, want := range assistantBrowserPinnedFixtures {
		raw, err := os.ReadFile(filepath.Join("testdata", assistantBrowserFixtureDirectory, name))
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(raw)
		if got := hex.EncodeToString(sum[:]); got != want {
			t.Errorf("%s sha256 = %s, want %s; the app file changed, which is a contract change", name, got, want)
		}
	}
	counts := map[string]int{}
	for _, directory := range []string{"valid", "invalid"} {
		entries, err := os.ReadDir(filepath.Join("testdata", assistantBrowserFixtureDirectory, directory))
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			counts[directory]++
			if _, pinned := assistantBrowserPinnedFixtures[directory+"/"+entry.Name()]; !pinned {
				t.Errorf("unpinned fixture %s/%s", directory, entry.Name())
			}
		}
	}
	if counts["valid"] != 21 || counts["invalid"] != 22 {
		t.Fatalf("fixture counts = %v, want 21 valid and 22 invalid", counts)
	}
}

type assistantBrowserFixtureEnvelope struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

func readAssistantBrowserFixture(t *testing.T, directory, name string) assistantBrowserFixtureEnvelope {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", assistantBrowserFixtureDirectory, directory, name))
	if err != nil {
		t.Fatal(err)
	}
	var envelope assistantBrowserFixtureEnvelope
	if err := json.Unmarshal(raw, &envelope); err != nil {
		t.Fatal(err)
	}
	return envelope
}

func parseAssistantBrowserFixture(t *testing.T, name string, envelope assistantBrowserFixtureEnvelope) (any, error) {
	t.Helper()
	switch {
	case strings.HasPrefix(name, "capability-manifest--"):
		var manifest CapabilityManifest
		if err := json.Unmarshal(envelope.Payload, &manifest); err != nil {
			t.Fatal(err)
		}
		return nil, ValidateAssistantBrowserCapability(manifest)
	case strings.HasPrefix(name, "command--"):
		return ParseAssistantBrowserCommandPayload(envelope.Payload)
	case strings.Contains(name, "session-state"):
		return ParseAssistantBrowserSessionStateEvent(envelope.Payload)
	case strings.Contains(name, "action-result"):
		return ParseAssistantBrowserActionResultEvent(envelope.Payload)
	}
	t.Fatalf("unknown fixture kind %s", name)
	return nil, nil
}

func TestAssistantBrowserValidFixturesAreAcceptedAndRoundTrip(t *testing.T) {
	for name := range assistantBrowserPinnedFixtures {
		directory, file, _ := strings.Cut(name, "/")
		if directory != "valid" {
			continue
		}
		t.Run(file, func(t *testing.T) {
			envelope := readAssistantBrowserFixture(t, directory, file)
			parsed, err := parseAssistantBrowserFixture(t, file, envelope)
			if err != nil {
				t.Fatalf("valid fixture refused: %v", err)
			}
			if parsed == nil {
				return
			}
			assertAssistantBrowserRoundTrip(t, parsed, envelope.Payload)
		})
	}
}

func assertAssistantBrowserRoundTrip(t *testing.T, parsed any, want []byte) {
	t.Helper()
	got, err := json.Marshal(parsed)
	if err != nil {
		t.Fatal(err)
	}
	gotValue, err := decodePreviewBlueprintJSON(got)
	if err != nil {
		t.Fatal(err)
	}
	wantValue, err := decodePreviewBlueprintJSON(want)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gotValue, wantValue) {
		t.Fatalf("round trip changed the payload:\n got %s\nwant %s", got, want)
	}
}

func TestAssistantBrowserInvalidFixturesAreRefusedForTheirNamedRule(t *testing.T) {
	for name := range assistantBrowserPinnedFixtures {
		directory, file, _ := strings.Cut(name, "/")
		if directory != "invalid" {
			continue
		}
		t.Run(file, func(t *testing.T) {
			envelope := readAssistantBrowserFixture(t, directory, file)
			_, err := parseAssistantBrowserFixture(t, file, envelope)
			if err == nil {
				t.Fatal("invalid fixture accepted")
			}
			want, named := assistantBrowserInvalidFixtureRules[file]
			if strings.HasPrefix(file, "capability-manifest--") {
				want, named = assistantBrowserExpectedRefusal{"assistant_browser", AssistantBrowserRuleAllOrNone}, true
			}
			if !named {
				t.Fatalf("no named rule for %s", file)
			}
			assertAssistantBrowserRefusal(t, err, want.path, want.rule)
		})
	}
}

func assertAssistantBrowserRefusal(t *testing.T, err error, path, rule string) {
	t.Helper()
	var fieldErr *AssistantBrowserFieldError
	if !errors.As(err, &fieldErr) {
		t.Fatalf("error %v is not a field error", err)
	}
	if fieldErr.Path != path || fieldErr.Rule != rule {
		t.Fatalf("refused at %s for %s, want %s for %s", fieldErr.Path, fieldErr.Rule, path, rule)
	}
}
