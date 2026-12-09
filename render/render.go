// Package render draws a [zpl.Label] as an image, the way a Zebra printer
// prints it. A render that differs from the print is a bug.
//
// # Usage
//
//	renderer := render.New(zpl.DPI203).WithSize(812, 1218)
//	err := renderer.RenderPNG(label, w)
//
// [Renderer.Render] returns an image with a white background and dark marks.
// Text has gray edges: [Renderer.RenderPNG] writes each pixel as black or
// white. [Renderer.RenderAll] returns one image for each label: pair it with
// [zpl.ParseAll], which splits ZPL that holds several labels.
//
// A Renderer adds the label home (^LH) to the position that a ^FO or a ^FT
// sets, as a printer does. [Renderer.WithIgnoreLabelHome](true) leaves the
// label home out of a preview.
//
// # Label Size
//
// The width and the height of the image come from [Renderer.WithSize]. Where
// that is zero they come from the label, whose ^PW and ^LL set them, and
// where the label has none they are 4 and 6 inches at the Renderer's DPI. A
// label's own length counts up to 32,000 dots: Zebra's guide gives ^LL that
// maximum and says a printer cuts a longer label off.
//
// A render draws an image of up to [MaxDots] dots: its width times its
// height. For a larger one, and for a negative width or height, a render
// returns an error and does not make the image. A caller cannot change the
// limit.
//
// So ZPL that a program did not write can ask for any size up to the limit.
// A render takes 4 bytes for each dot, and a PNG one more: about 500 MB for
// the largest image. To hold a render to less, set both the width and the
// height with WithSize, which the ZPL cannot change. [Renderer.RenderAll]
// holds one image for each label: count the labels before the call, or
// render them one at a time.
//
// The limit is on the image, not on the label's fields. A field that asks
// for a very large font or barcode can take much memory or time on a label
// of any size (issue 77).
//
// # Known Gaps
//
// The renderer does not yet draw these the way a Zebra prints them. Each is
// a bug to fix:
//
//   - Code 39 (^B3), EAN-13 (^BE), UPC-A (^BU) and Interleaved 2 of 5 (^B2)
//     barcodes, and graphic symbols (^GS), are not drawn. The data of each
//     is drawn as text (issues 44 to 47).
//   - Code 128 modes U and D are drawn as mode N (issue 68).
//   - A Code 128's interpretation line is sized by the bar height, not by
//     the module width, and a ^A before the ^BC does not change its font
//     (issue 121).
//   - Reversed text (^FR) is drawn white. A Zebra inverts what is under it,
//     so it prints black on white paper (issue 131).
//   - A QR code at a ^FT is drawn with its last row on the point's row. A
//     Zebra printed one 6.2 dots higher (issue 122).
//   - A Zebra picks a QR code's mask by a rule not yet known. The renderer
//     picks the mask that scores lowest by the first two penalty rules of
//     ISO/IEC 18004. Scored on what a Zebra printed, that rule gives the
//     printed mask for 34 of the 55 QR codes we scanned. A code with another
//     mask reads back the same, but its modules differ from the print (issue
//     128).
//   - A QR code with two switches and no data (^FDAB), or with ASCII in a
//     Kanji part, is not drawn. A Zebra prints one for each: for the first
//     it reads past the field data, and no reader decodes the second. These
//     are printer firmware faults, not rules to copy (issue 128).
//   - A compressed binary graphic (^GFC) is not drawn: Zebra has not
//     published its compression (issue 86). Neither is a graphic recalled
//     with ^XG or ^IM (issue 48).
//   - A :B64: or :Z64: graphic is drawn whatever its CRC, and a ^GF that
//     leaves a count or its bytes per row out is drawn. Zebra's guide says a
//     printer drops a graphic whose CRC does not match, and ignores a ^GF
//     that leaves one of the three out (issue 103).
//   - A circle (^GC) and an ellipse (^GE) are drawn up to 9 dots off a Zebra
//     print near their top and bottom, and a filled ellipse has a white line
//     across its middle (issue 124).
//   - Only font 0 is drawn with shapes traced from Zebra prints. Fonts A to
//     E are drawn with stand-in typefaces, and every other font with font
//     0's typeface (issue 49).
//   - A ^A@, which names a font file, is not read: its text is drawn in the
//     font in force (issue 90).
//   - Some parameters change nothing. Among them are the corner rounding of
//     ^GB, the hanging indent and the justified alignment of ^FB, the check
//     digit of ^BC, the model of ^BQ, the quality level and the aspect ratio
//     of ^BX, the truncation of ^B7 and the menu symbol of ^BO (issue 71).
//   - The label home does not move a field that has no ^FO and no ^FT
//     (issue 69).
//   - A ^FT that leaves a coordinate out is drawn with that coordinate at 0,
//     not after the field before it (issue 88).
//   - ^MU is not read: a label written in inches or millimetres is drawn as
//     if its numbers were dots (issue 91).
//   - Text is read as code page 850 under ^CI0 to ^CI13, as Windows-1252
//     under ^CI27 and as UTF-8 under every other set. The replaced
//     characters of sets 0 to 12, the other code pages, and a ^CI set before
//     the label are not read (issue 79).
//   - ^POI does not turn the image: the label is drawn the right way up.
//
// The issues are at https://github.com/StirlingMarketingGroup/go-zpl/issues.
package render

import (
	"cmp"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io"
	"strings"

	"golang.org/x/image/font"

	zpl "github.com/StirlingMarketingGroup/go-zpl"
)

// MaxDots is the largest image a render draws: its width times its height,
// in dots. A label of 32,000 dots, the longest that ^LL takes, can be 3,125
// dots wide, which is more than 10 inches at 300 DPI.
const MaxDots = 100_000_000

// Renderer holds configuration for rendering ZPL labels to images.
//
// A Renderer is safe for concurrent use by multiple goroutines, except for
// setting its fields and for its configuration methods, WithSize and
// WithIgnoreLabelHome. A render changes neither the Renderer nor the label,
// so goroutines can share both, as long as each command of the label can be
// written by several goroutines at once: a render writes the label's
// commands (see [zpl.Label]).
type Renderer struct {
	// DPI is the printer resolution (203, 300, or 600 dots per inch); zero means
	// DPI203. It sizes the default 4×6 inch canvas when neither the renderer nor
	// the label sets a size, a MaxiCode (^BD), which has a fixed size in
	// millimetres, and the modules of a QR code (^BQ) with no magnification.
	// ZPL coordinates are already in dots and are not scaled.
	DPI zpl.DPI

	// Width is the label width in dots. If zero, uses the label's configured width.
	Width int

	// Height is the label height in dots. If zero, uses the label's configured
	// height, up to 32,000 dots.
	Height int

	// IgnoreLabelHome controls whether ^LH (label home) offsets are applied.
	// When false (default), the label home is added to the position each ^FO
	// and ^FT sets.
	// When true, offsets are ignored for cleaner previews.
	IgnoreLabelHome bool
}

// New creates a new Renderer with the given DPI (203, 300, or 600; zero means
// DPI203). Width and height will be taken from the label if not set.
func New(dpi zpl.DPI) *Renderer {
	return &Renderer{DPI: dpi}
}

// WithSize sets the label dimensions in dots. Zero leaves a dimension to the
// label. A render returns an error for a size it does not draw: see Label
// Size in the package overview.
func (r *Renderer) WithSize(width, height int) *Renderer {
	r.Width = width
	r.Height = height
	return r
}

// WithIgnoreLabelHome sets whether to ignore ^LH label home offsets.
// When false (default), the label home is added to the position each ^FO and
// ^FT sets.
// When true, offsets are ignored for cleaner previews.
func (r *Renderer) WithIgnoreLabelHome(ignore bool) *Renderer {
	r.IgnoreLabelHome = ignore
	return r
}

// Render converts a Label to an image.
// The returned image uses white background with black elements,
// matching thermal label printer output.
//
// Render draws the label as its ZPL reads, so a label built in Go draws as
// the same label written and parsed back: see [zpl.Label.Parsed]. It reads
// one thing from the label as it is given: a width or a height below 0,
// which the label's ZPL leaves out, and which is an error whatever size the
// Renderer has.
//
// Render returns an error when the Renderer's DPI is not zero, 203, 300 or
// 600, when the label's size is one a render does not draw (see Label Size in
// the package overview), and when a command of the label fails to write its
// ZPL. A barcode whose data cannot be encoded and a compressed binary
// graphic (^GFC) are left out of the image, and Render returns no error for
// either.
func (r *Renderer) Render(label *zpl.Label) (image.Image, error) {
	// A zero-value Renderer literal has no DPI; treat it as the 203 DPI default
	// so the fallback canvas is never 0×0.
	dpi := r.DPI
	if dpi == 0 {
		dpi = zpl.DPI203
	}
	switch dpi {
	case zpl.DPI203, zpl.DPI300, zpl.DPI600:
	default:
		return nil, fmt.Errorf("unsupported DPI %d: want 203, 300, or 600", dpi)
	}

	// A size below 0 is the one thing read from the label as it is given.
	// The label's ZPL leaves such a size out, so the label would draw at
	// 4 by 6 inches and hide the mistake.
	if label.Width() < 0 || label.Height() < 0 {
		return nil, fmt.Errorf("unsupported label size %d by %d dots: want a width and a height of 1 or more", label.Width(), label.Height())
	}

	// A label is drawn as its ZPL reads: Parse works out what each field
	// prints, where, and with which data, and the size and the home the
	// label's commands set. From here on, label is that label.
	label, err := label.Parsed()
	if err != nil {
		return nil, err
	}

	// The renderer's own size comes first, then the size the ZPL reads, and
	// then 4 by 6 inches.
	//
	// Zebra's guide gives ^LL at most 32,000 dots and says a printer cuts a
	// longer label off. No print has checked it (issue 65).
	width := cmp.Or(r.Width, label.Width(), zpl.ToDots(4, zpl.UnitInches, dpi))
	height := cmp.Or(r.Height, min(label.Height(), 32000), zpl.ToDots(6, zpl.UnitInches, dpi))

	// A negative size stops here: image.Rect would swap its two ends into a
	// size that can be made, and the division below needs a height above 0.
	if width <= 0 || height <= 0 {
		return nil, fmt.Errorf("unsupported label size %d by %d dots: want a width and a height of 1 or more", width, height)
	}
	// Dividing cannot overflow, as width times height can.
	if width > MaxDots/height {
		return nil, fmt.Errorf("unsupported label size %d by %d dots: want at most %d dots in all (width times height)", width, height, MaxDots)
	}

	canvas, err := newCanvas(width, height)
	if err != nil {
		return nil, err
	}
	canvas.dpi = dpi

	// Apply label home offset (^LH) unless ignored
	// By default, offsets are applied (IgnoreLabelHome = false)
	if !r.IgnoreLabelHome {
		homeX, homeY := label.Home()
		canvas.homeX = homeX
		canvas.homeY = homeY
	}

	// Process all commands
	for _, cmd := range label.Commands() {
		canvas.processCommand(cmd)
	}

	// ^POI is not applied: see Known Gaps in the package overview.
	return canvas.Image(), nil
}

// RenderAll renders multiple labels and returns an image for each. It holds
// every image at once, at 4 bytes for each dot.
func (r *Renderer) RenderAll(labels []*zpl.Label) ([]image.Image, error) {
	images := make([]image.Image, 0, len(labels))
	for _, label := range labels {
		img, err := r.Render(label)
		if err != nil {
			return nil, err
		}
		images = append(images, img)
	}
	return images, nil
}

// RenderPNG renders the label and writes it as a PNG image to the writer.
func (r *Renderer) RenderPNG(label *zpl.Label, w io.Writer) error {
	img, err := r.Render(label)
	if err != nil {
		return err
	}

	// Convert to paletted image (1-bit black/white)
	// This is much faster to encode than RGBA since it's only 2 colors
	rgbaImg := img.(*image.RGBA)
	bounds := rgbaImg.Bounds()
	width := bounds.Dx()
	height := bounds.Dy()

	// Create a 2-color palette (white=0, black=1)
	palette := color.Palette{
		color.RGBA{255, 255, 255, 255}, // index 0: white
		color.RGBA{0, 0, 0, 255},       // index 1: black
	}
	palettedImg := image.NewPaletted(bounds, palette)

	// Fast conversion: operate directly on pixel arrays
	// RGBA is 4 bytes per pixel, Paletted is 1 byte per pixel
	rgbaPix := rgbaImg.Pix
	palPix := palettedImg.Pix
	rgbaStride := rgbaImg.Stride
	palStride := palettedImg.Stride

	for y := 0; y < height; y++ {
		rgbaRow := y * rgbaStride
		palRow := y * palStride
		for x := 0; x < width; x++ {
			// Check if pixel is dark enough to be black
			// RGBA layout: R, G, B, A for each pixel
			// Use threshold of 128 to capture anti-aliased text (gray pixels from font smoothing)
			if rgbaPix[rgbaRow+x*4] < 128 {
				palPix[palRow+x] = 1 // black
			}
			// else leave as 0 (white) - already initialized to zero
		}
	}

	// Use BestSpeed compression
	encoder := &png.Encoder{CompressionLevel: png.BestSpeed}
	return encoder.Encode(w, palettedImg)
}

// RenderJPEG renders the label and writes it as a JPEG image to the writer.
// Quality runs from 1 to 100, where 100 is the best. A value below 1 counts
// as 1, and a value above 100 as 100.
func (r *Renderer) RenderJPEG(label *zpl.Label, w io.Writer, quality int) error {
	img, err := r.Render(label)
	if err != nil {
		return err
	}

	// Clamp quality to valid range
	if quality < 1 {
		quality = 1
	}
	if quality > 100 {
		quality = 100
	}

	return jpeg.Encode(w, img, &jpeg.Options{Quality: quality})
}

// canvas manages the rendering state and image buffer.
type canvas struct {
	img *image.RGBA

	// Current position (set by ^FO or ^FT) and its justification: the
	// command's own z, or the one in force. Like the position, it lasts
	// to the end of the field.
	curX         int
	curY         int
	fieldJustify zpl.Justification
	// The justification in force: what the last ^FW's z set, which a ^FO or
	// a ^FT with no z of its own takes.
	defaultJustify zpl.Justification

	// Label home offset (set by ^LH)
	homeX int
	homeY int

	// The printer's resolution. A MaxiCode has a fixed size in millimetres,
	// and a QR code with no magnification takes its module size from it.
	dpi zpl.DPI

	fontMgr *fontManager

	// The font in force. defaultFont is what ^CF and ^FW set for every field
	// after them: the font, the height and the width of the last ^CF, and the
	// rotation of the last ^FW. fieldFont is the field's own ^A, which ends
	// with the field: a part that is zero takes the default's, so it is the
	// zero ScalableFont when the field has none, and has no Orientation when
	// the ^A names none or a ^FW came after it.
	defaultFont zpl.ScalableFont
	fieldFont   zpl.ScalableFont

	// Field state
	fieldReverse bool
	fieldRFID    bool        // the field has a ^RF: its data goes to an RFID tag and does not print
	fieldBlock   zpl.Command // the next field's *zpl.FieldBlock or *zpl.TextBlock; the later command wins
	useBaseline  bool        // true when position set by ^FT (baseline), false for ^FO (top-left)
	charSet      int         // ^CI. 28 is UTF-8, the default when a label sets none.

	// Barcode defaults (set by ^BY)
	barcodeModuleWidth int
	barcodeRatio       float64 // ^BY wide-to-narrow ratio
	barcodeHeight      int
}

func newCanvas(width, height int) (*canvas, error) {
	img := image.NewRGBA(image.Rect(0, 0, width, height))

	// Fill with white background using draw.Draw (faster than pixel-by-pixel)
	draw.Draw(img, img.Bounds(), &image.Uniform{color.RGBA{255, 255, 255, 255}}, image.Point{}, draw.Src)

	fonts, err := parseFontsOnce()
	if err != nil {
		return nil, fmt.Errorf("failed to initialize fonts: %w", err)
	}

	return &canvas{
		img: img,
		fontMgr: &fontManager{
			fontSet:      fonts,
			faceCache:    make(map[faceCacheKey]font.Face),
			faceCacheCJK: make(map[int]font.Face),
		},
		defaultFont:        zpl.ScalableFont{Font: zpl.Font0, Orientation: zpl.OrientationNormal},
		defaultJustify:     zpl.JustifyLeft,
		charSet:            zpl.CharSetUTF8,
		barcodeModuleWidth: 2, // Default module width
		barcodeRatio:       3.0,
		barcodeHeight:      100,
	}, nil
}

// Image returns the rendered image.
func (c *canvas) Image() image.Image {
	return c.img
}

// processCommand handles a single ZPL command.
func (c *canvas) processCommand(cmd zpl.Command) {
	switch v := cmd.(type) {
	case *zpl.FieldOrigin:
		c.curX = v.X + c.homeX
		c.curY = v.Y + c.homeY
		c.useBaseline = false
		c.fieldJustify = c.justification(v.Justification)

	case *zpl.FieldTypeset:
		c.curX = v.X + c.homeX
		c.curY = v.Y + c.homeY
		c.useBaseline = true
		c.fieldJustify = c.justification(v.Justification)

	case *zpl.ScalableFont:
		c.fieldFont = *v

	case *zpl.ChangeFont:
		if v.Font != 0 {
			c.defaultFont.Font = v.Font
		}
		if v.NamesSize() {
			c.defaultFont.Height, c.defaultFont.Width = v.Height, v.Width
		}

	case *zpl.FieldData:
		if !c.fieldRFID {
			c.drawText(v.Data)
		}

	case *zpl.FieldReverse:
		c.fieldReverse = true

	case *zpl.RFID:
		c.fieldRFID = true

	case *zpl.FieldDirection:
		if v.Orientation != 0 {
			c.defaultFont.Orientation = v.Orientation
			// A ^FW after the field's ^A turns the field: the later of the two wins.
			c.fieldFont.Orientation = 0
		}
		c.defaultJustify = c.justification(v.Justification)

	case *zpl.GraphicBox:
		c.drawBox(v)

	case *zpl.GraphicCircle:
		c.drawCircle(v)

	case *zpl.GraphicDiagonalLine:
		c.drawDiagonalLine(v)

	case *zpl.GraphicEllipse:
		c.drawEllipse(v)

	case *zpl.BarcodeDefault:
		c.setBarcodeDefault(v)

	case *zpl.BarcodeCode128:
		c.drawBarcode128(v, c.barcodeModuleWidth)

	case *zpl.GraphicField:
		c.drawGraphicField(v)

	case *zpl.BarcodeMaxiCode:
		c.drawMaxiCode(v)

	case *zpl.BarcodeQR:
		c.drawQRCode(v)

	case *zpl.BarcodeDataMatrix:
		c.drawDataMatrix(v)

	case *zpl.BarcodePDF417:
		c.drawPDF417(v)

	case *zpl.BarcodeAztec:
		c.drawAztec(v)

	case *zpl.BarcodeCodabar:
		c.drawCodabar(v)

	case *zpl.FieldGroup:
		for _, inner := range v.Commands {
			c.processCommand(inner)
		}

	case *zpl.Comment:
		// Comments are ignored

	case *zpl.FieldBlock:
		c.fieldBlock = v

	case *zpl.TextBlock:
		c.fieldBlock = v

	case *zpl.CharacterSet:
		c.charSet = v.CharSet
	}

	if zpl.EndsField(cmd) {
		c.endField()
	}
}

// justification returns the justification that a ^FO, a ^FT or a ^FW gives
// with z: left or right. The command writes no z for any other value, so for
// one the justification is the one in force.
func (c *canvas) justification(z zpl.Justification) zpl.Justification {
	if z == zpl.JustifyLeft || z == zpl.JustifyRight {
		return z
	}
	return c.defaultJustify
}

// endField clears what applies to a single field once the field ends: its ^A,
// ^FB, ^FR and ^RF, and its position: a field with no ^FO or ^FT prints at
// 0,0 (issue 65). See [zpl.EndsField].
func (c *canvas) endField() {
	c.fieldBlock = nil
	c.fieldReverse = false
	c.fieldRFID = false
	c.fieldFont = zpl.ScalableFont{}
	c.curX, c.curY = 0, 0
	c.useBaseline = false
	c.fieldJustify = 0
}

// drawText draws text at the current position in the font in force: the
// field's ^A, and what it leaves out from the defaults that ^CF and ^FW set.
func (c *canvas) drawText(text string) {
	if text == "" {
		return
	}

	// Text under a set that has no encoding is drawn as it is, as UTF-8.
	if textEncoding, err := zpl.CharacterSetEncoding(c.charSet); err == nil {
		text, _ = textEncoding.NewDecoder().String(text)
	}

	textFont := c.defaultFont
	if c.fieldFont.Font != 0 {
		textFont.Font = c.fieldFont.Font
	}
	if c.fieldFont.Orientation != 0 {
		textFont.Orientation = c.fieldFont.Orientation
	}
	if c.fieldFont.Height != 0 || c.fieldFont.Width != 0 {
		textFont.Height, textFont.Width = c.fieldFont.Height, c.fieldFont.Width
	}
	textFont.Height, textFont.Width = fontSize(textFont.Font, textFont.Height, textFont.Width)

	switch block := c.fieldBlock.(type) {
	case *zpl.FieldBlock:
		if block.Width > 0 {
			c.drawFieldBlock(text, block, textFont)
			return
		}
	case *zpl.TextBlock:
		c.drawTextBlock(text, block, textFont)
		return
	}

	x := c.curX
	y := c.curY
	// Right justification puts the right of a text field that has no block
	// at its point: under ^FO the top right corner of its box, under ^FT the
	// end of its baseline. A ^FB block keeps its own alignment, and
	// drawTextBlock aligns a ^TB.
	if c.fieldJustify == zpl.JustifyRight {
		tw := c.fontMgr.measureTextWidth(text, textFont.Font, textFont.Height, textFont.Width)
		switch textFont.Orientation {
		case zpl.OrientationRotated90:
			if c.useBaseline {
				y -= tw
			} else {
				x -= textFont.Height
			}
		case zpl.OrientationRotated180:
			if c.useBaseline {
				x += tw
			} else {
				x -= tw
			}
		case zpl.OrientationRotated270:
			if c.useBaseline {
				y += tw
			} else {
				x -= textFont.Height
			}
		default:
			x -= tw
		}
	}

	c.fontMgr.drawText(c.img, text, x, y, textFont.Font, textFont.Height, textFont.Width, textFont.Orientation, c.fieldReverse, c.useBaseline)
}

// drawFieldBlock lays out a ^FB once, then maps each line into the field orientation.
// ^FT anchors the baseline of the last possible line (maxLines-1), not line 0.
func (c *canvas) drawFieldBlock(text string, block *zpl.FieldBlock, textFont zpl.ScalableFont) {
	maxLines := max(1, block.MaxLines)
	lines := c.layoutFieldBlockLines(text, block.Width, textFont)

	pitch := textFont.Height + block.LineSpacing
	x := c.curX
	y := c.curY
	for i, line := range lines {
		tw := 0
		if line != "" {
			tw = c.fontMgr.measureTextWidth(line, textFont.Font, textFont.Height, textFont.Width)
		}
		u := 0
		switch block.Justification {
		case zpl.JustifyRight:
			u = block.Width - tw
		case zpl.JustifyCenter:
			u = (block.Width - tw) / 2
		}
		// A Zebra prints every line past the last one on top of it.
		i = min(i, maxLines-1)
		back := maxLines - 1 - i
		var lx, ly int
		switch textFont.Orientation {
		case zpl.OrientationRotated90:
			lx = x + back*pitch
			ly = y + u
		case zpl.OrientationRotated180:
			ly = y + back*pitch
			if c.useBaseline {
				lx = x - u
			} else {
				lx = x + block.Width - u - tw
			}
		case zpl.OrientationRotated270:
			if c.useBaseline {
				lx = x - back*pitch
				ly = y - u
			} else {
				lx = x + i*pitch
				ly = y + block.Width - u - tw
			}
		default:
			lx = x + u
			if c.useBaseline {
				ly = y - back*pitch
			} else {
				ly = y + i*pitch
			}
		}
		c.fontMgr.drawText(c.img, line, lx, ly, textFont.Font, textFont.Height, textFont.Width, textFont.Orientation, c.fieldReverse, c.useBaseline)
	}
}

// drawTextBlock lays out a ^TB the way a Zebra ZP 450 prints it: lines sit
// one font height apart, \& is literal text, and whatever passes the block's
// edge is cut off.
//
// A ^TB has no alignment of its own. Zebra's guide: "Justification of ^TB
// command comes from ^FO, ^FT, or ^FN command." So in a right-justified field
// each line ends at the block's far side. No print has checked it (issue 65).
func (c *canvas) drawTextBlock(text string, block *zpl.TextBlock, textFont zpl.ScalableFont) {
	orient := textFont.Orientation
	if block.Orientation != 0 {
		orient = block.Orientation
	}

	// The block as it sits on the label. ^FO gives its top-left corner;
	// ^FT gives the corner where the last line would start.
	area := image.Rect(0, 0, block.Width, block.Height)
	switch orient {
	case zpl.OrientationRotated90:
		area = image.Rect(0, 0, block.Height, block.Width)
	case zpl.OrientationRotated180:
		if c.useBaseline {
			area = area.Sub(image.Pt(block.Width, 0))
		}
	case zpl.OrientationRotated270:
		area = image.Rect(0, 0, block.Height, block.Width)
		if c.useBaseline {
			area = area.Sub(image.Pt(block.Height, block.Width))
		}
	default:
		if c.useBaseline {
			area = area.Sub(image.Pt(0, block.Height))
		}
		// An upright block prints a tenth of the font height below its origin.
		area = area.Add(image.Pt(0, textFont.Height/10))
	}
	area = area.Add(image.Pt(c.curX, c.curY))
	clipped := c.img.SubImage(area).(*image.RGBA)

	for i, line := range c.wrapFieldBlockSegment(text, block.Width, textFont) {
		down := i * textFont.Height
		if down >= block.Height {
			break
		}
		tw := c.fontMgr.measureTextWidth(line, textFont.Font, textFont.Height, textFont.Width)
		// The line starts this far along the block, in its reading direction.
		indent := 0
		if c.fieldJustify == zpl.JustifyRight {
			indent = block.Width - tw
		}
		var lx, ly int
		switch orient {
		case zpl.OrientationRotated90:
			lx, ly = area.Max.X-textFont.Height-down, area.Min.Y+indent
		case zpl.OrientationRotated180:
			lx, ly = area.Max.X-tw-indent, area.Max.Y-textFont.Height-down
		case zpl.OrientationRotated270:
			lx, ly = area.Min.X+down, area.Max.Y-tw-indent
		default:
			lx, ly = area.Min.X+indent, area.Min.Y+down
		}
		c.fontMgr.drawText(clipped, line, lx, ly, textFont.Font, textFont.Height, textFont.Width, orient, c.fieldReverse, false)
	}
}

// layoutFieldBlockLines splits text on ZPL \& hard breaks and word-wraps each
// segment to the field block width.
func (c *canvas) layoutFieldBlockLines(text string, width int, textFont zpl.ScalableFont) []string {
	// Split on literal \&; a trailing \& yields no trailing empty line.
	segments := strings.Split(text, `\&`)
	if len(segments) > 0 && segments[len(segments)-1] == "" {
		segments = segments[:len(segments)-1]
	}

	lines := make([]string, 0, len(segments))
	for _, seg := range segments {
		wrapped := c.wrapFieldBlockSegment(seg, width, textFont)
		lines = append(lines, wrapped...)
	}
	return lines
}

// wrapFieldBlockSegment greedy word-wraps a single segment to maxWidth.
// Breaks on spaces; a single word wider than maxWidth breaks at the last
// character that fits.
func (c *canvas) wrapFieldBlockSegment(text string, maxWidth int, textFont zpl.ScalableFont) []string {
	if text == "" {
		return []string{""}
	}

	measure := func(s string) int {
		return c.fontMgr.measureTextWidth(s, textFont.Font, textFont.Height, textFont.Width)
	}

	// Fast path: already fits
	if measure(text) <= maxWidth {
		return []string{text}
	}

	words := strings.Split(text, " ")
	var lines []string
	var current string

	flush := func() {
		if current != "" {
			lines = append(lines, current)
			current = ""
		}
	}

	for _, word := range words {
		// Character-break a word that exceeds the width on its own
		if measure(word) > maxWidth {
			flush()
			parts := breakWordToWidth(word, maxWidth, measure)
			for i, part := range parts {
				if i < len(parts)-1 {
					lines = append(lines, part)
				} else {
					current = part
				}
			}
			continue
		}

		if current == "" {
			current = word
			continue
		}

		trial := current + " " + word
		if measure(trial) <= maxWidth {
			current = trial
		} else {
			lines = append(lines, current)
			current = word
		}
	}
	flush()

	if len(lines) == 0 {
		return []string{""}
	}
	return lines
}

// breakWordToWidth splits a single word into pieces that each fit maxWidth.
func breakWordToWidth(word string, maxWidth int, measure func(string) int) []string {
	if word == "" {
		return []string{""}
	}
	if measure(word) <= maxWidth {
		return []string{word}
	}

	var parts []string
	var current string
	for _, r := range word {
		trial := current + string(r)
		if current != "" && measure(trial) > maxWidth {
			parts = append(parts, current)
			current = string(r)
		} else {
			current = trial
		}
	}
	if current != "" {
		parts = append(parts, current)
	}
	if len(parts) == 0 {
		return []string{word}
	}
	return parts
}

// drawBox renders a graphic box at the field's position.
func (c *canvas) drawBox(box *zpl.GraphicBox) {
	// A box is never narrower or shorter than its border: ^GB812,1,8 is a
	// line 8 dots thick, and a width or height of 0 is a line of the border's thickness.
	t := box.Thickness
	w := max(box.Width, t)
	h := max(box.Height, t)
	at := c.fieldTurn(image.Rect(0, 0, w, h), zpl.OrientationNormal).offset
	x := at.X
	y := at.Y
	isWhite := box.Color == zpl.LineColorWhite

	// For filled boxes (thickness >= min dimension / 2)
	if t >= w/2 || t >= h/2 {
		// Draw filled rectangle
		for dy := 0; dy < h; dy++ {
			for dx := 0; dx < w; dx++ {
				c.setPixel(x+dx, y+dy, isWhite)
			}
		}
		return
	}

	// Draw outline box
	// Top edge
	for dy := 0; dy < t; dy++ {
		for dx := 0; dx < w; dx++ {
			c.setPixel(x+dx, y+dy, isWhite)
		}
	}
	// Bottom edge
	for dy := h - t; dy < h; dy++ {
		for dx := 0; dx < w; dx++ {
			c.setPixel(x+dx, y+dy, isWhite)
		}
	}
	// Left edge
	for dy := t; dy < h-t; dy++ {
		for dx := 0; dx < t; dx++ {
			c.setPixel(x+dx, y+dy, isWhite)
		}
	}
	// Right edge
	for dy := t; dy < h-t; dy++ {
		for dx := w - t; dx < w; dx++ {
			c.setPixel(x+dx, y+dy, isWhite)
		}
	}
}

// setPixel sets a pixel, handling field reverse (^FR) by XOR-ing with existing pixels.
func (c *canvas) setPixel(px, py int, isWhite bool) {
	if px < 0 || px >= c.img.Bounds().Max.X || py < 0 || py >= c.img.Bounds().Max.Y {
		return
	}

	// ^FR inverts the background - black becomes white, white becomes black
	if c.fieldReverse {
		existing := c.img.RGBAAt(px, py)
		if existing.R == 0 && existing.G == 0 && existing.B == 0 {
			// Black -> White
			c.img.Set(px, py, color.RGBA{255, 255, 255, 255})
		} else {
			// White -> Black
			c.img.Set(px, py, color.RGBA{0, 0, 0, 255})
		}
		return
	}

	// Normal drawing
	if isWhite {
		c.img.Set(px, py, color.RGBA{255, 255, 255, 255})
	} else {
		c.img.Set(px, py, color.RGBA{0, 0, 0, 255})
	}
}

// drawCircle renders a graphic circle at the field's position.
func (c *canvas) drawCircle(circle *zpl.GraphicCircle) {
	at := c.fieldTurn(image.Rect(0, 0, circle.Diameter, circle.Diameter), zpl.OrientationNormal).offset
	cx := at.X + circle.Diameter/2
	cy := at.Y + circle.Diameter/2
	r := circle.Diameter / 2
	t := circle.Thickness
	isWhite := circle.Color == zpl.LineColorWhite

	rOuter := r
	rInner := r - t
	if rInner < 0 {
		rInner = 0
	}

	for dy := -r; dy <= r; dy++ {
		for dx := -r; dx <= r; dx++ {
			dist := dx*dx + dy*dy
			if dist <= rOuter*rOuter && dist >= rInner*rInner {
				c.setPixel(cx+dx, cy+dy, isWhite)
			}
		}
	}
}

// drawDiagonalLine renders a diagonal line at the field's position.
func (c *canvas) drawDiagonalLine(line *zpl.GraphicDiagonalLine) {
	w := line.Width
	h := line.Height
	at := c.fieldTurn(image.Rect(0, 0, w, h), zpl.OrientationNormal).offset
	t := line.Thickness
	isWhite := line.Color == zpl.LineColorWhite
	isRight := line.Orientation == zpl.DiagonalRightLeaning

	// A Zebra prints each row of the line t dots wide, from where the row
	// starts to the right. R leans right, as "/": its top row starts at w-1,
	// and each row down starts w/h dots further left. L leans left, as "\":
	// its top row starts at 1, and each row down starts w/h dots further
	// right. A print of ^GD64,40,4 shows these starts and widths in every row.
	for dy := range h {
		along := (dy*w + h/2) / h // dy*w/h, rounded
		start := 1 + along
		if isRight {
			start = w - 1 - along
		}
		for dx := range t {
			c.setPixel(at.X+start+dx, at.Y+dy, isWhite)
		}
	}
}

// drawEllipse renders an ellipse at the field's position.
func (c *canvas) drawEllipse(ellipse *zpl.GraphicEllipse) {
	at := c.fieldTurn(image.Rect(0, 0, ellipse.Width, ellipse.Height), zpl.OrientationNormal).offset
	cx := at.X + ellipse.Width/2
	cy := at.Y + ellipse.Height/2
	rx := ellipse.Width / 2
	ry := ellipse.Height / 2
	t := ellipse.Thickness
	isWhite := ellipse.Color == zpl.LineColorWhite

	for dy := -ry; dy <= ry; dy++ {
		for dx := -rx; dx <= rx; dx++ {
			// Ellipse equation: (x/rx)^2 + (y/ry)^2 = 1
			outer := float64(dx*dx)/float64(rx*rx) + float64(dy*dy)/float64(ry*ry)
			innerRx := rx - t
			innerRy := ry - t
			if innerRx < 1 {
				innerRx = 1
			}
			if innerRy < 1 {
				innerRy = 1
			}
			inner := float64(dx*dx)/float64(innerRx*innerRx) + float64(dy*dy)/float64(innerRy*innerRy)

			if outer <= 1.0 && inner >= 1.0 {
				c.setPixel(cx+dx, cy+dy, isWhite)
			}
		}
	}
}

// drawGraphicField renders a bitmap graphic field at the field's position. A
// compressed binary graphic (^GFC) draws nothing: Zebra has not published
// its compression (issue 86).
func (c *canvas) drawGraphicField(gf *zpl.GraphicField) {
	bitmap := gf.Bitmap()
	// Bitmap's rows are one byte when BytesPerRow is 0 or less.
	rowBytes := max(gf.BytesPerRow, 1)
	// The image area is the graphic's count of bytes, in whole rows: a last
	// row that is not full counts. A graphic that sets no count is the bytes
	// it holds.
	n := max(gf.TotalBytes, len(bitmap))
	rows := n / rowBytes
	if n%rowBytes != 0 {
		rows++
	}
	at := c.fieldTurn(image.Rect(0, 0, 8*rowBytes, rows), zpl.OrientationNormal).offset
	// The bytes of a row from this column on are past the label's right edge.
	// The sum is in int64 so that it cannot overflow a 32-bit int.
	offLabel := (int64(c.img.Bounds().Max.X) - int64(at.X) + 7) / 8
	for i, b := range bitmap {
		column := i % rowBytes
		if int64(column) >= offLabel {
			continue
		}
		x, y := at.X+8*column, at.Y+i/rowBytes
		for bit := range 8 {
			if b&(0x80>>bit) != 0 {
				c.setPixel(x+bit, y, false)
			}
		}
	}
}
