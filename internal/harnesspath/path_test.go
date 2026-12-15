package harnesspath

import "testing"

func TestStripWorkspacePrefix(t *testing.T) {
	tests := []struct {
		name string
		in   string
		rel  string
		ok   bool
	}{
		{name: "unix", in: "/tmp/harness/abc123/.m2/repository", rel: ".m2/repository", ok: true},
		{name: "windows upper C", in: "C:/tmp/harness/abc123/.m2/repository", rel: ".m2/repository", ok: true},
		{name: "windows lower c backslash", in: `c:\tmp\harness\Q3Nw_r3JS7OQRWJh9RzqQw\.m2\repository`, rel: ".m2/repository", ok: true},
		{name: "windows mixed", in: `C:\tmp\harness\uuid\.gradle\caches`, rel: ".gradle/caches", ok: true},
		{name: "non harness", in: "/usr/local/.m2/repository", ok: false},
		{name: "harness root only", in: "/tmp/harness/uuid", ok: false},
		{name: "relative", in: ".m2/repository", ok: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := StripWorkspacePrefix(tt.in)
			if ok != tt.ok {
				t.Fatalf("ok=%v want %v (got %q)", ok, tt.ok, got)
			}
			if ok && got != tt.rel {
				t.Fatalf("rel=%q want %q", got, tt.rel)
			}
		})
	}
}

func TestNormalizeDockerRemotePath(t *testing.T) {
	in := `c:\tmp\harness\Q3Nw_r3JS7OQRWJh9RzqQw\.m2\repository`
	got := NormalizeDockerRemotePath(in, true)
	want := "docker/.m2/repository"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}

	got = NormalizeDockerRemotePath(in, false)
	want = "c:/tmp/harness/Q3Nw_r3JS7OQRWJh9RzqQw/.m2/repository"
	if got != want {
		t.Fatalf("non-docker got %q want %q", got, want)
	}
}
