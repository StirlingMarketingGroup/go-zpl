package libzpl

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"testing"

	zpl "github.com/StirlingMarketingGroup/go-zpl"
	"github.com/StirlingMarketingGroup/go-zpl/render"
)

const (
	labelOne   = "^XA^PW400^LL200^FO20,20^A0N,40,40^FDLabel one^FS^XZ"
	labelTwo   = "^XA^PW400^LL200^FO20,20^A0N,40,40^FDLabel two^FS^XZ"
	labelThree = "^XA^PW400^LL200^FO20,20^A0N,40,40^FDLabel three^FS^XZ"

	// labelHome is labelOne with a label home. Its image is labelOne's only
	// when ^LH is not applied.
	labelHome = "^XA^PW400^LL200^LH40,40^FO20,20^A0N,40,40^FDLabel one^FS^XZ"

	// labelCopies is labelOne with a print quantity of three. It is still one
	// label, and one image.
	labelCopies = "^XA^PW400^LL200^PQ3^FO20,20^A0N,40,40^FDLabel one^FS^XZ"

	// labelUnsized has no ^PW and no ^LL, so its image is 4 by 6 inches at
	// the printer's DPI: only such a label shows what the DPI does.
	labelUnsized = "^XA^FO20,20^A0N,40,40^FDLabel one^FS^XZ"

	// noLabel holds one block, and the block prints nothing.
	noLabel = "^XA^PW400^LL200^XZ"

	// noBlock has no ^XA, so it holds no block at all.
	noBlock = "plain text"

	// labelTooLarge is just over the size limit: 3,126 by 32,000 dots, since
	// a label's own length counts up to 32,000. Its image takes 400 MB, so
	// the label is safe to run with the limit gone.
	labelTooLarge = "^XA^PW3126^LL32001^FO20,20^A0N,40,40^FDToo large^FS^XZ"
)

// pngAlone returns the image of the one label in text, made with the public
// API from that text alone. So what a test expects does not come from this
// package, or from the parser of several labels.
func pngAlone(t *testing.T, text string, dpi zpl.DPI, width, height int) []byte {
	t.Helper()
	label, err := zpl.Parse(text)
	if err != nil {
		t.Fatalf("Parse(%q): %v", text, err)
	}
	var buffer bytes.Buffer
	if err := render.New(dpi).WithSize(width, height).WithIgnoreLabelHome(true).RenderPNG(label, &buffer); err != nil {
		t.Fatalf("rendering %q at %d DPI, %d by %d: %v", text, dpi, width, height, err)
	}
	return buffer.Bytes()
}

func TestRenderPNG(t *testing.T) {
	tests := []struct {
		name          string
		data          string
		dpi           zpl.DPI
		width, height int
		want          string      // the label whose image is expected
		wantSize      image.Point // of the image, in dots
	}{
		{name: "one label", data: labelOne, dpi: zpl.DPI203, want: labelOne, wantSize: image.Pt(400, 200)},
		{name: "three labels give the first", data: labelOne + labelTwo + labelThree, dpi: zpl.DPI203, want: labelOne, wantSize: image.Pt(400, 200)},
		{name: "a block that prints nothing is skipped", data: noLabel + labelTwo, dpi: zpl.DPI203, want: labelTwo, wantSize: image.Pt(400, 200)},
		{name: "no block prints", data: noLabel, dpi: zpl.DPI203, want: noLabel, wantSize: image.Pt(400, 200)},
		{name: "no block", data: noBlock, dpi: zpl.DPI203, want: noBlock, wantSize: image.Pt(812, 1218)},
		{name: "empty", data: "", dpi: zpl.DPI203, want: "", wantSize: image.Pt(812, 1218)},
		{name: "the label home is not applied", data: labelHome, dpi: zpl.DPI203, want: labelOne, wantSize: image.Pt(400, 200)},
		{name: "203 DPI", data: labelUnsized, dpi: zpl.DPI203, want: labelUnsized, wantSize: image.Pt(812, 1218)},
		{name: "300 DPI", data: labelUnsized, dpi: zpl.DPI300, want: labelUnsized, wantSize: image.Pt(1200, 1800)},
		{name: "width and height", data: labelOne, dpi: zpl.DPI203, width: 600, height: 300, want: labelOne, wantSize: image.Pt(600, 300)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := RenderPNG(tt.data, tt.dpi, tt.width, tt.height)
			if err != nil {
				t.Fatalf("RenderPNG(%q, %d, %d, %d): %v", tt.data, tt.dpi, tt.width, tt.height, err)
			}
			if !bytes.Equal(got, pngAlone(t, tt.want, tt.dpi, tt.width, tt.height)) {
				t.Errorf("RenderPNG(%q, %d, %d, %d) is not the image of %q", tt.data, tt.dpi, tt.width, tt.height, tt.want)
			}
			config, err := png.DecodeConfig(bytes.NewReader(got))
			if err != nil {
				t.Fatalf("RenderPNG(%q, %d, %d, %d) is not a PNG: %v", tt.data, tt.dpi, tt.width, tt.height, err)
			}
			if size := image.Pt(config.Width, config.Height); size != tt.wantSize {
				t.Errorf("RenderPNG(%q, %d, %d, %d) is %v dots, want %v", tt.data, tt.dpi, tt.width, tt.height, size, tt.wantSize)
			}
		})
	}
}

func TestRenderAllPNG(t *testing.T) {
	tests := []struct {
		name          string
		data          string
		dpi           zpl.DPI
		width, height int
		want          []string // the label of each expected image
	}{
		{name: "three labels", data: labelOne + labelTwo + labelThree, dpi: zpl.DPI203, want: []string{labelOne, labelTwo, labelThree}},
		{name: "one label", data: labelOne, dpi: zpl.DPI203, want: []string{labelOne}},
		{name: "blocks that print nothing are skipped", data: noLabel + labelTwo + noLabel + labelThree, dpi: zpl.DPI203, want: []string{labelTwo, labelThree}},
		{name: "a print quantity does not repeat the image", data: labelCopies + labelTwo, dpi: zpl.DPI203, want: []string{labelOne, labelTwo}},
		{name: "no block prints", data: noLabel, dpi: zpl.DPI203, want: []string{noLabel}},
		{name: "no block", data: noBlock, dpi: zpl.DPI203, want: []string{noBlock}},
		{name: "empty", data: "", dpi: zpl.DPI203, want: []string{""}},
		{name: "the label home is not applied", data: labelHome + labelTwo, dpi: zpl.DPI203, want: []string{labelOne, labelTwo}},
		{name: "300 DPI", data: labelUnsized + labelTwo, dpi: zpl.DPI300, want: []string{labelUnsized, labelTwo}},
		{name: "width and height", data: labelOne + labelTwo, dpi: zpl.DPI203, width: 600, height: 300, want: []string{labelOne, labelTwo}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := RenderAllPNG(tt.data, tt.dpi, tt.width, tt.height)
			if err != nil {
				t.Fatalf("RenderAllPNG(%q, %d, %d, %d): %v", tt.data, tt.dpi, tt.width, tt.height, err)
			}
			if len(got) != len(tt.want) {
				t.Fatalf("RenderAllPNG(%q, %d, %d, %d) gave %d images, want %d", tt.data, tt.dpi, tt.width, tt.height, len(got), len(tt.want))
			}
			for i, want := range tt.want {
				if !bytes.Equal(got[i], pngAlone(t, want, tt.dpi, tt.width, tt.height)) {
					t.Errorf("RenderAllPNG(%q, %d, %d, %d): image %d is not the image of %q", tt.data, tt.dpi, tt.width, tt.height, i+1, want)
				}
			}

			first, err := RenderPNG(tt.data, tt.dpi, tt.width, tt.height)
			if err != nil {
				t.Fatalf("RenderPNG(%q, %d, %d, %d): %v", tt.data, tt.dpi, tt.width, tt.height, err)
			}
			if !bytes.Equal(got[0], first) {
				t.Errorf("RenderAllPNG(%q, %d, %d, %d): the first image is not what RenderPNG returns", tt.data, tt.dpi, tt.width, tt.height)
			}
		})
	}
}

// A render returns the renderer's error and no image when the label cannot
// be drawn.
func TestRenderFails(t *testing.T) {
	const tooLarge = ": want at most 100000000 dots in all (width times height)"
	const belowOne = ": want a width and a height of 1 or more"
	tests := []struct {
		name          string
		data          string
		dpi           zpl.DPI
		width, height int
		want          string // the error
	}{
		{name: "the renderer has no 150 DPI", data: labelOne + labelTwo, dpi: 150, want: "unsupported DPI 150: want 203, 300, or 600"},
		{name: "the ZPL asks for a label over the size limit", data: labelTooLarge, dpi: zpl.DPI203, want: "unsupported label size 3126 by 32000 dots" + tooLarge},
		{name: "the caller asks for a label over the size limit", data: labelOne, dpi: zpl.DPI203, width: 10001, height: 10000, want: "unsupported label size 10001 by 10000 dots" + tooLarge},
		{name: "the largest C int as width and height", data: labelOne, dpi: zpl.DPI203, width: math.MaxInt32, height: math.MaxInt32, want: "unsupported label size 2147483647 by 2147483647 dots" + tooLarge},
		{name: "a negative width", data: labelOne, dpi: zpl.DPI203, width: -1, height: 200, want: "unsupported label size -1 by 200 dots" + belowOne},
		{name: "a negative height", data: labelOne, dpi: zpl.DPI203, width: 400, height: -1, want: "unsupported label size 400 by -1 dots" + belowOne},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, err := RenderPNG(tt.data, tt.dpi, tt.width, tt.height); got != nil || err == nil || err.Error() != tt.want {
				t.Errorf("RenderPNG = %d bytes, %v; want no image and %q", len(got), err, tt.want)
			}
			if got, err := RenderAllPNG(tt.data, tt.dpi, tt.width, tt.height); got != nil || err == nil || err.Error() != tt.want {
				t.Errorf("RenderAllPNG = %d images, %v; want no image and %q", len(got), err, tt.want)
			}
		})
	}
}

// When the second label is over the size limit, RenderPNG gives the first
// label's image, and RenderAllPNG gives no image: not the first one either.
func TestRenderAllFailsAtALaterLabel(t *testing.T) {
	got, err := RenderPNG(labelOne+labelTooLarge, zpl.DPI203, 0, 0)
	if err != nil || !bytes.Equal(got, pngAlone(t, labelOne, zpl.DPI203, 0, 0)) {
		t.Errorf("RenderPNG = %d bytes, %v; want the first label's image", len(got), err)
	}
	if got, err := RenderAllPNG(labelOne+labelTooLarge, zpl.DPI203, 0, 0); got != nil || err == nil {
		t.Errorf("RenderAllPNG = %d images, %v; want no image and an error", len(got), err)
	}
}
