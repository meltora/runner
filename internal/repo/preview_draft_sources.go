package repo

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/previewdraft"
	"github.com/example/app-runner/internal/validation"
)

var ErrPreviewDraftReadDeadline = errors.New("preview blueprint draft read deadline exceeded")

type PreviewDraftReadOptions struct {
	ReadDeadline time.Duration
}

type PreviewDraftSources struct {
	CommitSHA       string
	Files           []previewdraft.SourceFile
	Present         []string
	SymlinksSkipped int
	FilesSkipped    int
}

func (m *Manager) ReadPreviewDraftSources(ctx context.Context, registeredURL, branchRef string, credential *GitHTTPSCredential, options PreviewDraftReadOptions) (PreviewDraftSources, error) {
	if !AgentConfigScanSupportedOS(runtime.GOOS) {
		return PreviewDraftSources{}, ErrScanUnavailable
	}
	if validateURL(registeredURL, m.AllowLocal) != nil || validation.AgentConfigScanBranch(branchRef) != nil {
		return PreviewDraftSources{}, ErrScanInvalidInput
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return PreviewDraftSources{}, err
	}
	parent := filepath.Join(m.Root, "preview-blueprint-drafts")
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return PreviewDraftSources{}, ErrScanUnavailable
	}
	dir, err := os.MkdirTemp(parent, "snapshot-")
	if err != nil {
		return PreviewDraftSources{}, ErrScanUnavailable
	}
	defer func() { _ = os.RemoveAll(dir) }()
	bare := filepath.Join(dir, "repository.git")
	transport, err := m.scanTransport(registeredURL, credential)
	if err != nil {
		return PreviewDraftSources{}, err
	}
	branch := strings.TrimPrefix(branchRef, "refs/heads/")
	if _, err := m.scanRemoteGit(ctx, dir, transport, "clone", "--bare", "--no-local", "--depth=1", "--single-branch", "--no-tags", "--template=", "--branch", branch, "--", registeredURL, bare); err != nil {
		return PreviewDraftSources{}, err
	}
	sha, err := m.fetchPinnedOrigin(ctx, bare, registeredURL, branchRef, transport)
	if err != nil {
		return PreviewDraftSources{}, err
	}
	deadline := options.ReadDeadline
	if deadline <= 0 {
		deadline = time.Duration(v1.PreviewBlueprintDraftLimitsV1().MaxReadSeconds) * time.Second
	}
	readCtx, cancelRead := context.WithTimeoutCause(ctx, deadline, ErrPreviewDraftReadDeadline)
	defer cancelRead()
	sources, err := m.readPreviewDraftTree(readCtx, bare, sha)
	if err != nil {
		if errors.Is(context.Cause(readCtx), ErrPreviewDraftReadDeadline) && ctx.Err() == nil {
			return PreviewDraftSources{}, ErrPreviewDraftReadDeadline
		}
		return PreviewDraftSources{}, err
	}
	return sources, nil
}

func (m *Manager) fetchPinnedOrigin(ctx context.Context, bare, registeredURL, branchRef string, transport scanNetwork) (string, error) {
	origin, err := m.scanGit(ctx, bare, 4096, "remote", "get-url", "origin")
	if err != nil {
		return "", err
	}
	if strings.TrimSuffix(string(origin), "\n") != registeredURL {
		return "", ErrScanUnavailable
	}
	if _, err := m.scanRemoteGit(ctx, bare, transport, "fetch", "--depth=1", "--no-tags", "--no-recurse-submodules", "--no-write-fetch-head", "--no-auto-maintenance", "origin", "+"+branchRef+":refs/heads/scan-input"); err != nil {
		return "", err
	}
	rawSHA, err := m.scanGit(ctx, bare, 256, "rev-parse", "--verify", "refs/heads/scan-input^{commit}")
	if err != nil {
		return "", err
	}
	sha := strings.TrimSuffix(string(rawSHA), "\n")
	if !validObjectID(sha) {
		return "", ErrScanUnavailable
	}
	return sha, nil
}

func (m *Manager) readPreviewDraftTree(ctx context.Context, bare, sha string) (PreviewDraftSources, error) {
	tree, err := m.scanGit(ctx, bare, previewdraft.MaxTreeBytes, "ls-tree", "-r", "-l", "-z", "--full-tree", sha)
	if err != nil {
		if errors.Is(err, ErrScanLimit) {
			return PreviewDraftSources{}, previewdraft.ErrLimit
		}
		return PreviewDraftSources{}, err
	}
	selection, err := previewdraft.SelectTree(tree)
	if err != nil {
		if errors.Is(err, previewdraft.ErrLimit) {
			return PreviewDraftSources{}, err
		}
		return PreviewDraftSources{}, ErrScanUnavailable
	}
	files := make([]previewdraft.SourceFile, 0, len(selection.Read))
	for _, entry := range selection.Read {
		if !validObjectID(entry.OID) {
			return PreviewDraftSources{}, ErrScanUnavailable
		}
		content, err := m.scanGit(ctx, bare, int(entry.Size), "cat-file", "blob", entry.OID)
		if err != nil {
			return PreviewDraftSources{}, err
		}
		if int64(len(content)) != entry.Size {
			return PreviewDraftSources{}, ErrScanUnavailable
		}
		files = append(files, previewdraft.SourceFile{Path: entry.Path, Content: content})
	}
	return PreviewDraftSources{CommitSHA: sha, Files: files, Present: selection.Present, SymlinksSkipped: selection.SymlinksSkipped, FilesSkipped: selection.FilesSkipped}, nil
}
