// Package zplrender implements the zplrender command. It renders ZPL files to
// PNG or JPEG images, one image for each label. The main function in
// cmd/zplrender only calls Main, so that tests run everything the command
// does.
package zplrender

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	zpl "github.com/StirlingMarketingGroup/go-zpl"
	"github.com/StirlingMarketingGroup/go-zpl/render"
)

// Main runs the command and returns its exit code. Args is the command line
// after the program name. The code is 0 when every image was written or the
// help was shown, 2 when the flags could not be parsed, and 1 for any other
// failure.
func Main(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("zplrender", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { usage(flags) }

	dpi := flags.Int("dpi", 203, "Printer DPI (203, 300, or 600)")
	width := flags.Int("width", 0, "Label width in dots (0 = auto from ZPL)")
	height := flags.Int("height", 0, "Label height in dots (0 = auto from ZPL)")
	format := flags.String("format", "png", "Output format: png or jpeg")
	quality := flags.Int("quality", 90, "JPEG quality (1-100)")
	output := flags.String("o", "", "Output file (default: input.<format>, or stdout if input is stdin)")
	applyLabelHome := flags.Bool("apply-label-home", false, "Apply label home offsets (^LH) - default ignores for cleaner previews")
	showHelp := flags.Bool("help", false, "Show help")
	showHelpH := flags.Bool("h", false, "Show help")

	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *showHelp || *showHelpH {
		flags.Usage()
		return 0
	}

	switch zpl.DPI(*dpi) {
	case zpl.DPI203, zpl.DPI300, zpl.DPI600:
	default:
		_, _ = fmt.Fprintf(stderr, "Error: Invalid DPI %d. Use 203, 300, or 600.\n", *dpi)
		return 1
	}

	*format = strings.ToLower(*format)
	if *format != "png" && *format != "jpeg" && *format != "jpg" {
		_, _ = fmt.Fprintf(stderr, "Error: Invalid format %q. Use png or jpeg.\n", *format)
		return 1
	}
	if *format == "jpg" {
		*format = "jpeg"
	}

	c := &command{
		// Zero dimensions pass through so Renderer applies its documented fallback.
		renderer: render.New(zpl.DPI(*dpi)).WithSize(*width, *height).WithIgnoreLabelHome(!*applyLabelHome),
		format:   *format,
		quality:  *quality,
		output:   *output,
		stdin:    stdin,
		stdout:   stdout,
		stderr:   stderr,
	}
	if err := c.run(flags.Args()); err != nil {
		_, _ = fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	return 0
}

// usage prints the help text around the flag defaults.
func usage(flags *flag.FlagSet) {
	_, _ = fmt.Fprint(flags.Output(), `zplrender - Convert ZPL files to images

Usage:
  zplrender [options] <input.zpl>...
  zplrender [options] < input.zpl
  cat input.zpl | zplrender [options]

Options:
`)
	flags.PrintDefaults()
	_, _ = fmt.Fprint(flags.Output(), `
Examples:
  zplrender label.zpl                     # Creates label.png
  zplrender -dpi 300 label.zpl            # Render at 300 DPI
  zplrender -format jpeg label.zpl        # Output as JPEG
  zplrender -o output.png label.zpl       # Specify output filename
  zplrender batch.zpl                     # Several labels: batch-1.png, batch-2.png
  zplrender -width 812 -height 1218 -     # Read from stdin with explicit size
  cat label.zpl | zplrender -o out.png    # Pipe input
  zplrender -apply-label-home label.zpl   # Include ^LH label home offsets

Supported DPI values: 203 (default), 300, 600
Note: By default, label home offsets (^LH) are ignored for cleaner previews.
Note: ZPL with several labels gives one image for each label, numbered
before the extension: label-1.png, label-2.png. The numbers are padded to
one width: ten labels give label-01.png to label-10.png. Stdout takes one
image, so several labels from stdin need -o.
Note: -o names the output of one input, so it takes one file.
Note: A label is at most 100,000,000 dots: its width times its height. A
larger label is not rendered. Without -height, the ZPL's own length counts
up to 32,000 dots.
`)
}

// A command is one run of zplrender: what the flags asked for, the streams it
// reads and writes, and the files it has written.
type command struct {
	renderer *render.Renderer
	format   string // "png" or "jpeg"
	quality  int    // of a JPEG
	output   string // the -o flag; empty means the default name, or stdout
	stdin    io.Reader
	stdout   io.Writer
	stderr   io.Writer
	written  []writtenFile
}

// A writtenFile is a file that a run has written.
type writtenFile struct {
	info  os.FileInfo // which file it is, however its name is spelled
	input string      // the input it came from
}

// run renders stdin when files is empty or is the one name "-", and each of
// files otherwise. It stops at the first input that fails. The -o flag names
// the output of one input, so run refuses it with more than one file.
func (c *command) run(files []string) error {
	if len(files) == 0 || (len(files) == 1 && files[0] == "-") {
		data, err := io.ReadAll(c.stdin)
		if err != nil {
			return fmt.Errorf("reading stdin: %w", err)
		}
		labels := parseLabels(data)
		if c.output == "" && len(labels) > 1 {
			return fmt.Errorf("stdin holds %d labels and stdout takes one image: name the output with -o", len(labels))
		}
		images, err := c.render(labels)
		if err != nil {
			return err
		}
		if c.output != "" {
			return c.write("stdin", c.output, images)
		}
		if _, err := c.stdout.Write(images[0]); err != nil {
			return fmt.Errorf("writing to stdout: %w", err)
		}
		return nil
	}

	if c.output != "" && len(files) > 1 {
		return fmt.Errorf("-o names the output of one input file: %d were given", len(files))
	}
	for _, file := range files {
		if err := c.renderFile(file); err != nil {
			return fmt.Errorf("processing %s: %w", file, err)
		}
	}
	return nil
}

// renderFile renders one ZPL file to the -o name, or without -o to the file's
// own name with the format as its extension: label.zpl gives label.png.
func (c *command) renderFile(file string) error {
	data, err := os.ReadFile(file) //nolint:gosec // the user names the file to read
	if err != nil {
		return fmt.Errorf("reading file: %w", err)
	}
	images, err := c.render(parseLabels(data))
	if err != nil {
		return err
	}
	name := c.output
	if name == "" {
		name = strings.TrimSuffix(file, filepath.Ext(file)) + "." + c.format
	}
	return c.write(file, name, images)
}

// parseLabels returns the labels of the ZPL in data: every block that prints,
// or, when no block prints, the one label that Parse gives. Its image is
// blank.
func parseLabels(data []byte) []*zpl.Label {
	// Neither ParseAll nor Parse returns an error for any input.
	labels, _ := zpl.ParseAll(string(data))
	if len(labels) == 0 {
		label, _ := zpl.Parse(string(data))
		labels = []*zpl.Label{label}
	}
	return labels
}

// render returns the encoded image of each label, in order.
func (c *command) render(labels []*zpl.Label) ([][]byte, error) {
	images := make([][]byte, len(labels))
	for i, label := range labels {
		var buffer bytes.Buffer
		var err error
		if c.format == "jpeg" {
			err = c.renderer.RenderJPEG(label, &buffer, c.quality)
		} else {
			err = c.renderer.RenderPNG(label, &buffer)
		}
		if err != nil {
			return nil, fmt.Errorf("rendering label %d: %w", i+1, err)
		}
		images[i] = buffer.Bytes()
	}
	return images, nil
}

// write writes the images of one input. One image goes to name. Several go to
// numbered names, label-1.png and label-2.png for label.png, with the numbers
// padded to one width so that the names sort in label order.
//
// No run writes one file from two inputs. Two inputs can ask for one file:
// a.zpl and a.txt both give a.png, and a numbered name of label.zpl is also
// the name of label-1.zpl's image. So write refuses a name when it is a file
// that another input was written to, before it writes any image of this
// input.
func (c *command) write(input, name string, images [][]byte) error {
	var names []string
	if len(images) == 1 {
		names = []string{name}
	} else {
		extension := filepath.Ext(name)
		base := strings.TrimSuffix(name, extension)
		digits := len(strconv.Itoa(len(images)))
		names = make([]string, len(images))
		for i := range images {
			names[i] = fmt.Sprintf("%s-%0*d%s", base, digits, i+1, extension)
		}
	}

	for _, outputName := range names {
		info, err := os.Stat(outputName)
		if err != nil {
			continue // there is no such file, so this run has not written it
		}
		for _, earlier := range c.written {
			if os.SameFile(info, earlier.info) && !sameFile(input, earlier.input) {
				return fmt.Errorf("%s is already the output of %s", outputName, earlier.input)
			}
		}
	}
	for i, outputName := range names {
		// The mode is what os.Create gives a new file: the umask narrows it.
		if err := os.WriteFile(outputName, images[i], 0o666); err != nil { //nolint:gosec // the user names the file to write
			return fmt.Errorf("writing output file: %w", err)
		}
		if info, err := os.Stat(outputName); err == nil {
			c.written = append(c.written, writtenFile{info, input})
		}
		_, _ = fmt.Fprintf(c.stderr, "Rendered to %s\n", outputName)
	}
	return nil
}

// sameFile reports whether two names are one file. Like os.SameFile, it
// compares the files and not the spellings: ./a.zpl and a.zpl are one file,
// and so are A.zpl and a.zpl where the file system ignores case.
func sameFile(name1, name2 string) bool {
	info1, err1 := os.Stat(name1)
	info2, err2 := os.Stat(name2)
	return err1 == nil && err2 == nil && os.SameFile(info1, info2)
}
