package zpl

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestFields(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want []Field
	}{
		{
			name: "text",
			src:  "^XA^FO10,20^A0N,30,30^FDHello^FS^XZ",
			want: []Field{{ZPL: "^FO10,20^A0N,30,30^FDHello^FS", Data: "Hello", HasData: true}},
		},
		{
			name: "barcode",
			src:  "^XA^FO0,0^BCN,80^FDABC^FS^XZ",
			want: []Field{{ZPL: "^FO0,0^BCN,80^FDABC^FS", Data: "ABC", HasData: true}},
		},
		{
			name: "box",
			src:  "^XA^FO0,0^GB10,20,3^FS^XZ",
			want: []Field{{ZPL: "^FO0,0^GB10,20,3^FS"}},
		},
		{
			name: "hex",
			src:  "^XA^FO0,0^FH_^FD_41_42^FS^XZ",
			want: []Field{{ZPL: "^FO0,0^FH_^FD_41_42^FS", Data: "AB", HasData: true}},
		},
		{
			name: "hex applies to one data command",
			src:  "^XA^FO0,0^FH^FD_41^FS^FO0,20^FD_41^FS^XZ",
			want: []Field{
				{ZPL: "^FO0,0^FH^FD_41^FS", Data: "A", HasData: true},
				{ZPL: "^FO0,20^FD_41^FS", Data: "_41", HasData: true},
			},
		},
		{
			name: "line break after ^FH is not the indicator",
			src:  "^XA\r\n^FO0,0\r\n^FH\r\n^FD_41^FS\r\n^XZ",
			want: []Field{{ZPL: "^FO0,0\r\n^FH\r\n^FD_41^FS\r\n", Data: "A", HasData: true}},
		},
		{
			name: "variable",
			src:  "^XA^FO0,0^FVName^FS^XZ",
			want: []Field{{ZPL: "^FO0,0^FVName^FS", Data: "Name", HasData: true}},
		},
		{
			name: "tilde in data",
			src:  "^XA^FO0,0^FD~10^FS^XZ",
			want: []Field{{ZPL: "^FO0,0^FD~10^FS", Data: "~10", HasData: true}},
		},
		{
			name: "state between fields",
			src:  "^XA^CF0,30,10^FO0,0^FDA^FS^BY2^FX note^FO0,20^FDB^FS^XZ",
			want: []Field{
				{ZPL: "^FO0,0^FDA^FS", Data: "A", HasData: true},
				{ZPL: "^FO0,20^FDB^FS", Data: "B", HasData: true},
			},
		},
		{
			name: "RFID write",
			src:  "^XA^RFW,H^FD1234^FS^FO20,20^FD5678^FS^XZ",
			want: []Field{
				{ZPL: "^RFW,H^FD1234^FS", Data: "1234", HasData: true},
				{ZPL: "^FO20,20^FD5678^FS", Data: "5678", HasData: true},
			},
		},
		{
			name: "stored image",
			src:  "^XA^ILR:FORM.GRF^FS^FO10,10^FDName^FS^XZ",
			want: []Field{
				{ZPL: "^ILR:FORM.GRF^FS"},
				{ZPL: "^FO10,10^FDName^FS", Data: "Name", HasData: true},
			},
		},
		{
			name: "state inside a field",
			src:  "^XA^FO0,0^BY3^BCN,80^FD1^FS^XZ",
			want: []Field{{ZPL: "^FO0,0^BY3^BCN,80^FD1^FS", Data: "1", HasData: true}},
		},
		{
			name: "missing separator",
			src:  "^XA^FO0,0^FDopen^XZ",
			want: []Field{{ZPL: "^FO0,0^FDopen", Data: "open", HasData: true}},
		},
		{
			name: "one line break belongs to the field",
			src:  "^XA\r\n^FO0,0^FDA^FS\r\n\r\n  ^FO0,20^FDB^FS\n^XZ\r\n",
			want: []Field{
				{ZPL: "^FO0,0^FDA^FS\r\n", Data: "A", HasData: true},
				{ZPL: "^FO0,20^FDB^FS\n", Data: "B", HasData: true},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := mustParse(t, tt.src).Fields(); !slices.Equal(got, tt.want) {
				t.Errorf("fields\n got %#v\nwant %#v", got, tt.want)
			}
		})
	}

	if fields := NewLabel().Fields(); len(fields) != 0 {
		t.Errorf("built label fields: %#v", fields)
	}
}

func TestSetFieldData(t *testing.T) {
	tests := []struct {
		name    string
		src     string
		index   int
		data    string
		want    string
		wantErr string
	}{
		{
			name: "text",
			src:  "^XA^FO10,20^A0N,30,30^FDHello^FS^XZ",
			data: "World",
			want: "^XA^FO10,20^A0N,30,30^FDWorld^FS^XZ",
		},
		{
			name: "default indicator",
			src:  "^XA^FO0,0^FH^FDA^FS^XZ",
			data: "X^Y",
			want: "^XA^FO0,0^FH^FDX_5EY^FS^XZ",
		},
		{
			name: "custom indicator",
			src:  "^XA^FO0,0^FH#^FDAB^FS^XZ",
			data: "A^B#C",
			want: "^XA^FO0,0^FH#^FDA#5EB#23C^FS^XZ",
		},
		{
			name: "indicator outside ASCII",
			src:  "^XA^FO0,0^FH\xe9^FDAB^FS^XZ",
			data: "A~B",
			want: "^XA^FO0,0^FH\xe9^FDA\xe97EB^FS^XZ",
		},
		{
			name: "line break after ^FH is not the indicator",
			src:  "^XA^FO0,0^FH\n^FDA^FS^XZ",
			data: "X^Y",
			want: "^XA^FO0,0^FH\n^FDX_5EY^FS^XZ",
		},
		{
			name: "control bytes are written as read",
			src:  "^XA^FO0,0^BD2^FH^FD[)>_1E01_1D96_04^FS^XZ",
			data: "[)>\x1e01\x1d97\x04",
			want: "^XA^FO0,0^BD2^FH^FD[)>_1E01_1D97_04^FS^XZ",
		},
		{
			name: "blank barcode",
			src:  "^XA^FO0,0^BCN,50^FD12345^FS^FO0,90^FDName^FS^XZ",
			data: "",
			want: "^XA^FO0,0^BCN,50^FD^FS^FO0,90^FDName^FS^XZ",
		},
		{
			name:    "caret without ^FH",
			src:     "^XA^FO0,0^FDHi^FS^XZ",
			data:    "A^B",
			wantErr: "no ^FH",
		},
		{
			name: "tilde without ^FH",
			src:  "^XA^FO0,0^FD~10^FS^XZ",
			data: "~20",
			want: "^XA^FO0,0^FD~20^FS^XZ",
		},
		{
			name: "blank",
			src:  "^XA^FO10,20^A0N,30,30^FDHello^FS^XZ",
			data: "",
			want: "^XA^FO10,20^A0N,30,30^FD^FS^XZ",
		},
		{
			name: "barcode",
			src:  "^XA^FO0,0^BCN,50^FD12345^FS^XZ",
			data: "999",
			want: "^XA^FO0,0^BCN,50^FD999^FS^XZ",
		},
		{
			name:    "no data command",
			src:     "^XA^FO0,0^GB10,10,2^FS^XZ",
			data:    "X",
			wantErr: "no ^FD or ^FV",
		},
		{
			name:    "index low",
			src:     "^XA^FO0,0^FDHi^FS^XZ",
			index:   -1,
			data:    "X",
			wantErr: "out of range",
		},
		{
			name:    "index high",
			src:     "^XA^FO0,0^FDHi^FS^XZ",
			index:   5,
			data:    "X",
			wantErr: "out of range",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			label := mustParse(t, tt.src)
			err := label.SetFieldData(tt.index, tt.data)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error %v, want %q", err, tt.wantErr)
				}
				if label.ZPL() != tt.src {
					t.Fatalf("label changed to %q", label.ZPL())
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := label.ZPL(); got != tt.want {
				t.Fatalf("ZPL\n got %q\nwant %q", got, tt.want)
			}
		})
	}
}

func TestSetFieldDataReparses(t *testing.T) {
	label := mustParse(t, "^XA^FO0,0^BCN,40^FD111^FS^XZ")
	label.SetDPI(DPI600)
	if err := label.SetFieldData(0, "222"); err != nil {
		t.Fatal(err)
	}
	if label.DPISetting() != DPI600 {
		t.Fatalf("dpi %d", label.DPISetting())
	}
	if got := label.ZPL(); got != "^XA^FO0,0^BCN,40^FD222^FS^XZ" {
		t.Fatalf("zpl %q", got)
	}
	var data string
	for _, cmd := range label.Commands() {
		if bc, ok := cmd.(*BarcodeCode128); ok {
			data = bc.Data
		}
	}
	if data != "222" {
		t.Fatalf("command data %q", data)
	}
}

func TestSetFieldDataBuiltLabel(t *testing.T) {
	label := NewLabel().TextField(0, 0, Font0, 10, 10, "Hi")
	before := label.ZPL()
	err := label.SetFieldData(0, "X")
	if !errors.Is(err, errNotParsed) {
		t.Fatalf("error %v", err)
	}
	if label.ZPL() != before {
		t.Fatal("built label changed")
	}
}

// Every edit method refuses a label with no source, and an index with no field.
func TestEditMethodsRefuse(t *testing.T) {
	field := []Command{NewFieldOrigin(1, 1), NewFieldData("Z")}
	edits := []struct {
		name string
		edit func(label *Label, index int) error
	}{
		{name: "SetFieldData", edit: func(label *Label, index int) error { return label.SetFieldData(index, "X") }},
		{name: "DeleteField", edit: func(label *Label, index int) error { return label.DeleteField(index) }},
		{name: "InsertField", edit: func(label *Label, index int) error { return label.InsertField(index, field...) }},
	}
	for _, tt := range edits {
		t.Run(tt.name, func(t *testing.T) {
			built := NewLabel().TextField(0, 0, Font0, 10, 10, "Hi")
			before := built.ZPL()
			if err := tt.edit(built, 0); !errors.Is(err, errNotParsed) {
				t.Errorf("built label: error %v, want errNotParsed", err)
			}
			if built.ZPL() != before {
				t.Error("built label changed")
			}

			src := "^XA^FO0,0^FDHi^FS^XZ"
			for _, index := range []int{-1, 5} {
				parsed := mustParse(t, src)
				err := tt.edit(parsed, index)
				if err == nil || !strings.Contains(err.Error(), "out of range") {
					t.Errorf("index %d: error %v, want out of range", index, err)
				}
				if parsed.ZPL() != src {
					t.Errorf("index %d: label changed to %q", index, parsed.ZPL())
				}
			}
		})
	}
}

func TestSetFieldDataAfterAdd(t *testing.T) {
	label := mustParse(t, "^XA^FO0,0^FDHi^FS^XZ")
	label.Add(NewComment("x"))
	before := label.ZPL()
	err := label.SetFieldData(0, "No")
	if !errors.Is(err, errNotParsed) {
		t.Fatalf("error %v", err)
	}
	if label.ZPL() != before {
		t.Fatal("label changed")
	}
}

func TestBuilderAfterParseGenerates(t *testing.T) {
	label := mustParse(t, "^XA^FO0,0^FDX^FS^XZ")
	label.Add(NewComment("added"))
	if !strings.Contains(label.ZPL(), "^FX added") {
		t.Fatalf("generated %q", label.ZPL())
	}
	if len(label.Fields()) != 0 {
		t.Fatal("changed label still lists fields")
	}
}

func TestDeleteField(t *testing.T) {
	src := "^XA^FO0,0^FDA^FS^FO0,10^FDB^FS^FO0,20^FDC^FS^XZ"
	lines := "^XA\r\n^CF0,30\r\n^FO0,0^FDA^FS\r\n^BY3\r\n^FO0,10^FDB^FS\r\n^XZ\r\n"
	tests := []struct {
		name  string
		src   string
		index int
		want  string
	}{
		{name: "start", src: src, index: 0, want: "^XA^FO0,10^FDB^FS^FO0,20^FDC^FS^XZ"},
		{name: "middle", src: src, index: 1, want: "^XA^FO0,0^FDA^FS^FO0,20^FDC^FS^XZ"},
		{name: "end", src: src, index: 2, want: "^XA^FO0,0^FDA^FS^FO0,10^FDB^FS^XZ"},
		{name: "its line goes, state commands stay", src: lines, index: 0, want: "^XA\r\n^CF0,30\r\n^BY3\r\n^FO0,10^FDB^FS\r\n^XZ\r\n"},
		{name: "blank line and indent after it stay", src: "^XA^FDA^FS\n\n  ^FDB^FS^XZ", index: 0, want: "^XA\n  ^FDB^FS^XZ"},
		{name: "state command inside it stays", src: "^XA^FO0,0^BY3^BCN,80^FD1^FS^FO0,90^BCN,80^FD2^FS^XZ", index: 0, want: "^XA^BY3^FO0,90^BCN,80^FD2^FS^XZ"},
		{name: "field with no ^FS", src: "^XA^FO0,0^FDA^FS^FO0,10^FDopen^XZ", index: 1, want: "^XA^FO0,0^FDA^FS^XZ"},
		{name: "RFID write goes with its data", src: "^XA^RFW,H^FD1234^FS^FO20,20^FD5678^FS^XZ", index: 0, want: "^XA^FO20,20^FD5678^FS^XZ"},
		{name: "printer command after graphic data stays", src: "^XA^FO0,0^GFA,1,1,1,FF~HI^FS^XZ", index: 0, want: "^XA~HI^XZ"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			label := mustParse(t, tt.src)
			if err := label.DeleteField(tt.index); err != nil {
				t.Fatal(err)
			}
			if got := label.ZPL(); got != tt.want {
				t.Fatalf("ZPL\n got %q\nwant %q", got, tt.want)
			}
		})
	}
}

func TestInsertField(t *testing.T) {
	src := "^XA^FO0,0^FDA^FS^FO0,10^FDB^FS^XZ"
	text := []Command{NewFieldOrigin(1, 1), NewFieldData("Z")}
	box := []Command{NewFieldOrigin(8, 9), NewGraphicBox(4, 5, 1)}
	tests := []struct {
		name  string
		index int
		cmds  []Command
		want  string
	}{
		{
			name:  "start",
			index: 0,
			cmds:  text,
			want:  "^XA^FO1,1^FDZ^FS^FO0,0^FDA^FS^FO0,10^FDB^FS^XZ",
		},
		{
			name:  "middle",
			index: 1,
			cmds:  text,
			want:  "^XA^FO0,0^FDA^FS^FO1,1^FDZ^FS^FO0,10^FDB^FS^XZ",
		},
		{
			name:  "end",
			index: 2,
			cmds:  text,
			want:  "^XA^FO0,0^FDA^FS^FO0,10^FDB^FS^FO1,1^FDZ^FS^XZ",
		},
		{
			name:  "box gets separator",
			index: 2,
			cmds:  box,
			want:  "^XA^FO0,0^FDA^FS^FO0,10^FDB^FS^FO8,9^GB4,5,1,B,0^FS^XZ",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			label := mustParse(t, src)
			if err := label.InsertField(tt.index, tt.cmds...); err != nil {
				t.Fatal(err)
			}
			if got := label.ZPL(); got != tt.want {
				t.Fatalf("ZPL\n got %q\nwant %q", got, tt.want)
			}
		})
	}
}

// Every field this package can generate goes into a parsed label as one
// field, reads back with its data, and comes out again without a trace.
func TestInsertFieldReadsBack(t *testing.T) {
	src := "^XA^CF0,30^FO0,0^FDnext^FS^XZ"
	tests := []struct {
		name     string
		field    Command
		wantData string
	}{
		{name: "text", field: NewFieldData("123"), wantData: "123"},
		{name: "Code 128", field: NewBarcodeCode128("123", 50), wantData: "123"},
		{name: "Code 39", field: NewBarcodeCode39("123", 50), wantData: "123"},
		{name: "QR", field: NewBarcodeQR("123", 3), wantData: "MA,123"},
		{name: "DataMatrix", field: NewBarcodeDataMatrix("123", 3), wantData: "123"},
		{name: "PDF417", field: NewBarcodePDF417("123", 5), wantData: "123"},
		{name: "Aztec", field: NewBarcodeAztec("123", 3), wantData: "123"},
		{name: "EAN-13", field: NewBarcodeEAN13("123456789012", 50), wantData: "123456789012"},
		{name: "UPC-A", field: NewBarcodeUPCA("12345678901", 50), wantData: "12345678901"},
		{name: "Interleaved 2 of 5", field: NewBarcodeInterleaved2of5("1234", 50), wantData: "1234"},
		{name: "MaxiCode", field: NewBarcodeMaxiCode("123", MaxiCodeMode(4)), wantData: "123"},
		{name: "symbol", field: NewGraphicSymbol('A', 30, 30), wantData: "A"},
		{name: "box", field: NewGraphicBox(10, 20, 3)},
		{name: "circle", field: NewGraphicCircle(10, 2)},
		{name: "diagonal line", field: NewGraphicDiagonalLine(10, 20, 3)},
		{name: "ellipse", field: NewGraphicEllipse(10, 20, 3)},
		{name: "ASCII graphic", field: NewGraphicFieldASCII(1, "FF00")},
		{name: "binary graphic", field: NewGraphicFieldBinary(1, []byte{'^', '~', 0xff})},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			label := mustParse(t, src)
			if err := label.InsertField(0, NewFieldOrigin(5, 5), tt.field); err != nil {
				t.Fatal(err)
			}
			fields := label.Fields()
			if len(fields) != 2 || fields[0].Data != tt.wantData || fields[1].Data != "next" {
				t.Fatalf("fields after the insert: %#v", fields)
			}
			if err := label.DeleteField(0); err != nil {
				t.Fatal(err)
			}
			if got := label.ZPL(); got != src {
				t.Errorf("ZPL after the delete\n got %q\nwant %q", got, src)
			}
		})
	}
}

func TestInsertFieldRefused(t *testing.T) {
	src := "^XA^FO0,0^FDA^FS^XZ"
	open := "^XA^FO0,0^FDopen^XZ"
	tests := []struct {
		name    string
		src     string
		index   int
		cmds    []Command
		wantErr string
	}{
		{
			name:    "no commands",
			src:     src,
			wantErr: "exactly one field",
		},
		{
			name:    "nil command",
			src:     src,
			cmds:    []Command{NewFieldOrigin(0, 0), nil},
			wantErr: "nil command",
		},
		{
			name:    "state command first",
			src:     src,
			cmds:    []Command{NewChangeFont(Font0, 30, 10), NewFieldOrigin(0, 0), NewFieldData("A")},
			wantErr: "exactly one field",
		},
		{
			name:    "two fields",
			src:     src,
			cmds:    []Command{NewFieldData("A"), NewFieldData("B")},
			wantErr: "exactly one field",
		},
		{
			name:    "a command that ends the block",
			src:     src,
			cmds:    []Command{NewFieldOrigin(0, 0), NewComment("end^XZ")},
			wantErr: "^XA or ^XZ",
		},
		{
			name:    "after unclosed field",
			src:     open,
			index:   1,
			cmds:    []Command{NewFieldOrigin(1, 2), NewFieldData("Z")},
			wantErr: "no ^FS",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			label := mustParse(t, tt.src)
			err := label.InsertField(tt.index, tt.cmds...)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("error %v, want %q", err, tt.wantErr)
			}
			if label.ZPL() != tt.src {
				t.Fatalf("label changed to %q", label.ZPL())
			}
		})
	}
}
