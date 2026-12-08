package render

import (
	"image"
	"testing"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/oned"
)

// A Codabar barcode reads back as the symbol it encodes, start and stop
// characters included, at a ^FO or a ^FT, and turned by ^FW.
func TestCodabarReadsBack(t *testing.T) {
	tests := []struct {
		src  string
		want string
	}{
		{"^XA^FO40,20^BY2,3^BKN,N,80,N,N,A,B^FD123456^FS^XZ", "A123456B"},
		{"^XA^FO40,20^BY3,2.5^BKN,N,80,N,N,C,D^FD31-$:/.+^FS^XZ", "C31-$:/.+D"},
		{"^XA^FO40,20^BY2,3^BKN,N,80,N,N,B,D^FDB0000000000000430D^FS^XZ", "B0000000000000430D"},
		{"^XA^FT40,150^BY2,3^BKN,N,80,N,N,A,B^FD123456^FS^XZ", "A123456B"},
		{"^XA^FWR^FO100,40^BY2,3^BK,N,80,N,N,A,B^FD123456^FS^XZ", "A123456B"},
	}
	hints := map[gozxing.DecodeHintType]interface{}{
		gozxing.DecodeHintType_TRY_HARDER:               true,
		gozxing.DecodeHintType_RETURN_CODABAR_START_END: true,
	}
	for _, tt := range tests {
		t.Run(tt.src, func(t *testing.T) {
			bmp, err := gozxing.NewBinaryBitmapFromImage(renderLabel(t, tt.src))
			if err != nil {
				t.Fatal(err)
			}
			result, err := oned.NewCodaBarReader().Decode(bmp, hints)
			if err != nil {
				t.Fatalf("decode: %v", err)
			}
			if got := result.GetText(); got != tt.want {
				t.Errorf("decoded %q, want %q", got, tt.want)
			}
		})
	}
}

// Data that is not Codabar, a start character that is not A to D, and a
// module width of 0 draw nothing.
func TestCodabarDrawsNothing(t *testing.T) {
	blank := renderLabel(t, "^XA^XZ")
	for _, src := range []string{
		"^XA^FO40,20^BY2,3^BKN,N,80,N,N,A,A^FD12X4^FS^XZ",
		"^XA^FO40,20^BY2,3^BKN,N,80,N,N,A,A^FD12A4^FS^XZ",
		"^XA^FO40,20^BY2,3^BKN,N,80,N,N,A,A^FDB12A4D^FS^XZ",
		"^XA^FO40,20^BY2,3^BKN,N,80,N,N,A,A^FD^FS^XZ",
		"^XA^FO40,20^BY2,3^BKN,N,80,N,N,0,1^FD123^FS^XZ",
		"^XA^FO40,20^BY0,3^BKN,N,80,N,N,A,A^FD123^FS^XZ",
	} {
		t.Run(src, func(t *testing.T) {
			if !imagesEqual(renderLabel(t, src), blank) {
				t.Error("the barcode draws")
			}
		})
	}
}

// The interpretation line is drawn below the bars, or above them, and not at
// all when it is off.
func TestCodabarInterpretationLine(t *testing.T) {
	below, above := image.Rect(0, 130, 812, 200), image.Rect(0, 0, 812, 50)
	off := renderLabel(t, "^XA^FO40,50^BY2,3^BKN,N,80,N,N,A,A^FD123^FS^XZ")
	for _, line := range []image.Rectangle{below, above} {
		if _, err := findBlackBounds(off, line); err == nil {
			t.Errorf("a barcode with no interpretation line draws in %v", line)
		}
	}
	if _, err := findBlackBounds(renderLabel(t, "^XA^FO40,50^BY2,3^BKN,N,80,Y,N,A,A^FD123^FS^XZ"), below); err != nil {
		t.Error("the line is not drawn below the bars")
	}
	if _, err := findBlackBounds(renderLabel(t, "^XA^FO40,50^BY2,3^BKN,N,80,Y,Y,A,A^FD123^FS^XZ"), above); err != nil {
		t.Error("the line is not drawn above the bars")
	}

	// A tall barcode has a tall line, which stays clear of the bars.
	bars := image.Rect(0, 100, 812, 400)
	tallOff := cropImage(renderLabel(t, "^XA^FO100,100^BKN,N,300,N,N,A,A^FD123456^FS^XZ"), bars)
	for _, src := range []string{
		"^XA^FO100,100^BKN,N,300,Y,Y,A,A^FD123456^FS^XZ",
		"^XA^FO100,100^BKN,N,300,Y,N,A,A^FD123456^FS^XZ",
	} {
		if !imagesEqual(cropImage(renderLabel(t, src), bars), tallOff) {
			t.Errorf("%s: the line reaches into the bars", src)
		}
	}
}

// A turned Codabar is the upright one, bars and line, turned: the same dots.
func TestCodabarTurns(t *testing.T) {
	dots := func(orientation string) image.Image {
		img := renderLabel(t, "^XA^FO300,300^BY2,3^BK"+orientation+",N,80,Y,N,A,B^FD123^FS^XZ")
		box, err := findBlackBounds(img, img.Bounds())
		if err != nil {
			t.Fatal(err)
		}
		return cropImage(img, box)
	}
	upright := dots("N")
	for orientation, want := range map[string]image.Image{
		"R": rotateImage90CW(upright), "I": rotateImage180(upright), "B": rotateImage270CW(upright),
	} {
		if !imagesEqual(dots(orientation), want) {
			t.Errorf("^BK%s is not the upright barcode turned", orientation)
		}
	}
}

// A wide bar is the module width times the ^BY ratio, rounded. A ratio
// outside 2.0 to 3.0 is clamped into that range.
func TestCodabarWideBar(t *testing.T) {
	tests := []struct {
		src          string
		narrow, wide int
	}{
		{"^XA^FO40,20^BY3,2.5^BKN,N,80,N,N,A,A^FD123^FS^XZ", 3, 8},
		{"^XA^FO40,20^BY2,1.5^BKN,N,80,N,N,A,A^FD123^FS^XZ", 2, 4},
		{"^XA^FO40,20^BY3,4^BKN,N,80,N,N,A,A^FD123^FS^XZ", 3, 9},
		{"^XA^FO40,20^BY2,NaN^BKN,N,80,N,N,A,A^FD123^FS^XZ", 2, 4},
	}
	for _, tt := range tests {
		t.Run(tt.src, func(t *testing.T) {
			if narrow, wide := barWidths(renderLabel(t, tt.src), 60); narrow != tt.narrow || wide != tt.wide {
				t.Errorf("bars are %d and %d dots, want narrow %d and wide %d", narrow, wide, tt.narrow, tt.wide)
			}
		})
	}
}

// The bars of A123A, with 2-dot narrow and 6-dot wide elements, are 126 dots
// long. A height of 0 uses the ^BY height, and 100 when that is 0 too. ^FO
// gives the top left corner of the bars, turned or not, and ^FT the left end
// of their base, which is on the point's row.
func TestCodabarBars(t *testing.T) {
	tests := []struct {
		src  string
		want image.Rectangle
	}{
		{"^XA^FO40,20^BKN,N,0,N^FD123^FS^XZ", image.Rect(40, 20, 166, 120)},
		{"^XA^FO40,20^BY2,3,40^BKN,N,0,N^FD123^FS^XZ", image.Rect(40, 20, 166, 60)},
		{"^XA^FO40,20^BY2,3,0^BKN,N,0,N^FD123^FS^XZ", image.Rect(40, 20, 166, 120)},
		{"^XA^FT40,150^BY2,3^BKN,N,80,N^FD123^FS^XZ", image.Rect(40, 71, 166, 151)},
		{"^XA^FO40,20^BY2,3^BKR,N,80,N^FD123^FS^XZ", image.Rect(40, 20, 120, 146)},
		{"^XA^FWR^FO40,20^BY2,3^BK,N,80,N^FD123^FS^XZ", image.Rect(40, 20, 120, 146)},
	}
	for _, tt := range tests {
		t.Run(tt.src, func(t *testing.T) {
			img := renderLabel(t, tt.src)
			if bars, err := findBlackBounds(img, img.Bounds()); err != nil || bars != tt.want {
				t.Errorf("bars %v, %v, want %v", bars, err, tt.want)
			}
		})
	}
}

// barWidths returns the narrowest and the widest black run on row y of img.
func barWidths(img image.Image, y int) (narrow, wide int) {
	run := 0
	for x := img.Bounds().Min.X; x <= img.Bounds().Max.X; x++ {
		if x < img.Bounds().Max.X && isBlack(img.At(x, y)) {
			run++
			continue
		}
		if run > 0 {
			if narrow == 0 || run < narrow {
				narrow = run
			}
			wide = max(wide, run)
			run = 0
		}
	}
	return narrow, wide
}
