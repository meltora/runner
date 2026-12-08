package previewdraft

import (
	"encoding/json"
	"errors"
	"math/rand/v2"
	"strings"
	"testing"
)

const (
	sentinelLive  = "sk_live_SENTINEL0123456789"
	sentinelPlain = "plain-sentinel-4f1d"
)

var propertyPool = []SourceFile{
	{Path: "package.json", Content: []byte(`{"scripts":{"build":"b","start":"s","db:migrate":"m","seed":"x"}}`)},
	{Path: "apps/web/package.json", Content: []byte(`{"scripts":{"start":"s"}}`)},
	{Path: "apps/api/package.json", Content: []byte(`{"scripts":{"migrate":"m"}}`)},
	{Path: "apps/my app/package.json", Content: []byte(`{}`)},
	{Path: "pnpm-lock.yaml", Content: []byte("lockfileVersion: '9.0'\n")},
	{Path: "yarn.lock", Content: []byte("")},
	{Path: "apps/web/package-lock.json", Content: []byte("{}")},
	{Path: "Dockerfile", Content: []byte("FROM node:20 AS b\nFROM node" + testDigest + "\nEXPOSE 3000\n")},
	{Path: "apps/web/Dockerfile", Content: []byte("FROM registry.corp/node:20\nEXPOSE 8080\n")},
	{Path: "compose.yaml", Content: []byte("services:\n  app:\n    build: .\n    ports: [\"9000:4000\"]\n    environment:\n      SECRET: " + sentinelPlain + "\n  db:\n    image: postgres:16\n    environment:\n      POSTGRES_PASSWORD: " + sentinelLive + "\n  cache:\n    image: valkey/valkey" + testDigest + "\n  mail:\n    image: mailhog/mailhog\n  odd:\n    image: ${X}/y\n")},
	{Path: "docker-compose.yml", Content: []byte("services:\n  db:\n    image: mysql:8\n")},
	{Path: ".env.example", Content: []byte("DATABASE_URL=postgres://u:" + sentinelLive + "@db/x\nREDIS_URL=\nSMTP_URL=\nAPP_URL=" + sentinelPlain + "\nJWT_SECRET=" + sentinelPlain + "\nAKIAABCDEFGHIJKLMNO=\n")},
	{Path: "apps/web/.env.sample", Content: []byte("NEXT_PUBLIC_APP_URL=\nAPI_TOKEN=" + sentinelLive + "\n")},
	{Path: ".nvmrc", Content: []byte("20\n")},
}

func TestDraftPropertyEveryOutputIsValidAndCarriesNoSentinel(t *testing.T) {
	random := rand.New(rand.NewPCG(16, 4))
	for iteration := range 500 {
		var files []SourceFile
		for _, file := range propertyPool {
			if random.IntN(2) == 0 {
				files = append(files, file)
			}
		}
		var present []string
		if random.IntN(3) == 0 {
			present = append(present, "bun.lockb")
		}
		draft, findings, err := Draft(files, present)
		if errors.Is(err, ErrNothingDetected) {
			continue
		}
		if err != nil {
			t.Fatalf("iteration %d: %v", iteration, err)
		}
		checkDraftOutput(t, draft, findings)
		encoded, err := json.Marshal(map[string]any{"draft": draft, "findings": findings})
		if err != nil {
			t.Fatal(err)
		}
		for _, sentinel := range []string{sentinelLive, sentinelPlain, "AKIA", "sk_live"} {
			if strings.Contains(string(encoded), sentinel) {
				t.Fatalf("iteration %d: output carries %q: %s", iteration, sentinel, encoded)
			}
		}
	}
}
