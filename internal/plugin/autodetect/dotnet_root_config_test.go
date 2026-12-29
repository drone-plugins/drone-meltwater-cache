package autodetect

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/meltwater/drone-cache/test"
)

const userNugetConfig = `<?xml version="1.0" encoding="utf-8"?>
<configuration>
  <packageSources>
    <clear />
    <add key="nuget.org" value="https://api.nuget.org/v3/index.json" />
  </packageSources>
</configuration>
`

// setupDotnetWorkspace writes files into a temp dir, makes it the working
// directory and returns its canonical path.
func setupDotnetWorkspace(t *testing.T, files map[string]string) string {
	t.Helper()
	t.Setenv("NUGET_PACKAGES", "")
	t.Setenv("HARNESS_WORKSPACE", "")
	dir := t.TempDir()
	for rel, content := range files {
		full := filepath.Join(dir, rel)
		test.Ok(t, os.MkdirAll(filepath.Dir(full), 0755))
		test.Ok(t, os.WriteFile(full, []byte(content), 0644))
	}
	t.Chdir(dir)
	wd, err := os.Getwd()
	test.Ok(t, err)
	return wd
}

// nugetConfigsUnder lists every NuGet config file below root, relative to it.
func nugetConfigsUnder(t *testing.T, root string) []string {
	t.Helper()
	var found []string
	test.Ok(t, filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() && strings.EqualFold(info.Name(), "nuget.config") {
			rel, _ := filepath.Rel(root, path)
			found = append(found, rel)
		}
		return nil
	}))
	sort.Strings(found)
	return found
}

// CI-26633: a nuget.config in every project dir is published by each Web SDK
// project and two of them collide (NETSDK1152). Only the root gets one.
func TestDotnetMultiProjectWritesOnlyRootConfig(t *testing.T) {
	root := setupDotnetWorkspace(t, map[string]string{
		"Server/Server.csproj": `<Project Sdk="Microsoft.NET.Sdk.Web"></Project>`,
		"Client/Client.csproj": `<Project Sdk="Microsoft.NET.Sdk.BlazorWebAssembly"></Project>`,
		"Lib/Lib.csproj":       `<Project Sdk="Microsoft.NET.Sdk"></Project>`,
	})
	test.Ok(t, os.MkdirAll(filepath.Join(root, ".git", "info"), 0755))

	dirs, tools, hash, err := DetectDirectoriesToCache(false)
	test.Ok(t, err)
	test.Equals(t, []string{filepath.Join(root, ".nuget", "packages")}, dirs)
	test.Equals(t, []string{"dotnet"}, tools)
	test.Assert(t, hash != "", "expected a hash")
	test.Equals(t, []string{"nuget.config"}, nugetConfigsUnder(t, root))

	data, err := os.ReadFile(filepath.Join(root, "nuget.config"))
	test.Ok(t, err)
	test.Assert(t, strings.Contains(string(data), nugetConfigMarker), "generated config should carry the marker")
	test.Assert(t, strings.Contains(string(data), filepath.Join(root, ".nuget", "packages")), "generated config should set globalPackagesFolder")

	exclude, err := os.ReadFile(filepath.Join(root, ".git", "info", "exclude"))
	test.Ok(t, err)
	test.Assert(t, strings.Contains(string(exclude), "/nuget.config\n"), "nuget.config should be git-excluded")
	test.Assert(t, strings.Contains(string(exclude), "/.nuget/\n"), ".nuget should be git-excluded")

	// The save step runs detection again: same answer, no duplicate excludes.
	dirs2, _, hash2, err := DetectDirectoriesToCache(false)
	test.Ok(t, err)
	test.Equals(t, dirs, dirs2)
	test.Equals(t, hash, hash2)
	exclude2, err := os.ReadFile(filepath.Join(root, ".git", "info", "exclude"))
	test.Ok(t, err)
	test.Equals(t, string(exclude), string(exclude2))
}

// The customer's layout: a tracked root NuGet.config with package sources and
// no globalPackagesFolder. It must not be modified or shadowed.
func TestDotnetUserRootConfigWithoutFolderIsLeftAlone(t *testing.T) {
	root := setupDotnetWorkspace(t, map[string]string{
		"NuGet.config":         userNugetConfig,
		"Server/Server.csproj": `<Project Sdk="Microsoft.NET.Sdk.Web"></Project>`,
		"Client/Client.csproj": `<Project Sdk="Microsoft.NET.Sdk.BlazorWebAssembly"></Project>`,
	})

	dirs, tools, hash, err := DetectDirectoriesToCache(false)
	test.Ok(t, err)
	test.Equals(t, 0, len(dirs))
	test.Equals(t, 0, len(tools))
	test.Equals(t, "", hash)

	entries, err := os.ReadDir(root)
	test.Ok(t, err)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	test.Assert(t, !containsTool(names, "nuget.config"), "no second config with other casing, got %v", names)
	test.Equals(t, []string{"NuGet.config"}, nugetConfigsUnder(t, root))
	data, err := os.ReadFile(filepath.Join(root, "NuGet.config"))
	test.Ok(t, err)
	test.Equals(t, userNugetConfig, string(data))
}

// Other tools are still cached when .NET is skipped.
func TestDotnetSkipDoesNotAbortOtherTools(t *testing.T) {
	root := setupDotnetWorkspace(t, map[string]string{
		"NuGet.config":   userNugetConfig,
		"App/App.csproj": `<Project Sdk="Microsoft.NET.Sdk"></Project>`,
		"go.mod":         "module example.com/x\n\ngo 1.22\n",
	})
	t.Setenv("GOPATH", filepath.Join(root, "gopath"))

	_, tools, _, err := DetectDirectoriesToCache(false)
	test.Ok(t, err)
	test.Equals(t, []string{"golang"}, tools)
}

// NUGET_PACKAGES is the workaround for a user-owned root config.
func TestDotnetUserRootConfigWithNugetPackagesEnv(t *testing.T) {
	root := setupDotnetWorkspace(t, map[string]string{
		"NuGet.config":   userNugetConfig,
		"App/App.csproj": `<Project Sdk="Microsoft.NET.Sdk"></Project>`,
	})
	test.Ok(t, os.MkdirAll(filepath.Join(root, ".git", "info"), 0755))
	t.Setenv("NUGET_PACKAGES", filepath.Join(root, ".nuget", "packages"))

	dirs, tools, _, err := DetectDirectoriesToCache(false)
	test.Ok(t, err)
	test.Equals(t, []string{filepath.Join(root, ".nuget", "packages")}, dirs)
	test.Equals(t, []string{"dotnet"}, tools)
	test.Equals(t, []string{"NuGet.config"}, nugetConfigsUnder(t, root))
	exclude, err := os.ReadFile(filepath.Join(root, ".git", "info", "exclude"))
	test.Ok(t, err)
	test.Equals(t, "/.nuget/packages/\n", string(exclude))
}

func TestDotnetPreparerHonoursUserGlobalPackagesFolder(t *testing.T) {
	cases := []struct {
		name, value, want string // want is relative to root; "" means skipped
	}{
		{"relative", "packages", "packages"},
		{"relative nested", "./build/nuget", filepath.Join("build", "nuget")},
		{"outside workspace", "/opt/nuget", ""},
		{"escapes workspace", "../nuget", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			config := `<configuration><config><add key="globalPackagesFolder" value="` + tc.value + `" /></config>` +
				`<packageSources><add key="feed" value="https://example.com/v3/index.json" /></packageSources></configuration>`
			root := setupDotnetWorkspace(t, map[string]string{"NuGet.Config": config})

			got, err := newDotnetPreparer().PrepareRepo(root)
			test.Ok(t, err)
			want := ""
			if tc.want != "" {
				want = filepath.Join(root, tc.want)
			}
			test.Equals(t, want, got)

			data, err := os.ReadFile(filepath.Join(root, "NuGet.Config"))
			test.Ok(t, err)
			test.Equals(t, config, string(data))
			test.Equals(t, []string{"NuGet.Config"}, nugetConfigsUnder(t, root))
		})
	}
}

func TestDotnetPreparerUnparsableConfigIsSkipped(t *testing.T) {
	root := setupDotnetWorkspace(t, map[string]string{"nuget.config": "<configuration><config>"})
	got, err := newDotnetPreparer().PrepareRepo(root)
	test.Ok(t, err)
	test.Equals(t, "", got)
}

func TestDotnetPreparerNoGitDirWritesNoExclude(t *testing.T) {
	root := setupDotnetWorkspace(t, nil)
	_, err := newDotnetPreparer().PrepareRepo(root)
	test.Ok(t, err)
	_, err = os.Stat(filepath.Join(root, ".git"))
	test.Assert(t, os.IsNotExist(err), ".git should not be created")
}
