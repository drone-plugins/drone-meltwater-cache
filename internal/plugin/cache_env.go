package plugin

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/go-kit/log"
	"github.com/go-kit/log/level"
)

// cacheEnvRequirement names the environment variable a tool must share with
// the build step so it reads and writes the directory the plugin caches.
type cacheEnvRequirement struct {
	tool         string
	env          string
	toolDefault  string
	cachedPath   string
	example      string
	needAbsolute bool
}

var cacheEnvRequirements = []cacheEnvRequirement{
	{
		tool:        "ccache",
		env:         "CCACHE_DIR",
		toolDefault: "~/.cache/ccache",
		cachedPath:  "<workspace>/.cache/ccache",
		example:     "/harness/.cache/ccache",
	},
	{
		tool:         "vcpkg",
		env:          "VCPKG_DEFAULT_BINARY_CACHE",
		toolDefault:  "~/.cache/vcpkg/archives",
		cachedPath:   "<workspace>/.cache/vcpkg",
		example:      "/harness/.cache/vcpkg",
		needAbsolute: true, // vcpkg rejects a relative VCPKG_DEFAULT_BINARY_CACHE.
	},
	{
		tool:        "conan",
		env:         "CONAN_HOME",
		toolDefault: "~/.conan2",
		cachedPath:  "<workspace>/.conan2/p",
		example:     "/harness/.conan2",
	},
}

// warnCacheEnv warns when a detected tool's cache environment variable is
// missing or unusable: the build would then write to the tool's own default
// location and the plugin would save an empty or missing workspace path.
func warnCacheEnv(logger log.Logger, buildTools []string) {
	for _, req := range cacheEnvRequirements {
		if !slices.Contains(buildTools, req.tool) {
			continue
		}

		value := strings.TrimSpace(os.Getenv(req.env))
		switch {
		case value == "":
			level.Warn(logger).Log( //nolint: errcheck
				"msg", req.env+" environment variable is not set; "+req.tool+" defaults to "+req.toolDefault+
					" while cache is configured for "+req.cachedPath+". Set "+req.env+" to a workspace path (e.g. "+
					req.example+") across all steps to avoid cache misses in build steps",
			)
		case req.needAbsolute && !filepath.IsAbs(value):
			level.Warn(logger).Log( //nolint: errcheck
				"msg", req.env+" must be an absolute path; "+req.tool+" rejects relative values such as "+value+
					". Set it to an absolute workspace path (e.g. "+req.example+") across all steps",
			)
		}
	}
}
