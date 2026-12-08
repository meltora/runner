package previewdraft

import (
	"maps"
	"slices"
	"strconv"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/validation"
)

func sweep(draft v1.PreviewBlueprintDraftV1, findings []v1.PreviewBlueprintDraftFinding) (v1.PreviewBlueprintDraftV1, []v1.PreviewBlueprintDraftFinding) {
	looksLive := validation.LooksLikePreviewBlueprintLiveCredential
	findings = slices.Clone(findings)
	dropped := map[string]bool{}
	services := slices.Clone(draft.Services)
	for index := range services {
		pointer := "/services/" + strconv.Itoa(index)
		services[index].Env = sweepEnv(services[index].Env, pointer, dropped)
		if looksLive(services[index].Image) {
			services[index].Image = ""
			findings = replaceFinding(findings, pointer+"/image")
		}
	}
	draft.Services = services
	if draft.App != nil {
		app := *draft.App
		app.Env = sweepEnv(app.Env, "/app", dropped)
		if looksLive(app.Image) {
			app.Image = ""
			findings = replaceFinding(findings, "/app/image")
		}
		if looksLive(app.WorkingDirectory) {
			app.WorkingDirectory = ""
			findings = slices.DeleteFunc(findings, func(finding v1.PreviewBlueprintDraftFinding) bool {
				return finding.Field == "/app/working_directory"
			})
			findings = append(findings, v1.PreviewBlueprintDraftFinding{Field: "/app/working_directory", Kind: findingNeedsHuman})
		}
		draft.App = &app
	}
	findings = slices.DeleteFunc(findings, func(finding v1.PreviewBlueprintDraftFinding) bool { return dropped[finding.Field] })
	return draft, findings
}

func sweepEnv(env map[string]v1.PreviewBlueprintDraftEnvValue, pointer string, dropped map[string]bool) map[string]v1.PreviewBlueprintDraftEnvValue {
	if env == nil {
		return nil
	}
	kept := maps.Clone(env)
	for key := range env {
		if validation.LooksLikePreviewBlueprintLiveCredential(key) {
			delete(kept, key)
			dropped[pointer+"/env/"+key] = true
		}
	}
	return kept
}

func replaceFinding(findings []v1.PreviewBlueprintDraftFinding, field string) []v1.PreviewBlueprintDraftFinding {
	for index, finding := range findings {
		if finding.Field == field {
			findings[index] = v1.PreviewBlueprintDraftFinding{Field: field, Kind: findingNeedsHuman, SourcePath: finding.SourcePath}
		}
	}
	return findings
}
