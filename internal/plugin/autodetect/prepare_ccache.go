package autodetect

import (
	"os"
	"path/filepath"
)

type ccachePreparer struct{}

func newCcachePreparer() *ccachePreparer { return &ccachePreparer{} }

// ccacheRoot follows cwd-relative CCACHE_DIR semantics, even for nested
// detection signals. The fallback matches Harness's workspace injection;
// build steps must receive CCACHE_DIR and actually invoke ccache.
func ccacheRoot(dir string) (string, error) {
	if configured := os.Getenv("CCACHE_DIR"); configured != "" {
		cwd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		return resolveRepoPath(cwd, configured)
	}
	return resolveRepoPath(workspaceRoot(dir), filepath.Join(".cache", "ccache"))
}

// PrepareRepo returns the single CCACHE_DIR directory without pre-creating it,
// so CMake repositories that do not invoke ccache skip uploading an empty cache.
func (*ccachePreparer) PrepareRepo(dir string) (string, error) {
	return ccacheRoot(dir)
}
