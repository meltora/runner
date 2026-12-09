package validation

import (
	"strings"
	"testing"

	v1 "github.com/example/app-runner/api/runner/v1"
)

func TestPreviewRestartPlanServiceNames(t *testing.T) {
	for _, names := range [][]string{nil, {}, {"db"}, {"db", "cache", "a", "b", "c", "d", "e", "f"}} {
		if err := PreviewRestartPlanServiceNames(names); err != nil {
			t.Fatalf("names %v refused: %v", names, err)
		}
	}
	for name, names := range map[string][]string{
		"duplicate": {"db", "db"},
		"uppercase": {"Db"},
		"empty":     {""},
		"too long":  {"a" + strings.Repeat("b", 32)},
		"too many":  {"a", "b", "c", "d", "e", "f", "g", "h", "i"},
	} {
		if err := PreviewRestartPlanServiceNames(names); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
}

func TestPreviewRestartPlanServiceHealth(t *testing.T) {
	valid := v1.PreviewBlueprintServiceHealthV1{Command: []string{"pg_isready", "-U", "preview"}, IntervalSeconds: 300}
	if err := PreviewRestartPlanServiceHealth(valid); err != nil {
		t.Fatal(err)
	}
	tooMany := make([]string, 17)
	for index := range tooMany {
		tooMany[index] = "x"
	}
	for name, health := range map[string]v1.PreviewBlueprintServiceHealthV1{
		"no command":      {IntervalSeconds: 1},
		"too many args":   {Command: tooMany, IntervalSeconds: 1},
		"empty arg":       {Command: []string{""}, IntervalSeconds: 1},
		"long arg":        {Command: []string{strings.Repeat("a", 257)}, IntervalSeconds: 1},
		"control arg":     {Command: []string{"a\x00"}, IntervalSeconds: 1},
		"live credential": {Command: []string{"ghp_" + strings.Repeat("a", 30)}, IntervalSeconds: 1},
		"zero interval":   {Command: []string{"x"}},
		"long interval":   {Command: []string{"x"}, IntervalSeconds: 301},
	} {
		if err := PreviewRestartPlanServiceHealth(health); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
}

func TestPreviewRestartPlanHealthChecks(t *testing.T) {
	valid := []v1.PreviewBlueprintHealthCheckV1{{ID: "root", Path: "/", ExpectedStatus: 200}, {ID: "api", Path: "/api", ExpectedStatus: 599}}
	if err := PreviewRestartPlanHealthChecks(valid); err != nil {
		t.Fatal(err)
	}
	tooMany := make([]v1.PreviewBlueprintHealthCheckV1, 17)
	for index := range tooMany {
		tooMany[index] = v1.PreviewBlueprintHealthCheckV1{ID: "c" + strings.Repeat("a", index), Path: "/", ExpectedStatus: 200}
	}
	for name, checks := range map[string][]v1.PreviewBlueprintHealthCheckV1{
		"none":           nil,
		"too many":       tooMany,
		"duplicate":      {{ID: "root", Path: "/", ExpectedStatus: 200}, {ID: "root", Path: "/b", ExpectedStatus: 200}},
		"invalid id":     {{ID: "1root", Path: "/", ExpectedStatus: 200}},
		"relative path":  {{ID: "root", Path: "x", ExpectedStatus: 200}},
		"traversal path": {{ID: "root", Path: "/a/../b", ExpectedStatus: 200}},
		"low status":     {{ID: "root", Path: "/", ExpectedStatus: 99}},
		"high status":    {{ID: "root", Path: "/", ExpectedStatus: 600}},
	} {
		if err := PreviewRestartPlanHealthChecks(checks); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
}
