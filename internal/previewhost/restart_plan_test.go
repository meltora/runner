package previewhost

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	v1 "github.com/example/app-runner/api/runner/v1"
)

func restartPlanSecretContent() v1.PreviewBlueprintContentV1 {
	content := testContent()
	content.Services[0].Env = map[string]v1.PreviewBlueprintEnvEntryV1{
		"DB_SENTINEL_KEY":   generated("random_secret"),
		"DB_FAKE_SENTINEL":  fake("fake-value-sentinel-db"),
		"DB_SECRET_PROJECT": {Kind: v1.PreviewBlueprintEnvSecret},
	}
	content.App.Env = map[string]v1.PreviewBlueprintEnvEntryV1{
		"APP_DATABASE_SENTINEL": generated("postgres_url"),
		"APP_FAKE_SENTINEL":     fake("fake-value-sentinel-app"),
		"APP_SECRET_SENTINEL":   {Kind: v1.PreviewBlueprintEnvSecret},
		"APP_DISABLED_SENTINEL": {Kind: v1.PreviewBlueprintEnvDisabled},
	}
	return content
}

func TestNewRestartPlanKeepsServiceOrderHealthAndEveryCheck(t *testing.T) {
	content := testContent()
	plan := NewRestartPlan(content)
	if plan.SchemaVersion != RestartPlanSchemaVersion {
		t.Fatalf("schema version = %d", plan.SchemaVersion)
	}
	names := make([]string, len(plan.Services))
	for index, service := range plan.Services {
		names[index] = service.Name
	}
	if !reflect.DeepEqual(names, []string{"db", "cache", "mail", "search"}) {
		t.Fatalf("service order = %v", names)
	}
	if plan.Services[0].Health == nil || !reflect.DeepEqual(*plan.Services[0].Health, *content.Services[0].Health) {
		t.Fatalf("db health = %+v", plan.Services[0].Health)
	}
	if plan.Services[1].Health != nil {
		t.Fatalf("cache health = %+v", plan.Services[1].Health)
	}
	if !reflect.DeepEqual(plan.HealthChecks, content.App.HealthChecks) {
		t.Fatalf("health checks = %+v", plan.HealthChecks)
	}
	if err := plan.Validate(); err != nil {
		t.Fatal(err)
	}
	content.Services[0].Health.Command[0] = "changed"
	content.App.HealthChecks[0].ID = "changed"
	if plan.Services[0].Health.Command[0] != "pg_isready" || plan.HealthChecks[0].ID != "root" {
		t.Fatal("plan shares memory with the blueprint content")
	}
}

func TestRestartPlanJSONHoldsNoEnvOrSecretMaterial(t *testing.T) {
	content := restartPlanSecretContent()
	raw, err := NewRestartPlan(content).Marshal()
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	forbidden := []string{
		"DB_SENTINEL_KEY", "DB_FAKE_SENTINEL", "DB_SECRET_PROJECT",
		"APP_DATABASE_SENTINEL", "APP_FAKE_SENTINEL", "APP_SECRET_SENTINEL", "APP_DISABLED_SENTINEL",
		"fake-value-sentinel-db", "fake-value-sentinel-app",
		"random_secret", "postgres_url", "secret", "generated", "env", "image", "sha256",
	}
	for _, value := range forbidden {
		if strings.Contains(text, value) {
			t.Fatalf("restart plan contains %q: %s", value, text)
		}
	}
	var object map[string]any
	if err := json.Unmarshal(raw, &object); err != nil {
		t.Fatal(err)
	}
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	if len(keys) != 3 || object["schema_version"] == nil || object["services"] == nil || object["health_checks"] == nil {
		t.Fatalf("top-level keys = %v", keys)
	}
}

func TestRestartPlanRoundTripsThroughParse(t *testing.T) {
	plan := NewRestartPlan(testContent())
	raw, err := plan.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseRestartPlan(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(parsed, plan) {
		t.Fatalf("parsed = %+v, want %+v", parsed, plan)
	}
	noServices := testContent()
	noServices.Services = nil
	raw, err = NewRestartPlan(noServices).Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"services":[]`) {
		t.Fatalf("empty services not encoded as an array: %s", raw)
	}
	if _, err := ParseRestartPlan(raw); err != nil {
		t.Fatal(err)
	}
}

func TestParseRestartPlanRefusesMalformedOrInvalidPlans(t *testing.T) {
	valid := `{"schema_version":1,"services":[{"name":"db","health":{"command":["pg_isready"],"interval_seconds":1}}],"health_checks":[{"id":"root","path":"/","expected_status":200}]}`
	if _, err := ParseRestartPlan([]byte(valid)); err != nil {
		t.Fatalf("valid plan refused: %v", err)
	}
	cases := map[string]string{
		"empty":                 ``,
		"null":                  `null`,
		"array":                 `[]`,
		"trailing data":         valid + `{}`,
		"unknown field":         `{"schema_version":1,"services":[],"health_checks":[{"id":"root","path":"/","expected_status":200}],"env":{}}`,
		"unknown service field": `{"schema_version":1,"services":[{"name":"db","image":"x"}],"health_checks":[{"id":"root","path":"/","expected_status":200}]}`,
		"wrong schema version":  `{"schema_version":2,"services":[],"health_checks":[{"id":"root","path":"/","expected_status":200}]}`,
		"missing services":      `{"schema_version":1,"health_checks":[{"id":"root","path":"/","expected_status":200}]}`,
		"missing checks":        `{"schema_version":1,"services":[]}`,
		"no checks":             `{"schema_version":1,"services":[],"health_checks":[]}`,
		"duplicate service":     `{"schema_version":1,"services":[{"name":"db"},{"name":"db"}],"health_checks":[{"id":"root","path":"/","expected_status":200}]}`,
		"invalid service name":  `{"schema_version":1,"services":[{"name":"Db"}],"health_checks":[{"id":"root","path":"/","expected_status":200}]}`,
		"too many services":     `{"schema_version":1,"services":[{"name":"a"},{"name":"b"},{"name":"c"},{"name":"d"},{"name":"e"},{"name":"f"},{"name":"g"},{"name":"h"},{"name":"i"}],"health_checks":[{"id":"root","path":"/","expected_status":200}]}`,
		"empty health command":  `{"schema_version":1,"services":[{"name":"db","health":{"command":[],"interval_seconds":1}}],"health_checks":[{"id":"root","path":"/","expected_status":200}]}`,
		"health interval zero":  `{"schema_version":1,"services":[{"name":"db","health":{"command":["x"],"interval_seconds":0}}],"health_checks":[{"id":"root","path":"/","expected_status":200}]}`,
		"health interval high":  `{"schema_version":1,"services":[{"name":"db","health":{"command":["x"],"interval_seconds":301}}],"health_checks":[{"id":"root","path":"/","expected_status":200}]}`,
		"control in command":    `{"schema_version":1,"services":[{"name":"db","health":{"command":["x\u0001"],"interval_seconds":1}}],"health_checks":[{"id":"root","path":"/","expected_status":200}]}`,
		"duplicate check":       `{"schema_version":1,"services":[],"health_checks":[{"id":"root","path":"/","expected_status":200},{"id":"root","path":"/x","expected_status":200}]}`,
		"invalid check id":      `{"schema_version":1,"services":[],"health_checks":[{"id":"Root","path":"/","expected_status":200}]}`,
		"relative check path":   `{"schema_version":1,"services":[],"health_checks":[{"id":"root","path":"health","expected_status":200}]}`,
		"query in check path":   `{"schema_version":1,"services":[],"health_checks":[{"id":"root","path":"/?a=1","expected_status":200}]}`,
		"status too low":        `{"schema_version":1,"services":[],"health_checks":[{"id":"root","path":"/","expected_status":99}]}`,
		"status too high":       `{"schema_version":1,"services":[],"health_checks":[{"id":"root","path":"/","expected_status":600}]}`,
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseRestartPlan([]byte(raw)); err == nil {
				t.Fatalf("plan accepted: %s", raw)
			}
		})
	}
}

func TestRestartPlanMarshalRefusesAnInvalidPlan(t *testing.T) {
	plan := NewRestartPlan(testContent())
	plan.HealthChecks = nil
	if _, err := plan.Marshal(); err == nil {
		t.Fatal("invalid plan marshalled")
	}
}
