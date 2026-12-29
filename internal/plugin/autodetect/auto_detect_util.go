package autodetect

import (
	"crypto/md5" // #nosec
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
)

type buildToolInfo struct {
	globToDetect string
	tool         string
	preparer     RepoPreparer
	// additionalCacheDirs resolves extra directories to cache for this tool.
	// Can be removed in the future by updating RepoPreparer.PrepareRepo to return []string.
	additionalCacheDirs func(dir string) ([]string, error)
	additionalHashGlob  string
	usePerProject       bool
	// prepareAtRoot calls the preparer once with the working directory
	// instead of once per project directory (usePerProject only).
	prepareAtRoot  bool
	excludeIfExist []string
}

// containsTool checks if a tool is already in the slice
func containsTool(slice []string, tool string) bool {
	for _, v := range slice {
		if v == tool {
			return true
		}
	}
	return false
}

func DetectDirectoriesToCache(skipPrepare bool) ([]string, []string, string, error) {
	return detectDirectoriesToCache(skipPrepare, false)
}

// DetectDirectoriesToCacheWithNpmPackageJSON forces package.json fallback detection for the save step.
func DetectDirectoriesToCacheWithNpmPackageJSON(skipPrepare bool) ([]string, []string, string, error) {
	return detectDirectoriesToCache(skipPrepare, true)
}

func detectDirectoriesToCache(skipPrepare, forceNpmPackageJSON bool) ([]string, []string, string, error) {
	var buildToolInfoMapping = []buildToolInfo{
		{
			globToDetect: "pom.xml",
			tool:         "maven",
			preparer:     newMavenPreparer(),
		},
		{
			globToDetect: "build.gradle.kts",
			tool:         "gradle",
			preparer:     newGradlePreparer(),
		},
		{
			globToDetect: "build.gradle",
			tool:         "gradle",
			preparer:     newGradlePreparer(),
		},
		{
			globToDetect: "build.sbt.lock",
			tool:         "sbt",
			preparer:     newSbtPreparer(),
		},
		{
			globToDetect:       "build.sbt",
			tool:               "sbt",
			preparer:           newSbtPreparer(),
			excludeIfExist:     []string{"build.sbt.lock"},
			additionalHashGlob: "project/build.properties",
		},
		{
			globToDetect: "MODULE.bazel",
			tool:         "bazel",
			preparer:     newBzlmodPreparer(),
		},
		{
			globToDetect: "WORKSPACE",
			tool:         "bazel",
			preparer:     newBazelPreparer(),
		},
		{
			globToDetect:        "package-lock.json",
			tool:                "node",
			preparer:            newNodePreparer(),
			additionalCacheDirs: npmCacheDirs,
		},
		{
			globToDetect:   "package.json",
			tool:           "node",
			preparer:       newNodeFallbackPreparer(),
			excludeIfExist: []string{"yarn.lock", "pnpm-lock.yaml", "bun.lock", "bun.lockb"},
		},
		{
			globToDetect:        "yarn.lock",
			tool:                "yarn",
			preparer:            newYarnPreparer(),
			additionalCacheDirs: yarnCacheDirs,
			additionalHashGlob:  "package.json",
		},
		{
			globToDetect:        "pnpm-lock.yaml",
			tool:                "pnpm",
			preparer:            newPnpmPreparer(),
			additionalCacheDirs: pnpmCacheDirs,
			additionalHashGlob:  "package.json",
		},
		{
			globToDetect:        "bun.lock",
			tool:                "bun",
			preparer:            newBunPreparer(),
			additionalCacheDirs: nodeModulesDirs,
			additionalHashGlob:  "package.json",
		},
		{
			globToDetect:        "bun.lockb",
			tool:                "bun",
			preparer:            newBunPreparer(),
			excludeIfExist:      []string{"bun.lock"},
			additionalCacheDirs: nodeModulesDirs,
			additionalHashGlob:  "package.json",
		},
		{
			globToDetect: "go.mod",
			tool:         "golang",
			preparer:     newGoPreparer(),
		},
		{
			globToDetect:  "*.csproj",
			tool:          "dotnet",
			preparer:      newDotnetPreparer(),
			usePerProject: true,
			prepareAtRoot: true,
		},
		{
			globToDetect:  "*.vbproj",
			tool:          "dotnet",
			preparer:      newDotnetPreparer(),
			usePerProject: true,
			prepareAtRoot: true,
		},
		{
			globToDetect:  "*.fsproj",
			tool:          "dotnet",
			preparer:      newDotnetPreparer(),
			usePerProject: true,
			prepareAtRoot: true,
		},
		{
			globToDetect:        "composer.lock",
			tool:                "composer",
			preparer:            newComposerPreparer(),
			additionalCacheDirs: composerCacheDirs,
		},
		{
			globToDetect:        "composer.json",
			tool:                "composer",
			preparer:            newComposerFallbackPreparer(),
			excludeIfExist:      []string{"composer.lock"},
			additionalCacheDirs: composerCacheDirs,
		},
		{
			globToDetect: "poetry.lock",
			tool:         "python-poetry",
			preparer:     newPoetryPreparer(),
		},
		{
			globToDetect: "uv.lock",
			tool:         "python-uv",
			preparer:     newUvPreparer(),
		},
		{
			globToDetect: "Pipfile.lock",
			tool:         "python-pipenv",
			preparer:     newPipenvPreparer(),
		},
		{
			globToDetect: "requirements.txt",
			tool:         "python-pip",
			preparer:     newPipPreparer(),
		},
		{
			globToDetect: "constraints.txt",
			tool:         "python-pip",
			preparer:     newPipPreparer(),
		},
		{
			globToDetect: "pyproject.toml",
			tool:         "python-pip",
			preparer:     newPipPreparer(),
			excludeIfExist: []string{
				"poetry.lock",
				"uv.lock",
				"Pipfile.lock",
			},
		},
		{
			globToDetect:       "Gemfile",
			tool:               "fastlane",
			preparer:           newFastlanePreparer(),
			additionalHashGlob: "Gemfile.lock",
		},
		{
			globToDetect:        "Podfile",
			tool:                "cocoapods",
			preparer:            newCocoapodsPreparer(),
			additionalCacheDirs: cocoapodsCacheDirs,
			additionalHashGlob:  "Podfile.lock",
		},
		{
			globToDetect:        "Package.swift",
			tool:                "spm",
			preparer:            newSPMPreparer(),
			additionalCacheDirs: spmCacheDirs,
			additionalHashGlob:  "Package.resolved",
		},
		{
			globToDetect:        "Cargo.lock",
			tool:                "cargo",
			preparer:            newCargoPreparer(),
			additionalCacheDirs: cargoCacheDirs,
		},
		{
			globToDetect:        "ccache.conf",
			tool:                "ccache",
			preparer:            newCcachePreparer(),
			additionalCacheDirs: ccacheAdditionalDirs,
		},
		// CMake ccache modules, matched case-insensitively: ccache.cmake, Ccache.cmake, CCache.cmake.
		{
			globToDetect:        "[cC][cC][aA][cC][hH][eE].cmake",
			tool:                "ccache",
			preparer:            newCcachePreparer(),
			additionalCacheDirs: ccacheAdditionalDirs,
		},
		// Prefixed modules such as EnableCcache.cmake or FindCCache.cmake; [^sS] keeps sccache modules out.
		{
			globToDetect:        "*[^sS][cC][cC][aA][cC][hH][eE].cmake",
			tool:                "ccache",
			preparer:            newCcachePreparer(),
			additionalCacheDirs: ccacheAdditionalDirs,
		},
		// Fallback for plain CMake C/C++ repos that already invoke ccache via launcher or PATH without a ccache config/module.
		// Generic task-runner files such as Makefile are intentionally excluded because non-C/C++ repos commonly use them.
		{
			globToDetect:        "CMakeLists.txt",
			tool:                "ccache",
			preparer:            newCcachePreparer(),
			additionalCacheDirs: ccacheAdditionalDirs,
		},
		{
			globToDetect:       "vcpkg.json",
			tool:               "vcpkg",
			preparer:           newVcpkgPreparer(),
			additionalHashGlob: "vcpkg-configuration.json",
		},
		{
			globToDetect: "vcpkg-configuration.json",
			tool:         "vcpkg",
			preparer:     newVcpkgPreparer(),
		},
		// Conan keys on the recipe, not conan.lock: builds often generate the
		// lockfile (--lockfile-out, conan lock create), which would make restore and
		// save compute different keys. Conan resolves packages by revision and
		// package ID, so extra or older entries in a restored cache are harmless.
		{
			globToDetect: "conanfile.txt",
			tool:         "conan",
			preparer:     newConanPreparer(),
		},
		{
			globToDetect: "conanfile.py",
			tool:         "conan",
			preparer:     newConanPreparer(),
		},
		// A lockfile alone (recipe elsewhere, e.g. passed with --requires) still detects Conan.
		{
			globToDetect: "conan.lock",
			tool:         "conan",
			preparer:     newConanPreparer(),
		},
	}

	var directoriesToCache []string

	var buildToolsDetected []string

	var hashes string

	for _, supportedTool := range buildToolInfoMapping {
		// Skip if this tool type was already detected
		// This prevents running both bazelPreparer and bzlmodPreparer
		// when a project has both WORKSPACE and MODULE.bazel, and
		// skips duplicate globs for the same manager (e.g. requirements.txt and constraints.txt).
		if containsTool(buildToolsDetected, supportedTool.tool) {
			continue
		}

		if supportedTool.usePerProject {
			hash, dirs, err := hashAllFilesPerProjectIfExist(supportedTool.globToDetect)
			if err != nil {
				return nil, nil, "", err
			}
			if hash == "" {
				hash, dirs, err = hashAllFilesPerProjectIfExist(filepath.Join("**", supportedTool.globToDetect))
				if err != nil {
					return nil, nil, "", err
				}
			}
			if hash != "" && !skipPrepare {
				if supportedTool.prepareAtRoot {
					wd, err := os.Getwd()
					if err != nil {
						return nil, nil, "", err
					}
					dirs = []string{wd}
				}
				var toolDirs []string
				for _, dir := range dirs {
					dirToCache, err := supportedTool.preparer.PrepareRepo(dir)
					if err != nil {
						return nil, nil, "", err
					}
					if dirToCache != "" {
						toolDirs = appendIfMissing(toolDirs, dirToCache)
					}
				}
				// A preparer returns "" when the tool cannot be cached as is.
				if len(toolDirs) == 0 {
					continue
				}
				for _, dirToCache := range toolDirs {
					directoriesToCache = appendIfMissing(directoriesToCache, dirToCache)
				}
				buildToolsDetected = appendIfMissing(buildToolsDetected, supportedTool.tool)
				hashes += hash
			}
		} else {
			if forceNpmPackageJSON && supportedTool.tool == "node" && supportedTool.globToDetect == "package-lock.json" {
				continue
			}

			var hash, dir string
			var err error
			if len(supportedTool.excludeIfExist) > 0 {
				hash, dir, err = hashFileOrNestedExcluding(supportedTool.globToDetect, supportedTool.excludeIfExist)
			} else {
				hash, dir, err = hashFileOrNested(supportedTool.globToDetect)
			}
			if err != nil {
				return nil, nil, "", err
			}

			if hash != "" && !skipPrepare {
				dirToCache, err := supportedTool.preparer.PrepareRepo(dir)
				if err != nil {
					return nil, nil, "", err
				}

				directoriesToCache = appendIfMissing(directoriesToCache, dirToCache)
				if supportedTool.additionalCacheDirs != nil {
					extraDirs, err := supportedTool.additionalCacheDirs(dir)
					if err != nil {
						return nil, nil, "", err
					}
					for _, extra := range extraDirs {
						if extra != "" {
							directoriesToCache = appendIfMissing(directoriesToCache, extra)
						}
					}
				}
				buildToolsDetected = appendIfMissing(buildToolsDetected, supportedTool.tool)

				if supportedTool.additionalHashGlob != "" {
					// Hash the companion file beside the selected detection file, so a
					// nested manifest never picks up an unrelated root-level companion.
					additionalHash, err := hashFileIfExist(filepath.Join(dir, supportedTool.additionalHashGlob))
					if err != nil {
						return nil, nil, "", err
					}

					hashes += additionalHash
				}

				hashes += hash
			}
		}
	}

	return dropNestedPaths(directoriesToCache), buildToolsDetected, hashes, nil
}

// dropNestedPaths removes paths that sit inside another cached path, such as
// Bun's cache under node_modules/.cache/bun. The parent archive already
// contains them, and archiving both would upload the same files twice.
func dropNestedPaths(paths []string) []string {
	var kept []string
	for _, path := range paths {
		nested := false
		for _, other := range paths {
			if other != path && pathWithin(path, other) {
				nested = true
				break
			}
		}
		if !nested {
			kept = append(kept, path)
		}
	}
	return kept
}

// NpmPackageJSONFallbackDetected reports whether package.json was selected as fallback.
func NpmPackageJSONFallbackDetected() (bool, error) {
	hash, _, err := hashFileOrNested("package-lock.json")
	if err != nil || hash != "" {
		return false, err
	}

	hash, _, err = hashFileOrNestedExcluding(
		"package.json",
		[]string{"yarn.lock", "pnpm-lock.yaml", "bun.lock", "bun.lockb"},
	)

	return hash != "", err
}

func appendIfMissing(slice []string, elem string) []string {
	for _, v := range slice {
		if v == elem {
			return slice
		}
	}
	return append(slice, elem)
}

// hashFileOrNested hashes the root match, falling back to one directory level down.
func hashFileOrNested(glob string) (string, string, error) {
	hash, dir, err := hashIfFileExist(glob)
	if err != nil {
		return "", "", err
	}

	if hash != "" {
		return hash, dir, nil
	}

	return hashIfFileExist(filepath.Join("**", glob))
}

func hashFileOrNestedExcluding(glob string, blockers []string) (string, string, error) {
	matches, _ := filepath.Glob(glob)
	if len(matches) > 0 {
		return hashIfFileExistExcluding(glob, blockers)
	}

	return hashIfFileExistExcluding(filepath.Join("**", glob), blockers)
}

func hashIfFileExistExcluding(glob string, blockers []string) (string, string, error) {
	matches, _ := filepath.Glob(glob)

	var eligible []string
	for _, match := range matches {
		blocked := false
		for _, blocker := range blockers {
			info, err := os.Stat(filepath.Join(filepath.Dir(match), blocker))
			if err == nil && !info.IsDir() {
				blocked = true
				break
			}
		}
		if !blocked {
			eligible = append(eligible, match)
		}
	}

	if len(eligible) == 0 {
		return "", "", nil
	}

	return calculateMd5FromFiles(eligible)
}

// hashFileIfExist hashes one exact path without glob expansion, so directory
// names containing glob metacharacters are matched literally.
func hashFileIfExist(path string) (string, error) {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) || (err == nil && info.IsDir()) {
		return "", nil
	}
	if err != nil {
		return "", err
	}

	hash, _, err := calculateMd5FromFiles([]string{path})
	return hash, err
}

func hashIfFileExist(glob string) (string, string, error) {
	matches, _ := filepath.Glob(glob)

	if len(matches) == 0 {
		return "", "", nil
	}

	return calculateMd5FromFiles(matches)
}

func hashAllFilesPerProjectIfExist(glob string) (string, []string, error) {
	matches, _ := filepath.Glob(glob)

	if len(matches) == 0 {
		return "", nil, nil
	}

	return calculateMd5FromAllFilesPerProject(matches)
}

func calculateMd5FromFiles(fileList []string) (string, string, error) {
	rootMostFile := shortestPath(fileList)
	file, err := os.Open(rootMostFile)

	if err != nil {
		return "", "", err
	}

	dir, err := filepath.Abs(filepath.Dir(rootMostFile))

	if err != nil {
		return "", "", err
	}

	defer file.Close()

	hash := md5.New() // #nosec
	_, err = io.Copy(hash, file)

	if err != nil {
		return "", "", err
	}

	return hex.EncodeToString(hash.Sum(nil)), dir, nil
}

// calculateMd5FromAllFilesPerProject hashes all files in the list and returns
// a deduplicated slice of their absolute parent directories. Used for .NET
// projects, so the cache key covers every project file.
//
// Files are sorted before hashing to ensure a stable cache key regardless
// of the order returned by filepath.Glob (which is filesystem-dependent).
func calculateMd5FromAllFilesPerProject(fileList []string) (string, []string, error) {
	if len(fileList) == 0 {
		return "", nil, nil
	}

	// Work on a sorted copy so hash is independent of input/Glob order.
	sorted := make([]string, len(fileList))
	copy(sorted, fileList)
	sort.Strings(sorted)

	hash := md5.New() // #nosec
	var dirs []string
	for _, filePath := range sorted {
		file, err := os.Open(filePath)
		if err != nil {
			return "", nil, err
		}
		_, err = io.Copy(hash, file)
		file.Close()
		if err != nil {
			return "", nil, err
		}
		absDir, err := filepath.Abs(filepath.Dir(filePath))
		if err != nil {
			return "", nil, err
		}
		dirs = appendIfMissing(dirs, absDir)
	}

	// Return directories in sorted order for stable, predictable output.
	sort.Strings(dirs)

	return hex.EncodeToString(hash.Sum(nil)), dirs, nil
}

func shortestPath(input []string) (shortest string) {
	size := len(input[0])
	for _, v := range input {
		if len(v) <= size {
			shortest = v
			size = len(v)
		}
	}

	return
}
