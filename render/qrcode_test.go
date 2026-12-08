package render

import (
	"fmt"
	"image"
	"image/draw"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/common"
	"github.com/makiuchi-d/gozxing/qrcode/decoder"
	"github.com/makiuchi-d/gozxing/qrcode/detector"
	xdraw "golang.org/x/image/draw"
	"rsc.io/qr/coding"

	zpl "github.com/StirlingMarketingGroup/go-zpl"
)

// qrRead is what a reader finds in a QR code: the modules it samples, and
// what it decodes from them.
type qrRead struct {
	*common.DecoderResult
	modules    *gozxing.BitMatrix
	mask       int
	moduleSize float64 // in dots
}

// readQR reads the one QR code in crop of img. It reads the crop drawn three
// times as large on white: a reader finds no QR code of 2-dot modules in a
// scan at 203 dpi.
func readQR(t *testing.T, img image.Image, crop image.Rectangle) qrRead {
	t.Helper()
	const scale = 3
	onWhite := image.NewRGBA(crop.Inset(-16))
	draw.Draw(onWhite, onWhite.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(onWhite, crop, img, crop.Min, draw.Src)
	large := image.NewRGBA(image.Rect(0, 0, onWhite.Bounds().Dx()*scale, onWhite.Bounds().Dy()*scale))
	xdraw.CatmullRom.Scale(large, large.Bounds(), onWhite, onWhite.Bounds(), xdraw.Src, nil)

	bmp, err := gozxing.NewBinaryBitmapFromImage(large)
	if err != nil {
		t.Fatalf("bitmap: %v", err)
	}
	black, err := bmp.GetBlackMatrix()
	if err != nil {
		t.Fatalf("black matrix: %v", err)
	}
	found, err := detector.NewDetector(black).Detect(nil)
	if err != nil {
		t.Fatalf("detect %v: %v", crop, err)
	}
	modules := found.GetBits()
	parser, err := decoder.NewBitMatrixParser(modules)
	if err != nil {
		t.Fatalf("modules: %v", err)
	}
	format, err := parser.ReadFormatInformation()
	if err != nil {
		t.Fatalf("format: %v", err)
	}
	// The decoder unmasks the modules it reads in place, so it reads a copy.
	grid := make([][]bool, modules.GetHeight())
	for y := range grid {
		grid[y] = make([]bool, modules.GetWidth())
		for x := range grid[y] {
			grid[y][x] = modules.Get(x, y)
		}
	}
	result, err := decoder.NewDecoder().DecodeBoolMap(grid, nil)
	if err != nil {
		t.Fatalf("decode %v: %v", crop, err)
	}
	// The points are the centers of the bottom left, top left and top right
	// finder patterns, which are 7 modules less than the symbol apart.
	points := found.GetPoints()
	return qrRead{
		DecoderResult: result,
		modules:       modules,
		mask:          int(format.GetDataMask()),
		moduleSize:    (points[2].GetX() - points[1].GetX()) / float64(modules.GetWidth()-7) / scale,
	}
}

// Each QR code a Zebra printed holds the data codewords that the renderer
// draws for its label, at the same level and module size. Where the renderer
// takes the printer's mask, every module matches; sameMask says where it does.
// The printer's own rule for the mask is issue 128.
//
// The survey rows leave out S22 and S25, which read only from the scan at 600
// dpi, and S37 to S39, which TestQRCodeSwitchesNotDrawn holds.
func TestQRCodeScans(t *testing.T) {
	tests := []struct {
		dir      string
		drawn    image.Rectangle // the code in our render of label.zpl
		scan     image.Rectangle // the code in scan.png
		sameMask bool
	}{
		{"qr_switches", image.Rect(36, 56, 144, 164), image.Rect(33, 121, 146, 234), true},
		{"qr_switches", image.Rect(436, 56, 544, 164), image.Rect(432, 121, 545, 234), true},
		{"qr_switches", image.Rect(36, 286, 144, 394), image.Rect(33, 351, 146, 464), true},
		{"qr_switches", image.Rect(436, 286, 544, 394), image.Rect(432, 351, 545, 464), true},
		{"qr_switches", image.Rect(36, 516, 144, 624), image.Rect(33, 581, 164, 712), false},
		{"qr_switches", image.Rect(436, 516, 544, 624), image.Rect(432, 581, 563, 712), false},
		{"qr_switches", image.Rect(36, 746, 144, 854), image.Rect(33, 811, 146, 924), true},
		{"qr_switches", image.Rect(436, 746, 544, 854), image.Rect(432, 811, 549, 924), false},
		{"qr_switches", image.Rect(36, 976, 144, 1084), image.Rect(33, 1041, 150, 1154), true},
		{"qr_switches", image.Rect(436, 976, 544, 1084), image.Rect(432, 1041, 549, 1154), true},
		{"qr_switches_2", image.Rect(36, 56, 104, 124), image.Rect(27, 125, 111, 208), false},
		{"qr_switches_2", image.Rect(436, 56, 654, 274), image.Rect(425, 122, 674, 371), true},
		{"qr_switches_2", image.Rect(36, 446, 144, 554), image.Rect(30, 517, 143, 631), false},
		{"qr_switches_2", image.Rect(436, 446, 544, 554), image.Rect(428, 517, 543, 631), true},
		{"qr_switches_2", image.Rect(36, 726, 144, 834), image.Rect(30, 797, 143, 911), true},
		{"turned_barcodes", image.Rect(640, 720, 703, 783), image.Rect(645, 742, 710, 807), true},
		{"qr_mask_survey", image.Rect(16, 48, 120, 152), image.Rect(16, 108, 136, 223), false},       // S1
		{"qr_mask_survey", image.Rect(176, 48, 280, 152), image.Rect(175, 108, 295, 223), true},      // S2
		{"qr_mask_survey", image.Rect(336, 48, 440, 152), image.Rect(334, 108, 454, 223), false},     // S3
		{"qr_mask_survey", image.Rect(496, 48, 600, 152), image.Rect(492, 108, 612, 223), true},      // S4
		{"qr_mask_survey", image.Rect(656, 48, 760, 152), image.Rect(651, 108, 771, 223), false},     // S5
		{"qr_mask_survey", image.Rect(16, 196, 120, 300), image.Rect(16, 254, 136, 369), false},      // S6
		{"qr_mask_survey", image.Rect(176, 196, 280, 300), image.Rect(175, 254, 295, 369), true},     // S7
		{"qr_mask_survey", image.Rect(336, 196, 440, 300), image.Rect(334, 254, 454, 369), false},    // S8
		{"qr_mask_survey", image.Rect(496, 196, 600, 300), image.Rect(492, 254, 612, 369), true},     // S9
		{"qr_mask_survey", image.Rect(656, 196, 760, 300), image.Rect(651, 254, 771, 369), true},     // S10
		{"qr_mask_survey", image.Rect(16, 344, 120, 448), image.Rect(16, 399, 136, 514), true},       // S11: masks 0 and 4 tie, and the print has the first
		{"qr_mask_survey", image.Rect(176, 344, 280, 448), image.Rect(175, 399, 295, 514), false},    // S12
		{"qr_mask_survey", image.Rect(336, 344, 440, 448), image.Rect(334, 399, 454, 514), true},     // S13
		{"qr_mask_survey", image.Rect(496, 344, 600, 448), image.Rect(492, 399, 612, 514), true},     // S14
		{"qr_mask_survey", image.Rect(656, 344, 760, 448), image.Rect(651, 399, 771, 514), false},    // S15
		{"qr_mask_survey", image.Rect(16, 492, 120, 596), image.Rect(16, 545, 136, 660), true},       // S16
		{"qr_mask_survey", image.Rect(176, 492, 280, 596), image.Rect(175, 545, 295, 660), true},     // S17
		{"qr_mask_survey", image.Rect(336, 492, 440, 596), image.Rect(334, 545, 454, 660), true},     // S18
		{"qr_mask_survey", image.Rect(496, 492, 600, 596), image.Rect(492, 545, 612, 660), false},    // S19
		{"qr_mask_survey", image.Rect(656, 492, 760, 596), image.Rect(651, 545, 771, 660), false},    // S20
		{"qr_mask_survey", image.Rect(16, 640, 120, 744), image.Rect(16, 691, 136, 806), false},      // S21
		{"qr_mask_survey", image.Rect(336, 640, 440, 744), image.Rect(334, 691, 454, 806), true},     // S23
		{"qr_mask_survey", image.Rect(496, 640, 600, 744), image.Rect(492, 691, 612, 806), false},    // S24
		{"qr_mask_survey", image.Rect(16, 788, 120, 892), image.Rect(16, 837, 136, 952), false},      // S26
		{"qr_mask_survey", image.Rect(176, 788, 280, 892), image.Rect(175, 837, 295, 952), true},     // S27
		{"qr_mask_survey", image.Rect(336, 788, 440, 892), image.Rect(334, 837, 454, 952), false},    // S28
		{"qr_mask_survey", image.Rect(496, 788, 600, 892), image.Rect(492, 837, 612, 952), false},    // S29
		{"qr_mask_survey", image.Rect(656, 788, 760, 892), image.Rect(651, 837, 771, 952), false},    // S30
		{"qr_mask_survey", image.Rect(16, 936, 120, 1040), image.Rect(16, 982, 136, 1097), true},     // S31
		{"qr_mask_survey", image.Rect(176, 936, 280, 1040), image.Rect(175, 982, 295, 1097), true},   // S32
		{"qr_mask_survey", image.Rect(336, 936, 440, 1040), image.Rect(334, 982, 454, 1097), true},   // S33
		{"qr_mask_survey", image.Rect(496, 936, 600, 1040), image.Rect(492, 982, 612, 1097), true},   // S34
		{"qr_mask_survey", image.Rect(656, 936, 760, 1040), image.Rect(651, 982, 771, 1097), false},  // S35
		{"qr_mask_survey", image.Rect(16, 1084, 120, 1188), image.Rect(16, 1128, 136, 1243), true},   // S36
		{"qr_mask_survey", image.Rect(656, 1084, 760, 1188), image.Rect(651, 1128, 771, 1243), true}, // S40
	}
	renders, scans := map[string]image.Image{}, map[string]image.Image{}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%s/%v", tt.dir, tt.drawn.Min), func(t *testing.T) {
			dir := filepath.Join("..", "testdata", "visual", tt.dir)
			if renders[tt.dir] == nil {
				label, err := os.ReadFile(filepath.Join(dir, "label.zpl"))
				if err != nil {
					t.Fatalf("read label: %v", err)
				}
				renders[tt.dir] = renderLabel(t, string(label))
				scans[tt.dir] = loadPNG(t, filepath.Join(dir, "scan.png"))
			}
			printed := readQR(t, scans[tt.dir], tt.scan)
			drawn := readQR(t, renders[tt.dir], tt.drawn)

			if drawn.GetText() != printed.GetText() || drawn.GetECLevel() != printed.GetECLevel() {
				t.Errorf("drew %q at level %s, the print holds %q at level %s", drawn.GetText(), drawn.GetECLevel(), printed.GetText(), printed.GetECLevel())
			}
			if !reflect.DeepEqual(drawn.GetRawBytes(), printed.GetRawBytes()) {
				t.Errorf("drew the codewords %x, the print holds %x", drawn.GetRawBytes(), printed.GetRawBytes())
			}
			if d := drawn.moduleSize - printed.moduleSize; d < -0.25 || d > 0.25 {
				t.Errorf("drew %.2f dots a module, the print has %.2f", drawn.moduleSize, printed.moduleSize)
			}
			if (drawn.mask == printed.mask) != tt.sameMask {
				t.Errorf("drew mask %d, the print has mask %d; want the same %t", drawn.mask, printed.mask, tt.sameMask)
			}
			if !tt.sameMask {
				return
			}
			if drawn.modules.GetWidth() != printed.modules.GetWidth() {
				t.Fatalf("drew %d modules a side, the print has %d", drawn.modules.GetWidth(), printed.modules.GetWidth())
			}
			for y := 0; y < printed.modules.GetHeight(); y++ {
				for x := 0; x < printed.modules.GetWidth(); x++ {
					if drawn.modules.Get(x, y) != printed.modules.Get(x, y) {
						t.Fatalf("module (%d,%d) differs from the print", x, y)
					}
				}
			}
		})
	}
}

// A QR code reads back as the data after its switches, with the error
// correction level, the mixed mode header and the version its field data
// gives. The sequence is the symbol's number less one, then the count of
// symbols less one, four bits each; -1 is no mixed mode header.
func TestQRCodeSwitchesScan(t *testing.T) {
	tests := []struct {
		fieldData string
		text      string
		level     string
		sequence  int
		parity    int
		version   int
	}{
		{"^FDMA,AC-42", "AC-42", "M", -1, -1, 1},
		{"^FDLA,AC-42", "AC-42", "L", -1, -1, 1},
		{"^FDHA,AC-42", "AC-42", "H", -1, -1, 1},
		{"^FDMM,AAC-42", "AC-42", "M", -1, -1, 1},
		{"^FDQM,N0123456789", "0123456789", "Q", -1, -1, 1},
		{"^FDMM,B0004ABCD", "ABCD", "M", -1, -1, 1},
		{"^FDD03048F,LM,N0123456789,A12AABB,B0006qrcode", "012345678912AABBqrcode", "L", 0x23, 0x8F, 2},
		{"^FDD03040C,LA,012345678912AABBqrcode", "012345678912AABBqrcode", "L", 0x23, 0x0C, 2},
		{"^FDD16160C,QA,AC-42", "AC-42", "Q", 0xFF, 0x0C, 1},
		{"^FDD03048f,LA,AC-42", "AC-42", "L", 0x23, 0x8F, 1},
		// The first three characters are the switches, whatever they are.
		{"^FDAC-42", "42", "M", -1, -1, 1},
		{"^FD?A,0123", "0123", "M", -1, -1, 1},
		{"^FD?M,N0123", "0123", "M", -1, -1, 1},
		{"^FDMM,N0123,AABC", "0123ABC", "M", -1, -1, 1},
		// A byte part's count takes its commas as data.
		{"^FDMM,B0005a,b,c", "a,b,c", "M", -1, -1, 1},
		{"^FDMM,B0003a,b,N42", "a,b42", "M", -1, -1, 1},
		// Small letters in an alphanumeric part are read as capitals, and
		// each byte of a numeric part as its value less '0'.
		{"^FDMM,Aabc", "ABC", "M", -1, -1, 1},
		{"^FDMM,N12AB", "1372", "M", -1, -1, 1},
		// Two Kanji in Shift JIS, 0x935F and 0xE4AA.
		{"^FH^FDHM,K_93_5F_E4_AA", "点茗", "H", -1, -1, 1},
		// A Zebra reads the first byte of a part as its mode whatever it is:
		// N, B and K are theirs, and any other byte, a comma too, is
		// alphanumeric. In an alphanumeric part a byte outside the 45 is 0.
		// A byte count past the data takes the bytes left, and a part with
		// no data is an empty segment. A row marked S is that code on the
		// survey label in testdata/visual/qr_mask_survey, as a Zebra printed
		// it.
		{"^FDMM,X12", "12", "M", -1, -1, 1},       // S33
		{"^FDMM,Aa@b", "A0B", "M", -1, -1, 1},     // S31
		{"^FDMM,B0010abc", "abc", "M", -1, -1, 1}, // S34
		{"^FDMM,N1,", "1", "M", -1, -1, 1},        // S36
		{"^FDMM,N1,,A2", "1A2", "M", -1, -1, 1},   // S35
		{"^FDMM,N", "", "M", -1, -1, 1},           // S40
		{"^FH^FDMM,A_C4_B1", "00", "M", -1, -1, 1},
		{"^FDMM,,N1", "N1", "M", -1, -1, 1},
		{"^FDMM,,,", "", "M", -1, -1, 1},
		{"^FDMM,A", "", "M", -1, -1, 1},
		{"^FDMM,K", "", "M", -1, -1, 1},
		{"^FDMM,B0000", "", "M", -1, -1, 1},
		{"^FDMM,N,B0000", "", "M", -1, -1, 1},
		{"^FDMM,N1,A", "1", "M", -1, -1, 1},
		// Automatic input in version 11, where a byte segment's count is 16
		// bits: the split is one byte segment, 2,580 bits of the 2,592 that
		// version 11 holds at level L.
		{"^FDLA," + strings.Repeat("a123456b", 40), strings.Repeat("a123456b", 40), "L", -1, -1, 11},
	}
	for _, tt := range tests {
		t.Run(tt.fieldData, func(t *testing.T) {
			img := renderLabel(t, "^XA^FO40,40^BQN,2,8"+tt.fieldData+"^FS^XZ")
			read := readQR(t, img, inkBounds(img))
			if read.GetText() != tt.text {
				t.Errorf("read %q, want %q", read.GetText(), tt.text)
			}
			if read.GetECLevel() != tt.level {
				t.Errorf("error correction level %s, want %s", read.GetECLevel(), tt.level)
			}
			if sequence, parity := read.GetStructuredAppendSequenceNumber(), read.GetStructuredAppendParity(); sequence != tt.sequence || parity != tt.parity {
				t.Errorf("mixed mode sequence %#x and parity %#x, want %#x and %#x", sequence, parity, tt.sequence, tt.parity)
			}
			if got, want := read.modules.GetWidth(), 4*tt.version+17; got != want {
				t.Errorf("%d modules a side, want %d (version %d)", got, want, tt.version)
			}
		})
	}
}

// These QR codes draw nothing. On the survey label in
// testdata/visual/qr_mask_survey, a Zebra printed nothing for S37, mixed mode
// symbol 5 of 4. For S38, two switches and no data, it read past the field
// data, and for S39, ASCII in a Kanji part, it printed a code that no reader
// decodes: these are printer firmware faults, not rules to copy. The other
// rows draw nothing by choice: no print shows what a Zebra does with them.
func TestQRCodeSwitchesNotDrawn(t *testing.T) {
	tests := []struct {
		name      string
		fieldData string
	}{
		{"a byte count of three digits", "^FDMM,B001"},
		{"a byte count with a sign", "^FDMM,B+001a"},
		{"bytes past the count", "^FDMM,B0002abcd"},
		{"no part", "^FDMM,"},
		{"half a Kanji", "^FH^FDMM,K_93"},
		{"ASCII in a Kanji part", "^FH^FDMM,K_41_42"},
		{"a Kanji whose second byte is below 0x40", "^FH^FDMM,K_82_30"},
		{"a Kanji whose second byte is 0x7F", "^FH^FDMM,K_82_7F"},
		{"a Kanji past 0xEBBF", "^FH^FDMM,K_EB_C0"},
		{"mixed mode symbol 0", "^FDD00048F,LA,X"},
		{"mixed mode symbol 5 of 4", "^FDD05048F,LA,X"},
		{"mixed mode with 1 symbol", "^FDD01018F,LA,X"},
		{"mixed mode with 17 symbols", "^FDD01178F,LA,X"},
		{"switches and no data", "^FDMA,"},
		{"two switches and no data", "^FDAB"},
		{"one digit more than the largest symbol holds", "^FDLM,N" + strings.Repeat("1", 7090)},
		{"one digit more than the largest symbol holds, automatic input", "^FDLA," + strings.Repeat("1", 7090)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if ink := darkBounds(t, "^XA^FO40,40^BQN,2,8"+tt.fieldData+"^FS^XZ"); !ink.Empty() {
				t.Errorf("drew %v, want nothing", ink)
			}
		})
	}
}

// The parser reads every unknown error correction letter as M, so only a
// label built in Go reaches the renderer with one. It is drawn at level M.
func TestQRCodeUnknownErrorCorrection(t *testing.T) {
	label := zpl.NewLabel().
		Add(zpl.NewFieldOrigin(40, 40)).
		Add(&zpl.BarcodeQR{MagnificationFactor: 8, Data: "0123"})
	img, err := New(zpl.DPI203).WithSize(812, 1218).Render(label)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	read := readQR(t, img, inkBounds(img))
	if read.GetText() != "0123" || read.GetECLevel() != "M" {
		t.Errorf("read %q at level %s, want 0123 at level M", read.GetText(), read.GetECLevel())
	}
}

// The magnification is the size of a module in dots, from 1 to 10: a Zebra
// prints a larger one at 10. With none, a printer takes 2 dots at 203 dpi, 3
// at 300 and 6 at 600. Each symbol here is 21 modules wide.
func TestQRCodeMagnification(t *testing.T) {
	tests := []struct {
		dpi        zpl.DPI
		field      string
		moduleSize int
	}{
		{zpl.DPI203, "^BQN,2^FDMA,1", 2},
		{zpl.DPI300, "^BQN,2^FDMA,1", 3},
		{zpl.DPI600, "^BQN,2^FDMA,1", 6},
		{zpl.DPI203, "^BQN,2,0^FDMA,1", 2},
		{zpl.DPI203, "^BQN,2,-3^FDMA,1", 2},
		{zpl.DPI203, "^BQN,2^FDMM,N1", 2},
		{zpl.DPI203, "^BQN,2,1^FDMA,1", 1},
		{zpl.DPI203, "^BQN,2,10^FDMA,1", 10},
		{zpl.DPI203, "^BQN,2,12^FDMA,1", 10},
		{zpl.DPI203, "^BQN,2,100^FDMM,N1", 10},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%d/%s", tt.dpi, tt.field), func(t *testing.T) {
			label, err := zpl.Parse("^XA^FO0,0" + tt.field + "^FS^XZ")
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			img, err := New(tt.dpi).WithSize(812, 1218).Render(label)
			if err != nil {
				t.Fatalf("render: %v", err)
			}
			if got, want := inkBounds(img), image.Rect(0, 0, 21*tt.moduleSize, 21*tt.moduleSize); got != want {
				t.Errorf("ink %v, want %v", got, want)
			}
		})
	}
}

// Each part of a QR code's manual input becomes a segment in the character
// mode of its first byte, and automatic input is one automaticText. A reader
// gives the text and not the modes, so the segments are checked here.
func TestQRSegments(t *testing.T) {
	header := structuredAppend{Code: 3, Divisions: 4, Parity: 0x0C}
	mixedMode := &zpl.QRMixedMode{Code: 3, Divisions: 4, Parity: 0x0C}
	tests := []struct {
		name string
		bc   zpl.BarcodeQR
		want []coding.Encoding
	}{
		{
			"manual parts in mixed mode",
			zpl.BarcodeQR{ManualInput: true, MixedMode: mixedMode, Data: "N0123456789,A12AABB,B0006qrcode"},
			[]coding.Encoding{header, numeric("0123456789"), coding.Alpha("12AABB"), coding.String("qrcode")},
		},
		{
			"bytes that could be alphanumeric",
			zpl.BarcodeQR{ManualInput: true, Data: "B0004ABCD"},
			[]coding.Encoding{coding.String("ABCD")},
		},
		{
			"bytes with commas, then a numeric part",
			zpl.BarcodeQR{ManualInput: true, Data: "B0003a,b,N42"},
			[]coding.Encoding{coding.String("a,b"), numeric("42")},
		},
		{
			"digits as alphanumeric",
			zpl.BarcodeQR{ManualInput: true, Data: "A0123"},
			[]coding.Encoding{coding.Alpha("0123")},
		},
		{
			"small letters as alphanumeric",
			zpl.BarcodeQR{ManualInput: true, Data: "Aabc"},
			[]coding.Encoding{coding.Alpha("ABC")},
		},
		{
			"Kanji",
			zpl.BarcodeQR{ManualInput: true, Data: "K\x93\x5f\xe4\xaa"},
			[]coding.Encoding{kanji("\x93\x5f\xe4\xaa")},
		},
		{
			"a byte outside the 45 as 0",
			zpl.BarcodeQR{ManualInput: true, Data: "Aa@b"},
			[]coding.Encoding{coding.Alpha("A0B")},
		},
		{
			"an unknown mode as alphanumeric",
			zpl.BarcodeQR{ManualInput: true, Data: "X12"},
			[]coding.Encoding{coding.Alpha("12")},
		},
		{
			"a comma as the mode",
			zpl.BarcodeQR{ManualInput: true, Data: "N1,,A2"},
			[]coding.Encoding{numeric("1"), coding.Alpha("A2")},
		},
		{
			"a comma after the last part",
			zpl.BarcodeQR{ManualInput: true, Data: "N1,"},
			[]coding.Encoding{numeric("1"), coding.Alpha("")},
		},
		{
			"a mode with no data",
			zpl.BarcodeQR{ManualInput: true, Data: "K"},
			[]coding.Encoding{kanji("")},
		},
		{
			"a byte count past the data",
			zpl.BarcodeQR{ManualInput: true, Data: "B0010abc"},
			[]coding.Encoding{coding.String("abc")},
		},
		{
			"automatic input in mixed mode",
			zpl.BarcodeQR{MixedMode: mixedMode, Data: "012345678912AABBqrcode"},
			[]coding.Encoding{header, automaticText("012345678912AABBqrcode")},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := qrSegments(&tt.bc)
			if err != nil {
				t.Fatalf("qrSegments: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("segments %#v, want %#v", got, tt.want)
			}
		})
	}
}

// qrPenalty adds the first two penalty rules of ISO/IEC 18004: a run of five
// modules of one color scores 3 and each module past five 1 more, in rows and
// in columns, and each 2 by 2 block of one color scores 3.
func TestQRPenalty(t *testing.T) {
	tests := []struct {
		name string
		rows []string
		want int
	}{
		{"no run of five and no block", []string{"#.#.#.", ".#.#.#", "#.#.#.", ".#.#.#", "#.#.#.", ".#.#.#"}, 0},
		{"runs of four and 9 blocks", []string{"....", "....", "....", "...."}, 9 * 3},
		{"one row of five", []string{"#####.", ".#.#.#", "#.#.#.", ".#.#.#", "#.#.#.", ".#.#.#"}, 3},
		{"one column of five", []string{"#.#.#.", "##.#.#", "#.#.#.", "##.#.#", "#.#.#.", ".#.#.#"}, 3},
		{"6 rows and 6 columns of six, and 25 blocks", []string{"######", "######", "######", "######", "######", "######"}, 12*4 + 25*3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n := len(tt.rows)
			code := &coding.Code{Bitmap: make([]byte, n), Size: n, Stride: 1}
			for y, row := range tt.rows {
				for x := 0; x < n; x++ {
					if row[x] == '#' {
						code.Bitmap[y] |= 0x80 >> x
					}
				}
			}
			if got := qrPenalty(code); got != tt.want {
				t.Errorf("penalty %d, want %d", got, tt.want)
			}
		})
	}
}

// Automatic input is split into the segments that take the fewest bits,
// which depends on the size of the character counts in the version.
func TestAutomaticTextSegments(t *testing.T) {
	tests := []struct {
		text    string
		version coding.Version
		want    []coding.Encoding
	}{
		{"", 1, nil},
		{"0123", 1, []coding.Encoding{numeric("0123")}},
		{"AC-42", 1, []coding.Encoding{coding.Alpha("AC-42")}},
		{"qrcode", 1, []coding.Encoding{coding.String("qrcode")}},
		// The split a Zebra printed (testdata/visual/qr_switches, row 6):
		// 146 bits, where digits, capitals and bytes take 149.
		{"012345678912AABBqrcode", 2, []coding.Encoding{numeric("012345678912"), coding.String("AABBqrcode")}},
		// Six digits between two bytes take 74 bits as three segments in
		// version 1, against 76 as one; from version 10 a byte segment's
		// count is 16 bits, and one segment takes the fewest (84 bits
		// against 92).
		{"a123456b", 1, []coding.Encoding{coding.String("a"), numeric("123456"), coding.String("b")}},
		{"a123456b", 10, []coding.Encoding{coding.String("a123456b")}},
		{"ABC123456789012abc", 1, []coding.Encoding{coding.Alpha("ABC"), numeric("123456789012"), coding.String("abc")}},
		{strings.Repeat("a123456b", 40), 11, []coding.Encoding{coding.String(strings.Repeat("a123456b", 40))}},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%q/%d", tt.text, tt.version), func(t *testing.T) {
			if got := automaticText(tt.text).segments(tt.version); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("segments %#v, want %#v", got, tt.want)
			}
		})
	}
}

// No split of automatic input takes fewer bits than automaticText's. Each
// string of up to six digits, capitals and small letters is checked against
// every split, in each size of character count.
func TestAutomaticTextTakesTheFewestBits(t *testing.T) {
	const alphabet = "0A-a"
	var texts []string
	for n, level := 1, []string{""}; n <= 6; n++ {
		var next []string
		for _, text := range level {
			for i := 0; i < len(alphabet); i++ {
				next = append(next, text+alphabet[i:i+1])
			}
		}
		texts, level = append(texts, next...), next
	}
	// fewest returns the fewest bits of any split of text, trying each
	// character mode that holds its first character for its first segment.
	var fewest func(text string, v coding.Version) int
	fewest = func(text string, v coding.Version) int {
		if text == "" {
			return 0
		}
		best := -1
		for end := 1; end <= len(text); end++ {
			for _, segment := range []coding.Encoding{coding.Num(text[:end]), coding.Alpha(text[:end]), coding.String(text[:end])} {
				if segment.Check() != nil {
					continue
				}
				if bits := segment.Bits(v) + fewest(text[end:], v); best < 0 || bits < best {
					best = bits
				}
			}
		}
		return best
	}
	for _, v := range []coding.Version{1, 10, 27} {
		for _, text := range texts {
			if got, want := automaticText(text).Bits(v), fewest(text, v); got != want {
				t.Errorf("%q in version %d takes %d bits, and a split of %d bits exists", text, v, got, want)
			}
		}
	}
}

// A Kanji is two bytes of Shift JIS from 0x8140 to 0x9FFC or from 0xE040 to
// 0xEBBF, whose second byte is from 0x40 to 0xFC and not 0x7F.
func TestKanjiCheck(t *testing.T) {
	tests := []struct {
		data string
		ok   bool
	}{
		{"\x81\x40", true},
		{"\x9f\xfc", true},
		{"\xe0\x40", true},
		{"\xeb\xbf", true},
		{"\x93\x5f\xe4\xaa", true},
		{"\x81\x3f", false},
		{"\x9f\xfd", false},
		{"\xa0\x40", false},
		{"\xdf\xfc", false},
		{"\xeb\xc0", false},
		{"\x82\x7f", false},
		{"\x93\x5f\xe4", false},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%x", tt.data), func(t *testing.T) {
			if err := kanji(tt.data).Check(); (err == nil) != tt.ok {
				t.Errorf("Check() = %v, want ok %t", err, tt.ok)
			}
		})
	}
}

// A Kanji segment's character count is 8 bits wide to version 9, 10 bits to
// version 26, and 12 bits from version 27. A symbol of each size reads back.
func TestKanjiCharacterCountSizes(t *testing.T) {
	tests := []struct {
		characters int
		version    int
	}{
		{2, 1},
		{200, 12},
		{900, 27},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprint(tt.characters), func(t *testing.T) {
			img := renderLabel(t, "^XA^FO20,20^BQN,2,3^FH^FDLM,K"+strings.Repeat("_93_5F", tt.characters)+"^FS^XZ")
			ink := inkBounds(img)
			if want := 3 * (4*tt.version + 17); ink.Dx() != want {
				t.Fatalf("%d dots wide, want %d", ink.Dx(), want)
			}
			if got, want := readQR(t, img, ink).GetText(), strings.Repeat("点", tt.characters); got != want {
				t.Errorf("read %d characters, want %d of 点", len([]rune(got)), tt.characters)
			}
		})
	}
}

// No data makes the renderer panic or fail on a QR code.
func FuzzQRCodeSegments(f *testing.F) {
	f.Add("N0123456789,A12AABB,B0006qrcode", true, true)
	f.Add("N1,,A2", true, false)
	f.Add("B0005a,b,c", true, false)
	f.Add("K\x93\x5f\xe4\xaa", true, false)
	f.Add("N12AB-", true, false)
	f.Add("012345678912AABBqrcode", false, true)
	f.Add("a123456b", false, false)
	f.Fuzz(func(t *testing.T, data string, manualInput, mixedMode bool) {
		qr := &zpl.BarcodeQR{
			MagnificationFactor: 1,
			ErrorCorrection:     zpl.QRCodeECLow,
			Data:                data,
			ManualInput:         manualInput,
		}
		if mixedMode {
			qr.MixedMode = &zpl.QRMixedMode{Code: 1, Divisions: 2}
		}
		label := zpl.NewLabel().Add(zpl.NewFieldOrigin(0, 0)).Add(qr)
		if _, err := New(zpl.DPI203).WithSize(64, 64).Render(label); err != nil {
			t.Fatalf("render: %v", err)
		}
	})
}
