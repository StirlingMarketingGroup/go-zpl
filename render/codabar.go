package render

import (
	"image"
	"image/draw"
	"math"
	"math/bits"

	"golang.org/x/image/font"

	zpl "github.com/StirlingMarketingGroup/go-zpl"
)

// codabarPatterns holds each Codabar character's seven elements, bar first,
// as bits from the most significant: 1 is a wide element.
var codabarPatterns = map[byte]uint8{
	'0': 0b0000011,
	'1': 0b0000110,
	'2': 0b0001001,
	'3': 0b1100000,
	'4': 0b0010010,
	'5': 0b1000010,
	'6': 0b0100001,
	'7': 0b0100100,
	'8': 0b0110000,
	'9': 0b1001000,
	'-': 0b0001100,
	'$': 0b0011000,
	':': 0b1000101,
	'/': 0b1010001,
	'.': 0b1010100,
	'+': 0b0010101,
	'A': 0b0011010,
	'B': 0b0101001,
	'C': 0b0001011,
	'D': 0b0001110,
}

// isCodabarStartStop reports whether c is a Codabar start or stop character.
func isCodabarStartStop(c rune) bool {
	return 'A' <= c && c <= 'D'
}

// codabarSymbol returns the characters a Codabar barcode encodes: the start
// character, the data and the stop character, or the data alone when it is at
// least two characters long and starts and ends with A, B, C or D. ok is
// false when the data is empty, when the start or the stop character is not
// A, B, C or D, when a character has no pattern, or when A, B, C or D is
// inside the data.
func codabarSymbol(bc *zpl.BarcodeCodabar) (symbol string, ok bool) {
	if bc.Data == "" {
		return "", false
	}
	symbol = bc.Data
	if len(symbol) < 2 || !isCodabarStartStop(rune(symbol[0])) || !isCodabarStartStop(rune(symbol[len(symbol)-1])) {
		if !isCodabarStartStop(bc.Start) || !isCodabarStartStop(bc.Stop) {
			return "", false
		}
		symbol = string(bc.Start) + bc.Data + string(bc.Stop)
	}
	for i := 0; i < len(symbol); i++ {
		_, known := codabarPatterns[symbol[i]]
		if !known || (isCodabarStartStop(rune(symbol[i])) && i > 0 && i < len(symbol)-1) {
			return "", false
		}
	}
	return symbol, true
}

// drawCodabar draws an ANSI Codabar barcode (^BK) at the field's position,
// turned as its field is, as drawBarcode128 draws a Code 128. A narrow
// element is the ^BY module width, and a wide one that width times the ^BY
// ratio, rounded. A narrow space separates characters. The ratio is clamped
// to 2.0 to 3.0, the range Zebra's guide accepts for ^BY, so a wide element
// is always wider than a narrow one. The interpretation line is the symbol,
// start and stop characters included.
func (c *canvas) drawCodabar(bc *zpl.BarcodeCodabar) {
	symbol, ok := codabarSymbol(bc)
	narrow := c.barcodeModuleWidth
	if !ok || narrow <= 0 {
		return
	}
	ratio := c.barcodeRatio
	switch {
	case math.IsNaN(ratio), ratio < 2:
		ratio = 2
	case ratio > 3:
		ratio = 3
	}
	wide := int(math.Round(float64(narrow) * ratio))

	height := bc.Height
	if height == 0 {
		height = c.barcodeHeight
	}
	if height == 0 {
		height = 100
	}

	// The length of the bars: a character is seven elements, and a narrow
	// space separates two characters.
	width := (len(symbol) - 1) * narrow
	for i := 0; i < len(symbol); i++ {
		wides := bits.OnesCount8(codabarPatterns[symbol[i]])
		width += (7-wides)*narrow + wides*wide
	}

	// The barcode is laid out upright, from the top left corner of its bars,
	// and each part is turned as it is drawn. A bar is filled straight onto
	// the label, which cuts it off at the edge.
	t := c.barcodeTurn(image.Rect(0, 0, width, height), bc.Orientation)
	x := 0
	for i := 0; i < len(symbol); i++ {
		pattern := codabarPatterns[symbol[i]]
		for bit := 6; bit >= 0; bit-- {
			w := narrow
			if pattern&(1<<bit) != 0 {
				w = wide
			}
			// A character starts with a bar, and bars and spaces alternate.
			if bit%2 == 0 {
				draw.Draw(c.img, t.rect(image.Rect(x, 0, x+w, height)), image.Black, image.Point{}, draw.Src)
			}
			x += w
		}
		x += narrow
	}

	if !bc.PrintInterpretation {
		return
	}

	// The line is a sixth of the bar height high, from 18 to 40 dots, and 5
	// dots clear of the bars. An estimate of its width centers it.
	textHeight := min(max(height/6, 18), 40)
	textY := height + 5
	if bc.InterpretationAbove {
		textY = -5 - textHeight
	}
	textX := (width - len(symbol)*textHeight*6/10) / 2

	// The line turns with the bars, in the box that its text is drawn in.
	if face, err := c.fontMgr.getFace(zpl.FontA, textHeight); err == nil {
		line := image.Rect(textX, textY, textX+font.MeasureString(face, symbol).Round(), textY+textHeight)
		at := t.rect(line).Min
		c.fontMgr.drawText(c.img, symbol, at.X, at.Y, zpl.FontA, textHeight, textHeight, t.orient, false, false)
	}
}
