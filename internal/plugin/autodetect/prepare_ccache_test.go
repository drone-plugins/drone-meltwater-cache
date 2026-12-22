package autodetect

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/meltwater/drone-cache/test"
)

func ccacheWorkspace(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	test.Ok(t, err)
	cwd, err := os.Getwd()
	test.Ok(t, err)
	test.Ok(t, os.Chdir(root))
	t.Cleanup(func() { _ = os.Chdir(cwd) })
	t.Setenv("HARNESS_WORKSPACE", "")
	t.Setenv("CCACHE_DIR", "")
	return root
}

func ccacheWrite(t *testing.T, path, content string) {
	t.Helper()
	test.Ok(t, os.MkdirAll(filepath.Dir(path), 0755))
	test.Ok(t, os.WriteFile(path, []byte(content), 0644))
}

func Test_ccachePreparer_Paths(t *testing.T) {
	root := ccacheWorkspace(t)
	for _, tc := range []struct{ name, env, want string }{
		{"default", "", filepath.Join(root, ".cache", "ccache")},
		{"relative", "custom/../compiler-cache", filepath.Join(root, "compiler-cache")},
		{"absolute", filepath.Join(root, "absolute"), filepath.Join(root, "absolute")},
		{"spaces", " cache data ", filepath.Join(root, " cache data ")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("CCACHE_DIR", tc.env)
			for i := 0; i < 2; i++ {
				got, err := newCcachePreparer().PrepareRepo(filepath.Join(root, "cmake"))
				test.Ok(t, err)
				test.Equals(t, filepath.Join(tc.want, "0"), got)
			}
			_, err := os.Stat(tc.want)
			test.Assert(t, os.IsNotExist(err), "detection must not create the cache")
		})
	}
	t.Setenv("HARNESS_WORKSPACE", filepath.Join(root, "shared"))
	p, err := newCcachePreparer().PrepareRepo(root)
	test.Ok(t, err)
	test.Equals(t, filepath.Join(root, "shared", ".cache", "ccache", "0"), p)
}

func Test_ccachePreparer_ConfigUntouched(t *testing.T) {
	root := ccacheWorkspace(t)
	cache := filepath.Join(root, "cache")
	t.Setenv("CCACHE_DIR", cache)
	t.Setenv("CCACHE_CONFIGPATH", filepath.Join(root, "native.conf"))
	for _, path := range []string{"ccache.conf", "native.conf", "cache/ccache.conf"} {
		ccacheWrite(t, path, "unparsed config\r\nremote_storage = https://example.invalid\r\n")
	}
	before, err := os.ReadFile("cache/ccache.conf")
	test.Ok(t, err)
	got, err := newCcachePreparer().PrepareRepo(root)
	test.Ok(t, err)
	test.Equals(t, filepath.Join(cache, "0"), got)
	after, err := os.ReadFile("cache/ccache.conf")
	test.Ok(t, err)
	test.Equals(t, string(before), string(after))
}

// The root ccache.conf may hold remote-storage credentials and must never be
// part of the archived paths; only the sixteen data shards are.
func Test_ccachePreparer_RootConfigNeverArchived(t *testing.T) {
	root := ccacheWorkspace(t)
	t.Setenv("CCACHE_DIR", filepath.Join(root, "cache"))
	first, err := newCcachePreparer().PrepareRepo(root)
	test.Ok(t, err)
	rest, err := ccacheAdditionalDirs(root)
	test.Ok(t, err)
	paths := append([]string{first}, rest...)
	test.Equals(t, 16, len(paths))
	for _, p := range paths {
		test.Equals(t, filepath.Join(root, "cache"), filepath.Dir(p))
		test.Assert(t, len(filepath.Base(p)) == 1, "only single-character shard dirs may be archived: %s", p)
	}
}
