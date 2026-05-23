package main

import (
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
)

// hfFileRef holds the parsed components of a Hugging Face Hub file reference.
type hfFileRef struct {
	repoID     string // "google/tipsv2-b14"
	repoType   string // "model" | "dataset" | "space"
	revision   string // "main", commit hash, etc.
	remotePath string // "subdir/model.safetensors"
}

// isHFRef reports whether the given string is a Hugging Face URL or short reference
// instead of a standard repository ID containing exactly one slash.
func isHFRef(s string) bool {
	return strings.HasPrefix(s, "http://") ||
		strings.HasPrefix(s, "https://") ||
		strings.Count(s, "/") >= 2
}

// parseHFFileRef parses a file reference string into an hfFileRef.
// It supports URLs and short reference formats, falling back to the
// provided default revision if none is specified in the input.
// Query parameters and fragments are ignored.
//
//	https://huggingface.co/{owner}/{repo}/blob/{rev}/{path}
//	https://huggingface.co/{owner}/{repo}/resolve/{rev}/{path}
//	https://huggingface.co/{owner}/{repo}/blame/{rev}/{path}
//	https://huggingface.co/datasets/{owner}/{repo}/.../{rev}/{path}
//	https://huggingface.co/spaces/{owner}/{repo}/.../{rev}/{path}
//	{owner}/{repo}/{path...}   — revision is taken from defaultRevision
func parseHFFileRef(input, defaultRevision string) (*hfFileRef, error) {
	ref := &hfFileRef{repoType: "model", revision: defaultRevision}
	if strings.HasPrefix(input, "http://") || strings.HasPrefix(input, "https://") {
		return parseHFURL(input, ref)
	}
	return parseHFShortRef(input, ref)
}

// parseHFURL parses a full Hugging Face URL and populates the provided file reference.
// It extracts the repository type, repository ID, revision, and remote file path from the URL path segments.
func parseHFURL(raw string, ref *hfFileRef) (*hfFileRef, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("invalid URL %q: %w", raw, err)
	}

	parts := strings.Split(strings.TrimPrefix(u.Path, "/"), "/")

	offset := 0
	switch parts[0] {
	case "datasets":
		ref.repoType = "dataset"
		offset = 1
	case "spaces":
		ref.repoType = "space"
		offset = 1
	}

	// Ожидаем: owner / repo / verb / revision / path...
	if len(parts) < offset+5 {
		return nil, fmt.Errorf(
			"URL path too short, expected owner/repo/verb/revision/file: %s", u.Path)
	}

	ref.repoID = parts[offset] + "/" + parts[offset+1]
	ref.revision = parts[offset+3]
	ref.remotePath = strings.Join(parts[offset+4:], "/")

	if ref.remotePath == "" {
		return nil, fmt.Errorf("no file path found in URL: %s", raw)
	}
	return ref, nil
}

// parseHFShortRef parses a short-form Hugging Face reference and populates the provided file reference.
// It extracts the repository ID and remote path, expecting at least three path segments.
func parseHFShortRef(input string, ref *hfFileRef) (*hfFileRef, error) {
	// owner/repo/path  or  owner/repo/sub/path
	parts := strings.Split(input, "/")
	if len(parts) < 3 {
		return nil, fmt.Errorf(
			"short reference must be at least owner/repo/file, got: %q", input)
	}
	ref.repoID = parts[0] + "/" + parts[1]
	ref.remotePath = strings.Join(parts[2:], "/")
	return ref, nil
}

// localNameFromRef returns the base name of the remote path to be used as the local file name.
// It serves as a fallback when no explicit local destination path is specified.
func localNameFromRef(ref *hfFileRef) string {
	return filepath.Base(ref.remotePath)
}
