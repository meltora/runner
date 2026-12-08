package previewdraft

import (
	"errors"
	"reflect"
	"testing"
)

func TestParseComposeReadsServicesWithoutFollowingIncludes(t *testing.T) {
	content := `include:
  - other.yml
x-base: &base
  image: redis:7
services:
  web:
    build: .
    extends:
      file: other.yml
      service: x
    ports:
      - "8080:3000"
      - target: 4000
  db:
    image: postgres:16
    environment:
      POSTGRES_PASSWORD: sk_live_sentinel
    ports: ["127.0.0.1:5432:5432/tcp"]
  cache: *base
  worker:
    command: run
  "Mail Sink":
    image: axllent/mailpit
    ports:
      - "1025:1025/udp"
`
	services, err := parseCompose([]byte(content))
	if err != nil {
		t.Fatal(err)
	}
	want := []composeService{
		{Name: "web", Build: true, Ports: []int{3000, 4000}},
		{Name: "db", Image: "postgres:16", Ports: []int{5432}},
		{Name: "cache", Image: "redis:7"},
		{Name: "worker"},
		{Name: "Mail Sink", Image: "axllent/mailpit"},
	}
	if !reflect.DeepEqual(services, want) {
		t.Fatalf("services %+v", services)
	}
}

func TestParseComposeRefusesUnsafeDocuments(t *testing.T) {
	if _, err := parseCompose([]byte("services:\n  web: !custom x\n")); !errors.Is(err, ErrLimit) {
		t.Fatalf("custom tag: %v", err)
	}
	for _, document := range []string{"", "services: [a]\n", "- a\n", "services:\n  web: [x]\n"} {
		services, err := parseCompose([]byte(document))
		if err != nil || len(services) != 0 {
			t.Fatalf("%q: %v %v", document, services, err)
		}
	}
	if _, err := parseCompose([]byte("services: [\n")); err == nil || errors.Is(err, ErrLimit) {
		t.Fatalf("malformed: %v", err)
	}
}
