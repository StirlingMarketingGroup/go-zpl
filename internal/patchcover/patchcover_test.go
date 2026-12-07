package patchcover

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
)

// The profile of a small module: parse.go has a block that ran (lines 10 to
// 12), one that did not (lines 12 to 14, sharing line 12), and render.go in
// a directory has one that did not.
const profile = `mode: atomic
example.com/mod/parse.go:10.20,12.15 2 4
example.com/mod/parse.go:12.15,14.3 1 0
example.com/mod/render/render.go:5.1,5.30 1 0
`

func TestUncovered(t *testing.T) {
	tests := []struct {
		name string
		diff string
		want []Line
	}{
		{
			name: "a line that ran",
			diff: "+++ b/parse.go\n@@ -10 +10 @@\n-old\n+new\n",
		},
		{
			name: "lines that did not run, and one shared with a block that did",
			diff: "+++ b/parse.go\n@@ -11,0 +12,3 @@\n+a\n+b\n+c\n",
			want: []Line{{"parse.go", 12}, {"parse.go", 13}, {"parse.go", 14}},
		},
		{
			name: "a line with no statement",
			diff: "+++ b/parse.go\n@@ -1 +1 @@\n-// old\n+// new\n",
		},
		{
			name: "a file in a directory",
			diff: "+++ b/render/render.go\n@@ -5 +5 @@\n-old\n+new\n",
			want: []Line{{"render/render.go", 5}},
		},
		{
			name: "a file the profile does not hold",
			diff: "+++ b/parse_test.go\n@@ -12 +12 @@\n-old\n+new\n",
		},
		{
			name: "a deleted file",
			diff: "--- a/parse.go\n+++ /dev/null\n@@ -12,3 +0,0 @@\n-a\n-b\n-c\n",
		},
		{
			name: "lines removed where others stay",
			diff: "+++ b/parse.go\n@@ -12,2 +11,0 @@\n-a\n-b\n",
		},
		{
			name: "content that looks like a header",
			diff: "+++ b/parse.go\n@@ -1 +1 @@\n--- old\n+++ b/render/render.go\n@@ -5 +13 @@\n-old\n+new\n",
			want: []Line{{"parse.go", 13}},
		},
		{
			name: "a last line with no line break",
			diff: "+++ b/parse.go\n@@ -1 +1 @@\n-old\n\\ No newline at end of file\n+++ b/render/render.go\n@@ -5 +13 @@\n-old\n+new\n",
			want: []Line{{"parse.go", 13}},
		},
		{
			name: "two files",
			diff: "+++ b/parse.go\n@@ -13 +13 @@\n-old\n+new\n+++ b/render/render.go\n@@ -5 +5 @@\n-old\n+new\n",
			want: []Line{{"parse.go", 13}, {"render/render.go", 5}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Uncovered(strings.NewReader(profile), strings.NewReader(tt.diff), "example.com/mod")
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("uncovered lines %v, want %v", got, tt.want)
			}
		})
	}
}

func TestUncoveredErrors(t *testing.T) {
	errRead := errors.New("read failed")
	const diff = "+++ b/parse.go\n@@ -13 +13 @@\n-old\n+new\n"
	tests := []struct {
		name    string
		profile string
		diff    string
		wantErr string
	}{
		{name: "empty profile", profile: "", diff: diff, wantErr: "does not start with a mode line"},
		{name: "profile with no mode line", profile: "example.com/mod/parse.go:10.20,12.15 2 4\n", diff: diff, wantErr: "does not start with a mode line"},
		{name: "profile line with no colon", profile: "mode: atomic\nno block here\n", diff: diff, wantErr: "malformed profile line"},
		{name: "profile line with a bad block", profile: "mode: atomic\nexample.com/mod/parse.go:10.20,x 2 4\n", diff: diff, wantErr: "malformed profile line"},
		{name: "profile of another module", profile: "mode: atomic\nexample.com/other/parse.go:10.20,12.15 2 4\n", diff: diff, wantErr: "is not in module"},
		{name: "hunk header that stops after one range", profile: profile, diff: "@@ -13\n", wantErr: "malformed hunk header"},
		{name: "hunk header with one range", profile: profile, diff: "@@ -13 @@\n", wantErr: "malformed hunk header"},
		{name: "hunk header with a bad start", profile: profile, diff: "@@ -x +13 @@\n", wantErr: "malformed hunk header"},
		{name: "hunk header with a bad count", profile: profile, diff: "@@ -13 +13,x @@\n", wantErr: "malformed hunk header"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Uncovered(strings.NewReader(tt.profile), strings.NewReader(tt.diff), "example.com/mod")
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error %v, want %q", err, tt.wantErr)
			}
		})
	}

	if _, err := Uncovered(iotest.ErrReader(errRead), strings.NewReader(diff), "example.com/mod"); !errors.Is(err, errRead) {
		t.Errorf("profile that fails to read: error %v, want %v", err, errRead)
	}
	if _, err := Uncovered(strings.NewReader(profile), iotest.ErrReader(errRead), "example.com/mod"); !errors.Is(err, errRead) {
		t.Errorf("diff that fails to read: error %v, want %v", err, errRead)
	}
}

func TestLineString(t *testing.T) {
	if got := (Line{File: "render/render.go", Number: 5}).String(); got != "render/render.go:5" {
		t.Errorf("String() = %q", got)
	}
}

// TestPatchIsCovered fails when the change under test has a line that no test
// covers. It runs when PATCH_PROFILE names the coverage profile of the whole
// module, PATCH_DIFF the output of "git diff -U0", and PATCH_MODULE the
// module path: the Makefile's patch-coverage target sets all three.
func TestPatchIsCovered(t *testing.T) {
	if os.Getenv("PATCH_PROFILE") == "" {
		t.Skip("PATCH_PROFILE is not set: run make patch-coverage")
	}
	profile, err := os.Open(os.Getenv("PATCH_PROFILE"))
	if err != nil {
		t.Fatal(err)
	}
	defer profile.Close()
	diff, err := os.Open(os.Getenv("PATCH_DIFF"))
	if err != nil {
		t.Fatal(err)
	}
	defer diff.Close()

	lines, err := Uncovered(profile, diff, os.Getenv("PATCH_MODULE"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range lines {
		t.Errorf("%s is changed and no test covers it", line)
	}
}
