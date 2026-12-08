// Package libzpl is what the C library libzpl does with ZPL. The exported C
// functions in cmd/libzpl only pass memory to and from C, so that tests run
// everything else.
//
// RenderPNG returns the first label, as image/gif.Decode returns the first
// frame. RenderAllPNG returns every label, as image/gif.DecodeAll returns
// every frame.
package libzpl

import (
	"bytes"

	zpl "github.com/StirlingMarketingGroup/go-zpl"
	"github.com/StirlingMarketingGroup/go-zpl/render"
)

// RenderPNG returns a PNG image of the first label in data: the label that
// zpl.Parse reads. Width and height are the label's size in dots, and zero
// takes it from the ZPL. The label home (^LH) is not applied. RenderPNG
// returns the renderer's error, such as for a label of more than
// render.MaxDots dots.
//
// For ZPL with several labels, use RenderAllPNG.
func RenderPNG(data string, dpi zpl.DPI, width, height int) ([]byte, error) {
	// Parse returns no error for any input.
	label, _ := zpl.Parse(data)
	return renderPNG(label, dpi, width, height)
}

// RenderAllPNG returns a PNG image of each label in data, in order: every
// ^XA...^XZ block that prints. When no block prints it returns one image, the
// blank one that RenderPNG returns, so its first image is always RenderPNG's.
// It returns no image when a label fails to render.
func RenderAllPNG(data string, dpi zpl.DPI, width, height int) ([][]byte, error) {
	// Neither ParseAll nor Parse returns an error for any input.
	labels, _ := zpl.ParseAll(data)
	if len(labels) == 0 {
		label, _ := zpl.Parse(data)
		labels = []*zpl.Label{label}
	}

	pngs := make([][]byte, len(labels))
	for i, label := range labels {
		png, err := renderPNG(label, dpi, width, height)
		if err != nil {
			return nil, err
		}
		pngs[i] = png
	}
	return pngs, nil
}

// renderPNG returns the PNG image of label, as both RenderPNG and
// RenderAllPNG draw it.
func renderPNG(label *zpl.Label, dpi zpl.DPI, width, height int) ([]byte, error) {
	// Zero dimensions pass through so Renderer applies its documented fallback.
	renderer := render.New(dpi).WithSize(width, height).WithIgnoreLabelHome(true)
	var png bytes.Buffer
	if err := renderer.RenderPNG(label, &png); err != nil {
		return nil, err
	}
	return png.Bytes(), nil
}
