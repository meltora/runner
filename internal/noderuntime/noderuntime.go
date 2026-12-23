package noderuntime

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/example/app-runner/internal/safeio"
)

const (
	DefaultMajor   = 24
	maxProjectFile = 256 << 10
	maxShownText   = 64
)

var installed = map[int]version{
	22: {22, 24, 0},
	24: {24, 24, 0},
	26: {26, 15, 1},
}

var installedMajors = []int{22, 24, 26}

var ltsCodenames = map[string]int{
	"argon": 4, "boron": 6, "carbon": 8, "dubnium": 10, "erbium": 12, "fermium": 14,
	"gallium": 16, "hydrogen": 18, "iron": 20, "jod": 22, "krypton": 24,
}

var firstNumber = regexp.MustCompile(`[0-9]+`)

type Choice struct {
	Requested  string
	Source     string
	Major      int
	Satisfied  bool
	Unreadable bool
}

func InstalledMajors() []int {
	return append([]int(nil), installedMajors...)
}

func BinDir(major int) string {
	return fmt.Sprintf("/opt/node/%d/bin", major)
}

func (c Choice) BinDir() string {
	return BinDir(c.Major)
}

func (c Choice) Message() string {
	used := fmt.Sprintf("Node.js %d", c.Major)
	switch {
	case c.Requested == "":
		return fmt.Sprintf("%s is used, the default, because the project does not name a Node.js version.", used)
	case c.Unreadable:
		return fmt.Sprintf("The project names Node.js %q in %s, which could not be read, so the default %s is used.", shown(c.Requested), c.Source, used)
	case c.Satisfied:
		return fmt.Sprintf("%s is used, as the project asks for %q in %s.", used, shown(c.Requested), c.Source)
	default:
		return fmt.Sprintf("The project asks for Node.js %q in %s, which this job does not have, so %s is used instead. Installed versions: %s. To change it, edit %s or use a job image that has that version.", shown(c.Requested), c.Source, used, installedList(), c.Source)
	}
}

func installedList() string {
	parts := make([]string, 0, len(installedMajors))
	for _, major := range installedMajors {
		parts = append(parts, strconv.Itoa(major))
	}
	return strings.Join(parts, ", ")
}

func shown(text string) string {
	text = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, text)
	if len(text) > maxShownText {
		return text[:maxShownText] + "…"
	}
	return text
}

type request struct {
	text   string
	source string
	exact  bool
}

func Resolve(repoDir string) Choice {
	req, found := projectRequest(repoDir)
	if !found {
		return Choice{Major: DefaultMajor, Satisfied: true}
	}
	choice := Choice{Requested: req.text, Source: req.source}
	major, satisfied, ok := choose(req)
	if !ok {
		choice.Major, choice.Unreadable = DefaultMajor, true
		return choice
	}
	choice.Major, choice.Satisfied = major, satisfied
	return choice
}

func choose(req request) (int, bool, bool) {
	text := strings.TrimSpace(req.text)
	lower := strings.ToLower(text)
	switch {
	case lower == "node" || lower == "latest" || lower == "current" || lower == "stable":
		return installedMajors[len(installedMajors)-1], true, true
	case lower == "lts/*" || lower == "lts":
		return DefaultMajor, true, true
	case strings.HasPrefix(lower, "lts/"):
		major, ok := ltsCodenames[strings.TrimPrefix(lower, "lts/")]
		if !ok {
			return 0, false, false
		}
		return closest(major)
	}
	if req.exact {
		if p, err := parsePartial(text); err == nil && len(p.parts) > 0 {
			return closest(p.parts[0])
		}
	}
	r, err := parseRange(text)
	if err != nil {
		return 0, false, false
	}
	if r.satisfiedBy(installed[DefaultMajor]) {
		return DefaultMajor, true, true
	}
	for i := len(installedMajors) - 1; i >= 0; i-- {
		if r.satisfiedBy(installed[installedMajors[i]]) {
			return installedMajors[i], true, true
		}
	}
	wanted := 0
	if match := firstNumber.FindString(text); match != "" {
		wanted, _ = strconv.Atoi(match)
	}
	major, _, _ := closest(wanted)
	return major, false, true
}

func closest(wanted int) (int, bool, bool) {
	for _, major := range installedMajors {
		if major == wanted {
			return major, true, true
		}
	}
	for _, major := range installedMajors {
		if major > wanted {
			return major, false, true
		}
	}
	return installedMajors[len(installedMajors)-1], false, true
}

func projectRequest(repoDir string) (request, bool) {
	for _, name := range []string{".nvmrc", ".node-version"} {
		data, ok := readProjectFile(repoDir, name)
		if !ok {
			continue
		}
		line := strings.TrimSpace(strings.SplitN(string(data), "\n", 2)[0])
		if line != "" {
			return request{text: line, source: name, exact: true}, true
		}
	}
	data, ok := readProjectFile(repoDir, "package.json")
	if !ok {
		return request{}, false
	}
	return packageJSONRequest(data)
}

type packageJSON struct {
	DevEngines struct {
		Runtime json.RawMessage `json:"runtime"`
	} `json:"devEngines"`
	Volta struct {
		Node string `json:"node"`
	} `json:"volta"`
	Engines struct {
		Node string `json:"node"`
	} `json:"engines"`
	PackageManager string `json:"packageManager"`
}

type devEngine struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

func parsePackageJSON(data []byte) (packageJSON, bool) {
	var parsed packageJSON
	if err := json.Unmarshal(data, &parsed); err != nil {
		return packageJSON{}, false
	}
	return parsed, true
}

func packageJSONRequest(data []byte) (request, bool) {
	parsed, ok := parsePackageJSON(data)
	if !ok {
		return request{}, false
	}
	if version := devEngineNodeVersion(parsed.DevEngines.Runtime); version != "" {
		return request{text: version, source: "package.json devEngines.runtime"}, true
	}
	if version := strings.TrimSpace(parsed.Volta.Node); version != "" {
		return request{text: version, source: "package.json volta.node", exact: true}, true
	}
	if version := strings.TrimSpace(parsed.Engines.Node); version != "" {
		return request{text: version, source: "package.json engines.node"}, true
	}
	return request{}, false
}

func devEngineNodeVersion(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var single devEngine
	if err := json.Unmarshal(raw, &single); err == nil {
		if strings.EqualFold(single.Name, "node") {
			return strings.TrimSpace(single.Version)
		}
		return ""
	}
	var many []devEngine
	if err := json.Unmarshal(raw, &many); err != nil {
		return ""
	}
	for _, entry := range many {
		if strings.EqualFold(entry.Name, "node") {
			return strings.TrimSpace(entry.Version)
		}
	}
	return ""
}

func readProjectFile(repoDir, name string) ([]byte, bool) {
	path := filepath.Join(repoDir, name)
	if _, err := os.Lstat(path); err != nil {
		return nil, false
	}
	data, err := safeio.ReadRegularFile(path, maxProjectFile, 0)
	if err != nil {
		return nil, false
	}
	return data, true
}
