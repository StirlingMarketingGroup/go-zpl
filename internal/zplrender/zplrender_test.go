package zplrender

import (
	"bytes"
	"errors"
	"fmt"
	"image/jpeg"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	zpl "github.com/StirlingMarketingGroup/go-zpl"
	"github.com/StirlingMarketingGroup/go-zpl/render"
)

const (
	labelOne   = "^XA^PW400^LL200^FO20,20^A0N,40,40^FDLabel one^FS^XZ"
	labelTwo   = "^XA^PW400^LL200^FO20,20^A0N,40,40^FDLabel two^FS^XZ"
	labelThree = "^XA^PW400^LL200^FO20,20^A0N,40,40^FDLabel three^FS^XZ"

	// labelHome draws its text at another place when ^LH is applied.
	labelHome = "^XA^PW400^LL200^LH40,40^FO20,20^A0N,40,40^FDLabel one^FS^XZ"

	// labelUnsized has no ^PW and no ^LL, so its image is 4 by 6 inches at
	// the printer's DPI: only such a label shows what -dpi does.
	labelUnsized = "^XA^FO20,20^A0N,40,40^FDLabel one^FS^XZ"

	// labelCopies asks the printer for three copies. It is still one label,
	// and one image.
	labelCopies = "^XA^PW400^LL200^PQ3^FO20,20^A0N,40,40^FDLabel one^FS^XZ"

	// noLabel holds one block, and the block prints nothing.
	noLabel = "^XA^PW400^LL200^XZ"

	// labelWide cannot be a JPEG: the encoder refuses an image 65,536 pixels
	// wide or more.
	labelWide = "^XA^PW70000^LL10^FO0,0^A0N,10,10^FDWide^FS^XZ"

	// labelTooLarge is just over the size limit: 3,126 by 32,000 dots, since
	// a label's own length counts up to 32,000. Its image takes 400 MB, so
	// the label is safe to run with the limit gone.
	labelTooLarge = "^XA^PW3126^LL32001^FO20,20^A0N,40,40^FDToo large^FS^XZ"
)

func TestMainFiles(t *testing.T) {
	// Each image is made from its label alone, so what a test expects does
	// not come from the parser of several labels that the command calls.
	one := pngOne(t, preview(), labelOne)
	two := pngOne(t, preview(), labelTwo)
	three := pngOne(t, preview(), labelThree)

	tests := []struct {
		name       string
		files      map[string]string
		args       []string
		want       map[string][]byte
		wantStderr string
	}{
		{
			name:       "one label",
			files:      map[string]string{"label.zpl": labelOne},
			args:       []string{"label.zpl"},
			want:       map[string][]byte{"label.png": one},
			wantStderr: "Rendered to label.png\n",
		},
		{
			name:       "three labels",
			files:      map[string]string{"label.zpl": labelOne + labelTwo + labelThree},
			args:       []string{"label.zpl"},
			want:       map[string][]byte{"label-1.png": one, "label-2.png": two, "label-3.png": three},
			wantStderr: "Rendered to label-1.png\nRendered to label-2.png\nRendered to label-3.png\n",
		},
		{
			name:       "-o with one label",
			files:      map[string]string{"label.zpl": labelOne},
			args:       []string{"-o", "out.png", "label.zpl"},
			want:       map[string][]byte{"out.png": one},
			wantStderr: "Rendered to out.png\n",
		},
		{
			name:       "-o with two labels",
			files:      map[string]string{"label.zpl": labelOne + labelTwo},
			args:       []string{"-o", "out.png", "label.zpl"},
			want:       map[string][]byte{"out-1.png": one, "out-2.png": two},
			wantStderr: "Rendered to out-1.png\nRendered to out-2.png\n",
		},
		{
			name:       "-o with no extension and two labels",
			files:      map[string]string{"label.zpl": labelOne + labelTwo},
			args:       []string{"-o", "out", "label.zpl"},
			want:       map[string][]byte{"out-1": one, "out-2": two},
			wantStderr: "Rendered to out-1\nRendered to out-2\n",
		},
		{
			name:       "-format jpeg",
			files:      map[string]string{"label.zpl": labelOne},
			args:       []string{"-format", "jpeg", "label.zpl"},
			want:       map[string][]byte{"label.jpeg": labelOneJPEG(t, 90)},
			wantStderr: "Rendered to label.jpeg\n",
		},
		{
			name:       "-format jpg",
			files:      map[string]string{"label.zpl": labelOne},
			args:       []string{"-format", "jpg", "label.zpl"},
			want:       map[string][]byte{"label.jpeg": labelOneJPEG(t, 90)},
			wantStderr: "Rendered to label.jpeg\n",
		},
		{
			name:       "-format in upper case",
			files:      map[string]string{"label.zpl": labelOne},
			args:       []string{"-format", "JPEG", "label.zpl"},
			want:       map[string][]byte{"label.jpeg": labelOneJPEG(t, 90)},
			wantStderr: "Rendered to label.jpeg\n",
		},
		{
			name:       "-quality",
			files:      map[string]string{"label.zpl": labelOne},
			args:       []string{"-format", "jpeg", "-quality", "20", "label.zpl"},
			want:       map[string][]byte{"label.jpeg": labelOneJPEG(t, 20)},
			wantStderr: "Rendered to label.jpeg\n",
		},
		{
			name:       "-dpi",
			files:      map[string]string{"label.zpl": labelUnsized},
			args:       []string{"-dpi", "300", "label.zpl"},
			want:       map[string][]byte{"label.png": pngOne(t, render.New(zpl.DPI300).WithIgnoreLabelHome(true), labelUnsized)},
			wantStderr: "Rendered to label.png\n",
		},
		{
			name:       "-width and -height",
			files:      map[string]string{"label.zpl": labelOne},
			args:       []string{"-width", "300", "-height", "150", "label.zpl"},
			want:       map[string][]byte{"label.png": pngOne(t, preview().WithSize(300, 150), labelOne)},
			wantStderr: "Rendered to label.png\n",
		},
		{
			name:       "-apply-label-home",
			files:      map[string]string{"label.zpl": labelHome},
			args:       []string{"-apply-label-home", "label.zpl"},
			want:       map[string][]byte{"label.png": pngOne(t, preview().WithIgnoreLabelHome(false), labelHome)},
			wantStderr: "Rendered to label.png\n",
		},
		{
			name:       "^LH with no -apply-label-home",
			files:      map[string]string{"label.zpl": labelHome},
			args:       []string{"label.zpl"},
			want:       map[string][]byte{"label.png": pngOne(t, preview(), labelHome)},
			wantStderr: "Rendered to label.png\n",
		},
		{
			name:       "^PQ",
			files:      map[string]string{"label.zpl": labelCopies},
			args:       []string{"label.zpl"},
			want:       map[string][]byte{"label.png": pngOne(t, preview(), labelCopies)},
			wantStderr: "Rendered to label.png\n",
		},
		{
			name:       "no block prints",
			files:      map[string]string{"label.zpl": noLabel},
			args:       []string{"label.zpl"},
			want:       map[string][]byte{"label.png": pngOne(t, preview(), noLabel)},
			wantStderr: "Rendered to label.png\n",
		},
		{
			name:       "an empty file",
			files:      map[string]string{"label.zpl": ""},
			args:       []string{"label.zpl"},
			want:       map[string][]byte{"label.png": pngOne(t, preview(), "")},
			wantStderr: "Rendered to label.png\n",
		},
		{
			name:  "two files",
			files: map[string]string{"a.zpl": labelOne, "b.zpl": labelOne + labelTwo},
			args:  []string{"a.zpl", "b.zpl"},
			want: map[string][]byte{
				"a.png":   one,
				"b-1.png": one,
				"b-2.png": two,
			},
			wantStderr: "Rendered to a.png\nRendered to b-1.png\nRendered to b-2.png\n",
		},
		{
			// Only a lone "-" means stdin.
			name:       "a file named - among several",
			files:      map[string]string{"-": labelOne, "b.zpl": labelTwo},
			args:       []string{"-", "b.zpl"},
			want:       map[string][]byte{"-.png": one, "b.png": two},
			wantStderr: "Rendered to -.png\nRendered to b.png\n",
		},
		{
			name:       "the same file twice",
			files:      map[string]string{"a.zpl": labelOne},
			args:       []string{"a.zpl", "a.zpl"},
			want:       map[string][]byte{"a.png": one},
			wantStderr: "Rendered to a.png\nRendered to a.png\n",
		},
		{
			name:       "the same file twice, spelled two ways",
			files:      map[string]string{"a.zpl": labelOne},
			args:       []string{"a.zpl", "./a.zpl"},
			want:       map[string][]byte{"a.png": one},
			wantStderr: "Rendered to a.png\nRendered to ./a.png\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stdout, stderr := run(t, tt.files, "", tt.args...)
			if code != 0 || len(stdout) != 0 || stderr != tt.wantStderr {
				t.Errorf("code %d, %d bytes on stdout, stderr %q; want code 0, nothing on stdout, stderr %q", code, len(stdout), stderr, tt.wantStderr)
			}
			checkDir(t, tt.files, tt.want)
		})
	}
}

// Ten labels need two digits, so the first nine names get a zero.
func TestMainPadsNumbers(t *testing.T) {
	var input, wantStderr strings.Builder
	want := map[string][]byte{}
	for number := 1; number <= 10; number++ {
		label := fmt.Sprintf("^XA^FO0,0^A0N,20,20^FD%d^FS^XZ", number)
		name := fmt.Sprintf("label-%02d.png", number)
		input.WriteString(label)
		// A small image keeps twenty renders fast.
		want[name] = pngOne(t, preview().WithSize(40, 40), label)
		fmt.Fprintf(&wantStderr, "Rendered to %s\n", name)
	}
	files := map[string]string{"label.zpl": input.String()}

	code, _, stderr := run(t, files, "", "-width", "40", "-height", "40", "label.zpl")
	if code != 0 || stderr != wantStderr.String() {
		t.Errorf("code %d, stderr %q; want code 0, stderr %q", code, stderr, wantStderr.String())
	}
	checkDir(t, files, want)
}

func TestMainStdin(t *testing.T) {
	one := pngOne(t, preview(), labelOne)
	two := pngOne(t, preview(), labelTwo)

	tests := []struct {
		name       string
		stdin      string
		args       []string
		wantCode   int
		wantStdout []byte
		want       map[string][]byte
		wantStderr string
	}{
		{
			name:       "one label",
			stdin:      labelOne,
			wantStdout: one,
		},
		{
			name:       "the name -",
			stdin:      labelOne,
			args:       []string{"-"},
			wantStdout: one,
		},
		{
			name:       "no block prints",
			stdin:      noLabel,
			wantStdout: pngOne(t, preview(), noLabel),
		},
		{
			name:       "-format jpeg and -quality",
			stdin:      labelOne,
			args:       []string{"-format", "jpeg", "-quality", "20"},
			wantStdout: labelOneJPEG(t, 20),
		},
		{
			name:       "-o with one label",
			stdin:      labelOne,
			args:       []string{"-o", "out.png"},
			want:       map[string][]byte{"out.png": one},
			wantStderr: "Rendered to out.png\n",
		},
		{
			name:       "-o with two labels",
			stdin:      labelOne + labelTwo,
			args:       []string{"-o", "out.png"},
			want:       map[string][]byte{"out-1.png": one, "out-2.png": two},
			wantStderr: "Rendered to out-1.png\nRendered to out-2.png\n",
		},
		{
			name:       "two labels and no -o",
			stdin:      labelOne + labelTwo,
			wantCode:   1,
			wantStderr: "Error: stdin holds 2 labels and stdout takes one image: name the output with -o\n",
		},
		{
			// The count is checked before a label is rendered: the first
			// label cannot be a JPEG, and the error is still about stdout.
			name:       "two labels and no -o, and the first cannot be rendered",
			stdin:      labelWide + labelOne,
			args:       []string{"-format", "jpeg"},
			wantCode:   1,
			wantStderr: "Error: stdin holds 2 labels and stdout takes one image: name the output with -o\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stdout, stderr := run(t, nil, tt.stdin, tt.args...)
			if code != tt.wantCode || stderr != tt.wantStderr {
				t.Errorf("code %d, stderr %q; want code %d, stderr %q", code, stderr, tt.wantCode, tt.wantStderr)
			}
			if !bytes.Equal(stdout, tt.wantStdout) {
				t.Errorf("stdout holds %d bytes, want the %d bytes of the library's image", len(stdout), len(tt.wantStdout))
			}
			checkDir(t, nil, tt.want)
		})
	}
}

// No run writes one file from two inputs. The input that asks for a file
// that another input was written to fails, and none of its images is
// written. The images of the inputs before it stay.
func TestMainRefusesTakenOutput(t *testing.T) {
	one := pngOne(t, preview(), labelOne)
	two := pngOne(t, preview(), labelTwo)
	three := pngOne(t, preview(), labelThree)

	tests := []struct {
		name       string
		files      map[string]string
		args       []string
		want       map[string][]byte
		wantStderr string
	}{
		{
			name:       "two files that differ in the extension only",
			files:      map[string]string{"a.zpl": labelOne, "a.txt": labelTwo},
			args:       []string{"a.zpl", "a.txt"},
			want:       map[string][]byte{"a.png": one},
			wantStderr: "Rendered to a.png\nError: processing a.txt: a.png is already the output of a.zpl\n",
		},
		{
			// The check compares the files and not the spellings.
			name:       "a file named like a numbered output, spelled another way",
			files:      map[string]string{"label.zpl": labelOne + labelTwo, "label-1.zpl": labelThree},
			args:       []string{"label.zpl", "./label-1.zpl"},
			want:       map[string][]byte{"label-1.png": one, "label-2.png": two},
			wantStderr: "Rendered to label-1.png\nRendered to label-2.png\nError: processing ./label-1.zpl: ./label-1.png is already the output of label.zpl\n",
		},
		{
			name:       "a file named like a numbered output",
			files:      map[string]string{"label.zpl": labelOne + labelTwo, "label-1.zpl": labelThree},
			args:       []string{"label.zpl", "label-1.zpl"},
			want:       map[string][]byte{"label-1.png": one, "label-2.png": two},
			wantStderr: "Rendered to label-1.png\nRendered to label-2.png\nError: processing label-1.zpl: label-1.png is already the output of label.zpl\n",
		},
		{
			name:       "the second of two numbered names",
			files:      map[string]string{"label-2.zpl": labelThree, "label.zpl": labelOne + labelTwo},
			args:       []string{"label-2.zpl", "label.zpl"},
			want:       map[string][]byte{"label-2.png": three},
			wantStderr: "Rendered to label-2.png\nError: processing label.zpl: label-2.png is already the output of label-2.zpl\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stdout, stderr := run(t, tt.files, "", tt.args...)
			if code != 1 || len(stdout) != 0 || stderr != tt.wantStderr {
				t.Errorf("code %d, %d bytes on stdout, stderr %q; want code 1, nothing on stdout, stderr %q", code, len(stdout), stderr, tt.wantStderr)
			}
			checkDir(t, tt.files, tt.want)
		})
	}
}

// Each of these runs fails before it writes an image.
func TestMainErrors(t *testing.T) {
	tests := []struct {
		name       string
		files      map[string]string
		stdin      string
		args       []string
		wantCode   int
		wantStderr string   // the whole of stderr, when it is set
		stderrHas  []string // parts of stderr, for text that the flag package or the system words
	}{
		{
			name:       "a DPI no printer has",
			args:       []string{"-dpi", "100"},
			wantCode:   1,
			wantStderr: "Error: Invalid DPI 100. Use 203, 300, or 600.\n",
		},
		{
			name:       "a format that is not png or jpeg",
			args:       []string{"-format", "GIF"},
			wantCode:   1,
			wantStderr: "Error: Invalid format \"gif\". Use png or jpeg.\n",
		},
		{
			name:      "a flag that does not exist",
			args:      []string{"-bogus"},
			wantCode:  2,
			stderrHas: []string{"flag provided but not defined: -bogus", "Usage:"},
		},
		{
			name:      "-help",
			args:      []string{"-help"},
			stderrHas: []string{"Usage:", "<input.zpl>...", "-apply-label-home", "label-1.png", "label-01.png", "-o names the output of one input", "100,000,000 dots"},
		},
		{
			name:      "-h",
			args:      []string{"-h"},
			stderrHas: []string{"Usage:", "<input.zpl>...", "-apply-label-home", "label-1.png", "label-01.png", "-o names the output of one input", "100,000,000 dots"},
		},
		{
			// One label and then two: out.png, out-1.png and out-2.png are
			// three names, and the run still writes none of them.
			name:       "-o with two files",
			files:      map[string]string{"a.zpl": labelOne, "b.zpl": labelOne + labelTwo},
			args:       []string{"-o", "out.png", "a.zpl", "b.zpl"},
			wantCode:   1,
			wantStderr: "Error: -o names the output of one input file: 2 were given\n",
		},
		{
			// Neither file exists: the run refuses before it reads one.
			name:       "-o with two files that do not exist",
			args:       []string{"-o", "out.png", "a.zpl", "b.zpl"},
			wantCode:   1,
			wantStderr: "Error: -o names the output of one input file: 2 were given\n",
		},
		{
			name:      "a file that does not exist",
			args:      []string{"missing.zpl"},
			wantCode:  1,
			stderrHas: []string{"Error: processing missing.zpl: reading file: "},
		},
		{
			name:      "-o in a directory that does not exist",
			files:     map[string]string{"label.zpl": labelOne},
			args:      []string{"-o", "missing/out.png", "label.zpl"},
			wantCode:  1,
			stderrHas: []string{"Error: processing label.zpl: writing output file: "},
		},
		{
			// The first label renders, and its image is still not written.
			name:      "a file whose second label fails to render",
			files:     map[string]string{"label.zpl": labelOne + labelWide},
			args:      []string{"-format", "jpeg", "label.zpl"},
			wantCode:  1,
			stderrHas: []string{"Error: processing label.zpl: rendering label 2: "},
		},
		{
			name:      "stdin whose second label fails to render",
			stdin:     labelOne + labelWide,
			args:      []string{"-format", "jpeg", "-o", "out.jpeg"},
			wantCode:  1,
			stderrHas: []string{"Error: rendering label 2: "},
		},
		{
			name:       "a file whose label is over the size limit",
			files:      map[string]string{"label.zpl": labelTooLarge},
			args:       []string{"label.zpl"},
			wantCode:   1,
			wantStderr: "Error: processing label.zpl: rendering label 1: unsupported label size 3126 by 32000 dots: want at most 100000000 dots in all (width times height)\n",
		},
		{
			name:       "a file whose second label is over the size limit",
			files:      map[string]string{"label.zpl": labelOne + labelTooLarge},
			args:       []string{"label.zpl"},
			wantCode:   1,
			wantStderr: "Error: processing label.zpl: rendering label 2: unsupported label size 3126 by 32000 dots: want at most 100000000 dots in all (width times height)\n",
		},
		{
			name:       "stdin whose label is over the size limit",
			stdin:      labelTooLarge,
			wantCode:   1,
			wantStderr: "Error: rendering label 1: unsupported label size 3126 by 32000 dots: want at most 100000000 dots in all (width times height)\n",
		},
		{
			name:       "-width and -height over the size limit",
			files:      map[string]string{"label.zpl": labelOne},
			args:       []string{"-width", "10001", "-height", "10000", "label.zpl"},
			wantCode:   1,
			wantStderr: "Error: processing label.zpl: rendering label 1: unsupported label size 10001 by 10000 dots: want at most 100000000 dots in all (width times height)\n",
		},
		{
			name:       "a negative -width",
			files:      map[string]string{"label.zpl": labelOne},
			args:       []string{"-width", "-5", "label.zpl"},
			wantCode:   1,
			wantStderr: "Error: processing label.zpl: rendering label 1: unsupported label size -5 by 200 dots: want a width and a height of 1 or more\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stdout, stderr := run(t, tt.files, tt.stdin, tt.args...)
			if code != tt.wantCode || len(stdout) != 0 {
				t.Errorf("code %d, %d bytes on stdout; want code %d, nothing on stdout", code, len(stdout), tt.wantCode)
			}
			if tt.wantStderr != "" && stderr != tt.wantStderr {
				t.Errorf("stderr %q, want %q", stderr, tt.wantStderr)
			}
			for _, part := range tt.stderrHas {
				if !strings.Contains(stderr, part) {
					t.Errorf("stderr %q does not hold %q", stderr, part)
				}
			}
			checkDir(t, tt.files, nil)
		})
	}
}

// A run stops at the first input that fails. The images of the inputs before
// it stay, and the inputs after it are not rendered.
func TestMainStopsAtFirstFailure(t *testing.T) {
	files := map[string]string{"a.zpl": labelOne, "c.zpl": labelTwo}
	code, _, stderr := run(t, files, "", "a.zpl", "missing.zpl", "c.zpl")
	wantStderr := "Rendered to a.png\nError: processing missing.zpl: reading file: "
	if code != 1 || !strings.HasPrefix(stderr, wantStderr) {
		t.Errorf("code %d, stderr %q; want code 1, and stderr that starts %q", code, stderr, wantStderr)
	}
	checkDir(t, files, map[string][]byte{"a.png": pngOne(t, preview(), labelOne)})
}

func TestMainStreamFails(t *testing.T) {
	failed := errors.New("stream failed")

	tests := []struct {
		name       string
		stdin      io.Reader
		stdout     io.Writer
		wantStderr string
	}{
		{
			name:       "stdin",
			stdin:      iotest.ErrReader(failed),
			stdout:     io.Discard,
			wantStderr: "Error: reading stdin: stream failed\n",
		},
		{
			name:       "stdout",
			stdin:      strings.NewReader(labelOne),
			stdout:     errorWriter{failed},
			wantStderr: "Error: writing to stdout: stream failed\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stderr bytes.Buffer
			code := Main(nil, tt.stdin, tt.stdout, &stderr)
			if code != 1 || stderr.String() != tt.wantStderr {
				t.Errorf("code %d, stderr %q; want code 1, stderr %q", code, stderr.String(), tt.wantStderr)
			}
		})
	}
}

// errorWriter is a writer whose every Write fails with err.
type errorWriter struct{ err error }

func (w errorWriter) Write([]byte) (int, error) { return 0, w.err }

// run calls Main in a new directory that holds files, with stdin as its
// input. It returns the exit code, and what Main wrote to stdout and stderr.
func run(t *testing.T, files map[string]string, stdin string, args ...string) (code int, stdout []byte, stderr string) {
	t.Helper()
	t.Chdir(t.TempDir())
	for name, text := range files {
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var stdoutBuffer, stderrBuffer bytes.Buffer
	code = Main(args, strings.NewReader(stdin), &stdoutBuffer, &stderrBuffer)
	return code, stdoutBuffer.Bytes(), stderrBuffer.String()
}

// checkDir fails the test unless the directory holds the input files and the
// want files and nothing else, and each want file holds its image.
func checkDir(t *testing.T, files map[string]string, want map[string][]byte) {
	t.Helper()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(entries))
	for i, entry := range entries {
		names[i] = entry.Name()
	}
	wantNames := slices.AppendSeq(slices.Collect(maps.Keys(files)), maps.Keys(want))
	slices.Sort(wantNames)
	if !slices.Equal(names, wantNames) {
		t.Fatalf("the directory holds %v, want %v", names, wantNames)
	}

	for name, image := range want {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(data, image) {
			t.Errorf("%s is not the library's image of its label", name)
		}
	}
}

// preview returns the renderer that the command's default flags ask for.
func preview() *render.Renderer {
	return render.New(zpl.DPI203).WithIgnoreLabelHome(true)
}

// pngOne returns the library's PNG of the label that zpl.Parse reads from text.
func pngOne(t *testing.T, renderer *render.Renderer, text string) []byte {
	t.Helper()
	label, err := zpl.Parse(text)
	if err != nil {
		t.Fatal(err)
	}
	var image bytes.Buffer
	if err := renderer.RenderPNG(label, &image); err != nil {
		t.Fatal(err)
	}
	return image.Bytes()
}

// labelOneJPEG returns the JPEG of labelOne at quality, rendered as the
// command's default flags ask. It encodes the rendered image itself and does
// not call RenderJPEG, so that a test does not compare the command with the
// call the command makes.
func labelOneJPEG(t *testing.T, quality int) []byte {
	t.Helper()
	label, err := zpl.Parse(labelOne)
	if err != nil {
		t.Fatal(err)
	}
	rendered, err := preview().Render(label)
	if err != nil {
		t.Fatal(err)
	}
	var image bytes.Buffer
	if err := jpeg.Encode(&image, rendered, &jpeg.Options{Quality: quality}); err != nil {
		t.Fatal(err)
	}
	return image.Bytes()
}
