package harnesspath

import (
	"path"
	"path/filepath"
	"strings"
)

const (
	unixHarnessPrefix        = "/tmp/harness/"
	windowsHarnessPrefixLower = "c:/tmp/harness/"
)

// StripWorkspacePrefix removes /tmp/harness/<id>/ or C:/tmp/harness/<id>/ (any
// drive-letter case) and returns the path relative to the workspace root.
// Returns ok=false when the path is not a harness workspace absolute path.
func StripWorkspacePrefix(src string) (relative string, ok bool) {
	// filepath.ToSlash only rewrites the OS separator. Windows paths observed on
	// Linux builders (and in cross-OS tests) still need '\' → '/'.
	normalized := strings.ReplaceAll(filepath.ToSlash(src), `\`, `/`)

	var remainder string
	switch {
	case strings.HasPrefix(normalized, unixHarnessPrefix):
		remainder = strings.TrimPrefix(normalized, unixHarnessPrefix)
	case strings.HasPrefix(strings.ToLower(normalized), windowsHarnessPrefixLower):
		// Drive letter case varies on Windows (c: vs C:); trim by known prefix length.
		remainder = normalized[len(windowsHarnessPrefixLower):]
	default:
		return "", false
	}

	idx := strings.Index(remainder, "/")
	if idx == -1 {
		return "", false
	}

	return remainder[idx+1:], true
}

// NormalizeDockerRemotePath converts Docker infra workspace absolute paths to a
// stable remote key segment (docker/<rel>) so cache keys do not embed per-run
// stage IDs. Non-matching paths are returned as slash-normalized originals.
func NormalizeDockerRemotePath(src string, isDockerStage bool) string {
	slashPath := strings.ReplaceAll(filepath.ToSlash(src), `\`, `/`)
	if !isDockerStage {
		return slashPath
	}
	rel, ok := StripWorkspacePrefix(src)
	if !ok {
		return slashPath
	}
	return path.Join("docker", rel)
}
