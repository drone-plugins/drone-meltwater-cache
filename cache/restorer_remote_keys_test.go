package cache

import (
	"errors"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/go-kit/log"
	"github.com/meltwater/drone-cache/key/generator"
	"github.com/meltwater/drone-cache/storage/common"
)

func TestRestoreDiscoversForwardSlashKeysOnWindows(t *testing.T) {
	for _, tc := range []struct {
		name      string
		namespace string
		validKey  string
		collision string
	}{
		{
			name:      "without namespace",
			validKey:  "cache-gzip/src/main/java",
			collision: "cache-gzip-1/should/not/restore",
		},
		{
			name:      "with namespace",
			namespace: "repo",
			validKey:  "repo/cache-gzip/src/main/java",
			collision: "repo/cache-gzip-1/should/not/restore",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			storage := &MockStorage{
				ListFunc: func(prefix string) ([]common.FileEntry, error) {
					if strings.Contains(prefix, `\`) {
						return nil, nil
					}
					return []common.FileEntry{{Path: tc.validKey}, {Path: tc.collision}}, nil
				},
			}
			archive := &MockArchive{
				ExtractFunc: func(_ string, r io.Reader) (int64, error) {
					return io.Copy(io.Discard, r)
				},
			}
			r := restorer{
				logger:            log.NewNopLogger(),
				a:                 archive,
				s:                 storage,
				g:                 generator.NewStatic("cache-gzip"),
				namespace:         tc.namespace,
				strictKeyMatching: true,
				windows:           true,
			}

			if err := r.Restore(nil, ""); err != nil {
				t.Fatalf("Restore returned an error: %v", err)
			}

			if len(archive.ExtractCalls) != 1 {
				t.Fatalf("expected one extracted directory, got %d", len(archive.ExtractCalls))
			}
			wantDst := filepath.Join("src", "main", "java")
			if archive.ExtractCalls[0].Dst != wantDst {
				t.Errorf("extract destination = %q, want %q", archive.ExtractCalls[0].Dst, wantDst)
			}
			if len(storage.GetCalls) != 1 || storage.GetCalls[0] != tc.validKey {
				t.Errorf("downloaded keys = %v, want [%s]", storage.GetCalls, tc.validKey)
			}
		})
	}
}

func TestRestoreDiscoversLegacyBackslashKeysOnWindows(t *testing.T) {
	var listPrefixes []string
	storage := &MockStorage{
		ListFunc: func(prefix string) ([]common.FileEntry, error) {
			listPrefixes = append(listPrefixes, prefix)
			if prefix == `repo\cache-gzip` {
				return []common.FileEntry{{Path: `repo\cache-gzip\src\main\java`}}, nil
			}
			return nil, nil
		},
	}
	archive := &MockArchive{
		ExtractFunc: func(_ string, r io.Reader) (int64, error) {
			return io.Copy(io.Discard, r)
		},
	}
	r := restorer{
		logger:            log.NewNopLogger(),
		a:                 archive,
		s:                 storage,
		g:                 generator.NewStatic("cache-gzip"),
		namespace:         "repo",
		strictKeyMatching: true,
		windows:           true,
	}

	if err := r.Restore(nil, ""); err != nil {
		t.Fatalf("Restore returned an error: %v", err)
	}

	if len(archive.ExtractCalls) != 1 {
		t.Fatalf("expected one extracted directory, got %d; list prefixes = %v", len(archive.ExtractCalls), listPrefixes)
	}
	wantDst := filepath.Join("src", "main", "java")
	if archive.ExtractCalls[0].Dst != wantDst {
		t.Errorf("extract destination = %q, want %q", archive.ExtractCalls[0].Dst, wantDst)
	}
	if len(storage.GetCalls) != 1 || storage.GetCalls[0] != `repo\cache-gzip\src\main\java` {
		t.Errorf(`downloaded keys = %v, want [repo\cache-gzip\src\main\java]`, storage.GetCalls)
	}
	if len(listPrefixes) != 2 || listPrefixes[0] != "repo/cache-gzip" || listPrefixes[1] != `repo\cache-gzip` {
		t.Errorf("list prefixes = %v, want [repo/cache-gzip repo\\cache-gzip]", listPrefixes)
	}
}

func TestRestoreDiscoversMixedWindowsKeyFormats(t *testing.T) {
	storage := &MockStorage{
		ListFunc: func(prefix string) ([]common.FileEntry, error) {
			if prefix == "repo/cache-gzip" {
				return []common.FileEntry{{Path: "repo/cache-gzip/src/main/java"}}, nil
			}
			return []common.FileEntry{
				{Path: "repo/cache-gzip/src/main/java"},
				{Path: `repo\cache-gzip\vendor\modules`},
			}, nil
		},
	}
	archive := &MockArchive{
		ExtractFunc: func(_ string, r io.Reader) (int64, error) {
			return io.Copy(io.Discard, r)
		},
	}
	r := restorer{
		logger:            log.NewNopLogger(),
		a:                 archive,
		s:                 storage,
		g:                 generator.NewStatic("cache-gzip"),
		namespace:         "repo",
		strictKeyMatching: true,
		windows:           true,
	}

	if err := r.Restore(nil, ""); err != nil {
		t.Fatalf("Restore returned an error: %v", err)
	}

	if len(archive.ExtractCalls) != 2 {
		t.Fatalf("expected two extracted directories, got %d", len(archive.ExtractCalls))
	}
	gotKeys := make(map[string]bool)
	for _, key := range storage.GetCalls {
		gotKeys[key] = true
	}
	for _, key := range []string{"repo/cache-gzip/src/main/java", `repo\cache-gzip\vendor\modules`} {
		if !gotKeys[key] {
			t.Errorf("downloaded keys = %v, missing %q", storage.GetCalls, key)
		}
	}
	if len(storage.GetCalls) != 2 {
		t.Errorf("downloaded keys = %v, want two distinct objects", storage.GetCalls)
	}
}

func TestRestoreDiscoversKeysWithCacheKeySeparator(t *testing.T) {
	for _, tc := range []struct {
		name           string
		objectKey      string
		matchingPrefix string
	}{
		{name: "canonical", objectKey: "repo/cache-gzip/src/main/java", matchingPrefix: "repo/cache-gzip/"},
		{name: "legacy", objectKey: `repo\cache-gzip\src\main\java`, matchingPrefix: `repo\cache-gzip\`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var listPrefixes []string
			storage := &MockStorage{
				ListFunc: func(prefix string) ([]common.FileEntry, error) {
					listPrefixes = append(listPrefixes, prefix)
					if prefix == tc.matchingPrefix {
						return []common.FileEntry{{Path: tc.objectKey}}, nil
					}
					return nil, nil
				},
			}
			archive := &MockArchive{
				ExtractFunc: func(_ string, r io.Reader) (int64, error) {
					return io.Copy(io.Discard, r)
				},
			}
			r := restorer{
				logger:                  log.NewNopLogger(),
				a:                       archive,
				s:                       storage,
				g:                       generator.NewStatic("cache-gzip"),
				namespace:               "repo",
				enableCacheKeySeparator: true,
				strictKeyMatching:       true,
				windows:                 true,
			}

			if err := r.Restore(nil, ""); err != nil {
				t.Fatalf("Restore returned an error: %v", err)
			}

			wantDst := filepath.Join("src", "main", "java")
			if len(archive.ExtractCalls) != 1 || archive.ExtractCalls[0].Dst != wantDst {
				t.Fatalf("extract calls = %v, want one call for %q", archive.ExtractCalls, wantDst)
			}
			if len(storage.GetCalls) != 1 || storage.GetCalls[0] != tc.objectKey {
				t.Errorf("downloaded keys = %v, want [%s]", storage.GetCalls, tc.objectKey)
			}
			if len(listPrefixes) != 2 || listPrefixes[0] != "repo/cache-gzip/" || listPrefixes[1] != `repo\cache-gzip\` {
				t.Errorf("list prefixes = %v, want canonical and legacy prefixes with trailing separators", listPrefixes)
			}
		})
	}
}

func TestRestorePrefersCanonicalKeyWhenLegacyAlsoExists(t *testing.T) {
	storage := &MockStorage{
		ListFunc: func(prefix string) ([]common.FileEntry, error) {
			switch prefix {
			case "repo/cache-gzip":
				return []common.FileEntry{{Path: "repo/cache-gzip/src/main/java"}}, nil
			case `repo\cache-gzip`:
				return []common.FileEntry{{Path: `repo\cache-gzip\src\main\java`}}, nil
			default:
				return nil, nil
			}
		},
	}
	archive := &MockArchive{
		ExtractFunc: func(_ string, r io.Reader) (int64, error) {
			return io.Copy(io.Discard, r)
		},
	}
	r := restorer{
		logger:            log.NewNopLogger(),
		a:                 archive,
		s:                 storage,
		g:                 generator.NewStatic("cache-gzip"),
		namespace:         "repo",
		strictKeyMatching: true,
		windows:           true,
	}

	if err := r.Restore(nil, ""); err != nil {
		t.Fatalf("Restore returned an error: %v", err)
	}

	if len(archive.ExtractCalls) != 1 {
		t.Fatalf("expected one extracted directory, got %d", len(archive.ExtractCalls))
	}
	if len(storage.GetCalls) != 1 || storage.GetCalls[0] != "repo/cache-gzip/src/main/java" {
		t.Errorf("downloaded keys = %v, want only [repo/cache-gzip/src/main/java]", storage.GetCalls)
	}
}

func TestRestorePrefersCanonicalKeyRegardlessOfListOrder(t *testing.T) {
	const (
		cacheKey           = "harness-cache-gzip-windows"
		canonicalFileKey   = cacheKey + "/C:/harness/cache_gzip.txt"
		legacyFileKey      = `harness-cache-gzip-windows\C:\harness\cache_gzip.txt`
		canonicalNestedKey = cacheKey + "/C:/harness/nested_dir"
		legacyNestedKey    = `harness-cache-gzip-windows\C:\harness\nested_dir`
	)
	contentByKey := map[string]string{
		canonicalFileKey:   "new-file",
		legacyFileKey:      "old-file",
		canonicalNestedKey: "new-nested",
		legacyNestedKey:    "old-nested",
	}

	for _, tc := range []struct {
		name    string
		entries []common.FileEntry
	}{
		{
			name: "legacy before canonical in a single list response",
			entries: []common.FileEntry{
				{Path: legacyFileKey},
				{Path: legacyNestedKey},
				{Path: canonicalFileKey},
				{Path: canonicalNestedKey},
			},
		},
		{
			name: "canonical before legacy in a single list response",
			entries: []common.FileEntry{
				{Path: canonicalFileKey},
				{Path: canonicalNestedKey},
				{Path: legacyFileKey},
				{Path: legacyNestedKey},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var listPrefixes []string
			restoredContent := make(map[string]string)
			var restoredContentMutex sync.Mutex
			storage := &MockStorage{
				ListFunc: func(prefix string) ([]common.FileEntry, error) {
					listPrefixes = append(listPrefixes, prefix)
					if prefix != cacheKey {
						return nil, nil
					}
					return tc.entries, nil
				},
				GetFunc: func(key string, w io.Writer) error {
					content, ok := contentByKey[key]
					if !ok {
						return errors.New("unexpected cache object")
					}
					_, err := w.Write([]byte(content))
					return err
				},
			}
			archive := &MockArchive{
				ExtractFunc: func(dst string, r io.Reader) (int64, error) {
					content, err := io.ReadAll(r)
					if err != nil {
						return 0, err
					}
					restoredContentMutex.Lock()
					restoredContent[dst] = string(content)
					restoredContentMutex.Unlock()
					return int64(len(content)), nil
				},
			}
			r := restorer{
				logger:              log.NewNopLogger(),
				a:                   archive,
				s:                   storage,
				g:                   generator.NewStatic(cacheKey),
				failIfKeyNotPresent: true,
				strictKeyMatching:   true,
				windows:             true,
			}

			if err := r.Restore(nil, ""); err != nil {
				t.Fatalf("Restore returned an error: %v", err)
			}

			if len(listPrefixes) != 1 || listPrefixes[0] != cacheKey {
				t.Errorf("list prefixes = %v, want one no-namespace prefix %q", listPrefixes, cacheKey)
			}
			if len(archive.ExtractCalls) != 2 {
				t.Fatalf("extract calls = %v, want file and nested-directory extractions", archive.ExtractCalls)
			}
			wantContent := map[string]string{
				filepath.FromSlash("C:/harness/cache_gzip.txt"): "new-file",
				filepath.FromSlash("C:/harness/nested_dir"):     "new-nested",
			}
			for dst, want := range wantContent {
				if got := restoredContent[dst]; got != want {
					t.Errorf("restored content for %q = %q, want newly saved canonical content %q", dst, got, want)
				}
			}
			if len(storage.GetCalls) != 2 {
				t.Fatalf("downloaded keys = %v, want canonical file and nested-directory objects", storage.GetCalls)
			}
			downloadedKeys := make(map[string]bool)
			for _, key := range storage.GetCalls {
				downloadedKeys[key] = true
			}
			for _, key := range []string{canonicalFileKey, canonicalNestedKey} {
				if !downloadedKeys[key] {
					t.Errorf("downloaded keys = %v, missing canonical object %q", storage.GetCalls, key)
				}
			}
		})
	}
}

func TestRestoreExplicitPathFallsBackToLegacyWindowsKey(t *testing.T) {
	for _, tc := range []struct {
		name                string
		failIfKeyNotPresent bool
	}{
		{name: "cold miss allowed", failIfKeyNotPresent: false},
		{name: "missing key required to fail", failIfKeyNotPresent: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("DRONE_STAGE_TYPE", "")
			storage := &MockStorage{
				ListFunc: func(string) ([]common.FileEntry, error) {
					t.Error("explicit restore paths must not invoke remote discovery")
					return nil, nil
				},
				ExistsFunc: func(key string) (bool, error) {
					return key == `repo\cache-gzip\src\main\java`, nil
				},
				GetFunc: func(key string, w io.Writer) error {
					if key != `repo\cache-gzip\src\main\java` {
						return errors.New("object does not exist")
					}
					_, err := w.Write([]byte("test data"))
					return err
				},
			}
			archive := &MockArchive{
				ExtractFunc: func(_ string, r io.Reader) (int64, error) {
					return io.Copy(io.Discard, r)
				},
			}
			r := restorer{
				logger:              log.NewNopLogger(),
				a:                   archive,
				s:                   storage,
				g:                   generator.NewStatic("cache-gzip"),
				namespace:           "repo",
				failIfKeyNotPresent: tc.failIfKeyNotPresent,
				windows:             true,
			}
			dst := filepath.Join("src", "main", "java")
			if err := r.Restore([]string{dst}, ""); err != nil {
				t.Fatalf("Restore returned an error: %v", err)
			}

			if len(archive.ExtractCalls) != 1 || archive.ExtractCalls[0].Dst != dst {
				t.Fatalf("extract calls = %v, want one call for %q", archive.ExtractCalls, dst)
			}
			if len(storage.GetCalls) != 1 || storage.GetCalls[0] != `repo\cache-gzip\src\main\java` {
				t.Errorf(`downloaded keys = %v, want [repo\cache-gzip\src\main\java]`, storage.GetCalls)
			}
		})
	}
}

func TestRestoreExplicitPathPrefersCanonicalWindowsKey(t *testing.T) {
	t.Setenv("DRONE_STAGE_TYPE", "")
	var existsKeys []string
	storage := &MockStorage{
		ExistsFunc: func(key string) (bool, error) {
			existsKeys = append(existsKeys, key)
			return true, nil
		},
	}
	archive := &MockArchive{
		ExtractFunc: func(_ string, r io.Reader) (int64, error) {
			return io.Copy(io.Discard, r)
		},
	}
	r := restorer{
		logger:    log.NewNopLogger(),
		a:         archive,
		s:         storage,
		g:         generator.NewStatic("cache-gzip"),
		namespace: "repo",
		windows:   true,
	}
	dst := filepath.Join("src", "main", "java")
	if err := r.Restore([]string{dst}, ""); err != nil {
		t.Fatalf("Restore returned an error: %v", err)
	}

	if len(storage.GetCalls) != 1 || storage.GetCalls[0] != "repo/cache-gzip/src/main/java" {
		t.Errorf("downloaded keys = %v, want only canonical object", storage.GetCalls)
	}
	if len(existsKeys) != 1 || existsKeys[0] != "repo/cache-gzip/src/main/java" {
		t.Errorf("existence checks = %v, want only canonical object", existsKeys)
	}
}

func TestRestoreExplicitPathColdMiss(t *testing.T) {
	for _, tc := range []struct {
		name                string
		failIfKeyNotPresent bool
	}{
		{name: "cold miss allowed"},
		{name: "missing key required to fail", failIfKeyNotPresent: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("DRONE_STAGE_TYPE", "")
			storage := &MockStorage{
				ExistsFunc: func(string) (bool, error) { return false, nil },
				GetFunc:    func(string, io.Writer) error { return errors.New("object does not exist") },
			}
			archive := &MockArchive{
				ExtractFunc: func(_ string, r io.Reader) (int64, error) {
					return io.Copy(io.Discard, r)
				},
			}
			r := restorer{
				logger:              log.NewNopLogger(),
				a:                   archive,
				s:                   storage,
				g:                   generator.NewStatic("cache-gzip"),
				namespace:           "repo",
				failIfKeyNotPresent: tc.failIfKeyNotPresent,
				windows:             true,
			}
			dst := filepath.Join("src", "main", "java")
			err := r.Restore([]string{dst}, "")

			if tc.failIfKeyNotPresent {
				if err == nil || !strings.Contains(err.Error(), "object does not exist") {
					t.Errorf("Restore error = %v, want canonical object missing error", err)
				}
				if len(storage.GetCalls) != 1 || storage.GetCalls[0] != "repo/cache-gzip/src/main/java" {
					t.Errorf("downloaded keys = %v, want only canonical missing object", storage.GetCalls)
				}
				return
			}
			if err != nil {
				t.Errorf("Restore returned an error for allowed cold miss: %v", err)
			}
			if len(storage.GetCalls) != 0 || len(archive.ExtractCalls) != 0 {
				t.Errorf("cold miss downloaded keys %v and made %d extract calls", storage.GetCalls, len(archive.ExtractCalls))
			}
		})
	}
}

func TestRestoreDiscoveryColdMiss(t *testing.T) {
	for _, tc := range []struct {
		name                string
		failIfKeyNotPresent bool
	}{
		{name: "cold miss allowed"},
		{name: "missing key required to fail", failIfKeyNotPresent: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			storage := &MockStorage{
				ListFunc: func(string) ([]common.FileEntry, error) { return nil, nil },
				GetFunc: func(string, io.Writer) error {
					t.Error("cold miss must not download an object")
					return nil
				},
			}
			archive := &MockArchive{
				ExtractFunc: func(_ string, r io.Reader) (int64, error) {
					t.Error("cold miss must not extract an archive")
					return 0, nil
				},
			}
			r := restorer{
				logger:              log.NewNopLogger(),
				a:                   archive,
				s:                   storage,
				g:                   generator.NewStatic("cache-gzip"),
				namespace:           "repo",
				failIfKeyNotPresent: tc.failIfKeyNotPresent,
				windows:             true,
			}

			err := r.Restore(nil, "")
			if tc.failIfKeyNotPresent && (err == nil || !strings.Contains(err.Error(), "does not exist")) {
				t.Errorf("Restore error = %v, want missing-key error", err)
			}
			if !tc.failIfKeyNotPresent && err != nil {
				t.Errorf("Restore returned an error for allowed cold miss: %v", err)
			}
			if len(storage.GetCalls) != 0 || len(archive.ExtractCalls) != 0 {
				t.Errorf("cold miss downloaded keys %v and made %d extract calls", storage.GetCalls, len(archive.ExtractCalls))
			}
		})
	}
}

func TestRestoreDiscoveryOffWindowsDoesNotTreatBackslashAsSeparator(t *testing.T) {
	storage := &MockStorage{
		ListFunc: func(string) ([]common.FileEntry, error) {
			return []common.FileEntry{
				{Path: "repo/cache-gzip/src/main/java"},
				{Path: `repo\cache-gzip\src\main\java`},
			}, nil
		},
	}
	archive := &MockArchive{
		ExtractFunc: func(_ string, r io.Reader) (int64, error) {
			return io.Copy(io.Discard, r)
		},
	}
	r := restorer{
		logger:            log.NewNopLogger(),
		a:                 archive,
		s:                 storage,
		g:                 generator.NewStatic("cache-gzip"),
		namespace:         "repo",
		strictKeyMatching: true,
		windows:           false,
	}

	if err := r.Restore(nil, ""); err != nil {
		t.Fatalf("Restore returned an error: %v", err)
	}
	if len(storage.GetCalls) != 1 || storage.GetCalls[0] != "repo/cache-gzip/src/main/java" {
		t.Errorf("downloaded keys = %v, want only canonical slash-delimited object", storage.GetCalls)
	}
}

func TestRestoreExplicitPathUsesOnlyCanonicalKeyOffWindows(t *testing.T) {
	for _, tc := range []struct {
		name                string
		failIfKeyNotPresent bool
	}{
		{name: "cold miss allowed"},
		{name: "missing key required to fail", failIfKeyNotPresent: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("DRONE_STAGE_TYPE", "")
			var existsKeys []string
			storage := &MockStorage{
				ListFunc: func(string) ([]common.FileEntry, error) {
					t.Error("explicit restore paths must not invoke remote discovery")
					return nil, nil
				},
				ExistsFunc: func(key string) (bool, error) {
					existsKeys = append(existsKeys, key)
					return key == "repo/cache-gzip/src/main/java", nil
				},
			}
			archive := &MockArchive{
				ExtractFunc: func(_ string, r io.Reader) (int64, error) {
					return io.Copy(io.Discard, r)
				},
			}
			r := restorer{
				logger:              log.NewNopLogger(),
				a:                   archive,
				s:                   storage,
				g:                   generator.NewStatic("cache-gzip"),
				namespace:           "repo",
				failIfKeyNotPresent: tc.failIfKeyNotPresent,
				windows:             false,
			}
			dst := filepath.Join("src", "main", "java")
			if err := r.Restore([]string{dst}, ""); err != nil {
				t.Fatalf("Restore returned an error: %v", err)
			}

			if len(storage.GetCalls) != 1 || storage.GetCalls[0] != "repo/cache-gzip/src/main/java" {
				t.Errorf("downloaded keys = %v, want only canonical object", storage.GetCalls)
			}
			for _, key := range existsKeys {
				if strings.Contains(key, `\`) {
					t.Errorf("non-Windows restore checked legacy key %q", key)
				}
			}
			if len(archive.ExtractCalls) != 1 {
				t.Errorf("expected one extraction, got %d", len(archive.ExtractCalls))
			}
		})
	}
}

func TestRestoreNormalizesWindowsStageWorkspaceInExplicitKey(t *testing.T) {
	t.Setenv("DRONE_STAGE_TYPE", "DOCKER")
	storage := &MockStorage{}
	archive := &MockArchive{
		ExtractFunc: func(_ string, r io.Reader) (int64, error) {
			return io.Copy(io.Discard, r)
		},
	}
	r := restorer{
		logger:    log.NewNopLogger(),
		a:         archive,
		s:         storage,
		g:         generator.NewStatic("cache-gzip"),
		namespace: "repo",
		windows:   true,
	}

	for _, stageID := range []string{"stage-one", "stage-two"} {
		dst := `C:\tmp\harness\` + stageID + `\src\main\java`
		if err := r.Restore([]string{dst}, ""); err != nil {
			t.Fatalf("Restore returned an error for stage %q: %v", stageID, err)
		}
	}

	if len(storage.GetCalls) != 2 {
		t.Fatalf("downloaded keys = %v, want two restores", storage.GetCalls)
	}
	for _, key := range storage.GetCalls {
		if key != "repo/cache-gzip/docker/src/main/java" {
			t.Errorf("downloaded key = %q, want stable stage-independent workspace key", key)
		}
	}
}
