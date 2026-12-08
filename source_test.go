package zpl

import (
	"errors"
	"io"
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
			want: []Field{{ZPL: "^FO10,20^A0N,30,30^FDHello^FS", Data: "Hello", HasData: true, CharacterSet: 28}},
		},
		{
			name: "barcode",
			src:  "^XA^FO0,0^BCN,80^FDABC^FS^XZ",
			want: []Field{{ZPL: "^FO0,0^BCN,80^FDABC^FS", Data: "ABC", HasData: true, CharacterSet: 28}},
		},
		{
			name: "box",
			src:  "^XA^FO0,0^GB10,20,3^FS^XZ",
			want: []Field{{ZPL: "^FO0,0^GB10,20,3^FS"}},
		},
		{
			name: "hex",
			src:  "^XA^FO0,0^FH_^FD_41_42^FS^XZ",
			want: []Field{{ZPL: "^FO0,0^FH_^FD_41_42^FS", Data: "AB", HasData: true, CharacterSet: 28}},
		},
		{
			name: "hex applies to one data command",
			src:  "^XA^FO0,0^FH^FD_41^FS^FO0,20^FD_41^FS^XZ",
			want: []Field{
				{ZPL: "^FO0,0^FH^FD_41^FS", Data: "A", HasData: true, CharacterSet: 28},
				{ZPL: "^FO0,20^FD_41^FS", Data: "_41", HasData: true, CharacterSet: 28},
			},
		},
		{
			name: "line break after ^FH is not the indicator",
			src:  "^XA\r\n^FO0,0\r\n^FH\r\n^FD_41^FS\r\n^XZ",
			want: []Field{{ZPL: "^FO0,0\r\n^FH\r\n^FD_41^FS\r\n", Data: "A", HasData: true, CharacterSet: 28}},
		},
		{
			name: "variable",
			src:  "^XA^FO0,0^FVName^FS^XZ",
			want: []Field{{ZPL: "^FO0,0^FVName^FS", Data: "Name", HasData: true, CharacterSet: 28}},
		},
		{
			name: "tilde in data",
			src:  "^XA^FO0,0^FD~10^FS^XZ",
			want: []Field{{ZPL: "^FO0,0^FD~10^FS", Data: "~10", HasData: true, CharacterSet: 28}},
		},
		{
			name: "state between fields",
			src:  "^XA^CF0,30,10^FO0,0^FDA^FS^BY2^FX note^FO0,20^FDB^FS^XZ",
			want: []Field{
				{ZPL: "^FO0,0^FDA^FS", Data: "A", HasData: true, CharacterSet: 28},
				{ZPL: "^FO0,20^FDB^FS", Data: "B", HasData: true, CharacterSet: 28},
			},
		},
		{
			name: "RFID write",
			src:  "^XA^RFW,H^FD1234^FS^FO20,20^FD5678^FS^XZ",
			want: []Field{
				{ZPL: "^RFW,H^FD1234^FS", Data: "1234", HasData: true, CharacterSet: 28},
				{ZPL: "^FO20,20^FD5678^FS", Data: "5678", HasData: true, CharacterSet: 28},
			},
		},
		{
			name: "stored image",
			src:  "^XA^ILR:FORM.GRF^FS^FO10,10^FDName^FS^XZ",
			want: []Field{
				{ZPL: "^ILR:FORM.GRF^FS"},
				{ZPL: "^FO10,10^FDName^FS", Data: "Name", HasData: true, CharacterSet: 28},
			},
		},
		{
			name: "state inside a field",
			src:  "^XA^FO0,0^BY3^BCN,80^FD1^FS^XZ",
			want: []Field{{ZPL: "^FO0,0^BY3^BCN,80^FD1^FS", Data: "1", HasData: true, CharacterSet: 28}},
		},
		{
			name: "missing separator",
			src:  "^XA^FO0,0^FDopen^XZ",
			want: []Field{{ZPL: "^FO0,0^FDopen", Data: "open", HasData: true, CharacterSet: 28}},
		},
		{
			name: "one line break belongs to the field",
			src:  "^XA\r\n^FO0,0^FDA^FS\r\n\r\n  ^FO0,20^FDB^FS\n^XZ\r\n",
			want: []Field{
				{ZPL: "^FO0,0^FDA^FS\r\n", Data: "A", HasData: true, CharacterSet: 28},
				{ZPL: "^FO0,20^FDB^FS\n", Data: "B", HasData: true, CharacterSet: 28},
			},
		},
		{
			name: "spaces before the line break belong to the field",
			src:  "^XA^FO0,0^FDA^FS  \r\n  ^FO0,10^FDB^FS ^XZ",
			want: []Field{
				{ZPL: "^FO0,0^FDA^FS  \r\n", Data: "A", HasData: true, CharacterSet: 28},
				{ZPL: "^FO0,10^FDB^FS", Data: "B", HasData: true, CharacterSet: 28},
			},
		},
		{
			name: "text after ^FS belongs to the field",
			src:  "^XA^FO0,0^FDA^FS // name\n  ^FO0,10^FDB^FS^XZ",
			want: []Field{
				{ZPL: "^FO0,0^FDA^FS // name\n", Data: "A", HasData: true, CharacterSet: 28},
				{ZPL: "^FO0,10^FDB^FS", Data: "B", HasData: true, CharacterSet: 28},
			},
		},
		{
			name: "binary graphic that holds ^XZ and ~",
			src:  "^XA^FO0,0^GFB,4,4,1,^XZ~^FS^FO0,20^FDName^FS^XZ",
			want: []Field{
				{ZPL: "^FO0,0^GFB,4,4,1,^XZ~^FS"},
				{ZPL: "^FO0,20^FDName^FS", Data: "Name", HasData: true, CharacterSet: 28},
			},
		},
		{
			name: "compressed binary graphic that holds ^XZ and ~",
			src:  "^XA^FO0,0^GFC,4,8,1,^XZ~^FS^FO0,20^FDName^FS^XZ",
			want: []Field{
				{ZPL: "^FO0,0^GFC,4,8,1,^XZ~^FS"},
				{ZPL: "^FO0,20^FDName^FS", Data: "Name", HasData: true, CharacterSet: 28},
			},
		},
		{
			name: "several origins",
			src:  "^XA^FM10,10,10,200^B7N,5^FDABC^FS^XZ",
			want: []Field{{ZPL: "^FM10,10,10,200^B7N,5^FDABC^FS", Data: "ABC", HasData: true, CharacterSet: 28}},
		},
		{
			name: "no origin of its own",
			src:  "^XA^FO10,10^FDA^FS^FDB^FS^XZ",
			want: []Field{
				{ZPL: "^FO10,10^FDA^FS", Data: "A", HasData: true, CharacterSet: 28},
				{ZPL: "^FDB^FS", Data: "B", HasData: true, CharacterSet: 28},
			},
		},
		{
			name: "caret changed",
			src:  "^XA^CC!!FO10,20!FDa^b!FS!XZ",
			want: []Field{{ZPL: "!FO10,20!FDa^b!FS", Data: "a^b", HasData: true, CharacterSet: 28}},
		},
		{
			name: "tilde changed",
			src:  "^XA^CT+^FO0,0^FDa~b^FS+HI^FO0,20^FDc^FS^XZ",
			want: []Field{
				{ZPL: "^FO0,0^FDa~b^FS", Data: "a~b", HasData: true, CharacterSet: 28},
				{ZPL: "^FO0,20^FDc^FS", Data: "c", HasData: true, CharacterSet: 28},
			},
		},
		{
			name: "caret changed inside a field",
			src:  "^XA^FO0,0^CC!!FDA!FS!XZ",
			want: []Field{{ZPL: "^FO0,0^CC!!FDA!FS", Data: "A", HasData: true, CharacterSet: 28}},
		},
		{
			name: "hex under a changed caret",
			src:  "^XA^CC!!FO0,0!FH!FD_21!FS!XZ",
			want: []Field{{ZPL: "!FO0,0!FH!FD_21!FS", Data: "!", HasData: true, CharacterSet: 28}},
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

// A label changed by a builder method writes ZPL generated from its commands.
// That ZPL reads back to the field data the source had.
func TestBuilderAfterParseKeepsFieldData(t *testing.T) {
	tests := []struct {
		src  string
		want []string
	}{
		{"^XA^FO0,0^FH^FDa_5Eb^FS^XZ", []string{"a^b"}},
		{"^XA^CC!!FO0,0!FDa^b!FS!XZ", []string{"a^b"}},
		{"^XA^FO0,0^BD2^FH^FD002840100450000[)>_1E01_1D96_5F41_5E_04^FS^XZ", []string{"002840100450000[)>\x1e01\x1d96_41^\x04"}},
		{"^XA^FO0,0^BD2^FH#^FD002840100450000[)>#1E01#1D96#04^FS^XZ", []string{"002840100450000[)>\x1e01\x1d96\x04"}},
		{"^XA^FO0,0^B7N,5^FH^FD[)>_1E01_5E_04^FS^XZ", []string{"[)>\x1e01^\x04"}},
		{"^XA^FO0,0^BQN,2,4^FH^FDMA,a_5Eb^FS^XZ", []string{"MA,a^b"}},
		{"^XA^FO0,0^BQN,2,4^FH^FDMM,B0004ABC_5E^FS^XZ", []string{"MM,B0004ABC^"}},
		{"^XA^FO0,0^BCN,50^FH^FD12_5E3^FS^XZ", []string{"12^3"}},
		{"^XA^FO0,0^BXN,4,200^FH^FDa_7Eb^FS^XZ", []string{"a~b"}},
		{"^XA^FO0,0^BON,4^FH^FDa_5Eb^FS^XZ", []string{"a^b"}},
		{"^XA^FO0,0^FDa~b^FS^FO0,40^FD_41^FS^XZ", []string{"a~b", "_41"}},
	}
	fieldData := func(label *Label) []string {
		fields := label.Fields()
		data := make([]string, len(fields))
		for i, field := range fields {
			data[i] = field.Data
		}
		return data
	}
	for _, tt := range tests {
		t.Run(tt.src, func(t *testing.T) {
			label := mustParse(t, tt.src)
			if got := fieldData(label); !slices.Equal(got, tt.want) {
				t.Fatalf("the source's data\n got %q\nwant %q", got, tt.want)
			}
			label.SetSizeDots(400, 300)
			generated := mustParse(t, label.ZPL())
			if generated.Width() != 400 || generated.Height() != 300 {
				t.Fatalf("%q is not generated from the commands: it has no size", label.ZPL())
			}
			if got := fieldData(generated); !slices.Equal(got, tt.want) {
				t.Fatalf("the data of %q\n got %q\nwant %q", label.ZPL(), got, tt.want)
			}
		})
	}
}

func TestFieldCharacterSet(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want []int
	}{
		{"no ^CI", "^XA^FO0,0^FDa^FS^XZ", []int{28}},
		{"one ^CI", "^XA^CI27^FO0,0^FDa^FS^XZ", []int{27}},
		{"set changes between fields", "^XA^FO0,0^FDa^FS^CI13^FO0,20^FDb^FS^XZ", []int{28, 13}},
		{"inside a field", "^XA^FO0,0^CI27^FDa^FS^FO0,20^FDb^FS^XZ", []int{27, 27}},
		{"the toggle", "^XA^CI28^FO0,0^FDa^FS^CI0^FO0,20^FDb^FS^XZ", []int{28, 0}},
		{"^CI with no number", "^XA^CI^FO0,0^FDa^FS^XZ", []int{0}},
		{"between a barcode and its data", "^XA^FO0,0^BCN,50^CI27^FDa^FS^XZ", []int{27}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fields := mustParse(t, tt.src).Fields()
			got := make([]int, len(fields))
			for i, field := range fields {
				if !field.HasData {
					t.Fatalf("field %d has no data: %#v", i, field)
				}
				got[i] = field.CharacterSet
			}
			if !slices.Equal(got, tt.want) {
				t.Fatalf("character sets %v, want %v", got, tt.want)
			}
		})
	}

	t.Run("a field with no data keeps 0", func(t *testing.T) {
		fields := mustParse(t, "^XA^CI27^FO0,0^GB10,10,2^FS^XZ").Fields()
		if len(fields) != 1 || fields[0].HasData || fields[0].CharacterSet != 0 {
			t.Fatalf("fields %#v", fields)
		}
	})

	t.Run("the second label starts again", func(t *testing.T) {
		labels := mustParseAll(t, "^XA^CI27^FO0,0^FDa^FS^XZ^XA^FO0,0^FDb^FS^XZ")
		if len(labels) != 2 || len(labels[0].Fields()) != 1 || len(labels[1].Fields()) != 1 {
			t.Fatalf("labels %d", len(labels))
		}
		if got := labels[0].Fields()[0].CharacterSet; got != 27 {
			t.Errorf("first label set %d, want 27", got)
		}
		if got := labels[1].Fields()[0].CharacterSet; got != 28 {
			t.Errorf("second label set %d, want 28", got)
		}
	})

	t.Run("SetFieldData leaves the sets", func(t *testing.T) {
		src := "^XA^CI28^FO0,0^FDa^FS^CI0^FO0,20^FDb^FS^XZ"
		label := mustParse(t, src)
		if err := label.SetFieldData(0, "z"); err != nil {
			t.Fatal(err)
		}
		fields := label.Fields()
		if len(fields) != 2 || fields[0].CharacterSet != 28 || fields[1].CharacterSet != 0 {
			t.Fatalf("fields %#v", fields)
		}
	})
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
		{
			name:  "binary graphic before it stays as it is",
			src:   "^XA^FO0,0^GFB,4,4,1,A^~B^FS^FO0,20^FDName^FS^XZ",
			index: 1,
			data:  "X",
			want:  "^XA^FO0,0^GFB,4,4,1,A^~B^FS^FO0,20^FDX^FS^XZ",
		},
		{
			name:    "caret in force without ^FH",
			src:     "^XA^CC!!FO0,0!FDHi!FS!XZ",
			data:    "A!B",
			wantErr: "cannot hold !",
		},
		{
			name: "^ is data after ^CC",
			src:  "^XA^CC!!FO0,0!FDHi!FS!XZ",
			data: "A^B",
			want: "^XA^CC!!FO0,0!FDA^B!FS!XZ",
		},
		{
			name:    "caret changed inside the field",
			src:     "^XA^FO0,0^CC!!FDHi!FS!XZ",
			data:    "A!B",
			wantErr: "cannot hold !",
		},
		{
			name: "prefixes in force are escaped with ^FH",
			src:  "^XA^CC!!CT+!FO0,0!FH!FDx!FS!XZ",
			data: "a!b+c^d~e",
			want: "^XA^CC!!CT+!FO0,0!FH!FDa_21b_2Bc^d~e!FS!XZ",
		},
		{
			name:    "escape would hold a caret that is the ^FH indicator",
			src:     "^XA^CC__FO0,0_FH_FDold_FS_XZ",
			data:    "a\nb",
			wantErr: "would hold the caret _",
		},
		{
			name:    "escape would hold a caret that is a hex digit",
			src:     "^XA^CCAAFO0,0AFHAFDoldAFSAXZ",
			data:    "a\nb",
			wantErr: "would hold the caret A",
		},
		{
			name: "no escape to write after ^CC made the caret the ^FH indicator",
			src:  "^XA^CC__FO0,0_FH_FDold_FS_XZ",
			data: "new",
			want: "^XA^CC__FO0,0_FH_FDnew_FS_XZ",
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
		{name: "text after its ^FS goes with it", src: "^XA^CF0,30\n^FO0,0^FDA^FS // name\n  ^FO0,10^FDB^FS^XZ", index: 0, want: "^XA^CF0,30\n  ^FO0,10^FDB^FS^XZ"},
		{name: "its line goes with the spaces that end it", src: "^XA\n^FO0,0^FDA^FS  \n^FO0,10^FDB^FS\n^XZ", index: 0, want: "^XA\n^FO0,10^FDB^FS\n^XZ"},
		{name: "caret changed", src: "^XA^CC!!FO0,0!FDA!FS!FO0,10!FDB!FS!XZ", index: 1, want: "^XA^CC!!FO0,0!FDA!FS!XZ"},
		{name: "prefix change inside it stays", src: "^XA^FO0,0^CC!!FDA!FS!FO0,10!FDB!FS!XZ", index: 0, want: "^XA^CC!!FO0,10!FDB!FS!XZ"},
		{name: "binary graphic that holds ^ and ~", src: "^XA^FO0,0^GFB,4,4,1,A^~B^FS^FO0,20^FDName^FS^XZ", index: 0, want: "^XA^FO0,20^FDName^FS^XZ"},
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

// A control command after the deleted field still starts a command when a
// comment comes before the field: the comment ends at the tilde.
func TestDeleteFieldBetweenCommentAndControlCommand(t *testing.T) {
	label := mustParse(t, "^XA^FX heading^FO0,0^FDA^FS~CC!!FO0,10!FDB!FS!XZ")
	if err := label.DeleteField(0); err != nil {
		t.Fatal(err)
	}
	if got := label.ZPL(); got != "^XA^FX heading~CC!!FO0,10!FDB!FS!XZ" {
		t.Fatalf("ZPL %q", got)
	}
	want := []Field{{ZPL: "!FO0,10!FDB!FS", Data: "B", HasData: true, CharacterSet: 28}}
	if got := label.Fields(); !slices.Equal(got, want) {
		t.Errorf("fields\n got %#v\nwant %#v", got, want)
	}
}

func TestInsertField(t *testing.T) {
	src := "^XA^FO0,0^FDA^FS^FO0,10^FDB^FS^XZ"
	bang := "^XA^CC!!FO0,0!FDA!FS!XZ"
	text := []Command{NewFieldOrigin(1, 1), NewFieldData("Z")}
	box := []Command{NewFieldOrigin(8, 9), NewGraphicBox(4, 5, 1)}
	tests := []struct {
		name  string
		src   string
		index int
		cmds  []Command
		want  string
	}{
		{
			name:  "start",
			src:   src,
			index: 0,
			cmds:  text,
			want:  "^XA^FO1,1^FDZ^FS^FO0,0^FDA^FS^FO0,10^FDB^FS^XZ",
		},
		{
			name:  "middle",
			src:   src,
			index: 1,
			cmds:  text,
			want:  "^XA^FO0,0^FDA^FS^FO1,1^FDZ^FS^FO0,10^FDB^FS^XZ",
		},
		{
			name:  "end",
			src:   src,
			index: 2,
			cmds:  text,
			want:  "^XA^FO0,0^FDA^FS^FO0,10^FDB^FS^FO1,1^FDZ^FS^XZ",
		},
		{
			name:  "box gets separator",
			src:   src,
			index: 2,
			cmds:  box,
			want:  "^XA^FO0,0^FDA^FS^FO0,10^FDB^FS^FO8,9^GB4,5,1,B,0^FS^XZ",
		},
		{
			name:  "start, caret changed",
			src:   bang,
			index: 0,
			cmds:  text,
			want:  "^XA^CC!!FO1,1!FDZ!FS!FO0,0!FDA!FS!XZ",
		},
		{
			name:  "end, caret changed",
			src:   bang,
			index: 1,
			cmds:  text,
			want:  "^XA^CC!!FO0,0!FDA!FS!FO1,1!FDZ!FS!XZ",
		},
		{
			name:  "box gets separator, caret changed",
			src:   bang,
			index: 1,
			cmds:  box,
			want:  "^XA^CC!!FO0,0!FDA!FS!FO8,9!GB4,5,1,B,0!FS!XZ",
		},
		{
			name:  "control command gets the tilde in force",
			src:   "^XA^CC!!CT+!FO0,0!FDA!FS!XZ",
			index: 1,
			cmds:  []Command{NewFieldOrigin(8, 9), NewGraphicFieldASCII(1, "FF~HI")},
			want:  "^XA^CC!!CT+!FO0,0!FDA!FS!FO8,9!GFA,2,2,1,FF+HI!FS!XZ",
		},
		{
			name:  "data that holds ^, ~ and a control character",
			src:   src,
			index: 2,
			cmds:  []Command{NewFieldOrigin(1, 2), NewFieldData("a^b~c\x1e")},
			want:  "^XA^FO0,0^FDA^FS^FO0,10^FDB^FS^FO1,2^FH^FDa_5Eb_7Ec_1E^FS^XZ",
		},
		{
			name:  "data that holds ^ and ~, prefixes changed",
			src:   "^XA^CC!!CT+!FO0,0!FDA!FS!XZ",
			index: 1,
			cmds:  []Command{NewFieldOrigin(1, 2), NewFieldData("a^b~c")},
			want:  "^XA^CC!!CT+!FO0,0!FDA!FS!FO1,2!FH!FDa_5Eb_7Ec!FS!XZ",
		},
		{
			name:  "block with no ^XZ after a prefix change",
			src:   "^XA^FO0,0^FDA^FS^CC!",
			index: 1,
			cmds:  text,
			want:  "^XA^FO0,0^FDA^FS^CC!!FO1,1!FDZ!FS",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			label := mustParse(t, tt.src)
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
		{name: "compressed binary graphic", field: &GraphicField{Format: GraphicFieldCompressed, DataBytes: 3, TotalBytes: 8, BytesPerRow: 1, BinaryData: []byte{'^', '~', 0xff}}},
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
			// The label holds the field as its command wrote it, byte for byte.
			if want := "^FO5,5" + tt.field.ZPL(); !strings.HasPrefix(fields[0].ZPL, want) {
				t.Fatalf("inserted field %q, want it to start with %q", fields[0].ZPL, want)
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

// rawCommand is a command of the caller's own: it writes its text as it is.
type rawCommand string

func (c rawCommand) ZPL() string { return string(c) }

func (c rawCommand) WriteTo(w io.Writer) (int64, error) {
	n, err := io.WriteString(w, string(c))
	return int64(n), err
}

func TestInsertFieldRefused(t *testing.T) {
	src := "^XA^FO0,0^FDA^FS^XZ"
	open := "^XA^FO0,0^FDopen^XZ"
	// Its count would take the ^FS and the start of the next field as data.
	short := NewGraphicFieldBinary(1, []byte("X"))
	short.DataBytes = 8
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
			name:    "nil pointer as a command",
			src:     src,
			cmds:    []Command{NewFieldOrigin(0, 0), (*FieldData)(nil)},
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
			cmds:    []Command{NewFieldOrigin(0, 0), rawCommand("^FXend^XZ")},
			wantErr: "^XA or ^XZ",
		},
		{
			name:    "after unclosed field",
			src:     open,
			index:   1,
			cmds:    []Command{NewFieldOrigin(1, 2), NewFieldData("Z")},
			wantErr: "no ^FS",
		},
		{
			name:    "data that holds the caret in force",
			src:     "^XA^CC!!FO0,0!FDA!FS!XZ",
			cmds:    []Command{NewFieldOrigin(0, 0), NewFieldData("Hi!")},
			wantErr: "cannot hold !",
		},
		{
			name:    "data that holds the tilde in force",
			src:     "^XA^CC!!CT+!FO0,0!FDA!FS!XZ",
			index:   1,
			cmds:    []Command{NewFieldOrigin(1, 2), NewFieldData("Dock + 4")},
			wantErr: "cannot hold +",
		},
		{
			name:    "a hex escape that holds the caret in force",
			src:     "^XA^CCAAFO0,0AFDoldAFSAXZ",
			cmds:    []Command{NewFieldOrigin(0, 0), NewFieldData("a\nb")},
			wantErr: "cannot hold A",
		},
		{
			name:    "a hex escape that holds the tilde in force",
			src:     "^XA^CT5^FO0,0^FDA^FS^XZ",
			cmds:    []Command{NewFieldOrigin(0, 0), NewFieldData("a^b")},
			wantErr: "cannot hold 5",
		},
		{
			name:    "a command that changes the prefixes",
			src:     src,
			cmds:    []Command{NewFieldOrigin(0, 0), rawCommand("^FXx^CC!")},
			wantErr: "^CC or ^CT",
		},
		{
			name:    "after a ^CC that has no character yet",
			src:     "^XA^FO0,0^FDA^FS^CC",
			index:   1,
			cmds:    []Command{NewFieldOrigin(1, 2), NewFieldData("Z")},
			wantErr: "would not read the new field",
		},
		{
			name:    "a graphic that counts more bytes than it holds",
			src:     src,
			cmds:    []Command{NewFieldOrigin(1, 2), short},
			wantErr: "would not read the new field",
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

// An edit of one field leaves every other field reading as it did, and an
// edit that is refused leaves the label as it was.
func FuzzEditFields(f *testing.F) {
	for _, src := range roundTripInputs() {
		f.Add(src, "A!^~_b+", 0)
	}
	for _, label := range fixtureLabels(f) {
		f.Add(label.zpl, "x", 1)
	}
	f.Add("^XA^A^FS^A^FS^A^^FSA^GB", "x", 2)                          // text after ^FS, and a lone caret that stays
	f.Add("^XA^FH^FS^FD_00", "x", 1)                                  // a ^FH in a field with no data
	f.Add("^XA^FO0,0^FDA^FS^CC", "x", 1)                              // a ^CC with no character yet
	f.Add("^XA^A^FS^A^FS^FD0^FS\r\r", "x", 2)                         // a line break that stays behind
	f.Add("^XA^FX heading^FO0,0^FDA^FS~CC!!FO0,10!FDB!FS!XZ", "x", 0) // a comment before the field, a control command after it
	f.Add("^XA^CC!!CT+!FO0,0!FDA!FS!XZ", "Dock + 4", 1)               // data that holds the tilde in force
	f.Add("^XA^CC!!CT+!FO0,0!FDA!FS!XZ", "Dock 4!", 1)                // data that holds the caret in force
	f.Add("^XA^FO0,0^FDA^FS^XZ", "a^b~c\x1e", 1)                      // data that a command writes as hex escapes
	f.Add("^XA^CC!!FO0,0!FDA!FS!XZ", "a^b", 0)                        // data that holds ^ after the caret changed
	f.Fuzz(func(t *testing.T, src, data string, index int) {
		// Each edit starts from its own parse of the labels.
		labels, forDelete, forInsert := mustParseAll(t, src), mustParseAll(t, src), mustParseAll(t, src)
		for n, label := range labels {
			before, part := label.Fields(), label.ZPL()
			if index < 0 || index > len(before) {
				continue
			}

			if index < len(before) {
				if err := label.SetFieldData(index, data); err != nil {
					if label.ZPL() != part {
						t.Fatalf("SetFieldData(%d, %q) on %q failed with %v and left %q", index, data, part, err, label.ZPL())
					}
				} else {
					// The field's own text changes with its data.
					want, after := slices.Clone(before), label.Fields()
					want[index].Data = data
					if len(after) == len(want) {
						want[index].ZPL = after[index].ZPL
					}
					if !slices.Equal(after, want) {
						t.Fatalf("SetFieldData(%d, %q) on %q left %q", index, data, part, label.ZPL())
					}
				}

				label = forDelete[n]
				if err := label.DeleteField(index); err != nil {
					t.Fatalf("DeleteField(%d) on %q: %v", index, part, err)
				}
				// White space left behind can become the end of the line of
				// the field before. Every other field keeps its exact text.
				want, after := slices.Delete(slices.Clone(before), index, index+1), label.Fields()
				if index > 0 && len(after) == len(want) {
					if grown, ok := strings.CutPrefix(after[index-1].ZPL, want[index-1].ZPL); ok && strings.Trim(grown, " \t\r\n") == "" {
						want[index-1].ZPL = after[index-1].ZPL
					}
				}
				if !slices.Equal(after, want) {
					t.Fatalf("DeleteField(%d) on %q left %q", index, part, label.ZPL())
				}
			}

			label = forInsert[n]
			if err := label.InsertField(index, NewFieldOrigin(1, 2), NewFieldData(data)); err != nil {
				if label.ZPL() != part {
					t.Fatalf("InsertField(%d, %q) on %q failed with %v and left %q", index, data, part, err, label.ZPL())
				}
				continue
			}
			after := label.Fields()
			if len(after) != len(before)+1 || !slices.Equal(slices.Delete(slices.Clone(after), index, index+1), before) {
				t.Fatalf("InsertField(%d, %q) on %q left %q", index, data, part, label.ZPL())
			}
			// The new field reads as it was written, but for its prefixes. A
			// command writes no other ^: one in its data is a hex escape.
			field := after[index]
			caret := field.ZPL[:1]
			if want := strings.ReplaceAll("^FO1,2"+NewFieldData(data).ZPL(), "^", caret); field.ZPL != want || field.Data != data {
				t.Fatalf("InsertField(%d, %q) on %q wrote the field as %q with data %q", index, data, part, field.ZPL, field.Data)
			}
		}
	})
}
