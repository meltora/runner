package previewdraft

import (
	"slices"
	"strings"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/validation"
)

const (
	findingDetected     = "detected"
	findingDefaultValue = "default_value"
	findingUnpinned     = "unpinned_image"
	findingNeedsHuman   = "needs_human"
	findingSecretValue  = "secret_value_not_copied"
)

var findingPriority = map[string]int{findingNeedsHuman: 0, findingUnpinned: 1, findingSecretValue: 2, findingDefaultValue: 3, findingDetected: 4}

type repository struct {
	files   map[string][]byte
	present []string
}

func (r repository) has(path string) bool {
	_, read := r.files[path]
	return read || slices.Contains(r.present, path)
}

func joinPath(directory, name string) string {
	if directory == "" {
		return name
	}
	return directory + "/" + name
}

type draftBuilder struct {
	app         v1.PreviewBlueprintDraftApp
	appDetected bool
	services    []v1.PreviewBlueprintDraftService
	findings    []v1.PreviewBlueprintDraftFinding
}

func (b *draftBuilder) add(field, kind, source string) {
	b.findings = append(b.findings, v1.PreviewBlueprintDraftFinding{Field: field, Kind: kind, SourcePath: source})
}

func Draft(files []SourceFile, present []string) (v1.PreviewBlueprintDraftV1, []v1.PreviewBlueprintDraftFinding, error) {
	repo := repository{files: make(map[string][]byte, len(files)), present: present}
	for _, file := range files {
		repo.files[file.Path] = file.Content
	}
	builder := &draftBuilder{}
	appDirectory, err := builder.detectPackage(repo)
	if err != nil {
		return v1.PreviewBlueprintDraftV1{}, nil, err
	}
	builder.detectDockerfile(repo, appDirectory)
	if err := builder.detectCompose(repo, appDirectory); err != nil {
		return v1.PreviewBlueprintDraftV1{}, nil, err
	}
	builder.detectEnv(repo, appDirectory)
	draft := v1.PreviewBlueprintDraftV1{SchemaVersion: 1, Services: builder.services}
	if builder.appDetected {
		builder.app.HealthChecks = []v1.PreviewBlueprintHealthCheckV1{{ID: "home", Path: "/", ExpectedStatus: 200}}
		builder.add("/app/health_checks", findingDefaultValue, "")
		if builder.app.Port == 0 {
			builder.add("/app/port", findingNeedsHuman, "")
		}
		if builder.app.Image == "" && !slices.ContainsFunc(builder.findings, func(finding v1.PreviewBlueprintDraftFinding) bool { return finding.Field == "/app/image" }) {
			builder.add("/app/image", findingNeedsHuman, "")
		}
		app := builder.app
		draft.App = &app
	}
	if draft.App == nil && len(draft.Services) == 0 && len(builder.findings) == 0 {
		return v1.PreviewBlueprintDraftV1{}, nil, ErrNothingDetected
	}
	draft, findings := sweep(draft, builder.findings)
	findings = capFindings(findings)
	if validation.PreviewBlueprintDraft(draft) != nil || validation.PreviewBlueprintDraftFindings(findings) != nil || validation.PreviewBlueprintDraftOutputConsistency(draft, findings) != nil {
		return v1.PreviewBlueprintDraftV1{}, nil, ErrLimit
	}
	return draft, findings, nil
}

func capFindings(findings []v1.PreviewBlueprintDraftFinding) []v1.PreviewBlueprintDraftFinding {
	if len(findings) <= v1.PreviewBlueprintDraftMaxFindings {
		return findings
	}
	order := make([]int, len(findings))
	for index := range order {
		order[index] = index
	}
	slices.SortStableFunc(order, func(a, b int) int { return findingPriority[findings[a].Kind] - findingPriority[findings[b].Kind] })
	kept := order[:v1.PreviewBlueprintDraftMaxFindings]
	slices.Sort(kept)
	capped := make([]v1.PreviewBlueprintDraftFinding, 0, len(kept))
	for _, index := range kept {
		capped = append(capped, findings[index])
	}
	return capped
}

func imageFinding(image, field, source string) (string, v1.PreviewBlueprintDraftFinding) {
	finding := v1.PreviewBlueprintDraftFinding{Field: field, Kind: findingNeedsHuman, SourcePath: source}
	if strings.Contains(image, "@") {
		if validation.PreviewBlueprintDraftPinnedImage(image) == nil {
			finding.Kind = findingDetected
			return image, finding
		}
		return "", finding
	}
	if validation.PreviewBlueprintDraftUnpinnedReference(image) && !slices.ContainsFunc(strings.Split(image, "/"), validation.LooksLikePreviewBlueprintLiveCredential) {
		finding.Kind, finding.Reference = findingUnpinned, image
	}
	return "", finding
}
