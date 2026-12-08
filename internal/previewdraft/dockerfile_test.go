package previewdraft

import "testing"

func TestParseDockerfileUsesTheFinalStage(t *testing.T) {
	cases := []struct {
		name, content, image string
		port                 int
	}{
		{"single", "FROM node:20@sha256:abc\nEXPOSE 3000\n", "node:20@sha256:abc", 3000},
		{"multi", "FROM node:20 AS build\nEXPOSE 9999\nRUN x\n# comment\nfrom --platform=linux/amd64 nginx:1 as final\nexpose 8080/tcp 9090\n", "nginx:1", 8080},
		{"stage_reference", "FROM node:20 AS base\nFROM base\nEXPOSE 3000\n", "", 3000},
		{"continuation", "FROM \\\n  node:20\nEXPOSE \\\n  4000\n", "node:20", 4000},
		{"variable_port", "FROM node:20\nEXPOSE $PORT 5000\n", "node:20", 5000},
		{"low_port", "FROM node:20\nEXPOSE 80\n", "node:20", 0},
		{"high_port", "FROM node:20\nEXPOSE 70000\n", "node:20", 0},
		{"scratch", "FROM scratch\n", "", 0},
		{"no_from", "EXPOSE 3000\n", "", 0},
		{"expose_before_final", "FROM a:1\nEXPOSE 3000\nFROM b:1\n", "b:1", 0},
		{"crlf", "FROM node:20\r\nEXPOSE 3000\r\n", "node:20", 3000},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			image, port := parseDockerfile([]byte(testCase.content))
			if image != testCase.image || port != testCase.port {
				t.Fatalf("image %q port %d", image, port)
			}
		})
	}
}
