// Package plugin for caching directories using given backends
package plugin

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/meltwater/drone-cache/internal/plugin/autodetect"

	"github.com/meltwater/drone-cache/archive"
	"github.com/meltwater/drone-cache/cache"
	"github.com/meltwater/drone-cache/internal/metadata"
	"github.com/meltwater/drone-cache/key"
	keygen "github.com/meltwater/drone-cache/key/generator"
	"github.com/meltwater/drone-cache/storage"
	"github.com/meltwater/drone-cache/storage/backend"

	"github.com/go-kit/log"
	"github.com/go-kit/log/level"
)

// Error recognized error from plugin.
type Error string

// Error is a sentinel plugin error.
func (e Error) Error() string { return string(e) }

// Unwrap unwraps underlying error.
func (e Error) Unwrap() error { return e }

// Plugin stores metadata about current plugin.
type Plugin struct {
	logger log.Logger

	Metadata metadata.Metadata
	Config   Config
}

// New creates a new plugin.
func New(logger log.Logger) *Plugin {
	return &Plugin{logger: logger}
}

// Exec entry point of Plugin, where the magic happens.
func (p *Plugin) Exec() error { // nolint:funlen
	cfg := p.Config

	// 1. Check parameters
	if cfg.Debug {
		level.Debug(p.logger).Log("msg", "DEBUG MODE enabled!")

		for _, pair := range os.Environ() {
			level.Debug(p.logger).Log("var", pair)
		}

		level.Debug(p.logger).Log("msg", "plugin initialized wth config", "config", fmt.Sprintf("%#v", p.Config))
		level.Debug(p.logger).Log("msg", "plugin initialized with metadata", "metadata", fmt.Sprintf("%#v", p.Metadata))
	}

	// FLUSH

	if cfg.Rebuild && cfg.Restore {
		return errors.New("rebuild and restore are mutually exclusive, please set only one of them")
	}

	var localRoot string
	if p.Config.LocalRoot != "" {
		localRoot = filepath.Clean(p.Config.LocalRoot)
	} else {
		workspace, err := os.Getwd()
		if err != nil {
			return fmt.Errorf("get working directory, %w", err)
		}

		localRoot = workspace
	}

	var options []cache.Option
	// Removing below namespace from cache path so that saved cache path is same for PR and manual runs.
	// if p.Config.RemoteRoot != "" {
	// 	options = append(options, cache.WithNamespace(p.Config.RemoteRoot))
	// } else {
	// 	options = append(options, cache.WithNamespace(p.Metadata.Repo.Name))
	// }

	var generator key.Generator
	var fallbackPlanUsed bool

	switch {
	case cfg.AutoDetect:
		{
			var toolDetected bool
			pathOverridden := len(p.Config.Mount) > 0
			keyOverriden := cfg.CacheKeyTemplate != ""

			var fallbackPlan autodetect.AutoDetectPlan
			var fallbackPlanFound bool
			if cfg.Rebuild && !pathOverridden && !keyOverriden &&
				strings.TrimSpace(os.Getenv("HARNESS_TMP_PATH")) != "" {
				var err error
				fallbackPlan, fallbackPlanFound, err = autodetect.ReadAutoDetectPlan()
				if err != nil {
					level.Warn(p.logger).Log(
						"msg", "could not read package.json cache plan; using current workspace state",
						"err", err,
					)
					_ = autodetect.RemoveAutoDetectPlan()
					fallbackPlanFound = false
				}
			}

			var dirs, buildTools []string
			var cacheKey string
			var err error
			if fallbackPlanFound {
				dirs, buildTools, cacheKey, err =
					autodetect.DetectDirectoriesToCacheWithNpmPackageJSON(pathOverridden)
			} else {
				dirs, buildTools, cacheKey, err =
					autodetect.DetectDirectoriesToCache(pathOverridden)
			}
			if err != nil {
				return fmt.Errorf("autodetect enabled but failed to detect, falling back to default, %w", err)
			}
			if len(buildTools) > 0 {
				toolDetected = true
				p.logger.Log("msg", "build tools detected: "+strings.Join(buildTools, ", ")) //nolint: errcheck
				if slices.Contains(buildTools, "cargo") && strings.TrimSpace(os.Getenv("CARGO_HOME")) == "" {
					level.Warn(p.logger).Log( //nolint: errcheck
						"msg", "CARGO_HOME environment variable is not set; Cargo defaults to ~/.cargo while cache is configured for <workspace>/.cache/cargo. Set CARGO_HOME to a workspace path (e.g. /harness/.cache/cargo) across all steps to avoid cache misses in build steps",
					)
				}
				warnCacheEnv(p.logger, buildTools)
			} else if pathOverridden {
				p.logger.Log("msg", "using provided cache path") //nolint: errcheck
			} else {
				p.logger.Log("msg", "no supported build tool detected") //nolint: errcheck
			}
			if cfg.CacheKeyTemplate != "" {
				cacheKey = cfg.CacheKeyTemplate
			} else if cacheKey == "" {
				cacheKey = "default"
			}

			if !keyOverriden && !pathOverridden {
				if cfg.Restore && toolDetected {
					fallbackDetected, err := autodetect.NpmPackageJSONFallbackDetected()
					if err != nil {
						return fmt.Errorf("identify package.json cache fallback, %w", err)
					}
					if fallbackDetected {
						plan := autodetect.AutoDetectPlan{
							Key:     cacheKey,
							PathIDs: autodetect.PathIdentities(dirs),
						}
						if err := autodetect.WriteAutoDetectPlan(plan); err != nil {
							level.Warn(p.logger).Log(
								"msg", "could not record package.json cache plan",
								"err", err,
							)
						}
					}
				}

				if cfg.Rebuild && fallbackPlanFound {
					cacheKey = fallbackPlan.Key
					dirs = autodetect.FilterPathsForPlan(dirs, fallbackPlan.PathIDs)
					toolDetected = true
					fallbackPlanUsed = true
				}
			}

			if !pathOverridden {
				p.Config.Mount = dirs
				options = append(options, cache.WithGracefulDetect(true))
			} else {
				options = append(options, cache.WithGracefulDetect(false))
			}

			/*
				Tool Detected    Key Override    Path Override    Key Used      Path Used
				---------------------------------------------------------------
				Yes              Yes             Yes              user key      user path
				Yes              Yes             No               user key      auto path
				Yes              No              Yes              do nothing    do nothing
				Yes              No              No               auto key      auto path
				No               Yes             Yes              user key      user path
				No               Yes             No               do nothing    do nothing
				No               No              Yes              do nothing    do nothing
				No               No              No               do nothing    do nothing
			*/
			if cfg.AutoDetectEarlyExit {
				if pathOverridden && !keyOverriden {
					p.logger.Log("msg", "A key must be provided if any custom paths are used. Skipping cache")
				}
			}

			if !toolDetected {
				if !keyOverriden && !pathOverridden {
					// log message and end step
					p.logger.Log("msg", "no build tool detected. Please provide custom key and path to use cache")
					return nil
				}
			}

			keyTemplate := cfg.AccountID + "/" + cacheKey
			level.Info(p.logger).Log("msg", "resolved cache key template", "key", keyTemplate, "source", "auto-detect")
			generator = keygen.NewMetadata(p.logger, keyTemplate, p.Metadata)
			if err := generator.Check(); err != nil {
				level.Error(p.logger).Log("msg", "failed to parse cache key template", "key", keyTemplate, "source", "auto-detect", "err", err)
				return fmt.Errorf("parse failed, falling back to default, %w", err)
			}

			options = append(options, cache.WithFallbackGenerator(keygen.NewHash(cfg.AccountID+p.Metadata.Commit.Branch)))
		}
	case cfg.CacheKeyTemplate != "":
		level.Info(p.logger).Log("msg", "resolved cache key template", "key", cfg.CacheKeyTemplate, "source", "custom")
		generator = keygen.NewMetadata(p.logger, cfg.CacheKeyTemplate, p.Metadata)
		if err := generator.Check(); err != nil {
			level.Error(p.logger).Log("msg", "failed to parse cache key template", "key", cfg.CacheKeyTemplate, "source", "custom", "err", err)
			return fmt.Errorf("parse failed, falling back to default, %w", err)
		}

		options = append(options, cache.WithFallbackGenerator(keygen.NewHash(p.Metadata.Commit.Branch)))
	default:
		{
			level.Info(p.logger).Log("msg", "resolved cache key template", "key", p.Metadata.Commit.Branch, "source", "branch-hash")
			generator = keygen.NewHash(p.Metadata.Commit.Branch)
			options = append(options, cache.WithFallbackGenerator(keygen.NewStatic(p.Metadata.Commit.Branch)))
		}
	}

	options = append(options, cache.WithOverride(p.Config.Override),
		cache.WithFailRestoreIfKeyNotPresent(p.Config.FailRestoreIfKeyNotPresent),
		cache.WithIgnoreMissingPaths(p.Config.IgnoreMissingPaths),
		cache.WithEnableCacheKeySeparator(p.Config.EnableCacheKeySeparator),
		cache.WithStrictKeyMatching(p.Config.StrictKeyMatching))

	// Thread cache type from Harness backend config to cache layer to decide unified vs legacy behavior
	if cfg.Backend == backend.Harness {
		options = append(options, cache.WithCacheType(cfg.Harness.CacheType))
	}

	// 2. Initialize storage backend.
	b, err := backend.FromConfig(p.logger, cfg.Backend, backend.Config{
		Debug:      cfg.Debug,
		Azure:      cfg.Azure,
		FileSystem: cfg.FileSystem,
		GCS:        cfg.GCS,
		S3:         cfg.S3,
		SFTP:       cfg.SFTP,
		Harness:    cfg.Harness,
	})
	if err != nil {
		return fmt.Errorf("initialize backend <%s>, %w", cfg.Backend, err)
	}

	// 3. Initialize cache.
	c := cache.New(p.logger,
		storage.New(p.logger, b, cfg.StorageOperationTimeout),
		archive.FromFormat(p.logger, localRoot, cfg.ArchiveFormat,
			archive.WithSkipSymlinks(cfg.SkipSymlinks),
			archive.WithCompressionLevel(cfg.CompressionLevel),
			archive.WithPreserveMetadata(cfg.PreserveMetadata && (cfg.Backend == backend.S3 || cfg.Backend == backend.GCS || cfg.Backend == backend.Azure)),
		),
		generator,
		cfg.Backend,
		cfg.AccountID,
		options...,
	)

	// 4. Expand the mount paths.
	p.Config.Mount = expandConfigPath(p.Config.Mount)

	// 5. Select mode
	if cfg.Rebuild {
		if err := c.Rebuild(p.Config.Mount); err != nil {
			level.Error(p.logger).Log("msg", "cache save step failed", "err", err)
			return Error(fmt.Sprintf("[IMPORTANT] build cache, %+v\n", err))
		}
		if fallbackPlanUsed {
			if err := autodetect.RemoveAutoDetectPlan(); err != nil {
				level.Warn(p.logger).Log("msg", "could not remove consumed package.json cache plan", "err", err)
			}
		}
	}

	if cfg.Restore {
		if err := c.Restore(p.Config.Mount, p.Config.MetricsFile); err != nil {
			level.Error(p.logger).Log("msg", "cache restore step failed", "err", err)
			return Error(fmt.Sprintf("[IMPORTANT] restore cache, %+v\n", err))
		}
	}

	// FLUSH

	return nil
}
