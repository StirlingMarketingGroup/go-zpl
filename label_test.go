package zpl

import (
	"bytes"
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
// after a field's data stays in that field.
func TestChangedLabelKeepsItsFields(t *testing.T) {
	tests := []struct {
		src   string
		holds string
	}{
		{"^XA^FO0,0^FDa^A0N,50^FS^FO0,80^FDb^FS^XZ", "^FDa^A0N,50,0^FS"},
		{"^XA^FO0,0^FDa^FR^FS^FO0,80^FDb^FS^XZ", "^FDa^FR^FS"},
		{"^XA^FO0,0^FDa^FB100,2^FS^FO0,80^FDb^FS^XZ", "^FDa^FB100,2,0,L,0^FS"},
		{"^XA^FO0,0^FDa^TBN,100,50^FS^FO0,80^FDb^FS^XZ", "^FDa^TBN,100,50^FS"},
		{"^XA^FO0,0^FDa^A0N,50\x0f^FO0,80^FDb\x0f^XZ", "^FDa^A0N,50,0^FS"},
		{"^XA^FO0,0^FDa^A0N,50^FR^FS^FO0,80^FDb^FS^XZ", "^FDa^A0N,50,0^FR^FS"},
		{"^XA^FO0,0^GB10,10,1^FR^FS^FO0,80^FDb^FS^XZ", "^GB10,10,1,B,0^FR^FS"},
		{"^XA^FO0,0^GFA,1,1,1,FF^FR^FS^FO0,80^FDb^FS^XZ", "^GFA,1,1,1,FF^FR^FS"},
		{"^XA^FO0,0^BQN,2,3^FDMA,x^A0N,50^FS^FO0,80^FDb^FS^XZ", "^FDMA,x^A0N,50,0^FS"},
		{"^XA^FO0,0^FDa^FO5,5^FS^FO0,80^FDb^FS^XZ", "^FDa^FO5,5^FS"},
		{"^XA^FO0,0^FDa^CF0,50^FS^FO0,80^FDb^FS^XZ", "^FDa^CF0,50"},
		{"^XA^FO0,0^FDa^BY3^FS^FO0,80^BCN,40^FD1^FS^XZ", "^FDa^BY3"},
		{"^XA^FO0,0^FDa^FX note^FS^FO0,80^FDb^FS^XZ", "^FDa^FX note^FS"},
		{"^XA^FO0,0^BCN,40^FD^FR^FS^FO0,60^FDx^FS^XZ", "^FD^FR^FS"},
		{"^XA^FO0,0^B7N,5^FD^A0N,50^FS^XZ", "^FD^A0N,50,0^FS"},
		{"^XA^FO0,0^FR^FN1^FS^FO0,60^FDName^FS^XZ", "^FO0,0^FR^FN1^FS"},
		{"^XA^FO0,0^FS^FO0,60^FDName^FS^XZ", "^FO0,0^FS"},
		{"^XA^FO0,0^ABN,70,25^FX note^FS^FO0,80^FDb^FS^XZ", "^ABN,70,25^FX note^FS"},
		{"^XA^FO0,0^FDa^A0N,50^XZ", "^FDa^A0N,50,0^FS"},
		{"^XA^FO10,10^FDName^FS^FO10,50^FN1^FS^XZ", "^FDName^FS\n^FO10,50^FN1^FS"},
		{"^XA^FO0,0^FDa^FS^FX note^FO0,60^FR^FN1^FS^XZ", "^FDa^FS\n^FX note\n^FO0,60^FR^FN1^FS"},
		{"^XA^FO0,0^GB10,10,1^FO20,20^A0N,30^FDa^FS^FO0,80^FDb^FS^XZ", "^GB10,10,1,B,0^FO20,20^A0N,30,0^FDa^FS"},
		{"^XA^FO0,0^FDa^FS^FN1^FS^FO0,80^FDb^FS^XZ", "^FN1^FS"},
		{"^XA^FO0,0^FDa^FS^XGR:LOGO.GRF,1,1^FS^FO0,80^FDb^FS^XZ", "^XGR:LOGO.GRF,1,1^FS"},
		{"^XA^FO0,0^RFW,H^FD1234^FS^FO0,80^FDb^FS^XZ", "^RFW,H"},
		{"^XA^FO0,0^B3N,N,50^FD123^FS^XZ", "^B3N,N,50"},
		{"^XA^FO0,0^BKN,N,50^FD123^FS^XZ", "^BKN,N,50,Y,N,A,A^FD123^FS"},
		{"^XA^FH^FS^FO0,80^FDb^FS^XZ", "^FH^FS"},
		{"^XA^FO0,0^BD2^FS^FO0,60^FDName^FS^XZ", "^FO0,0^BD2^FS"},
		{"^XA^GFA,0,0,1,^FS^FO0,60^FDName^FS^XZ", "^GFA,0,0,1,^FS"},
		{"^XA^FO0,0^GFA,0,0,1,^FS^FO0,60^FDName^FS^XZ", "^FO0,0^GFA,0,0,1,^FS"},
		{"^XA^GFX,1,1,1,FF^FS^FO0,60^FDName^FS^XZ", "^GFX,1,1,1,FF^FS"},
		{"^XA^FH^CF0,30^FS^FO0,60^FDx^FS^XZ", "^FH^CF0,30,0^FS"},
		{"^XA^FH^GFA,0,0,1,^FS^XZ", "^FH^GFA,0,0,1,^FS"},
		{"^XA^FO0,0^FDa_41^FH^FS^XZ", "^FDa_41^FH^FS"},
		{"^XA^FWR^FO40,50^BK,N,80,N^FD123^FS^XZ", "^BK,N,80,N,N,A,A^FD123^FS"},
		{"^XA^CC!!FO0,0!FN1^FS!FDa!FS!XZ", "^FN1 FS"},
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

// A built FieldGroup reads back as the commands it was built with. A group
// whose field ends at its one command that draws reads back flat.
func TestFieldGroupReadsBack(t *testing.T) {
	tests := []struct {
		name string
		cmds []Command
		want []string
	}{
		{
			name: "a font after the field data",
			cmds: []Command{NewFieldGroup(NewFieldOrigin(0, 0), NewFieldData("a"), NewScalableFont(Font0, 50, 0))},
			want: []string{"FieldGroup[FieldOrigin FieldData:a ScalableFont]"},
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
			want: []string{"FieldGroup[FieldOrigin BarcodeCode128: FieldReverse]"},
		},
		{
			name: "two commands that draw",
			cmds: []Command{NewFieldGroup(NewFieldOrigin(0, 0), NewFieldData("a"), NewFieldOrigin(0, 60), NewFieldData("b"))},
			want: []string{"FieldGroup[FieldOrigin FieldData:a FieldOrigin FieldData:b]"},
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
	want := []string{"FieldOrigin", "FieldData:a", "FieldGroup[FieldOrigin FieldData:b FieldReverse]"}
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
}

func TestLabelCommands(t *testing.T) {
	label := NewLabel().
		Add(NewFieldOrigin(10, 20)).
		Add(NewFieldData("test"))

	cmds := label.Commands()
	if len(cmds) != 2 {
		t.Errorf("expected 2 commands, got %d", len(cmds))
	}
}
