//go:build windows

package tar

import (
	stdtar "archive/tar"
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/go-kit/log"
)

func TestCreateSkipsWindowsJunction(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source")
	target := filepath.Join(root, "target")
	junction := filepath.Join(source, "junction")
	content := []byte("regular file")

	for _, dir := range []string{source, target} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(source, "regular.txt"), content, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "outside.txt"), []byte("must not be archived"), 0644); err != nil {
		t.Fatal(err)
	}

	output, err := exec.Command("cmd", "/c", "mklink", "/J", junction, target).CombinedOutput()
	if err != nil {
		t.Fatalf("create junction: %v\n%s", err, output)
	}
	info, err := os.Lstat(junction)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeIrregular == 0 || info.IsDir() {
		t.Fatalf("junction mode = %v, IsDir = %t; want irregular non-directory", info.Mode(), info.IsDir())
	}

	t.Chdir(root)
	for _, tc := range []struct {
		name        string
		src         string
		wantEntries int
		wantWritten int64
	}{
		{name: "nested junction", src: "source", wantEntries: 2, wantWritten: int64(len(content))},
		{name: "junction as cache root", src: filepath.Join("source", "junction")},
	} {
		for _, skipSymlinks := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/skipSymlinks=%t", tc.name, skipSymlinks), func(t *testing.T) {
				var buf bytes.Buffer
				a := New(log.NewNopLogger(), ".", skipSymlinks, false)
				written, err := a.Create([]string{tc.src}, &buf, true)
				if err != nil {
					t.Fatalf("Create returned an error: %v", err)
				}
				if written != tc.wantWritten {
					t.Fatalf("written = %d, want %d", written, tc.wantWritten)
				}

				entries := make(map[string]bool)
				tr := stdtar.NewReader(&buf)
				for {
					h, err := tr.Next()
					if err == io.EOF {
						break
					}
					if err != nil {
						t.Fatal(err)
					}
					entries[filepath.Clean(h.Name)] = true
				}
				if len(entries) != tc.wantEntries {
					t.Fatalf("archive entries = %v, want %d", entries, tc.wantEntries)
				}
				if entries[filepath.Join("source", "junction")] || entries[filepath.Join("source", "junction", "outside.txt")] {
					t.Fatalf("junction or its target was archived: %v", entries)
				}
			})
		}
	}
}
