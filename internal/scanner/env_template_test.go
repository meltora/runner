package scanner

import (
	"context"
	"fmt"
	"strings"
	"testing"

	v1 "github.com/example/app-runner/api/runner/v1"
)

const envTemplateKeys = "PORT=3000\nPREVIEW_LOGIN_USER=\nPREVIEW_LOGIN_PASSWORD=\n"

func envTemplateSecret() string {
	return "API_" + "TOKEN=" + strings.Repeat("Q7x", 8) + "\n"
}

func TestScanSkipsEnvTemplatesWithoutSecretContent(t *testing.T) {
	for _, name := range []string{".env.example", ".env.sample", ".env.template", ".env.dist", "service/.ENV.EXAMPLE"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, name, envTemplateKeys, 0o644)
			inventory, err := Scan(root)
			if err != nil {
				t.Fatal(err)
			}
			if len(inventory.Items) != 0 {
				t.Fatalf("env template became a setup item: %#v", inventory.Items)
			}
			if RequiresApprovedRuntimeSnapshot(inventory) {
				t.Fatal("an env template with key names only must not block jobs")
			}
		})
	}
}

func TestScanRejectsEnvTemplatesThatHoldSecretContent(t *testing.T) {
	root := t.TempDir()
	write(t, root, ".env.example", envTemplateKeys+envTemplateSecret(), 0o644)
	inventory, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	item := byPath(inventory, ".env.example")
	if item == nil || item.Decision != v1.AgentConfigDecisionRejected || item.SourceType != v1.AgentConfigCredential ||
		item.PackReasonCode != v1.AgentConfigPackReasonSecretContent || item.DigestSHA256 != "" {
		t.Fatalf("secret env template not rejected: %#v", inventory.Items)
	}
	if !RequiresApprovedRuntimeSnapshot(inventory) {
		t.Fatal("a secret in an env template must still block jobs")
	}
}

func TestScanKeepsRealEnvFilesAsCredentials(t *testing.T) {
	for _, name := range []string{".env", ".env.local", ".env.production", ".env.staging", ".env.example.local", ".ssh/.env.example"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, name, envTemplateKeys, 0o644)
			inventory, err := Scan(root)
			if err != nil {
				t.Fatal(err)
			}
			item := byPath(inventory, name)
			if item == nil || item.Decision != v1.AgentConfigDecisionRejected || item.SourceType != v1.AgentConfigCredential {
				t.Fatalf("real env file not rejected: %#v", inventory.Items)
			}
		})
	}
}

func TestScanGitTreeSkipsEnvTemplatesAndNeverKeepsTheirContent(t *testing.T) {
	tree := treeRecord("100644", "blob", fmt.Sprint(len(envTemplateKeys)), ".env.example")
	reads := 0
	inventory, err := ScanGitTreeWithContents(context.Background(), []byte(tree), func(context.Context, string) ([]byte, error) {
		reads++
		return []byte(envTemplateKeys), nil
	}, 1<<16)
	if err != nil {
		t.Fatal(err)
	}
	if reads != 1 || len(inventory.Items) != 0 || len(inventory.Contents) != 0 {
		t.Fatalf("reads %d, items %#v, contents %d", reads, inventory.Items, len(inventory.Contents))
	}
}

func TestScanGitTreeRejectsEnvTemplatesThatHoldSecretContent(t *testing.T) {
	content := envTemplateKeys + envTemplateSecret()
	tree := treeRecord("100644", "blob", fmt.Sprint(len(content)), ".env.sample")
	inventory, err := ScanGitTreeWithContents(context.Background(), []byte(tree), func(context.Context, string) ([]byte, error) {
		return []byte(content), nil
	}, 1<<16)
	if err != nil {
		t.Fatal(err)
	}
	if len(inventory.Items) != 1 || inventory.Items[0].PackReasonCode != v1.AgentConfigPackReasonSecretContent ||
		inventory.Items[0].Decision != v1.AgentConfigDecisionRejected || len(inventory.Contents) != 0 {
		t.Fatalf("secret env template not rejected: %#v, contents %d", inventory.Items, len(inventory.Contents))
	}
}
