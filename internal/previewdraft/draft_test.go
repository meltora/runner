package previewdraft

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/validation"
)

var testDigest = "@sha256:" + strings.Repeat("ab", 32)

func sources(pairs ...string) []SourceFile {
	files := make([]SourceFile, 0, len(pairs)/2)
	for index := 0; index+1 < len(pairs); index += 2 {
		files = append(files, SourceFile{Path: pairs[index], Content: []byte(pairs[index+1])})
	}
	return files
}

func findingLines(findings []v1.PreviewBlueprintDraftFinding) []string {
	lines := make([]string, 0, len(findings))
	for _, finding := range findings {
		lines = append(lines, strings.Join([]string{finding.Field, finding.Kind, finding.SourcePath, finding.Reference, finding.Generator}, "|"))
	}
	slices.Sort(lines)
	return lines
}

func draftJSON(t *testing.T, draft v1.PreviewBlueprintDraftV1) string {
	t.Helper()
	encoded, err := json.Marshal(draft)
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}

func checkDraftOutput(t *testing.T, draft v1.PreviewBlueprintDraftV1, findings []v1.PreviewBlueprintDraftFinding) {
	t.Helper()
	if err := validation.PreviewBlueprintDraft(draft); err != nil {
		t.Fatalf("draft refused by the validator: %v", err)
	}
	if err := validation.PreviewBlueprintDraftFindings(findings); err != nil {
		t.Fatalf("findings refused by the validator: %v", err)
	}
	if err := validation.PreviewBlueprintDraftOutputConsistency(draft, findings); err != nil {
		t.Fatalf("inconsistent output: %v", err)
	}
}

func assertDraft(t *testing.T, files []SourceFile, present []string, wantDraft string, wantFindings []string) {
	t.Helper()
	draft, findings, err := Draft(files, present)
	if err != nil {
		t.Fatal(err)
	}
	checkDraftOutput(t, draft, findings)
	if got := draftJSON(t, draft); got != wantDraft {
		t.Fatalf("draft\n got %s\nwant %s", got, wantDraft)
	}
	slices.Sort(wantFindings)
	if got := findingLines(findings); !slices.Equal(got, wantFindings) {
		t.Fatalf("findings\n got %q\nwant %q", got, wantFindings)
	}
}

const healthJSON = `"health_checks":[{"id":"home","path":"/","expected_status":200}]`

func TestDraftPnpmRootAppWithPinnedDockerfile(t *testing.T) {
	files := sources(
		"package.json", `{"name":"x","scripts":{"build":"next build","start":"next start","db:migrate":"prisma migrate deploy","prisma:migrate":"x","seed":"node seed.js","lint":"eslint"}}`,
		"pnpm-lock.yaml", "lockfileVersion: '9.0'\n",
		"package-lock.json", "{}",
		"Dockerfile", "FROM node:20 AS build\nFROM node"+testDigest+"\nEXPOSE 3000\n",
		".nvmrc", "20\n",
	)
	assertDraft(t, files, nil,
		`{"schema_version":1,"app":{"image":"node`+testDigest+`","working_directory":".","install":["pnpm install --frozen-lockfile"],"build":["pnpm run build"],"migrate":["pnpm run db:migrate"],"seed":["pnpm run seed"],"start":"pnpm run start","port":3000,`+healthJSON+`}}`,
		[]string{
			"/app/image|detected|Dockerfile||",
			"/app/working_directory|detected|package.json||",
			"/app/install|detected|pnpm-lock.yaml||",
			"/app/build|detected|package.json||",
			"/app/migrate|detected|package.json||",
			"/app/seed|detected|package.json||",
			"/app/start|detected|package.json||",
			"/app/port|detected|Dockerfile||",
			"/app/health_checks|default_value|||",
		})
}

func TestDraftComposeServicesAndEnvMapping(t *testing.T) {
	compose := `services:
  app:
    build: .
    ports: ["8080:4000"]
  Postgres_DB:
    image: postgres:16
    environment:
      POSTGRES_PASSWORD: plain-sentinel-value
  cache:
    image: redis:7
  mail:
    image: axllent/mailpit
  search:
    image: "getmeili/meilisearch` + testDigest + `"
`
	env := "DATABASE_URL=postgres://u:sk_live_sentinel@db/x\nREDIS_URL=\nSMTP_URL=\nAPP_URL=\nSESSION_SECRET=\nDB_PASSWORD=\nSECRET_KEY_BASE=\nSTRIPE_KEY=sk_live_sentinel\nPOSTGRES_URL=\n"
	files := sources("package.json", `{"scripts":{}}`, "yarn.lock", "", "docker-compose.yml", compose, ".env.example", env)
	assertDraft(t, files, nil,
		`{"schema_version":1,"services":[{"name":"postgres-db","role":"database"},{"name":"cache","role":"cache"},{"name":"mail","role":"mail_sink"},{"name":"search","role":"other","image":"getmeili/meilisearch`+testDigest+`"}],"app":{"working_directory":".","install":["yarn install --frozen-lockfile"],"port":4000,`+healthJSON+`,"env":{"APP_URL":{"kind":"generated","generator":"preview_url"},"DATABASE_URL":{"kind":"generated","generator":"postgres_url"},"DB_PASSWORD":{"kind":"generated","generator":"random_secret"},"POSTGRES_URL":{"kind":"generated","generator":"postgres_url"},"REDIS_URL":{"kind":"generated","generator":"redis_url"},"SECRET_KEY_BASE":{"kind":"generated","generator":"random_secret"},"SESSION_SECRET":{"kind":"generated","generator":"random_secret"},"SMTP_URL":{"kind":"generated","generator":"smtp_url"},"STRIPE_KEY":{"kind":"secret"}}}}`,
		[]string{
			"/app/working_directory|detected|package.json||",
			"/app/install|detected|yarn.lock||",
			"/app/port|detected|docker-compose.yml||",
			"/app/health_checks|default_value|||",
			"/services/0|detected|docker-compose.yml||",
			"/services/0/image|unpinned_image|docker-compose.yml|postgres:16|",
			"/services/1|detected|docker-compose.yml||",
			"/services/1/image|unpinned_image|docker-compose.yml|redis:7|",
			"/services/2|detected|docker-compose.yml||",
			"/services/2/image|unpinned_image|docker-compose.yml|axllent/mailpit|",
			"/services/3|detected|docker-compose.yml||",
			"/services/3/image|detected|docker-compose.yml||",
			"/app/env/APP_URL|detected|.env.example||preview_url",
			"/app/env/DATABASE_URL|detected|.env.example||postgres_url",
			"/app/env/DATABASE_URL|secret_value_not_copied|.env.example||",
			"/app/env/DB_PASSWORD|detected|.env.example||random_secret",
			"/app/env/POSTGRES_URL|detected|.env.example||postgres_url",
			"/app/env/REDIS_URL|detected|.env.example||redis_url",
			"/app/env/SECRET_KEY_BASE|detected|.env.example||random_secret",
			"/app/env/SESSION_SECRET|detected|.env.example||random_secret",
			"/app/env/SMTP_URL|detected|.env.example||smtp_url",
			"/app/env/STRIPE_KEY|detected|.env.example||",
			"/app/env/STRIPE_KEY|secret_value_not_copied|.env.example||",
		})
}

func TestDraftGeneratorsNeedTheirServices(t *testing.T) {
	files := sources(".env.sample", "DATABASE_URL=\nREDIS_URL=\nSMTP_URL=\n")
	assertDraft(t, files, nil,
		`{"schema_version":1,"app":{`+healthJSON+`,"env":{"DATABASE_URL":{"kind":"secret"},"REDIS_URL":{"kind":"secret"},"SMTP_URL":{"kind":"secret"}}}}`,
		[]string{
			"/app/port|needs_human|||",
			"/app/health_checks|default_value|||",
			"/app/env/DATABASE_URL|detected|.env.sample||",
			"/app/env/REDIS_URL|detected|.env.sample||",
			"/app/env/SMTP_URL|detected|.env.sample||",
		})
}

func TestDraftImageFallbacks(t *testing.T) {
	compose := `services:
  a:
    image: registry.corp/app:1
  b:
    image: ${REGISTRY}/app:${TAG}
  c:
    image: localhost:5000/app
  d:
    image: Acme/App:1
  e:
    image: registry.internal/app` + testDigest + `
  f:
    image: postgres:sk_live_sentinel
  g:
    image: 10.0.0.1/app:1
`
	draft, findings, err := Draft(sources("compose.yaml", compose), nil)
	if err != nil {
		t.Fatal(err)
	}
	checkDraftOutput(t, draft, findings)
	want := []string{}
	for index := range 7 {
		pointer := "/services/" + string(rune('0'+index))
		want = append(want, pointer+"|detected|compose.yaml||", pointer+"/image|needs_human|compose.yaml||")
	}
	slices.Sort(want)
	if got := findingLines(findings); !slices.Equal(got, want) {
		t.Fatalf("findings %q", got)
	}
	if draft.App != nil || len(draft.Services) != 7 || draft.Services[5].Role != "database" {
		t.Fatalf("draft %s", draftJSON(t, draft))
	}
}

func TestDraftWorkingDirectoryRules(t *testing.T) {
	assertDraft(t, sources("apps/web/package.json", `{"scripts":{"start":"x"}}`, "pnpm-lock.yaml", ""), nil,
		`{"schema_version":1,"app":{"working_directory":"apps/web","install":["pnpm install --frozen-lockfile"],"start":"pnpm run start",`+healthJSON+`}}`,
		[]string{
			"/app/working_directory|detected|apps/web/package.json||",
			"/app/install|detected|pnpm-lock.yaml||",
			"/app/start|detected|apps/web/package.json||",
			"/app/port|needs_human|||",
			"/app/health_checks|default_value|||",
		})
	assertDraft(t, sources("apps/my app/package.json", `{"scripts":{"build":"x"}}`), []string{"apps/my app/bun.lockb"},
		`{"schema_version":1,"app":{"install":["bun install --frozen-lockfile"],"build":["bun run build"],`+healthJSON+`}}`,
		[]string{
			"/app/working_directory|needs_human|||",
			"/app/install|detected|apps/my app/bun.lockb||",
			"/app/build|detected|apps/my app/package.json||",
			"/app/port|needs_human|||",
			"/app/health_checks|default_value|||",
		})
	assertDraft(t, sources("apps/a/package.json", `{"scripts":{"build":"x"}}`, "apps/b/package.json", `{"scripts":{"build":"x"}}`, "libs/c/d/package.json", "{}"), nil,
		`{"schema_version":1}`,
		[]string{"/app/working_directory|needs_human|||"})
	assertDraft(t, sources("package.json", `{"scripts":{"migrate":"x","prisma:migrate":"y","db:seed":"z"}}`, "apps/web/package.json", "{}"), nil,
		`{"schema_version":1,"app":{"working_directory":".","install":["npm ci"],"migrate":["npm run migrate"],"seed":["npm run db:seed"],`+healthJSON+`}}`,
		[]string{
			"/app/working_directory|detected|package.json||",
			"/app/install|detected|package.json||",
			"/app/migrate|detected|package.json||",
			"/app/seed|detected|package.json||",
			"/app/port|needs_human|||",
			"/app/health_checks|default_value|||",
		})
}

func TestDraftLockfileNearestAncestorAndPrecedence(t *testing.T) {
	files := sources("apps/web/package.json", "{}", "pnpm-lock.yaml", "", "yarn.lock", "", "apps/package-lock.json", "{}")
	draft, findings, err := Draft(files, []string{"bun.lockb"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(draft.App.Install, []string{"npm ci"}) || !slices.Contains(findingLines(findings), "/app/install|detected|apps/package-lock.json||") {
		t.Fatalf("install %v %q", draft.App.Install, findingLines(findings))
	}
	draft, _, err = Draft(sources("apps/web/package.json", "{}", "yarn.lock", "", "package-lock.json", "{}"), []string{"bun.lockb"})
	if err != nil || !slices.Equal(draft.App.Install, []string{"yarn install --frozen-lockfile"}) {
		t.Fatalf("root precedence %v %v", draft.App, err)
	}
}

func TestDraftNothingDetected(t *testing.T) {
	for _, files := range [][]SourceFile{
		nil,
		sources(".nvmrc", "20\n", ".node-version", "20\n"),
		sources("compose.yml", "services: {}\n"),
		sources("Dockerfile", "FROM scratch\n"),
		sources(".env.example", "# nothing\nlower=x\n"),
	} {
		if _, _, err := Draft(files, nil); !errors.Is(err, ErrNothingDetected) {
			t.Fatalf("%v: %v", files, err)
		}
	}
}

func TestDraftLimitsPropagate(t *testing.T) {
	deep := strings.Repeat("[", 33) + strings.Repeat("]", 33)
	if _, _, err := Draft(sources("package.json", deep), nil); !errors.Is(err, ErrLimit) {
		t.Fatalf("deep JSON: %v", err)
	}
	if _, _, err := Draft(sources("compose.yml", "services:\n  a: !custom x\n"), nil); !errors.Is(err, ErrLimit) {
		t.Fatalf("custom tag: %v", err)
	}
	draft, _, err := Draft(sources("package.json", "{not json", "Dockerfile", "FROM node\nEXPOSE 3000\n"), nil)
	if err != nil || draft.App == nil || draft.App.Port != 3000 || len(draft.App.Install) != 0 {
		t.Fatalf("malformed package.json: %v %v", draft.App, err)
	}
}

func TestDraftSweepRepairs(t *testing.T) {
	env := "AKIAABCDEFGHIJKLMNO=\nGOOD_KEY=\n"
	draft, findings, err := Draft(sources(".env.template", env), nil)
	if err != nil {
		t.Fatal(err)
	}
	checkDraftOutput(t, draft, findings)
	if _, ok := draft.App.Env["AKIAABCDEFGHIJKLMNO"]; ok || len(draft.App.Env) != 1 {
		t.Fatalf("credential-like env key kept: %s", draftJSON(t, draft))
	}
	for _, line := range findingLines(findings) {
		if strings.Contains(line, "AKIA") {
			t.Fatalf("finding names the dropped key: %s", line)
		}
	}
	app := &v1.PreviewBlueprintDraftApp{WorkingDirectory: "sk_live_x", Start: "npm run start"}
	repaired, repairedFindings := sweep(v1.PreviewBlueprintDraftV1{SchemaVersion: 1, App: app}, []v1.PreviewBlueprintDraftFinding{{Field: "/app/working_directory", Kind: "detected"}, {Field: "/app/start", Kind: "detected"}})
	if repaired.App.WorkingDirectory != "" {
		t.Fatalf("working directory kept: %v", repaired.App)
	}
	pinned := &v1.PreviewBlueprintDraftApp{Image: "sk_live_x" + testDigest}
	repaired, repairedFindings = sweep(v1.PreviewBlueprintDraftV1{SchemaVersion: 1, App: pinned, Services: []v1.PreviewBlueprintDraftService{{Name: "db", Role: "database", Image: "sk_live_y" + testDigest}}}, []v1.PreviewBlueprintDraftFinding{{Field: "/app/image", Kind: "detected", SourcePath: "Dockerfile"}, {Field: "/services/0/image", Kind: "detected"}})
	if repaired.App.Image != "" || repaired.Services[0].Image != "" || pinned.Image == "" {
		t.Fatalf("image kept: %s", draftJSON(t, repaired))
	}
	if got := findingLines(repairedFindings); !slices.Equal(got, []string{"/app/image|needs_human|Dockerfile||", "/services/0/image|needs_human|||"}) {
		t.Fatalf("image findings %q", got)
	}
	repaired, repairedFindings = sweep(v1.PreviewBlueprintDraftV1{SchemaVersion: 1, App: app}, []v1.PreviewBlueprintDraftFinding{{Field: "/app/working_directory", Kind: "detected"}, {Field: "/app/start", Kind: "detected"}})
	if got := findingLines(repairedFindings); !slices.Equal(got, []string{"/app/start|detected|||", "/app/working_directory|needs_human|||"}) {
		t.Fatalf("findings %q", got)
	}
	if app.WorkingDirectory != "sk_live_x" {
		t.Fatal("sweep mutated its input")
	}
	if _, _, err := Draft(sources("compose.yml", "services:\n  glpat-service:\n    image: postgres:16\n"), nil); !errors.Is(err, ErrLimit) {
		t.Fatalf("credential-like service name: %v", err)
	}
	if _, _, err := Draft(sources("sk_live_x/package.json", "{}"), nil); !errors.Is(err, ErrLimit) {
		t.Fatalf("credential-like source path: %v", err)
	}
}

func TestDraftBoundsServicesEnvAndFindings(t *testing.T) {
	var compose strings.Builder
	compose.WriteString("services:\n")
	for _, name := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j"} {
		compose.WriteString("  " + name + ":\n    image: " + name + "x:1\n")
	}
	compose.WriteString("  A:\n    image: postgres:16\n  \"9\":\n    image: redis:7\n")
	var env strings.Builder
	for index := range 140 {
		env.WriteString("KEY_" + strings.Repeat("A", index%5) + string(rune('A'+index/26)) + string(rune('A'+index%26)) + "=v\n")
	}
	draft, findings, err := Draft(sources("compose.yml", compose.String(), ".env.example", env.String()), nil)
	if err != nil {
		t.Fatal(err)
	}
	checkDraftOutput(t, draft, findings)
	if len(draft.Services) != 8 || len(draft.App.Env) != 128 || len(findings) != v1.PreviewBlueprintDraftMaxFindings {
		t.Fatalf("services %d env %d findings %d", len(draft.Services), len(draft.App.Env), len(findings))
	}
	kept := map[string]int{}
	for _, finding := range findings {
		kept[finding.Kind]++
	}
	if kept["unpinned_image"] != 8 || kept["needs_human"] != 1 || kept["detected"] != 0 {
		t.Fatalf("kept %v", kept)
	}
}

func TestServiceNameSanitization(t *testing.T) {
	var used []string
	for raw, want := range map[string]string{
		"Postgres_DB":                 "postgres-db",
		"9cache":                      "cache",
		"--":                          "service",
		"a" + strings.Repeat("b", 40): "a" + strings.Repeat("b", 31),
		"web.app":                     "web-app",
	} {
		if got := serviceName(raw, nil); got != want {
			t.Errorf("%q = %q want %q", raw, got, want)
		}
	}
	for _, raw := range []string{"db", "DB", "db"} {
		used = append(used, serviceName(raw, used))
	}
	if strings.Join(used, ",") != "db,db-2,db-3" {
		t.Fatalf("unique names %v", used)
	}
}
