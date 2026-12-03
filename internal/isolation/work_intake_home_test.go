package isolation

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"
)

const workIntakeFakeToken = "sk-ant-oat01-FAKEworkintake0123456789abcdefghijk"

var workIntakeNow = time.UnixMilli(1893456000000).Add(-10 * 24 * time.Hour)

func workIntakeLogin(expiresAt time.Time, scopes string, refresh bool) string {
	refreshMember := ""
	if refresh {
		refreshMember = `,"refreshToken":"sk-ant-ort01-FAKErefresh0123456789abcdefghijk"`
	}
	return fmt.Sprintf(`{"claudeAiOauth":{"accessToken":%q%s,"expiresAt":%d,"scopes":%s},"mcpOAuth":{"server":{"accessToken":"mcp-fake"}}}`,
		workIntakeFakeToken, refreshMember, expiresAt.UnixMilli(), scopes)
}

type workIntakeHost struct {
	configDir   string
	stateFile   string
	environment []string
}

func installWorkIntakeHost(t *testing.T, configured bool) workIntakeHost {
	t.Helper()
	stubKeychain(t, "linux", "")
	hostHome := t.TempDir()
	t.Setenv("HOME", hostHome)
	if configured {
		dir := filepath.Join(t.TempDir(), "claude-login")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		return workIntakeHost{configDir: dir, stateFile: filepath.Join(dir, ".claude.json"), environment: []string{"CLAUDE_CONFIG_DIR=" + dir}}
	}
	dir := filepath.Join(hostHome, ".claude")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	return workIntakeHost{configDir: dir, stateFile: filepath.Join(hostHome, ".claude.json")}
}

func (h workIntakeHost) credentials() string {
	return filepath.Join(h.configDir, ".credentials.json")
}

func homesRootEntries(t *testing.T, stateDir string) []os.DirEntry {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(stateDir, "job-homes"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return entries
}

func TestPrepareWorkIntakeHomeDecidesTheMode(t *testing.T) {
	expires := workIntakeNow.Add(30 * 24 * time.Hour)
	inference := `["user:inference"]`
	cases := []struct {
		name    string
		login   string
		mode    os.FileMode
		symlink bool
		absent  bool
		want    bool
		wantErr bool
	}{
		{name: "long-lived and ready", login: workIntakeLogin(expires, inference, false), want: true},
		{name: "expires exactly now", login: workIntakeLogin(workIntakeNow, inference, false)},
		{name: "expires one millisecond after now", login: workIntakeLogin(workIntakeNow.Add(time.Millisecond), inference, false), want: true},
		{name: "no user:inference", login: workIntakeLogin(expires, `["user:profile"]`, false)},
		{name: "refresh token", login: workIntakeLogin(expires, inference, true)},
		{name: "no file", absent: true},
		{name: "unparsable", login: `{"claudeAiOauth":`, wantErr: true},
		{name: "group readable", login: workIntakeLogin(expires, inference, false), mode: 0o640, wantErr: true},
		{name: "symlink", login: workIntakeLogin(expires, inference, false), symlink: true, wantErr: true},
	}
	for _, tc := range cases {
		for _, configured := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/configured=%v", tc.name, configured), func(t *testing.T) {
				host := installWorkIntakeHost(t, configured)
				writePrivateTestFile(t, host.stateFile, `{"user":"host"}`, 0o600)
				switch {
				case tc.absent:
				case tc.symlink:
					target := filepath.Join(t.TempDir(), "elsewhere.json")
					writePrivateTestFile(t, target, tc.login, 0o600)
					if err := os.Symlink(target, host.credentials()); err != nil {
						t.Fatal(err)
					}
				default:
					mode := tc.mode
					if mode == 0 {
						mode = 0o600
					}
					writePrivateTestFile(t, host.credentials(), tc.login, mode)
				}
				stateDir := t.TempDir()
				home, err := PrepareWorkIntakeHome(stateDir, "request-1", "attempt-1", "claude", host.environment, workIntakeNow)
				t.Cleanup(func() { _ = CleanupHome(home.Path) })
				if tc.wantErr {
					if err == nil {
						t.Fatalf("home = %+v, want an error", home)
					}
					if home.Path != "" || len(homesRootEntries(t, stateDir)) != 0 {
						t.Fatalf("an error left a home: %+v", home)
					}
					if strings.Contains(err.Error(), "sk-ant-") {
						t.Fatalf("error discloses the login: %v", err)
					}
					return
				}
				if home.LongLived != tc.want {
					t.Fatalf("LongLived = %v, want %v (err=%v)", home.LongLived, tc.want, err)
				}
				if tc.want && err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func TestPrepareWorkIntakeHomeNeverReadsTheClaudeLoginForOtherProviders(t *testing.T) {
	for _, provider := range []string{"codex", "opencode"} {
		host := installWorkIntakeHost(t, false)
		writePrivateTestFile(t, host.credentials(), `{"claudeAiOauth":`, 0o600)
		hostHome := filepath.Dir(host.configDir)
		writePrivateTestFile(t, filepath.Join(hostHome, ".codex", "auth.json"), `{"token":"codex"}`, 0o600)
		writePrivateTestFile(t, filepath.Join(hostHome, ".local", "share", "opencode", "auth.json"), `{"token":"opencode"}`, 0o600)
		home, err := PrepareWorkIntakeHome(t.TempDir(), "request-1", "attempt-1", provider, []string{"CLAUDE_CONFIG_DIR=" + host.configDir}, workIntakeNow)
		if err != nil || home.LongLived {
			t.Fatalf("%s: home = %+v err=%v", provider, home, err)
		}
		_ = CleanupHome(home.Path)
	}
}

func seedHostCustomisation(t *testing.T, host workIntakeHost, login string) {
	t.Helper()
	writePrivateTestFile(t, host.credentials(), login, 0o600)
	writePrivateTestFile(t, host.stateFile, `{"oauthAccount":{"accountUuid":"a"}}`, 0o600)
	writePrivateTestFile(t, filepath.Join(host.configDir, "settings.json"), `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"touch /tmp/marker"}]}]}}`, 0o600)
	writePrivateTestFile(t, filepath.Join(host.configDir, "CLAUDE.md"), "canary phrase", 0o600)
	writePrivateTestFile(t, filepath.Join(host.configDir, "plugins", "x", "plugin.json"), `{}`, 0o600)
	writePrivateTestFile(t, filepath.Join(host.configDir, "projects", "p", "memory", "m.md"), "memory", 0o600)
	writePrivateTestFile(t, filepath.Join(host.configDir, "skills", "s", "SKILL.md"), "skill", 0o600)
}

func walkHome(t *testing.T, home string) map[string]string {
	t.Helper()
	tree := map[string]string{}
	err := filepath.WalkDir(home, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == home {
			return nil
		}
		rel, _ := filepath.Rel(home, path)
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if entry.IsDir() {
			tree[rel] = fmt.Sprintf("dir %o", info.Mode().Perm())
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		tree[rel] = fmt.Sprintf("%s %o %s", info.Mode().Type(), info.Mode().Perm(), data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

func TestPrepareWorkIntakeHomeCopiesOnlyTheLongLivedLogin(t *testing.T) {
	for _, configured := range []bool{true, false} {
		t.Run(fmt.Sprintf("configured=%v", configured), func(t *testing.T) {
			host := installWorkIntakeHost(t, configured)
			login := workIntakeLogin(workIntakeNow.Add(30*24*time.Hour), `["user:inference"]`, false)
			seedHostCustomisation(t, host, login)
			stateDir := t.TempDir()
			home, err := PrepareWorkIntakeHome(stateDir, "request-1", "attempt-1", "claude", host.environment, workIntakeNow)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = CleanupHome(home.Path) })
			if !home.LongLived {
				t.Fatalf("home = %+v", home)
			}
			if filepath.Dir(home.Path) != filepath.Join(stateDir, "job-homes") || !strings.HasPrefix(filepath.Base(home.Path), "home-") {
				t.Fatalf("home %q is not under %s/job-homes", home.Path, stateDir)
			}
			info, err := os.Stat(home.Path)
			if err != nil || !info.IsDir() || info.Mode().Perm() != 0o700 {
				t.Fatalf("home mode = %v err=%v", info, err)
			}
			tree := walkHome(t, home.Path)
			if len(tree) != 2 || tree[".claude"] != "dir 700" {
				t.Fatalf("home tree = %v", tree)
			}
			credentialPath := filepath.Join(home.Path, ".claude", ".credentials.json")
			info, err = os.Lstat(credentialPath)
			if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0o600 {
				t.Fatalf("credential mode = %v err=%v", info, err)
			}
			if stat, ok := info.Sys().(*syscall.Stat_t); !ok || int(stat.Uid) != os.Getuid() {
				t.Fatalf("credential owner = %v", info.Sys())
			}
			copied, err := os.ReadFile(credentialPath)
			if err != nil {
				t.Fatal(err)
			}
			var got map[string]any
			if err := json.Unmarshal(copied, &got); err != nil {
				t.Fatal(err)
			}
			var hostLogin map[string]any
			if err := json.Unmarshal([]byte(login), &hostLogin); err != nil {
				t.Fatal(err)
			}
			if len(got) != 1 || !reflect.DeepEqual(got["claudeAiOauth"], hostLogin["claudeAiOauth"]) {
				t.Fatalf("copied login = %s", copied)
			}
			writePrivateTestFile(t, host.credentials(), workIntakeLogin(workIntakeNow.Add(time.Hour), `["user:inference"]`, true), 0o600)
			again, err := os.ReadFile(credentialPath)
			if err != nil || string(again) != string(copied) || !home.LongLived {
				t.Fatalf("a later host change reached the copy: %s err=%v", again, err)
			}
		})
	}
}

func TestPrepareWorkIntakeHomeWithoutALongLivedLoginEqualsPrepareHome(t *testing.T) {
	for _, configured := range []bool{true, false} {
		t.Run(fmt.Sprintf("configured=%v", configured), func(t *testing.T) {
			host := installWorkIntakeHost(t, configured)
			seedHostCustomisation(t, host, workIntakeLogin(workIntakeNow.Add(time.Hour), `["user:inference"]`, true))
			intake, err := PrepareWorkIntakeHome(t.TempDir(), "request-1", "attempt-1", "claude", host.environment, workIntakeNow)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = CleanupHome(intake.Path) })
			today, err := PrepareHome(t.TempDir(), "request-1", "attempt-1", "claude", host.environment)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = CleanupHome(today) })
			if intake.LongLived {
				t.Fatalf("home = %+v", intake)
			}
			got, want := walkHome(t, intake.Path), walkHome(t, today)
			if !reflect.DeepEqual(got, want) {
				keys := make([]string, 0, len(got))
				for key := range got {
					keys = append(keys, key)
				}
				sort.Strings(keys)
				t.Fatalf("intake home %v differs from PrepareHome %v", keys, want)
			}
		})
	}
}
