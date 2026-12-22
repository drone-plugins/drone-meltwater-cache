package plugin

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/go-kit/log"
	"github.com/meltwater/drone-cache/test"
)

func TestWarnCacheEnv(t *testing.T) {
	for _, tc := range []struct {
		name    string
		tools   []string
		env     map[string]string
		want    []string
		notWant []string
	}{
		{
			name:  "allUnset",
			tools: []string{"ccache", "vcpkg", "conan"},
			want: []string{
				"CCACHE_DIR environment variable is not set",
				"VCPKG_DEFAULT_BINARY_CACHE environment variable is not set",
				"CONAN_HOME environment variable is not set",
			},
		},
		{
			name:  "allSet",
			tools: []string{"ccache", "vcpkg", "conan"},
			env: map[string]string{
				"CCACHE_DIR":                 "/harness/.cache/ccache",
				"VCPKG_DEFAULT_BINARY_CACHE": "/harness/.cache/vcpkg",
				"CONAN_HOME":                 "/harness/.conan2",
			},
			notWant: []string{"level=warn"},
		},
		{
			name:    "relativeVcpkg",
			tools:   []string{"vcpkg"},
			env:     map[string]string{"VCPKG_DEFAULT_BINARY_CACHE": ".cache/vcpkg"},
			want:    []string{"VCPKG_DEFAULT_BINARY_CACHE must be an absolute path"},
			notWant: []string{"is not set"},
		},
		{
			// Only vcpkg is known to reject relative paths, so only vcpkg checks for one.
			name:  "relativeCcacheAndConan",
			tools: []string{"ccache", "conan"},
			env: map[string]string{
				"CCACHE_DIR": ".cache/ccache",
				"CONAN_HOME": ".conan2",
			},
			notWant: []string{"level=warn"},
		},
		{
			name:    "toolNotDetected",
			tools:   []string{"golang"},
			notWant: []string{"level=warn"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, req := range cacheEnvRequirements {
				t.Setenv(req.env, tc.env[req.env])
			}

			buf := &bytes.Buffer{}
			warnCacheEnv(log.NewLogfmtLogger(buf), tc.tools)
			out := buf.String()

			for _, w := range tc.want {
				test.Assert(t, strings.Contains(out, w), "expected %q in log, got: %s", w, out)
			}
			for _, w := range tc.notWant {
				test.Assert(t, !strings.Contains(out, w), "unexpected %q in log: %s", w, out)
			}
		})
	}
}

func TestExecVcpkgWarnsWhenBinaryCacheUnset(t *testing.T) {
	workspace := t.TempDir()
	t.Chdir(workspace)
	t.Setenv("HARNESS_WORKSPACE", "")
	t.Setenv("VCPKG_DEFAULT_BINARY_CACHE", "")

	test.Ok(t, os.WriteFile("vcpkg.json", []byte(`{"dependencies":["fmt"]}`), 0644))

	buf := &bytes.Buffer{}
	p := autoDetectPlugin(t, t.TempDir(), true, false)
	// Exec logs from several goroutines, so the buffer must be synchronized.
	p.logger = log.NewLogfmtLogger(log.NewSyncWriter(buf))
	_ = p.Exec()

	out := buf.String()
	test.Assert(t, strings.Contains(out, "level=warn"), "expected warn log level, got: %s", out)
	test.Assert(t, strings.Contains(out, "VCPKG_DEFAULT_BINARY_CACHE environment variable is not set"),
		"expected VCPKG_DEFAULT_BINARY_CACHE warning, got: %s", out)
}
