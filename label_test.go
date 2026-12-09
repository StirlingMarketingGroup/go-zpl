package zpl

import (
	"bytes"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
)

func TestNewLabel(t *testing.T) {
	label := NewLabel()
	if label == nil {
		t.Fatal("NewLabel returned nil")
	}
	if label.dpi != DPI203 {
		t.Errorf("expected default DPI %d, got %d", DPI203, label.dpi)
	}
	if label.printOrientation != PrintOrientationNormal {
		t.Errorf("expected default orientation %c, got %c", PrintOrientationNormal, label.printOrientation)
	}
}

func TestLabelSetSize(t *testing.T) {
	tests := []struct {
		name          string
		width, height float64
		unit          Unit
		dpi           DPI
		wantWidth     int
		wantHeight    int
	}{
		{"4x6 inches at 203 DPI", 4, 6, UnitInches, DPI203, 812, 1218},
		{"4x6 inches at 300 DPI", 4, 6, UnitInches, DPI300, 1200, 1800},
		{"100x150 mm at 203 DPI", 100, 150, UnitMillimeters, DPI203, 799, 1198},
		{"dots direct", 800, 1200, UnitDots, DPI203, 800, 1200},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			label := NewLabel().SetDPI(tt.dpi).SetSize(tt.width, tt.height, tt.unit)
			if label.Width() != tt.wantWidth {
				t.Errorf("Width() = %d, want %d", label.Width(), tt.wantWidth)
			}
			if label.Height() != tt.wantHeight {
				t.Errorf("Height() = %d, want %d", label.Height(), tt.wantHeight)
			}
		})
	}
}

func TestLabelBasicOutput(t *testing.T) {
	label := NewLabel().
		SetSizeDots(800, 1200)

	zpl := label.String()

	if !strings.HasPrefix(zpl, "^XA\n") {
		t.Error("ZPL should start with ^XA")
	}
	if !strings.HasSuffix(zpl, "^XZ\n") {
		t.Error("ZPL should end with ^XZ")
	}
	if !strings.Contains(zpl, "^PW800") {
		t.Error("ZPL should contain print width")
	}
	if !strings.Contains(zpl, "^LL1200") {
		t.Error("ZPL should contain label length")
	}
}

func TestLabelWithText(t *testing.T) {
	label := NewLabel().
		SetSizeDots(400, 300).
		TextField(50, 50, Font0, 30, 30, "Hello World")

	zpl := label.String()

	if !strings.Contains(zpl, "^FO50,50") {
		t.Error("ZPL should contain field origin")
	}
	if !strings.Contains(zpl, "^A0N,30,30") {
		t.Error("ZPL should contain font command")
	}
	if !strings.Contains(zpl, "^FDHello World^FS") {
		t.Error("ZPL should contain field data")
	}
}

func TestLabelWithBarcode(t *testing.T) {
	label := NewLabel().
		SetSizeDots(400, 300).
		Code128(50, 100, "12345678", 50)

	zpl := label.String()

	if !strings.Contains(zpl, "^FO50,100") {
		t.Error("ZPL should contain field origin")
	}
	if !strings.Contains(zpl, "^BC") {
		t.Error("ZPL should contain Code 128 barcode command")
	}
	if !strings.Contains(zpl, "^FD12345678^FS") {
		t.Error("ZPL should contain barcode data")
	}
}

func TestLabelWithQRCode(t *testing.T) {
	label := NewLabel().
		SetSizeDots(400, 400).
		QRCode(50, 50, "https://example.com", 5)

	zpl := label.String()

	if !strings.Contains(zpl, "^BQ") {
		t.Error("ZPL should contain QR code command")
	}
	if !strings.Contains(zpl, "https://example.com") {
		t.Error("ZPL should contain QR data")
	}
}

func TestLabelWithGraphics(t *testing.T) {
	label := NewLabel().
		SetSizeDots(400, 300).
		Box(10, 10, 380, 280, 2).
		HorizontalLine(10, 150, 380, 2).
		Circle(200, 200, 50, 2)

	zpl := label.String()

	if !strings.Contains(zpl, "^GB380,280,2") {
		t.Error("ZPL should contain graphic box")
	}
	if !strings.Contains(zpl, "^GC50,2") {
		t.Error("ZPL should contain graphic circle")
	}
}

func TestLabelWriteTo(t *testing.T) {
	label := NewLabel().
		SetSizeDots(400, 300).
		TextField(50, 50, Font0, 30, 30, "Test")

	var buf bytes.Buffer
	n, err := label.WriteTo(&buf)
	if err != nil {
		t.Fatalf("WriteTo error: %v", err)
	}
	if n != int64(buf.Len()) {
		t.Errorf("WriteTo returned %d, but buffer has %d bytes", n, buf.Len())
	}
	if buf.String() != label.String() {
		t.Error("WriteTo output differs from String()")
	}
}

func TestLabelMarshalText(t *testing.T) {
	label := NewLabel().
		SetSizeDots(400, 300)

	text, err := label.MarshalText()
	if err != nil {
		t.Fatalf("MarshalText error: %v", err)
	}
	if string(text) != label.String() {
		t.Error("MarshalText output differs from String()")
	}
}

func TestLabelPrintQuantity(t *testing.T) {
	label := NewLabel().
		SetSizeDots(400, 300).
		SetPrintQuantity(5, 0, 0, false)

	zpl := label.String()

	if !strings.Contains(zpl, "^PQ5,0,0,N") {
		t.Errorf("ZPL should contain print quantity, got: %s", zpl)
	}
}

func TestLabelHome(t *testing.T) {
	label := NewLabel().
		SetSizeDots(400, 300).
		SetHomeDots(10, 20)

	zpl := label.String()

	if !strings.Contains(zpl, "^LH10,20") {
		t.Error("ZPL should contain label home")
	}
}

func TestLabelPrintOrientation(t *testing.T) {
	label := NewLabel().
		SetSizeDots(400, 300).
		SetPrintOrientation(PrintOrientationInverted)

	zpl := label.String()

	if !strings.Contains(zpl, "^POI") {
		t.Error("ZPL should contain inverted print orientation")
	}
}

// A parsed label changed through the builder writes ZPL that reads back with
// its source's fields, each with its kind, data and font. A command written
// after a field's data stays in that field, and is written before what prints.
func TestChangedLabelKeepsItsFields(t *testing.T) {
	tests := []struct {
		src   string
		holds string
	}{
		{"^XA^FO0,0^FDa^A0N,50^FS^FO0,80^FDb^FS^XZ", "^A0N,50,0\n^FDa^FS"},
		{"^XA^FO0,0^FDa^FR^FS^FO0,80^FDb^FS^XZ", "^FR\n^FDa^FS"},
		{"^XA^FO0,0^FDa^FB100,2^FS^FO0,80^FDb^FS^XZ", "^FB100,2,0,L,0\n^FDa^FS"},
		{"^XA^FO0,0^FDa^TBN,100,50^FS^FO0,80^FDb^FS^XZ", "^TBN,100,50\n^FDa^FS"},
		{"^XA^FO0,0^FDa^A0N,50\x0f^FO0,80^FDb\x0f^XZ", "^A0N,50,0\n^FDa^FS"},
		{"^XA^FO0,0^FDa^A0N,50^FR^FS^FO0,80^FDb^FS^XZ", "^A0N,50,0\n^FR\n^FDa^FS"},
		{"^XA^FO0,0^GB10,10,1^FR^FS^FO0,80^FDb^FS^XZ", "^FR\n^GB10,10,1,B,0^FS"},
		// A ^GF ends its field, so the ^FR after it is a field of its own.
		{"^XA^FO0,0^GFA,1,1,1,FF^FR^FS^FO0,80^FDb^FS^XZ", "^GFA,1,1,1,FF^FS\n^FR^FS"},
		{"^XA^FO0,0^BQN,2,3^FDMA,x^A0N,50^FS^FO0,80^FDb^FS^XZ", "^A0N,50,0\n^BQN,2,3^FDMA,x^FS"},
		{"^XA^FO0,0^FDa^FO5,5^FS^FO0,80^FDb^FS^XZ", "^FO5,5\n^FDa^FS"},
		{"^XA^FO0,0^FDa^CF0,50^FS^FO0,80^FDb^FS^XZ", "^CF0,50,0\n^FDa^FS"},
		{"^XA^FO0,0^FDa^BY3^FS^FO0,80^BCN,40^FD1^FS^XZ", "^BY3,3.0,10\n^FDa^FS"},
		{"^XA^FO0,0^FDa^FX note^FS^FO0,80^FDb^FS^XZ", "^FX note\n^FDa^FS"},
		// A ^FH after the data goes after the barcode that takes the data.
		{"^XA^FO0,0^FDa_41^FH^BCN,50^FS^XZ", "^BCN,50,Y,N,N,N^FDa_41^FH^FS"},
		{"^XA^FO0,0^BCN,40^FD^FR^FS^FO0,60^FDx^FS^XZ", "^FR\n^BCN,40,Y,N,N,N^FD^FS"},
		{"^XA^FO0,0^B7N,5^FD^A0N,50^FS^XZ", "^A0N,50,0\n^B7N,5,0,0,0,N^FD^FS"},
		{"^XA^FO0,0^FR^FN1^FS^FO0,60^FDName^FS^XZ", "^FO0,0^FR^FN1^FS"},
		{"^XA^FO0,0^FS^FO0,60^FDName^FS^XZ", "^FO0,0^FS"},
		{"^XA^FO0,0^ABN,70,25^FX note^FS^FO0,80^FDb^FS^XZ", "^ABN,70,25^FX note^FS"},
		{"^XA^FO0,0^FDa^A0N,50^XZ", "^A0N,50,0\n^FDa^FS"},
		{"^XA^FO10,10^FDName^FS^FO10,50^FN1^FS^XZ", "^FDName^FS\n^FO10,50^FN1^FS"},
		{"^XA^FO0,0^FDa^FS^FX note^FO0,60^FR^FN1^FS^XZ", "^FDa^FS\n^FX note\n^FO0,60^FR^FN1^FS"},
		{"^XA^FO0,0^GB10,10,1^FO20,20^A0N,30^FDa^FS^FO0,80^FDb^FS^XZ", "^GB10,10,1,B,0^FO20,20^A0N,30,0^FDa^FS"},
		{"^XA^FO0,0^FDa^FS^FN1^FS^FO0,80^FDb^FS^XZ", "^FN1^FS"},
		{"^XA^FO0,0^FDa^FS^XGR:LOGO.GRF,1,1^FS^FO0,80^FDb^FS^XZ", "^XGR:LOGO.GRF,1,1^FS"},
		{"^XA^FO0,0^RFW,H^FD1234^FS^FO0,80^FDb^FS^XZ", "^RFW,H"},
		{"^XA^FO0,0^BCN,50^FS^XZ", "^FO0,0^BCN,50,Y,N,N,N^FS"},
		{"^XA^FO0,0^FDa^BCN,50^FS^XZ", "^BCN,50,Y,N,N,N^FDa^FS"},
		{"^XA^FO0,0^GB1,1,1^BCN,50^FS^XZ", "^GB1,1,1,B,0^BCN,50,Y,N,N,N^FS"},
		{"^XA^FO0,0^BCN,50^FD^FS^XZ", "^BCN,50,Y,N,N,N^FD^FS"},
		{"^XA^FO0,0^BCN,50^FR^FD^FS^XZ", "^FR\n^BCN,50,Y,N,N,N^FD^FS"},
		{"^XA^FO0,0^B7N,5^FS^XZ", "^FO0,0^B7N,5,0,0,0,N^FS"},
		{"^XA^BK^FS^XZ", "^BK,N,0,Y,N,A,A^FS"},
		{"^XA^FO0,0^BQN,2,3^FS^XZ", "^FO0,0^BQN,2,3^FS"},
		{"^XA^FO0,0^BXN,3^FS^XZ", "^FO0,0^BXN,3,200,0,0,6,~,1^FS"},
		{"^XA^FO0,0^BON,3^FS^XZ", "^FO0,0^BON,3,N,0,N,1,^FS"},
		{"^XA^FO0,0^BKN,N,50^FD^FS^XZ", "^BKN,N,50,Y,N,A,A^FD^FS"},
		{"^XA^FO0,0^BXN,3,200,0,0,6,~,1^FD^FS^XZ", "^BXN,3,200,0,0,6,~,1^FD^FS"},
		{"^XA^FO0,0^BXN,3,200,0,0,6,~,1^FS^XZ", "^FO0,0^BXN,3,200,0,0,6,~,1^FS"},
		{"^XA^FO0,0^BXN,3,200,0,0,6,~^FS^XZ", "^FO0,0^BXN,3,200,0,0,6,~,1^FS"},
		{"^XA^FO0,0^BXN,3,200,0,0,6,\n~,1^FS^XZ", "^FO0,0^BXN,3,200,0,0,6,~,1^FS"},
		{"^XA^FO0,0^BXN,3,200,0,0,6, ^FS^XZ", "^FO0,0^BXN,3,200,0,0,6, ,1^FS"},
		{"^XA^CT!^CD~^FO0~0^BXN~3~200~0~0~6~~1^FS^XZ", "^FO0,0^BXN,3,200,0,0,6,~,1^FS"},
		{"^XA^FO0,0^BON,3^FD^FS^XZ", "^BON,3,N,0,N,1,^FD^FS"},
		{"^XA^FO0,0^BD4,1,1^FD^FS^XZ", "^BD4,1,1^FD^FS"},
		{"^XA^FO0,0^BCN,50^XGR:LOGO.GRF,1,1^FD123^FS^XZ", "^XGR:LOGO.GRF,1,1\n^BCN,50,Y,N,N,N^FD123^FS"},
		{"^XA^FO0,0^BCN,50^IMR:LOGO.PNG^FD123^FS^XZ", "^IMR:LOGO.PNG\n^BCN,50,Y,N,N,N^FD123^FS"},
		{"^XA^FO0,0^BCN,50^ILR:LOGO.GRF^FD123^FS^XZ", "^ILR:LOGO.GRF\n^BCN,50,Y,N,N,N^FD123^FS"},
		{"^XA^FO0,0^B7N,5^FD^FS^XZ", "^B7N,5,0,0,0,N^FD^FS"},
		{"^XA^FO0,0^BON,3,N,0,N,2,AB ^FS^XZ", "^BON,3,N,0,N,2,AB ^FS"},
		{"^XA^CD;^FO0;0^BXN,0;3;200;0;0;6;~CC!^FS^FO0;50^FDhello^FS^XZ", "^BXN,3,200,0,0,6,~,1^FS"},
		{"^XA^FO0,0^B3N,N,50^FD123^FS^XZ", "^B3N,N,50"},
		{"^XA^FO0,0^BKN,N,50^FD123^FS^XZ", "^BKN,N,50,Y,N,A,A^FD123^FS"},
		{"^XA^FH^FS^FO0,80^FDb^FS^XZ", "^FH^FS"},
		{"^XA^FO0,0^BD2^FS^FO0,60^FDName^FS^XZ", "^FO0,0^BD2,1,1^FS"},
		{"^XA^FO0,0^BQN,2,3^GSN,30,30^FDA^FS^XZ", "^BQN,2,3^GSN,30,30^FDA^FS"},
		{"^XA^FO0,0^BQN,2,3^GB2,2,1^FDMA,hello^FS^XZ", "^FO0,0^BQN,2,3^FDMA,hello^GB2,1,1,B,0^FS"},
		{"^XA^FO10,10^BQN,2,3^GB2,2,1^RFW,H^FD4142^FS^XZ", "^FO10,10^BQN,2,3^RFW,H^FD4142^GB2,1,1,B,0^FS"},
		{"^XA^FO0,0^BXN,3,200,32,0,6,~,1^FN1^FS^XZ", "^BXN,3,200,32,0,6,~,1^FN1^FS"},
		{"^XA^FO0,0^BXN,3,200,0,32,6,~,1^FN1^FS^XZ", "^BXN,3,200,0,32,6,~,1^FN1^FS"},
		{"^XA^FO0,0^BXN,3,200,32,0^FD123^FS^XZ", "^BXN,3,200,32,0,6,~,1^FD123^FS"},
		{"^XA^GFA,0,0,1,^FS^FO0,60^FDName^FS^XZ", "^GFA,0,0,1,^FS"},
		{"^XA^FO0,0^GFA,0,0,1,^FS^FO0,60^FDName^FS^XZ", "^FO0,0^GFA,0,0,1,^FS"},
		{"^XA^GFX,1,1,1,FF^FS^FO0,60^FDName^FS^XZ", "^GFX,1,1,1,FF^FS"},
		{"^XA^FH^CF0,30^FS^FO0,60^FDx^FS^XZ", "^FH^CF0,30,0^FS"},
		{"^XA^FH^GFA,0,0,1,^FS^XZ", "^FH^GFA,0,0,1,^FS"},
		{"^XA^FO0,0^FDa_41^FH^FS^XZ", "^FDa_41^FH^FS"},
		{"^XA^FWR^FO40,50^BK,N,80,N^FD123^FS^XZ", "^BK,N,80,N,N,A,A^FD123^FS"},
		{"^XA^CC!!FO0,0!FN1^FS!FDa!FS!XZ", "^FN1 FS"},
		{"^XA^FO0,0^FH^GFA,1,1,1,F0^FS^XZ", "^FH\n^GFA,1,1,1,F0^FS"},
		{"^XA^FO0,0^FDab^GFA,0,0,1,^FS^XZ", "^FO0,0^FDab^GFA,0,0,1,^FS"},
	}
	for _, tt := range tests {
		t.Run(tt.src, func(t *testing.T) {
			label := mustParse(t, tt.src)
			before := textlessFields(t, label)
			label.Add(NewComment("edited"))
			written := label.ZPL()
			if !strings.Contains(written, tt.holds) {
				t.Fatalf("ZPL %q does not hold %q", written, tt.holds)
			}
			if after := textlessFields(t, mustParse(t, written)); !slices.Equal(after, before) {
				t.Fatalf("ZPL %q reads back with fields %#v, want %#v", written, after, before)
			}
		})
	}

	label := mustParse(t, tests[0].src)
	label.Add(NewComment("edited"))
	again := mustParse(t, label.ZPL())
	if err := again.SetFieldData(1, "c"); err != nil {
		t.Fatal(err)
	}
	fields := again.Fields()
	if len(fields) != 2 || fields[0].Data != "a" || fields[1].Data != "c" {
		t.Fatalf("after SetFieldData, fields %#v", fields)
	}
}

// A parsed label changed through the builder reads back with its source's
// fields, for every field made of up to three of these pieces: a setting,
// field data, a shape, a symbol, an RFID write, and each barcode the parser
// reads, with data, with an empty ^FD and with no ^FD.
func TestGeneratedFieldsKeepTheirFields(t *testing.T) {
	pieces := []string{
		"^FR", "^A0N,60,60", "^FB300,1", "^FN1", "^FX note", "^FO200,40", "^FS^FO40,130",
		"^FH", "^FH^FDa_5E", "^FV12",
		"^FDab", "^FD", "^GB40,40,40", "^GFA,1,1,1,F0", "^GSN,30,30^FDA", "^B3N,N,40^FD12", "^RFW,H", "^RFW,H^FD4142",
		"^BCN,40^FD12", "^B7N,4,2^FD12", "^BQN,2,3^FDMA,ab", "^BXN,4,200^FD12", "^BON,3^FD12", "^BD4^FD12", "^BKN,N,40^FD12",
		"^BCN,40^FD", "^B7N,4,2^FD", "^BQN,2,3^FDMA,", "^BXN,4,200^FD", "^BON,3^FD", "^BD4^FD", "^BKN,N,40^FD",
		"^BCN,40", "^B7N,4,2", "^BXN,4,200", "^BON,3", "^BD4", "^BKN,N,40",
		"^BQN,2,3^FS^FO40,130", "^BQN,2,3^GSN,30,30^FDA", "^BQN,2,3^RFW,H^FD4142",
	}
	var check func(field string, depth int)
	check = func(field string, depth int) {
		if field != "" {
			label := mustParse(t, "^XA^FO0,0"+field+"^FS^XZ")
			before := textlessFields(t, label)
			label.Add(NewComment("edited"))
			if after := textlessFields(t, mustParse(t, label.ZPL())); !slices.Equal(after, before) {
				t.Fatalf("%s reads back from %q with fields %#v, want %#v", field, label.ZPL(), after, before)
			}
			// Every one of these fields can be deleted, last to first, and
			// the fields before it stay as they were.
			label = mustParse(t, "^XA^FO0,0"+field+"^FS^XZ")
			for i := len(before) - 1; i >= 0; i-- {
				if err := label.DeleteField(i); err != nil {
					t.Fatalf("DeleteField(%d) on %q: %v", i, label.ZPL(), err)
				}
				if left := textlessFields(t, label); !slices.Equal(left, before[:i]) {
					t.Fatalf("DeleteField(%d) left %q with fields %#v, want %#v", i, label.ZPL(), left, before[:i])
				}
			}
		}
		if depth == 0 {
			return
		}
		for _, piece := range pieces {
			check(field+piece, depth-1)
		}
	}
	check("", 3)
}

// textlessFields returns the label's fields without what depends on how their
// text is written: the text, its spans and the ^FH indicator. A label written
// again holds its fields in other text, with a ^FH only where data needs one.
func textlessFields(t *testing.T, label *Label) []Field {
	t.Helper()
	fields := spanlessFields(t, label)
	for i := range fields {
		fields[i].ZPL, fields[i].HexIndicator = "", 0
	}
	return fields
}

// Each fixture label, changed through the builder, writes ZPL that reads back
// with its source's fields.
func TestFixturesKeepTheirFields(t *testing.T) {
	for _, file := range fixtureLabels(t) {
		for i, label := range mustParseAll(t, file.zpl) {
			before := textlessFields(t, label)
			label.Add(NewComment("edited"))
			after := textlessFields(t, mustParse(t, label.ZPL()))
			j := 0
			for j < len(before) && j < len(after) && after[j] == before[j] {
				j++
			}
			if j < len(before) || j < len(after) {
				t.Errorf("%s, label %d: field %d differs; %d fields read back, %d in the source", file.path, i, j, len(after), len(before))
			}
		}
	}
}

// A built FieldGroup reads back as what the field prints. A command after
// the data comes before it. The field is flat when nothing was kept as
// written, exactly one command draws, and that command is last.
func TestFieldGroupReadsBack(t *testing.T) {
	tests := []struct {
		name string
		cmds []Command
		want []string
	}{
		{
			name: "a font after the field data",
			cmds: []Command{NewFieldGroup(NewFieldOrigin(0, 0), NewFieldData("a"), NewScalableFont(Font0, 50, 0))},
			want: []string{"FieldOrigin", "ScalableFont", "FieldData:a"},
		},
		{
			name: "a field with only an origin",
			cmds: []Command{NewFieldGroup(NewFieldOrigin(0, 0))},
			want: []string{"FieldGroup[FieldOrigin]"},
		},
		{
			name: "a field that draws nothing after a field that draws",
			cmds: []Command{NewFieldData("a"), NewFieldGroup(NewFieldOrigin(0, 60))},
			want: []string{"FieldData:a", "FieldGroup[FieldOrigin]"},
		},
		{
			name: "a reverse after a Code 128 with no data",
			cmds: []Command{NewFieldGroup(NewFieldOrigin(0, 0), NewBarcodeCode128("", 50), NewFieldReverse())},
			want: []string{"FieldOrigin", "FieldReverse", "BarcodeCode128:"},
		},
		{
			name: "a Code 128 with no data and field data after it",
			cmds: []Command{NewFieldGroup(NewFieldOrigin(0, 0), NewBarcodeCode128("", 50), NewFieldData("x"))},
			want: []string{"FieldGroup[FieldOrigin RawCommand:^FD BarcodeCode128:x]"},
		},
		{
			name: "two commands that draw",
			cmds: []Command{NewFieldGroup(NewFieldOrigin(0, 0), NewFieldData("a"), NewFieldOrigin(0, 60), NewFieldData("b"))},
			want: []string{"FieldGroup[FieldOrigin RawCommand:^FDa FieldOrigin FieldData:b]"},
		},
		{
			name: "a group whose field ends at its data",
			cmds: []Command{NewFieldGroup(NewFieldOrigin(0, 0), NewFieldData("a"))},
			want: []string{"FieldOrigin", "FieldData:a"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			written := NewLabel().AddAll(tt.cmds...).ZPL()
			if got := commandKinds(mustParse(t, written).Commands()); !slices.Equal(got, tt.want) {
				t.Errorf("%q reads back as %q, want %q", written, got, tt.want)
			}
		})
	}

	label := mustParse(t, "^XA^FO0,0^FDa^FS^XZ")
	label.Add(NewFieldGroup(NewFieldOrigin(0, 60), NewFieldData("b"), NewFieldReverse()))
	want := []string{"FieldOrigin", "FieldData:a", "FieldOrigin", "FieldReverse", "FieldData:b"}
	if got := commandKinds(mustParse(t, label.ZPL()).Commands()); !slices.Equal(got, want) {
		t.Errorf("ZPL %q reads back as %q, want %q", label.ZPL(), got, want)
	}
}

// A FieldGroup counts by the commands it holds, and a label that only writes
// to an RFID tag still prints.
func TestFieldGroupDrawableContent(t *testing.T) {
	labels := mustParseAll(t, "^XA^FO0,0^RFW,H^FD1234^FS^XZ")
	if len(labels) != 1 {
		t.Fatalf("labels: %d", len(labels))
	}
	withData := NewLabel().Add(NewFieldGroup(NewFieldOrigin(0, 0), NewFieldData("x"), NewFieldReverse()))
	if !withData.HasDrawableContent() {
		t.Error("a group with field data has nothing to draw")
	}
	originOnly := NewLabel().Add(NewFieldGroup(NewFieldOrigin(0, 0)))
	if originOnly.HasDrawableContent() {
		t.Error("a group with only an origin draws")
	}
	// A field prints its last ^FD, so a group whose last field data is empty
	// draws nothing, as its ZPL parsed back.
	lastEmpty := NewLabel().Add(NewFieldGroup(NewFieldData("A"), NewFieldData("")))
	if lastEmpty.HasDrawableContent() || mustParse(t, lastEmpty.ZPL()).HasDrawableContent() {
		t.Error("a group whose last field data is empty has something to draw")
	}
	var none *Label
	if none.HasDrawableContent() {
		t.Error("a nil label has something to draw")
	}
}

// Parsed reads a label as Parse reads its ZPL: a built label from the ZPL it
// writes, and a parsed label from its own source, with the command
// characters in force where its part of the source starts.
func TestLabelParsed(t *testing.T) {
	built := NewLabel().SetDPI(DPI300).Add(NewFieldGroup(NewFieldData("A"), NewFieldData("B")))
	read, err := built.Parsed()
	if err != nil {
		t.Fatal(err)
	}
	if fields := read.Fields(); len(fields) != 1 || fields[0].Data != "B" || read.DPISetting() != DPI300 || read.ZPL() != built.ZPL() {
		t.Errorf("the built label reads as %q with the fields %#v at %d dpi", read.ZPL(), fields, read.DPISetting())
	}

	labels := mustParseAll(t, "^XA^CC!!FO0,0!FDA!FS!XZ!XA!FO0,0!GB9,9,9!GB5,5,5!FS!XZ")
	if len(labels) != 2 {
		t.Fatalf("labels: %d", len(labels))
	}
	second := labels[1].SetDPI(DPI600)
	if read, err = second.Parsed(); err != nil {
		t.Fatal(err)
	}
	if read == second || read.ZPL() != second.ZPL() || read.DPISetting() != DPI600 || !slices.Equal(commandKinds(read.Commands()), commandKinds(second.Commands())) {
		t.Errorf("the second label reads as %q with the commands %q, want %q with %q", read.ZPL(), commandKinds(read.Commands()), second.ZPL(), commandKinds(second.Commands()))
	}
	// A command value put in a parsed group does not change what the source
	// reads as.
	second.Commands()[0].(*FieldGroup).Commands[1] = NewGraphicBox(9, 9, 9)
	swapped, err := second.Parsed()
	if err != nil {
		t.Fatal(err)
	}
	if got := commandKinds(swapped.Commands()); !slices.Equal(got, commandKinds(read.Commands())) {
		t.Errorf("after a box replaced the kept command, the label reads as %q, want %q", got, commandKinds(read.Commands()))
	}

	none := mustParse(t, "no block")
	noneRead, err := none.Parsed()
	if err != nil {
		t.Fatal(err)
	}
	if noneRead.ZPL() != "no block" || len(noneRead.Commands()) != 0 {
		t.Errorf("a label with no ^XA reads as %q with the commands %q", noneRead.ZPL(), commandKinds(noneRead.Commands()))
	}

	// A label that cannot write its ZPL cannot be read as a printer reads it.
	broken := NewLabel().AddAll(NewFieldData("ORDER"), failingCommand{}, NewBarcodeCode128("12345", 50))
	if read, err := broken.Parsed(); read != nil || !errors.Is(err, errFailingCommand) {
		t.Errorf("a label with a command that fails to write reads as %v with the error %v", read, err)
	}
	if broken.HasDrawableContent() {
		t.Error("a label with a command that fails to write has something to draw")
	}
	grouped := NewLabel().Add(NewFieldGroup(NewFieldData("ORDER"), failingCommand{}))
	if read, err := grouped.Parsed(); read != nil || !errors.Is(err, errFailingCommand) || grouped.HasDrawableContent() {
		t.Errorf("a label with a command in a group that fails to write reads as %v with the error %v", read, err)
	}
	nilComment := NewLabel().AddAll(NewFieldData("ORDER"), (*Comment)(nil))
	if read, err := nilComment.Parsed(); read != nil || err == nil || nilComment.HasDrawableContent() {
		t.Errorf("a label with a nil comment reads as %v with the error %v", read, err)
	}
	// So is a parsed label whose added command fails after it writes the
	// bytes that end the label: what it writes is still the source's.
	ended := mustParse(t, "^XA^FDORDER^FS^XZ")
	ended.Add(endingCommand{})
	if read, err := ended.Parsed(); read != nil || !errors.Is(err, errFailingCommand) {
		t.Errorf("a parsed label with a command that fails to write reads as %v with the error %v", read, err)
	}
	if err := ended.SetFieldData(0, "x"); !errors.Is(err, errNotParsed) {
		t.Errorf("SetFieldData on a parsed label with a command that fails to write returned %v", err)
	}

	// Each command is written once, however the label is read: a command
	// that hands its text over once reads the same through Parsed and
	// through the label's ZPL.
	once := func() *Label {
		return mustParse(t, "^XA^FDOLD^FS^XZ").Add(readerCommand{strings.NewReader("^FDNEW^FS")})
	}
	read, err = once().Parsed()
	if err != nil {
		t.Fatal(err)
	}
	if got, want := len(read.Fields()), len(mustParse(t, once().ZPL()).Fields()); got != 2 || want != 2 {
		t.Errorf("a label with a command written once reads with %d fields through Parsed and %d through its ZPL, want 2", got, want)
	}
	// The label that Parsed returns holds the text, so it can be asked again.
	if !read.HasDrawableContent() || !strings.Contains(read.ZPL(), "NEW") {
		t.Errorf("the label read from a command written once has nothing to draw, or writes %q", read.ZPL())
	}
}

// failingCommand is a caller's own command that fails to write its ZPL.
type failingCommand struct{}

var errFailingCommand = errors.New("the command cannot be written")

func (failingCommand) ZPL() string { return "" }

func (failingCommand) WriteTo(io.Writer) (int64, error) { return 0, errFailingCommand }

// readerCommand writes its text once: after that its reader is at its end.
type readerCommand struct{ *strings.Reader }

func (readerCommand) ZPL() string { return "^FDNEW^FS" }

// endingCommand writes the ^XZ that ends a label, and then fails.
type endingCommand struct{}

func (endingCommand) ZPL() string { return "^XZ\n" }

func (endingCommand) WriteTo(w io.Writer) (int64, error) {
	n, _ := io.WriteString(w, "^XZ\n")
	return int64(n), errFailingCommand
}

// A label or a group that holds itself cannot be written: its write would
// never end. WriteTo and Parsed return an error, and it has nothing to draw.
func TestLabelHoldsItself(t *testing.T) {
	// A builder method returns its label, so this adds the label to itself.
	itself := NewLabel()
	itself.Add(itself.TextField(10, 10, Font0, 30, 30, "A"))
	first, second := NewLabel().Add(NewFieldData("A")), NewLabel()
	first.Add(second)
	second.Add(first)
	group := NewFieldGroup(NewFieldData("A"))
	group.Commands = append(group.Commands, NewFieldGroup(group))
	for name, label := range map[string]*Label{"itself": itself, "another label": first, "a group": NewLabel().Add(group)} {
		if read, err := label.Parsed(); read != nil || err == nil || label.HasDrawableContent() {
			t.Errorf("a label that holds %s reads as %v with the error %v", name, read, err)
		}
		if n, err := label.WriteTo(io.Discard); n != 0 || err == nil {
			t.Errorf("a label that holds %s wrote %d bytes with the error %v", name, n, err)
		}
	}
	if n, err := group.WriteTo(io.Discard); n != 0 || err == nil || group.ZPL() != "" {
		t.Errorf("a group that holds itself wrote %d bytes with the error %v, and its ZPL is %q", n, err, group.ZPL())
	}

	// A group in a label twice holds nothing of itself.
	twice := NewFieldGroup(NewFieldData("A"))
	if read, err := NewLabel().AddAll(twice, twice).Parsed(); err != nil || len(read.Fields()) != 2 {
		t.Errorf("a label with one group twice reads with the error %v", err)
	}
}

// A parsed label's WriteTo reports the writer's error before a command's, and
// a short write, as io.Copy does.
func TestParsedLabelWriteToErrors(t *testing.T) {
	broken := mustParse(t, "^XA^FDA^FS^XZ").Add(failingCommand{})
	if _, err := broken.WriteTo(errWriter{errWriterFails}); !errors.Is(err, errWriterFails) {
		t.Errorf("WriteTo to a failing writer returned %v, want %v", err, errWriterFails)
	}
	if _, err := mustParse(t, "^XA^FDA^FS^XZ").WriteTo(shortWriter{}); !errors.Is(err, io.ErrShortWrite) {
		t.Errorf("WriteTo to a short writer returned %v, want %v", err, io.ErrShortWrite)
	}
}

var errWriterFails = errors.New("the writer fails")

// errWriter takes no byte and returns its error.
type errWriter struct{ err error }

func (w errWriter) Write([]byte) (int, error) { return 0, w.err }

// shortWriter takes all but one byte, and reports no error.
type shortWriter struct{}

func (shortWriter) Write(p []byte) (int, error) { return max(len(p)-1, 0), nil }

func TestLabelCommands(t *testing.T) {
	label := NewLabel().
		Add(NewFieldOrigin(10, 20)).
		Add(NewFieldData("test"))

	cmds := label.Commands()
	if len(cmds) != 2 {
		t.Errorf("expected 2 commands, got %d", len(cmds))
	}
}
