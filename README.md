# drone-cache

[![Latest Release](https://img.shields.io/github/release/meltwater/drone-cache.svg?)](https://github.com/meltwater/drone-cache/releases/latest) [![Maintenance](https://img.shields.io/maintenance/yes/2021.svg)](https://github.com/meltwater/drone-cache/commits/master) ![GitHub](https://img.shields.io/github/license/meltwater/drone-cache) [![drone](https://cloud.drone.io/api/badges/meltwater/drone-cache/status.svg)](https://cloud.drone.io/meltwater/drone-cache) ![release](https://github.com/meltwater/drone-cache/workflows/release/badge.svg) ![snapshot](https://github.com/meltwater/drone-cache/workflows/snapshot/badge.svg)

[![Go Doc](https://godoc.org/github.com/meltwater/drone-cache?status.svg)](http://godoc.org/github.com/meltwater/drone-cache) [![Go Code reference](https://img.shields.io/badge/code%20reference-go.dev-darkblue.svg)](https://pkg.go.dev/github.com/meltwater/drone-cache?tab=subdirectories) [![CII Best Practices](https://bestpractices.coreinfrastructure.org/projects/2713/badge)](https://bestpractices.coreinfrastructure.org/projects/2713) [![Go Report Card](https://goreportcard.com/badge/github.com/meltwater/drone-cache)](https://goreportcard.com/report/github.com/meltwater/drone-cache) [![codebeat badge](https://codebeat.co/badges/802c6149-ac2d-4514-8648-f618c63a8d9e)](https://codebeat.co/projects/github-com-meltwater-drone-cache-master)

[![meltwater/drone-cache on DockerHub](https://img.shields.io/badge/docker-ready-blue.svg)](https://hub.docker.com/r/meltwater/drone-cache) [![DockerHub Pulls](https://img.shields.io/docker/pulls/meltwater/drone-cache.svg)](https://hub.docker.com/r/meltwater/drone-cache) [![](https://images.microbadger.com/badges/image/meltwater/drone-cache.svg)](https://microbadger.com/images/meltwater/drone-cache) [![](https://images.microbadger.com/badges/version/meltwater/drone-cache.svg)](https://microbadger.com/images/meltwater/drone-cache)

<p align="center"><img src="images/drone_gopher.png" width="400"></p>

A Drone plugin for caching current workspace files between builds to reduce your build times. `drone-cache` is a small CLI program, written in Go without any external OS dependencies (such as tar, etc).

With `drone-cache`, you can provide your **own cache key templates**, specify **archive format** (tar, tar.gz, etc) and you can use [**popular object storage**](#supported-storage-backends) as storage for your cached files, even better you can implement **your custom storage backend** to cover your use case.

For detailed usage information and a list of available options please take a look at [usage](#usage) and [examples](#example-usage-of-drone-cache). If you want to learn more about custom cache keys, see [cache key templates](docs/cache_key_templates.md).

If you want to learn more about the story behind `drone-cache`, you can read our blogpost [Making Drone Builds 10 Times Faster!](https://underthehood.meltwater.com/blog/2019/04/10/making-drone-builds-10-times-faster/)!

### Git Leaks

Run the following script to install git-leaks support to this repo.
```
chmod +x ./git-hooks/install.sh
./git-hooks/install.sh
```

## Supported Storage Backends

* [AWS S3](https://aws.amazon.com/s3/)
  * [Configuration](#)
  * [Example](#)
  * Other AWS API compatible stores:
    * [Minio](https://min.io/)
    * [Red Hat Ceph](https://www.redhat.com/en/technologies/storage/ceph)
    * [IBM Object Store](https://www.ibm.com/cloud/object-storage)
    * and many many others
* [Azure Storage](https://azure.microsoft.com/en-us/services/storage/blobs/)
  * [Configuration](#)
  * [Example](#)
* [Google Cloud Storage](https://cloud.google.com/storage/)
  * [Configuration](#)
  * [Example](#)
* or any mounted local volume
  * [Configuration](#)
  * [Example](#)

## How does it work

`drone-cache` stores mounted directories and files under a key at the specified backend (by default S3).

Use this plugin to cache data that makes your builds faster. In the case of a _cache miss_ or an _empty cache_ restore it will fail silently in won't break your running pipeline.

The best example would be to use this with your package managers such as Mix, Bundler or Maven. After your initial download, you can build a cache and then you can restore that cache in your next build.

<p align="center"><img src="images/diagram.png" width="400"></p>

With restored dependencies from a cache, commands like `mix deps.get` will only need to download new dependencies, rather than re-download every package on each build.

## Supported Build Tools

`drone-cache` automatically detects and configures cache directories for popular build tools. Configuration is injected into native tool config files, enabling caching to work seamlessly in containerized CI environments where only the repository directory is mounted.

### Auto-Detection and Configuration

The plugin automatically detects the presence of lock/manifest files and configures the respective package manager to cache dependencies in repo-local directories (under `.cache/`), unless the build already points the tool elsewhere via its cache environment variable, in which case that path is cached as-is. This enables caching across CI steps in containerized environments.

#### Supported Tools and Configuration

| Build Tool | Detection File | Config Method | Cache Location | Config Preserved |
|------------|----------------|----------------|-----------------|-----------------|
| **Maven** | `pom.xml` | `.mvn/maven.config` | `.m2/repository` | ✅ Appended |
| **Gradle** | `build.gradle[.kts]` | `gradle.properties` | `.gradle` | ✅ Appended |
| **sbt** | `build.sbt.lock` / `build.sbt` | required `COURSIER_CACHE` shared across steps | `.cache/sbt/https` | ✅ Read-only |
| **Node.js** | `package-lock.json` | existing `npm_config_cache` / `.npmrc` `cache`, or `~/.npm` when that path is already inside the workspace | `.npm` | ✅ Read-only. Does not write `.npmrc` |
| **Yarn 1** | `yarn.lock` | `.yarnrc` | `.yarn`, `node_modules` | ✅ Appended |
| **Yarn Berry (v2+)** | `yarn.lock` (Berry when `.yarnrc.yml`, a `__metadata` lockfile or `packageManager: yarn@2+`) | required `YARN_ENABLE_GLOBAL_CACHE=false`; `YARN_CACHE_FOLDER` / `.yarnrc.yml` `cacheFolder` | `.yarn/cache`, `.yarn/install-state.gz`, `node_modules` | ✅ Read-only. Does not write `.yarnrc.yml` |
| **pnpm** | `pnpm-lock.yaml` (key adds `package.json`) | required `pnpm_config_store_dir` (pnpm 11+) and `npm_config_store_dir` (pnpm ≤10); `pnpm-workspace.yaml` `storeDir` / `.npmrc` `store-dir` | `.cache/pnpm`, `node_modules` | ✅ Read-only |
| **Bun** | `bun.lock` / `bun.lockb` (key adds `package.json`) | required `BUN_INSTALL_CACHE_DIR`; `bunfig.toml` `[install.cache] dir` | `node_modules` (includes `node_modules/.cache/bun`) | ✅ Read-only |
| **Go** | `go.mod` | `$GOPATH/pkg/mod` | `vendor` (Go modules) | ✅ Native |
| **.NET** | `*.csproj` / `*.vbproj` / `*.fsproj` | `NUGET_PACKAGES`; root `nuget.config` `globalPackagesFolder` | `.nuget/packages` | ✅ An existing `nuget.config` is never modified |
| **Bazel** | `WORKSPACE/MODULE.bazel` | `.bazelrc` | `bazel-cache` | ✅ Appended |
| **Poetry** | `poetry.lock` | `POETRY_CACHE_DIR` / `poetry.toml` | `.cache/poetry` | ✅ Merged |
| **uv** | `uv.lock` | `UV_CACHE_DIR` / `uv.toml` or `pyproject.toml` | `.cache/uv` | ✅ Merged |
| **Pipenv** | `Pipfile.lock` | `PIPENV_CACHE_DIR` / `.env` | `.cache/pipenv` | ✅ Merged |
| **pip** | `requirements.txt` / `constraints.txt` / `pyproject.toml` | `PIP_CACHE_DIR` / `pip.conf` | `.cache/pip` | ✅ Merged |
| **Composer** | `composer.lock` / `composer.json` | `COMPOSER_VENDOR_DIR` / `COMPOSER_CACHE_DIR` / `composer.json` | `vendor` | ✅ Read-only. Does not modify `composer.json` |
| **Fastlane** | `Gemfile` (key adds `Gemfile.lock`) | `.bundle/config` `BUNDLE_PATH` | `vendor/bundle` | ✅ Appended. An existing `BUNDLE_PATH` is kept |
| **CocoaPods** | `Podfile` (key adds `Podfile.lock`) | `CP_CACHE_DIR` / `CP_HOME_DIR` | `Pods`, plus `~/Library/Caches/CocoaPods` and `~/.cocoapods/cache` on macOS | ✅ Read-only |
| **Swift PM** | `Package.swift` (key adds `Package.resolved`) | None | `.build/checkouts`, `.build/repositories`, plus `~/Library/Caches/org.swift.swiftpm` on macOS | ✅ Read-only |
| **Cargo** | `Cargo.lock` | required `CARGO_HOME` shared across steps | `.cache/cargo/{registry/index,registry/cache,git/db}` | ✅ Read-only; excludes config and credentials |
| **ccache** | `ccache.conf`, CMake ccache module (`cmake/ccache.cmake`), or `CMakeLists.txt` fallback | required `CCACHE_DIR` shared across steps | `.cache/ccache` | ✅ Read-only |
| **vcpkg** | `vcpkg.json` (key adds `vcpkg-configuration.json`) / `vcpkg-configuration.json` | required `VCPKG_DEFAULT_BINARY_CACHE` shared across steps | `.cache/vcpkg` | Creates the binary cache directory on cold runs so vcpkg succeeds |
| **Conan** | `conanfile.txt` / `conanfile.py` / `conan.lock` | required `CONAN_HOME` shared across steps | `.conan2/p` | ✅ Read-only; excludes `credentials.json`, `global.conf`, `remotes.json`, profiles |

#### iOS Build Tool Details

The detected tool names are `fastlane`, `cocoapods` and `spm`. The cache key is
the checksum of the manifest plus the checksum of its lockfile, so it changes
when resolved versions change. Commit the lockfile: if the build rewrites it
between restore and save (for example `bundle update`), the saved cache gets a
different key and the next restore misses.

On Linux only the workspace directories are cached by default. CocoaPods download
cache can be redirected to the workspace (e.g. `/harness/.cocoapods-cache`) on
Linux or macOS by exporting `CP_CACHE_DIR` or `CP_HOME_DIR`. The shared `$HOME` caches
(`~/Library/Caches/CocoaPods` and `~/.cocoapods/cache` for CocoaPods; `~/Library/Caches/org.swift.swiftpm` for SPM)
are added on macOS, where the build and the cache step share the same `HOME`.
Missing directories are skipped without failing the build. In Harness CI,
enabling Cache Intelligence on the stage turns this on without extra steps.

```yaml
steps:
  - name: restore-cache
    image: meltwater/drone-cache
    settings:
      restore: true
      auto_cache: true
  - name: build
    image: ruby:3.2
    commands:
      - bundle install # installs into vendor/bundle via .bundle/config
      - bundle exec fastlane ios build
  - name: rebuild-cache
    image: meltwater/drone-cache
    settings:
      rebuild: true
      auto_cache: true
```

#### sbt (Scala) Details

`build.sbt.lock` (primary) or `build.sbt` (fallback when no lockfile is present) detects sbt at the repository root or one directory level below.
The cache key is calculated from the checksum of `build.sbt.lock` (or `build.sbt` plus `project/build.properties`).

The plugin caches only Coursier dependency downloads under `COURSIER_CACHE`:
- `.cache/sbt/https` (downloaded HTTPS artifacts and resolution metadata)

**Build environment:** Set `COURSIER_CACHE=/harness/.cache/sbt` (or `<workspace>/.cache/sbt` on non-containerized runners) in restore, build, and save steps so dependency downloads are stored in the shared workspace.

Compiler build artifacts (`target/`), sbt boot and launcher state (`.sbt/`), Ivy repositories (`.ivy2/`), and credentials (`credentials.sbt`) are strictly excluded.

#### C/C++ (ccache, vcpkg, Conan) Details

**ccache:** `ccache.conf`, a CMake `*ccache.cmake` module (`sccache` excluded), or `CMakeLists.txt` as fallback detects ccache at the repository root or one directory level below; a `Makefile` alone does not. The cache key is the checksum of the detection file. Only the sixteen data shards (`0`-`f`) under `CCACHE_DIR` are cached; the root `ccache.conf` (which may hold remote-storage credentials) and `tmp` are never archived or restored.

**vcpkg:** `vcpkg.json` (key adds `vcpkg-configuration.json` beside it) or a standalone `vcpkg-configuration.json` detects vcpkg. Caches `VCPKG_DEFAULT_BINARY_CACHE` and creates it on restore if missing. vcpkg requires an absolute path.

**Conan 2:** `conanfile.txt`, `conanfile.py` or `conan.lock` detects Conan. The key is the recipe rather than the lockfile, so a build that generates `conan.lock` still saves under the key it restored. Only `<CONAN_HOME>/p` is cached; `credentials.json`, `global.conf`, `remotes.json` and profiles are excluded.

**Build environment:** Set `CCACHE_DIR=/harness/.cache/ccache`, `VCPKG_DEFAULT_BINARY_CACHE=/harness/.cache/vcpkg` and `CONAN_HOME=/harness/.conan2` (or the `<workspace>` equivalents on non-containerized runners) in restore, build and save steps; Harness Cache Intelligence injects them. The plugin does not install ccache or wrap compilers, so the build must use it, for example with `-DCMAKE_<LANG>_COMPILER_LAUNCHER=ccache`. Linux only is validated. Use trusted storage, since the archives hold build output.

Native behavior is documented in the [ccache manual](https://ccache.dev/manual/latest.html).

#### Cargo (Rust) Details

`Cargo.lock` detects Cargo at the repository root or one directory level below.
The cache key is calculated from the checksum of `Cargo.lock`.

The plugin caches only dependency downloads and index metadata under `CARGO_HOME`:
- `registry/index` (crates.io index metadata)
- `registry/cache` (downloaded `.crate` archives)
- `git/db` (git dependencies mirror)

**Build environment:** Set `CARGO_HOME=/harness/.cache/cargo` (or `<workspace>/.cache/cargo` on non-containerized runners) in restore, build, and save steps so dependency downloads are stored in the shared workspace.

Compiler build artifacts (`target/`), extracted source (`registry/src/`), installed binaries (`bin/`), and credentials/configuration (`credentials.toml`, `config.toml`) are strictly excluded.

#### JavaScript (pnpm, Bun, Yarn Berry) Details

`pnpm-lock.yaml`, `bun.lock` (preferred over `bun.lockb`) and `yarn.lock` detect the
tool at the repository root or one directory level below. The cache key is the
checksum of `package.json` plus the checksum of the lockfile. None of these
preparers writes project config.

**Build environment:** set these in restore, build, and save steps so downloads land in the shared workspace:
- pnpm: `pnpm_config_store_dir` and `npm_config_store_dir` both set to `/harness/.cache/pnpm`. pnpm 11+ reads only the first and pnpm ≤10 only the second. Keep the path stable across runs, because pnpm rejects a restored `node_modules` built against a different store.
- Bun: `BUN_INSTALL_CACHE_DIR=/harness/node_modules/.cache/bun`. Bun's cache holds unpacked packages under their real file names, so it has to sit under `node_modules`, which repo-wide `eslint .` and `prettier --check .` skip. In any other folder of the checkout, such as `.cache/bun`, those commands lint it. A cache path inside another cached path is archived only once, as part of the parent.
- Yarn Berry: `YARN_ENABLE_GLOBAL_CACHE=false`, so Berry uses its per-project `.yarn/cache`. This overrides `enableGlobalCache: true` in `.yarnrc.yml`, and zero-install repos that commit `.yarn/cache` keep working.

A store path configured in `pnpm-workspace.yaml` (`storeDir`) or `.npmrc` (`store-dir`) is cached too, since pnpm ≤10 lets those override the environment. Plug'n'Play projects have no `node_modules`; that path is skipped.

#### Python Package Manager Details

Every Python tool resolves its cache location from an environment variable in
preference to any config file. When the build already exports that variable the
plugin caches exactly that path and writes no config file, because the tool
would ignore the file anyway. The env var is therefore the reliable way to point
a Python cache somewhere specific:

| Tool | Environment variable |
|------|----------------------|
| Poetry | `POETRY_CACHE_DIR` |
| uv | `UV_CACHE_DIR` |
| Pipenv | `PIPENV_CACHE_DIR` |
| pip | `PIP_CACHE_DIR` |

The config-file fallbacks below apply only when the variable is unset.

**Poetry**: Modifies or creates Poetry's project-local `poetry.toml` file.

```toml
cache-dir = ".cache/poetry"
```

**uv**: Modifies `uv.toml` when it exists; otherwise it adds the setting to
`[tool.uv]` in `pyproject.toml`. If neither file exists, it creates `uv.toml`.
`UV_CACHE_DIR` outranks all three, so when it is set none of them are touched.

```toml
[tool.uv]
cache-dir = ".cache/uv"
```

**Pipenv**: Records the repo-local path in `.env`. Pipenv reads
`PIPENV_CACHE_DIR` at process start and does not re-read `.env` afterwards, so
later install steps must also have `PIPENV_CACHE_DIR=.cache/pipenv` exported for
the `.env` fallback to have any effect.

```dotenv
PIPENV_CACHE_DIR=.cache/pipenv
```

**pip**: Writes `pip.conf` and caches `.cache/pip`. pip never loads a
repository-local config file by itself, so for the fallback to work later
install steps must set `PIP_CONFIG_FILE=pip.conf` or
`PIP_CACHE_DIR=.cache/pip`. Detection files are `requirements.txt`,
`constraints.txt`, and `pyproject.toml` (when no Poetry/uv/Pipenv lock is
present).

```ini
[global]
cache-dir = .cache/pip
```

Only each tool's package-download cache is cached — not the `.venv`/`venv`
directory itself. A venv bakes in absolute interpreter paths (e.g. symlinks
into the base image's system Python), which can go dangling if a later step
or build uses a different image, so it is rebuilt from the warm download
cache on every run instead of being restored directly.

#### Example: Python Project with Poetry

For projects using Poetry (`poetry.lock`), the plugin will:
1. Automatically detect `poetry.lock`
2. Use `POETRY_CACHE_DIR` if the build exports it, otherwise modify
   `poetry.toml` to set Poetry cache to `.cache/poetry`
3. Cache and restore that directory across builds

No explicit mount configuration needed - just add the cache steps to your pipeline.

#### Composer (PHP) Details

Composer manages dependencies for PHP projects. The plugin prioritizes caching
the repository-local `vendor/` directory, which allows `composer install` in the
build container to immediately verify installed dependencies and skip network downloads.

- **Detection**: Automatically detects `composer.lock` (primary) or `composer.json`
  (fallback for libraries that do not commit a lockfile). When `composer.lock` is
  present, it takes precedence and determines the cache key.
- **Vendor Directory**: Defaults to `vendor/` in the project directory. If
  `COMPOSER_VENDOR_DIR` is set or `config.vendor-dir` is configured in `composer.json`,
  that directory is cached instead.
- **Download Cache**: If `COMPOSER_CACHE_DIR`, `COMPOSER_HOME`, or `config.cache-dir` in `composer.json`
  points to a workspace path, the download cache (`$COMPOSER_HOME/cache`) is also cached as an additional directory.
- **Read-Only / Zero Mutation**: The plugin never modifies `composer.json` or writes
  to the repository. Tracked files remain clean for downstream git and release steps.
- **Security**: The global `$COMPOSER_HOME` root directory (which may contain `auth.json`
  with private tokens) is never cached; only the package download cache subfolder is included.

#### .NET (NuGet) Details

`*.csproj`, `*.vbproj` or `*.fsproj` files at the repository root or one
directory level below detect .NET. The cache key is calculated from the
checksum of all of them. The plugin caches the NuGet global packages folder,
chosen in this order:

1. **`NUGET_PACKAGES`**: when set, that path is cached as-is. NuGet gives it
   priority over every `nuget.config`. If it is inside the repository, it is
   added to `.git/info/exclude`.
2. **An existing root `nuget.config`** (any casing: `nuget.config`,
   `NuGet.config`, `NuGet.Config`) that sets `globalPackagesFolder` inside the
   workspace: that folder is cached. The file is never modified.
3. **No root `nuget.config`**: the plugin writes one `nuget.config` at the
   repository root that sets `globalPackagesFolder` to `.nuget/packages`, and
   adds `/nuget.config` and `/.nuget/` to `.git/info/exclude`. NuGet reads it
   from every project by walking up the directory tree.

.NET caching is skipped, with a warning, when the root `nuget.config` sets
`globalPackagesFolder` outside the workspace, does not set it, or cannot be
parsed. Set `NUGET_PACKAGES=/harness/.nuget/packages` (or
`<workspace>/.nuget/packages` on non-containerized runners) as a stage variable
to cache NuGet packages in that case.

No `nuget.config` is written into project directories: the Web and Blazor SDKs
publish `*.config` files, and two of them in one publish output fail with
`NETSDK1152`.

## Example Usage of drone-cache

The following example configuration file (`.drone.yml`) shows the most common use of drone-cache.

[//]: # (TODO: Move to a dedicated directory in docs, per backend!)
### Simple (with AWS S3 backend)

```yaml
kind: pipeline
name: default

steps:
  - name: restore-cache
    image: meltwater/drone-cache
    environment:
      AWS_ACCESS_KEY_ID:
        from_secret: aws_access_key_id
      AWS_SECRET_ACCESS_KEY:
        from_secret: aws_secret_access_key
    pull: true
    settings:
      restore: true
      cache_key: {{ .Commit.Branch }}-{{ checksum "go.mod" }} # default if ommitted is {{ .Commit.Branch }}
      bucket: drone-cache-bucket
      region: eu-west-1
      mount:
        - 'vendor'

  - name: build
    image: golang:1.22.4-alpine3.19
    pull: true
    commands:
      - apk add --update make git
      - make drone-cache

  - name: rebuild-cache
    image: meltwater/drone-cache
    pull: true
    environment:
      AWS_ACCESS_KEY_ID:
        from_secret: aws_access_key_id
      AWS_SECRET_ACCESS_KEY:
        from_secret: aws_secret_access_key
    settings:
      rebuild: true
      cache_key: {{ .Commit.Branch }}-{{ checksum "go.mod" }} # default if ommitted is {{ .Commit.Branch }}
      bucket: drone-cache-bucket
      region: eu-west-1
      mount:
        - 'vendor'

```

### More Examples

- examples for Drone, see [docs/examples/drone-1.0.md](docs/examples/drone.md)

## Usage

### Using executable (with CLI args)

[embedmd]:# (tmp/help.txt)
```txt
NAME:
   Drone cache plugin - Drone cache plugin

USAGE:
   drone-cache [global options] command [command options] [arguments...]

VERSION:
   v1.1.0

COMMANDS:
   help, h  Shows a list of commands or help for one command

GLOBAL OPTIONS:
   --log.level value                     log filtering level. ('error', 'warn', 'info', 'debug') (default: "info") [$PLUGIN_LOG_LEVEL, $LOG_LEVEL]
   --log.format value                    log format to use. ('logfmt', 'json') (default: "logfmt") [$PLUGIN_LOG_FORMAT, $LOG_FORMAT]
   --repo.fullname value                 repository full name [$DRONE_REPO]
   --repo.namespace value                repository namespace [$DRONE_REPO_NAMESPACE]
   --repo.owner value                    repository owner (for Drone version < 1.0) [$DRONE_REPO_OWNER]
   --repo.name value                     repository name [$DRONE_REPO_NAME]
   --repo.link value                     repository link [$DRONE_REPO_LINK]
   --repo.avatar value                   repository avatar [$DRONE_REPO_AVATAR]
   --repo.branch value                   repository default branch [$DRONE_REPO_BRANCH]
   --repo.private                        repository is private (default: false) [$DRONE_REPO_PRIVATE]
   --repo.trusted                        repository is trusted (default: false) [$DRONE_REPO_TRUSTED]
   --remote.url value                    git remote url [$DRONE_REMOTE_URL]
   --commit.sha value                    git commit sha [$DRONE_COMMIT_SHA]
   --commit.ref value                    git commit ref (default: "refs/heads/master") [$DRONE_COMMIT_REF]
   --commit.branch value                 git commit branch (default: "master") [$DRONE_COMMIT_BRANCH]
   --commit.message value                git commit message [$DRONE_COMMIT_MESSAGE]
   --commit.link value                   git commit link [$DRONE_COMMIT_LINK]
   --commit.author.name value            git author name [$DRONE_COMMIT_AUTHOR]
   --commit.author.email value           git author email [$DRONE_COMMIT_AUTHOR_EMAIL]
   --commit.author.avatar value          git author avatar [$DRONE_COMMIT_AUTHOR_AVATAR]
   --build.event value                   build event (default: "push") [$DRONE_BUILD_EVENT]
   --build.number value                  build number (default: 0) [$DRONE_BUILD_NUMBER]
   --build.created value                 build created (default: 0) [$DRONE_BUILD_CREATED]
   --build.started value                 build started (default: 0) [$DRONE_BUILD_STARTED]
   --build.finished value                build finished (default: 0) [$DRONE_BUILD_FINISHED]
   --build.status value                  build status (default: "success") [$DRONE_BUILD_STATUS]
   --build.link value                    build link [$DRONE_BUILD_LINK]
   --build.deploy value                  build deployment target [$DRONE_DEPLOY_TO]
   --yaml.verified                       build yaml is verified (default: false) [$DRONE_YAML_VERIFIED]
   --yaml.signed                         build yaml is signed (default: false) [$DRONE_YAML_SIGNED]
   --prev.build.number value             previous build number (default: 0) [$DRONE_PREV_BUILD_NUMBER]
   --prev.build.status value             previous build status [$DRONE_PREV_BUILD_STATUS]
   --prev.commit.sha value               previous build sha [$DRONE_PREV_COMMIT_SHA]
   --backend value                       cache backend to use in plugin (s3, filesystem, sftp, azure, gcs) (default: "s3") [$PLUGIN_BACKEND]
   --mount value                         cache directories, an array of folders to cache [$PLUGIN_MOUNT]
   --rebuild                             rebuild the cache directories (default: false) [$PLUGIN_REBUILD]
   --restore                             restore the cache directories (default: false) [$PLUGIN_RESTORE]
   --cache-key value                     cache key to use for the cache directories [$PLUGIN_CACHE_KEY]
   --remote-root value                   remote root directory to contain all the cache files created (default repo.name) [$PLUGIN_REMOTE_ROOT]
   --local-root value                    local root directory to base given mount paths (default pwd [present working directory]) [$PLUGIN_LOCAL_ROOT]
   --override                            override even if cache key already exists in backend (default: true) [$PLUGIN_OVERRIDE]
   --archive-format value                archive format to use to store the cache directories (tar, gzip, zstd) (default: "tar") [$PLUGIN_ARCHIVE_FORMAT]
   --compression-level value             compression level to use for gzip/zstd compression when archive-format specified as gzip/zstd
                                             (check https://godoc.org/compress/flate#pkg-constants for available options for gzip
                                             and https://pkg.go.dev/github.com/klauspost/compress/zstd#EncoderLevelFromZstd for zstd) (default: -1)
   --skip-symlinks                       skip symbolic links in archive (default: false) [$PLUGIN_SKIP_SYMLINKS, $SKIP_SYMLINKS]
   --preserve-metadata                   preserve file metadata (mode, ownership, timestamps) (default: false) [$PLUGIN_PRESERVE_METADATA]
   --debug                               debug (default: false) [$PLUGIN_DEBUG, $DEBUG]
   --backend.operation-timeout value     timeout value to use for each storage operations (default: 3m0s) [$PLUGIN_BACKEND_OPERATION_TIMEOUT, $BACKEND_OPERATION_TIMEOUT]
   --endpoint value                      endpoint for the s3/cloud storage connection [$PLUGIN_ENDPOINT, $S3_ENDPOINT, $GCS_ENDPOINT]
   --bucket value                        AWS bucket name [$PLUGIN_BUCKET, $S3_BUCKET, $GCS_BUCKET]
   --filesystem.cache-root value         local filesystem root directory for the filesystem cache (default: "/tmp/cache") [$PLUGIN_FILESYSTEM_CACHE_ROOT, $FILESYSTEM_CACHE_ROOT]
   --access-key value                    AWS access key [$PLUGIN_ACCESS_KEY, $AWS_ACCESS_KEY_ID, $CACHE_AWS_ACCESS_KEY_ID]
   --secret-key value                    AWS secret key [$PLUGIN_SECRET_KEY, $AWS_SECRET_ACCESS_KEY, $CACHE_AWS_SECRET_ACCESS_KEY]
   --region value                        AWS bucket region. (us-east-1, eu-west-1, ...) [$PLUGIN_REGION, $S3_REGION]
   --path-style                          AWS path style to use for bucket paths. (true for minio, false for aws) (default: false) [$PLUGIN_PATH_STYLE, $AWS_PLUGIN_PATH_STYLE]
   --acl value                           upload files with acl (private, public-read, ...) [$PLUGIN_ACL, $AWS_ACL]
   --encryption value                    server-side encryption algorithm, defaults to none. (AES256, aws:kms) [$PLUGIN_ENCRYPTION, $AWS_ENCRYPTION]
   --sts-endpoint value                  Custom STS endpoint for IAM role assumption [$PLUGIN_STS_ENDPOINT, $AWS_STS_ENDPOINT]
   --role-arn value                      AWS IAM role ARN to assume [$PLUGIN_ASSUME_ROLE_ARN, $AWS_ASSUME_ROLE_ARN]
   --gcs.api-key value                   Google service account API key [$PLUGIN_API_KEY, $GCP_API_KEY]
   --gcs.json-key value                  Google service account JSON key [$PLUGIN_JSON_KEY, $GCS_CACHE_JSON_KEY]
   --gcs.acl value                       upload files with acl (private, public-read, ...) (default: "private") [$PLUGIN_GCS_ACL, $GCS_ACL]
   --gcs.encryption-key value            server-side encryption key, must be a 32-byte AES-256 key, defaults to none
                                             (See https://cloud.google.com/storage/docs/encryption for details.) [$PLUGIN_GCS_ENCRYPTION_KEY, $GCS_ENCRYPTION_KEY]
   --azure.account-name value            Azure Blob Storage Account Name [$PLUGIN_ACCOUNT_NAME, $AZURE_ACCOUNT_NAME]
   --azure.account-key value             Azure Blob Storage Account Key [$PLUGIN_ACCOUNT_KEY, $AZURE_ACCOUNT_KEY]
   --azure.container-name value          Azure Blob Storage container name [$PLUGIN_CONTAINER, $AZURE_CONTAINER_NAME]
   --azure.blob-storage-url value        Azure Blob Storage URL (default: "blob.core.windows.net") [$AZURE_BLOB_STORAGE_URL]
   --azure.blob-max-retry-requets value  Azure Blob Storage Max Retry Requests (default: 4) [$AZURE_BLOB_MAX_RETRY_REQUESTS]
   --sftp.cache-root value               sftp root directory [$SFTP_CACHE_ROOT]
   --sftp.username value                 sftp username [$PLUGIN_USERNAME, $SFTP_USERNAME]
   --sftp.password value                 sftp password [$PLUGIN_PASSWORD, $SFTP_PASSWORD]
   --sftp.public-key-file value          sftp public key file path [$PLUGIN_PUBLIC_KEY_FILE, $SFTP_PUBLIC_KEY_FILE]
   --sftp.auth-method value              sftp auth method, defaults to none. (PASSWORD, PUBLIC_KEY_FILE) [$SFTP_AUTH_METHOD]
   --sftp.host value                     sftp host [$SFTP_HOST]
   --sftp.port value                     sftp port [$SFTP_PORT]
   --help, -h                            show help (default: false)
   --version, -v                         print the version (default: false)
```

### Using Docker (with Environment variables)

```bash
$ docker run --rm \
      -v "$(pwd)":/app \
      -e DRONE_REPO=octocat/hello-world \
      -e DRONE_REPO_BRANCH=master \
      -e DRONE_COMMIT_BRANCH=master \
      -e PLUGIN_MOUNT=/app/node_modules \
      -e PLUGIN_RESTORE=false \
      -e PLUGIN_REBUILD=true \
      -e PLUGIN_BUCKET=<bucket> \
      -e AWS_ACCESS_KEY_ID=<token> \
      -e AWS_SECRET_ACCESS_KEY=<secret> \
      meltwater/drone-cache
```

## Building the Docker image

The images are built from the Dockerfiles in `docker/` (one per OS and architecture). Each Dockerfile copies a prebuilt
binary from `release/<os>/<arch>/drone-cache`, so build the binary for the target platform first, then the image.
`--platform` makes Docker pull and tag the image for that platform even when you build on a different machine, for
example an Apple Silicon Mac building a Linux amd64 image.

Linux amd64 example (run from the repository root):

```bash
IMAGE=registry.example.com/drone-cache:dev

# 1. Build the static binary for linux/amd64
mkdir -p release/linux/amd64
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags '-s -w' -o release/linux/amd64/drone-cache .

# 2. Build the image for linux/amd64
docker build --platform linux/amd64 -f docker/Dockerfile.linux.amd64 -t "$IMAGE" .

# 3. Check the platform of the image, then push it
docker image inspect "$IMAGE" --format '{{.Os}}/{{.Architecture}}'
docker push "$IMAGE"
```

For another platform, change `GOARCH`, the `release/` path, the `--platform` value and the Dockerfile together:

| Platform | `GOOS`/`GOARCH` | Binary path | `--platform` | Dockerfile |
|----------|-----------------|-------------|--------------|------------|
| Linux amd64 | `linux`/`amd64` | `release/linux/amd64/drone-cache` | `linux/amd64` | `docker/Dockerfile.linux.amd64` |
| Linux arm64 | `linux`/`arm64` | `release/linux/arm64/drone-cache` | `linux/arm64` | `docker/Dockerfile.linux.arm64` |

The rootless variants (`Dockerfile.rootless.linux.*`) and the Windows Dockerfiles follow the same pattern. Windows images
must be built on a Windows host.

Note: `make container` is outdated (it expects a `Dockerfile` in the repository root), so use the commands above.

## Development

[embedmd]:# (tmp/make_help.txt)
```txt
Usage:
  make <target>

Targets:
  setup          	  Setups dev environment
  drone-cache    	  Runs drone-cache target
  clean          	  Cleans build resourcess
  docs           	  Generates docs
  generate       	  Generate documentation, website and yaml files,
  vendor         	  Updates vendored copy of dependencies
  compress       	  Creates compressed binary
  container      	  Builds drone-cache docker image with latest tag
  container-push 	  Pushes latest $(CONTAINER_REPO) image to repository
  test           	  Runs tests
  test-integration	  Runs integration tests
  test-unit      	  Runs unit tests
  lint           	  Runs golangci-lint analysis
  fix            	  Runs golangci-lint fix
  format         	  Runs gofmt
  help           	  Shows this help message
```

## Configuration Variables for Secondary Role Assumption with External ID

The following environment variables enable the plugin to assume a secondary IAM role using IRSA, with an External ID if required by the role’s trust policy.

### Variables

#### `PLUGIN_USER_ROLE_ARN`

- **Type**: String
- **Required**: No
- **Description**: Specifies the secondary IAM role to be assumed by the plugin, allowing it to inherit permissions associated with this role and access specific AWS resources.

#### `PLUGIN_USER_ROLE_EXTERNAL_ID`

- **Type**: String
- **Required**: No
- **Description**: Provide the External ID necessary for the role assumption process if the secondary role’s trust policy mandates it. This is often required for added security, ensuring that only authorized entities assume the role.

### Usage Notes

- If the role secondary role (`PLUGIN_USER_ROLE_ARN`) requires an External ID then pass it through `PLUGIN_USER_ROLE_EXTERNAL_ID`.

## Releases

Release management handled by the CI pipeline. When you create a tag on `master` branch, CI handles the rest.

You can find released artifacts (binaries, code, archives) under [releases](https://github.com/meltwater/drone-cache/releases).

You can find released images at [DockerHub](https://hub.docker.com/r/meltwater/drone-cache/tags).

**PLEASE DO NOT INTRODUCE BREAKING CHANGES**

> Keep in mind that users usually use the image tagged with `latest` in their pipeline, please make sure you do not interfere with their working workflow. Latest stable releases will be tagged with the `latest`.

## Versioning

`drone-cache` uses [SemVer](http://semver.org/) for versioning. For the versions available, see the [tags on this repository](https://github.com/meltwater/drone-cache/tags).

As the versioning scheme dictates, `drone-cache` respects _backward compatibility_ within the major versions. However, the project only offers guarantees regarding the command-line interface (flags and environment variables). **Any exported public package can change its API.**

## Authors and Acknowledgement

See the list of [all contributors](https://github.com/meltwater/drone-cache/graphs/contributors).

- [@dim](https://github.com/dim) - Thanks for [original work](https://github.com/bsm/drone-s3-cache)!
- [@AdamGlazerMW](https://github.com/AdamGlazerMW) - Special thanks to Adam for the amazing artwork!

### Inspiration

- [github.com/bsm/drone-s3-cache](https://github.com/bsm/drone-s3-cache) (original work)
- [github.com/Drillster/drone-volume-cache](https://github.com/Drillster/drone-volume-cache)
- [github.com/drone/drone-cache-lib](https://github.com/drone/drone-cache-lib)

## Contributing

Please read [CONTRIBUTING.md](CONTRIBUTING.md) to understand how to submit pull requests to us, and also see our [code of conduct](CODE_OF_CONDUCT.md).

## Future work

All ideas for new features and bug reports will be kept in [github.com/meltwater/drone-cache/issues](https://github.com/meltwater/drone-cache/issues).

One bigger area of future investment is to add a couple of [new storage backends](https://github.com/meltwater/drone-cache/labels/storage-backend) for caching the workspace files.

## License and Copyright

This project is licensed under the [Apache License 2.0](LICENSE).
.