package zpl

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"testing"
)

func TestGraphicBox(t *testing.T) {
	tests := []struct {
		name    string
		box     *GraphicBox
		wantZPL string
	}{
		{
			name:    "basic box",
			box:     NewGraphicBox(100, 50, 2),
			wantZPL: "^GB100,50,2,B,0^FS",
		},
		{
			name:    "box with white color",
			box:     NewGraphicBox(100, 50, 2).WithColor(LineColorWhite),
			wantZPL: "^GB100,50,2,W,0^FS",
		},
		{
			name:    "box with rounded corners",
			box:     NewGraphicBox(100, 50, 2).WithCornerRadius(5),
			wantZPL: "^GB100,50,2,B,5^FS",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.box.ZPL(); got != tt.wantZPL {
				t.Errorf("ZPL() = %s, want %s", got, tt.wantZPL)
			}
		})
	}
}

func TestGraphicCircle(t *testing.T) {
	tests := []struct {
		name    string
		circle  *GraphicCircle
		wantZPL string
	}{
		{
			name:    "basic circle",
			circle:  NewGraphicCircle(100, 3),
			wantZPL: "^GC100,3,B^FS",
		},
		{
			name:    "white circle",
			circle:  NewGraphicCircle(50, 1).WithColor(LineColorWhite),
			wantZPL: "^GC50,1,W^FS",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.circle.ZPL(); got != tt.wantZPL {
				t.Errorf("ZPL() = %s, want %s", got, tt.wantZPL)
			}
		})
	}
}

func TestGraphicDiagonalLine(t *testing.T) {
	tests := []struct {
		name    string
		line    *GraphicDiagonalLine
		wantZPL string
	}{
		{
			name:    "basic diagonal",
			line:    NewGraphicDiagonalLine(100, 100, 2),
			wantZPL: "^GD100,100,2,B,R^FS",
		},
		{
			name:    "left leaning diagonal",
			line:    NewGraphicDiagonalLine(100, 100, 2).WithLeftLeaning(),
			wantZPL: "^GD100,100,2,B,L^FS",
		},
		{
			name:    "white diagonal",
			line:    NewGraphicDiagonalLine(50, 75, 1).WithColor(LineColorWhite),
			wantZPL: "^GD50,75,1,W,R^FS",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.line.ZPL(); got != tt.wantZPL {
				t.Errorf("ZPL() = %s, want %s", got, tt.wantZPL)
			}
		})
	}
}

func TestGraphicEllipse(t *testing.T) {
	tests := []struct {
		name    string
		ellipse *GraphicEllipse
		wantZPL string
	}{
		{
			name:    "basic ellipse",
			ellipse: NewGraphicEllipse(100, 50, 2),
			wantZPL: "^GE100,50,2,B^FS",
		},
		{
			name:    "white ellipse",
			ellipse: NewGraphicEllipse(80, 40, 3).WithColor(LineColorWhite),
			wantZPL: "^GE80,40,3,W^FS",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.ellipse.ZPL(); got != tt.wantZPL {
				t.Errorf("ZPL() = %s, want %s", got, tt.wantZPL)
			}
		})
	}
}

func TestGraphicSymbol(t *testing.T) {
	tests := []struct {
		name    string
		symbol  *GraphicSymbol
		wantZPL string
	}{
		{
			name:    "registered trademark",
			symbol:  NewGraphicSymbol(SymbolRegisteredTrademark, 50, 50),
			wantZPL: "^GSN,50,50^FDA^FS",
		},
		{
			name:    "copyright rotated",
			symbol:  NewGraphicSymbol(SymbolCopyright, 30, 30).WithOrientation(OrientationRotated90),
			wantZPL: "^GSR,30,30^FDB^FS",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.symbol.ZPL(); got != tt.wantZPL {
				t.Errorf("ZPL() = %s, want %s", got, tt.wantZPL)
			}
		})
	}
}

func TestGraphicFieldWritesItsData(t *testing.T) {
	tests := []struct {
		name    string
		field   *GraphicField
		wantZPL string
	}{
		{
			name:    "ASCII",
			field:   NewGraphicFieldASCII(1, "FF00"),
			wantZPL: "^GFA,2,2,1,FF00^FS",
		},
		{
			name:    "binary",
			field:   NewGraphicFieldBinary(1, []byte{'^', '~', 0xff}),
			wantZPL: "^GFB,3,3,1,^~\xff^FS",
		},
		{
			name:    "compressed binary",
			field:   &GraphicField{Format: GraphicFieldCompressed, DataBytes: 3, TotalBytes: 8, BytesPerRow: 1, BinaryData: []byte{'^', '~', 0xff}},
			wantZPL: "^GFC,3,8,1,^~\xff^FS",
		},
		{
			name:    "compressed binary with a first count that is not its length",
			field:   &GraphicField{Format: GraphicFieldCompressed, DataBytes: 8, TotalBytes: 8, BytesPerRow: 1, BinaryData: []byte("X")},
			wantZPL: "^GFC,1,8,1,X^FS",
		},
		{
			// Binary data ends by its count, so the count is its length.
			name:    "binary with a first count that is not its length",
			field:   &GraphicField{Format: GraphicFieldBinary, DataBytes: 8, TotalBytes: 1, BytesPerRow: 1, BinaryData: []byte("X")},
			wantZPL: "^GFB,1,1,1,X^FS",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.field.ZPL(); got != tt.wantZPL {
				t.Errorf("ZPL() = %q, want %q", got, tt.wantZPL)
			}
		})
	}
}

func TestGraphicFieldBitmap(t *testing.T) {
	dots := bytes.Repeat([]byte{0xA5}, 64)
	var deflated bytes.Buffer
	zw := zlib.NewWriter(&deflated)
	if _, err := zw.Write(dots); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	z64 := ":Z64:" + base64.StdEncoding.EncodeToString(deflated.Bytes()) + ":ABCD"
	// Without its last 6 bytes the zlib data ends before its checksum.
	cut := ":Z64:" + base64.StdEncoding.EncodeToString(deflated.Bytes()[:deflated.Len()-6]) + ":0000"

	tests := []struct {
		name  string
		field *GraphicField
		want  []byte
	}{
		{
			name:  "hex digits",
			field: &GraphicField{Format: GraphicFieldASCII, Data: "FF00"},
			want:  []byte{0xFF, 0x00},
		},
		{
			name:  "lower case hex with a line break and spaces",
			field: &GraphicField{Format: GraphicFieldASCII, Data: "ff\n 00"},
			want:  []byte{0xFF, 0x00},
		},
		{
			name:  "a last hex digit alone is left out",
			field: &GraphicField{Format: GraphicFieldASCII, Data: "FF8"},
			want:  []byte{0xFF},
		},
		{
			// H is 2 and Z is 20: 22 digits F.
			name:  "count letters H and Z",
			field: &GraphicField{Format: GraphicFieldASCII, Data: "HFZF"},
			want:  bytes.Repeat([]byte{0xFF}, 11),
		},
		{
			// g is 20 and z is 400: 420 digits 0.
			name:  "count letters g and z",
			field: &GraphicField{Format: GraphicFieldASCII, Data: "g0z0"},
			want:  make([]byte, 210),
		},
		{
			name:  "two count letters add up",
			field: &GraphicField{Format: GraphicFieldASCII, Data: "GIF"},
			want:  []byte{0xFF, 0xFF},
		},
		{
			name:  "comma fills the row with zeros",
			field: &GraphicField{Format: GraphicFieldASCII, BytesPerRow: 2, Data: "F,"},
			want:  []byte{0xF0, 0x00},
		},
		{
			name:  "exclamation fills the row with ones",
			field: &GraphicField{Format: GraphicFieldASCII, BytesPerRow: 2, Data: "A!"},
			want:  []byte{0xAF, 0xFF},
		},
		{
			name:  "colon repeats the row",
			field: &GraphicField{Format: GraphicFieldASCII, BytesPerRow: 1, Data: "AB:"},
			want:  []byte{0xAB, 0xAB},
		},
		{
			name:  "colon first is a row of zeros",
			field: &GraphicField{Format: GraphicFieldASCII, BytesPerRow: 1, Data: ":"},
			want:  []byte{0x00},
		},
		{
			name:  "a count before a colon repeats the row",
			field: &GraphicField{Format: GraphicFieldASCII, BytesPerRow: 1, Data: "ABH:"},
			want:  []byte{0xAB, 0xAB, 0xAB},
		},
		{
			name:  "a character that is no data",
			field: &GraphicField{Format: GraphicFieldASCII, Data: "F;F"},
			want:  []byte{0xFF},
		},
		{
			name:  "a last row that is not full",
			field: &GraphicField{Format: GraphicFieldASCII, BytesPerRow: 2, Data: "ABCDEF"},
			want:  []byte{0xAB, 0xCD, 0xEF},
		},
		{
			name:  "base64 with a CRC",
			field: &GraphicField{Format: GraphicFieldASCII, Data: ":B64:/wA=:ABCD"},
			want:  []byte{0xFF, 0x00},
		},
		{
			name:  "base64 with no CRC and no last colon",
			field: &GraphicField{Format: GraphicFieldASCII, Data: ":B64:/wA="},
			want:  []byte{0xFF, 0x00},
		},
		{
			name:  "base64 with its padding left out",
			field: &GraphicField{Format: GraphicFieldASCII, Data: ":B64:/wA"},
			want:  []byte{0xFF, 0x00},
		},
		{
			name:  "a line break before base64",
			field: &GraphicField{Format: GraphicFieldASCII, Data: "\n:B64:/wA=:0000"},
			want:  []byte{0xFF, 0x00},
		},
		{
			name:  "base64 that does not decode",
			field: &GraphicField{Format: GraphicFieldASCII, Data: ":B64:!!!!:0000"},
		},
		{
			name:  "zlib base64",
			field: &GraphicField{Format: GraphicFieldASCII, Data: z64},
			want:  dots,
		},
		{
			name:  "zlib base64 that is not zlib",
			field: &GraphicField{Format: GraphicFieldASCII, Data: ":Z64:AAAA:54AD"},
		},
		{
			name:  "zlib data cut short",
			field: &GraphicField{Format: GraphicFieldASCII, Data: cut},
		},
		{
			name:  "binary",
			field: NewGraphicFieldBinary(1, []byte{0x12, 0x34}),
			want:  []byte{0x12, 0x34},
		},
		{
			name:  "binary with a first count that is not its length",
			field: &GraphicField{Format: GraphicFieldBinary, DataBytes: -1, BinaryData: []byte{0x12, 0x34}},
			want:  []byte{0x12, 0x34},
		},
		{
			name:  "compressed binary",
			field: &GraphicField{Format: GraphicFieldCompressed, BinaryData: []byte{0xFF, 0xFF}},
		},
		{
			name:  "a format that is none of the three",
			field: &GraphicField{Format: 'a', Data: "FF", BinaryData: []byte{0xFF}},
		},
		{
			name:  "ascii cut at total bytes",
			field: &GraphicField{Format: GraphicFieldASCII, TotalBytes: 2, Data: "FF00FF"},
			want:  []byte{0xFF, 0x00},
		},
		{
			name:  "binary cut at total bytes",
			field: &GraphicField{Format: GraphicFieldBinary, TotalBytes: 2, BinaryData: []byte{1, 2, 3, 4}},
			want:  []byte{1, 2},
		},
		{
			name:  "total bytes zero keeps all of the data",
			field: &GraphicField{Format: GraphicFieldASCII, Data: "FF00"},
			want:  []byte{0xFF, 0x00},
		},
		{
			name:  "total bytes and bytes per row below zero",
			field: &GraphicField{Format: GraphicFieldASCII, TotalBytes: -1, BytesPerRow: -1, Data: "F,81"},
			want:  []byte{0xF0, 0x81},
		},
		{
			name:  "no bytes per row with a comma",
			field: &GraphicField{Format: GraphicFieldASCII, Data: "F,"},
			want:  []byte{0xF0},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.field.Bitmap(); !bytes.Equal(got, tt.want) {
				t.Errorf("Bitmap() = %x, want %x", got, tt.want)
			}
		})
	}

	// The bitmap of a binary graphic is BinaryData itself, as the doc comment
	// of Bitmap says.
	binary := NewGraphicFieldBinary(1, []byte{0x80})
	binary.Bitmap()[0] = 0x01
	if binary.BinaryData[0] != 0x01 {
		t.Error("a change to the bitmap of a binary graphic did not reach BinaryData")
	}
}

// Inflated data that ends at the size limit is read to its end, where zlib
// checks it: with a wrong checksum it gives no dots.
func TestBitmapChecksZlibDataOfTheSizeLimit(t *testing.T) {
	var deflated bytes.Buffer
	zw := zlib.NewWriter(&deflated)
	if _, err := zw.Write(bytes.Repeat([]byte{0xFF}, maxGraphicFieldBytes)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	graphic := func(zlibData []byte) *GraphicField {
		return &GraphicField{Format: GraphicFieldASCII, Data: ":Z64:" + base64.StdEncoding.EncodeToString(zlibData) + ":0000"}
	}
	if got := len(graphic(deflated.Bytes()).Bitmap()); got != maxGraphicFieldBytes {
		t.Errorf("the bitmap is %d bytes, want %d", got, maxGraphicFieldBytes)
	}

	wrong := bytes.Clone(deflated.Bytes())
	wrong[len(wrong)-1] ^= 1
	if got := len(graphic(wrong).Bitmap()); got != 0 {
		t.Errorf("data with a wrong checksum gives a bitmap of %d bytes, want none", got)
	}
}
