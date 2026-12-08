// Zplrender converts ZPL files to PNG or JPEG images.
//
// Install:
//
//	go install github.com/StirlingMarketingGroup/go-zpl/cmd/zplrender@latest
//
// Usage:
//
//	zplrender [options] <input.zpl>...
//	zplrender [options] < input.zpl
//	cat input.zpl | zplrender [options]
//
// Flags:
//
//	-dpi int
//	      Printer DPI (203, 300, or 600) (default 203); sizes the default
//	      4×6 inch canvas when the ZPL and -width/-height give no size
//	-width int
//	      Label width in dots (0 = auto from ZPL)
//	-height int
//	      Label height in dots (0 = auto from ZPL)
//	-format string
//	      Output format: png or jpeg (default "png"); jpg is also accepted
//	-quality int
//	      JPEG quality (1-100) (default 90)
//	-o string
//	      Output file (default: input.<format>, or stdout if input is stdin)
//	-apply-label-home
//	      Apply label home offsets (^LH) - default ignores for cleaner previews
//	-help, -h
//	      Show help
//
// With no file, or with "-" as the only one, ZPL is read from stdin. Stdin
// with no -o writes the image to stdout. The -o flag names the output of one
// input, so it takes one file.
//
// ZPL with several labels gives one image for each label, numbered before
// the extension: label-1.png, label-2.png. The numbers are padded to one
// width, so ten labels give label-01.png to label-10.png. Stdout takes one
// image, so several labels from stdin need -o. ZPL with no label that prints
// gives one blank image.
//
// A label is at most 100,000,000 dots: its width times its height. Zplrender
// does not render a larger label, or one with a negative -width or -height.
// Without -height, the ZPL's own length counts up to 32,000 dots, the most
// that ^LL takes.
//
//	zplrender label.zpl
//	zplrender -o output.png label.zpl
//	zplrender batch.zpl
//	zplrender -dpi 300 label.zpl
//	zplrender -format jpeg label.zpl
//	cat label.zpl | zplrender -o output.png
//	zplrender -help
//
// Zplrender exits with 0 when every image was written or the help was shown,
// with 2 when the flags could not be parsed, and with 1 for any other
// failure.
package main

import (
	"os"

	"github.com/StirlingMarketingGroup/go-zpl/internal/zplrender"
)

func main() {
	os.Exit(zplrender.Main(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
