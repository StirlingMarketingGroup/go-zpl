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
			got := mustParse(t, tt.src).Fields()
			for i := range got {
				// The other fields have their own tests.
				got[i] = Field{ZPL: got[i].ZPL, Data: got[i].Data, HasData: got[i].HasData, CharacterSet: got[i].CharacterSet}
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("fields\n got %#v\nwant %#v", got, tt.want)
			}
		})
	}

	if fields := NewLabel().Fields(); len(fields) != 0 {
		t.Errorf("built label fields: %#v", fields)
	}
}

// checkFieldSpans fails the test unless Pos, End, DataPos and DataEnd of each
// field of the label hold what they say in the label's ZPL.
func checkFieldSpans(t *testing.T, label *Label) {
	t.Helper()
	text := label.ZPL()
	previousEnd := 0
	fields := label.Fields()
	for i := range fields {
		field := &fields[i]
		if field.Pos < previousEnd || field.Pos > field.End || field.End > len(text) || text[field.Pos:field.End] != field.ZPL {
			t.Fatalf("field %d of %q: Pos %d End %d ZPL %q", i, text, field.Pos, field.End, field.ZPL)
		}
		if field.HasData {
			if field.Pos > field.DataPos || field.DataPos > field.DataEnd || field.DataEnd > field.End {
				t.Fatalf("field %d of %q: data Pos %d End %d, field Pos %d End %d", i, text, field.DataPos, field.DataEnd, field.Pos, field.End)
			}
			raw := text[field.DataPos:field.DataEnd]
			got := raw
			if field.HexIndicator != 0 {
				got = decodeHexEscapes(raw, field.HexIndicator)
			}
			if got != field.Data {
				t.Fatalf("field %d of %q: data %q from %q, want %q", i, text, got, raw, field.Data)
			}
		} else if field.DataPos != 0 || field.DataEnd != 0 || field.HexIndicator != 0 {
			t.Fatalf("field %d of %q has no data and holds %#v", i, text, field)
		}
		previousEnd = field.End
	}
}

// spanlessFields returns the label's fields with their spans checked and then
// set to 0. An edit moves the fields after it, so the fields of a label
// before and after an edit are compared without their spans.
func spanlessFields(t *testing.T, label *Label) []Field {
	t.Helper()
	checkFieldSpans(t, label)
	fields := label.Fields()
	for i := range fields {
		fields[i].Pos, fields[i].End, fields[i].DataPos, fields[i].DataEnd = 0, 0, 0, 0
	}
	return fields
}

func TestFieldSpans(t *testing.T) {
	for _, label := range fixtureLabels(t) {
		for _, parsed := range mustParseAll(t, label.zpl) {
			checkFieldSpans(t, parsed)
		}
	}
	for _, src := range roundTripInputs() {
		for _, label := range mustParseAll(t, src) {
			checkFieldSpans(t, label)
		}
	}

	tests := []struct {
		name string
		src  string
		want []Field
	}{
		{
			name: "plain text",
			src:  "^XA^FO0,0^FDA^FS^XZ",
			want: []Field{{Pos: 3, End: 16, DataPos: 12, DataEnd: 13}},
		},
		{
			name: "hex escape",
			src:  "^XA^FO0,0^FH_^FD_41_42^FS^XZ",
			want: []Field{{Pos: 3, End: 25, DataPos: 16, DataEnd: 22, HexIndicator: '_'}},
		},
		{
			name: "named indicator",
			src:  "^XA^FO0,0^FH#^FD#41^FS^XZ",
			want: []Field{{Pos: 3, End: 22, DataPos: 16, DataEnd: 19, HexIndicator: '#'}},
		},
		{
			name: "^FH that names no indicator",
			src:  "^XA^FO0,0^FH^FD_41^FS^XZ",
			want: []Field{{Pos: 3, End: 21, DataPos: 15, DataEnd: 18, HexIndicator: '_'}},
		},
		{
			name: "^FH after the data",
			src:  "^XA^FO0,0^FD_41^FH^FS^XZ",
			want: []Field{{Pos: 3, End: 21, DataPos: 12, DataEnd: 15}},
		},
		{
			name: "^FH in a field with no data",
			src:  "^XA^FO0,0^FH^FS^FO0,20^FDA^FS^XZ",
			want: []Field{
				{Pos: 3, End: 15},
				{Pos: 15, End: 29, DataPos: 25, DataEnd: 26},
			},
		},
		{
			name: "box",
			src:  "^XA^FO0,0^GB10,10,2^FS^XZ",
			want: []Field{{Pos: 3, End: 22}},
		},
		{
			name: "text before ^XA and a line break after ^FS",
			src:  "note^XA^FO0,0^FDA^FS\n^XZ",
			want: []Field{{Pos: 7, End: 21, DataPos: 16, DataEnd: 17}},
		},
		{
			name: "caret changed",
			src:  "^XA^CC!!FO0,0!FDA!FS!XZ",
			want: []Field{{Pos: 7, End: 20, DataPos: 16, DataEnd: 17}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			label := mustParse(t, tt.src)
			got := label.Fields()
			if len(got) != len(tt.want) {
				t.Fatalf("fields %d, want %d", len(got), len(tt.want))
			}
			for i, field := range got {
				want := tt.want[i]
				if field.Pos != want.Pos || field.End != want.End || field.DataPos != want.DataPos || field.DataEnd != want.DataEnd || field.HexIndicator != want.HexIndicator {
					t.Fatalf("field %d of %q: Pos %d End %d DataPos %d DataEnd %d indicator %q, want %d %d %d %d %q",
						i, tt.src, field.Pos, field.End, field.DataPos, field.DataEnd, field.HexIndicator,
						want.Pos, want.End, want.DataPos, want.DataEnd, want.HexIndicator)
				}
			}
			checkFieldSpans(t, label)
		})
	}

	t.Run("offsets count from the label", func(t *testing.T) {
		labels := mustParseAll(t, "AA^XA^FO0,0^FDA^FS^XZ\n^XA^FO0,0^FDB^FS^XZBB")
		if len(labels) != 2 {
			t.Fatalf("labels %d", len(labels))
		}
		field := labels[1].Fields()[0]
		if field.Pos != 3 || field.End != 16 || field.DataPos != 12 || field.DataEnd != 13 || field.HexIndicator != 0 {
			t.Fatalf("second label %q field Pos %d End %d DataPos %d DataEnd %d", labels[1].ZPL(), field.Pos, field.End, field.DataPos, field.DataEnd)
		}
		checkFieldSpans(t, labels[0])
		checkFieldSpans(t, labels[1])
	})

	t.Run("an edit moves the next field", func(t *testing.T) {
		label := mustParse(t, "^XA^FO0,0^FDA^FS^FO0,10^FDB^FS^XZ")
		before := label.Fields()[1].Pos
		if err := label.SetFieldData(0, "longer text"); err != nil {
			t.Fatal(err)
		}
		if got, want := label.Fields()[1].Pos, before+len("longer text")-len("A"); got != want {
			t.Fatalf("second field Pos %d, want %d", got, want)
		}
		checkFieldSpans(t, label)
	})
}

func TestFieldKind(t *testing.T) {
	tests := []struct {
		name    string
		src     string
		want    []FieldKind
		hasData []bool
	}{
		{name: "^FD", src: "^XA^FO0,0^FDA^FS^XZ", want: []FieldKind{FieldText}},
		{name: "^FV", src: "^XA^FO0,0^FVA^FS^XZ", want: []FieldKind{FieldText}},
		{name: "serial number", src: "^XA^FO0,0^A0N,30^SN001,1,Y^FS^XZ", want: []FieldKind{FieldText}, hasData: []bool{false}},
		{name: "^BC", src: "^XA^FO0,0^BCN,80^FD1^FS^XZ", want: []FieldKind{FieldBarcode}},
		{name: "barcode the parser does not model", src: "^XA^FO0,0^B3N,N,100^FD123^FS^XZ", want: []FieldKind{FieldBarcode}},
		{name: "^BY and text", src: "^XA^FO0,0^BY3^FDa^FS^XZ", want: []FieldKind{FieldText}},
		{name: "^BY and a barcode", src: "^XA^FO0,0^BY3^BCN,80^FD1^FS^XZ", want: []FieldKind{FieldBarcode}},
		{name: "box", src: "^XA^FO0,0^GB10,10,2^FS^XZ", want: []FieldKind{FieldGraphic}},
		{name: "graphic field", src: "^XA^FO0,0^GFA,1,1,1,FF^FS^XZ", want: []FieldKind{FieldGraphic}},
		{name: "compressed binary graphic", src: "^XA^FO0,0^GFC,4,8,1,abcd^FS^XZ", want: []FieldKind{FieldGraphic}},
		{name: "graphic symbol", src: "^XA^FO0,0^GSN,30,30^FDA^FS^XZ", want: []FieldKind{FieldGraphic}},
		{name: "recall graphic", src: "^XA^XGR:LOGO.GRF,1,1^FS^XZ", want: []FieldKind{FieldGraphic}},
		{name: "image move", src: "^XA^IMR:LOGO.GRF^FS^XZ", want: []FieldKind{FieldGraphic}},
		{name: "image load", src: "^XA^ILR:FORM.GRF^FS^XZ", want: []FieldKind{FieldGraphic}},
		{name: "box and data", src: "^XA^FO0,0^GB10,10,2^FDa^FS^XZ", want: []FieldKind{FieldGraphic}, hasData: []bool{true}},
		{name: "box then barcode", src: "^XA^FO0,0^GB10,10,2^BCN,50^FD1^FS^XZ", want: []FieldKind{FieldBarcode}},
		{name: "barcode then box", src: "^XA^FO0,0^BCN,50^GB10,10,2^FD1^FS^XZ", want: []FieldKind{FieldGraphic}},
		{name: "barcode, box, then ^A: the barcode prints", src: "^XA^FO0,0^BCN,50^GB10,10,1^A0N,30^FD1^FS^XZ", want: []FieldKind{FieldBarcode}},
		{name: "box then ^A, no data: nothing prints", src: "^XA^FO0,0^GB10,10,1^A0N,30^FS^XZ", want: []FieldKind{FieldOther}},
		{name: "box then ^A, the text prints", src: "^XA^FO0,0^GB10,10,1^A0N,30^FD1^FS^XZ", want: []FieldKind{FieldText}},
		{name: "^A then box, the box prints", src: "^XA^FO0,0^A0N,30^GB10,10,1^FD1^FS^XZ", want: []FieldKind{FieldGraphic}},
		{name: "RFID write", src: "^XA^RFW,H^FD1234^FS^XZ", want: []FieldKind{FieldRFID}},
		{name: "RFID read", src: "^XA^RFR,H^FN1^FS^XZ", want: []FieldKind{FieldRFID}},
		{name: "barcode then RFID", src: "^XA^FO0,0^BCN,50^RFW,H^FD1^FS^XZ", want: []FieldKind{FieldRFID}},
		{name: "RFID then barcode", src: "^XA^FO0,0^RFW,H^BCN,50^FD1^FS^XZ", want: []FieldKind{FieldRFID}},
		{name: "origin only", src: "^XA^FO10,10^FS^XZ", want: []FieldKind{FieldOther}},
		{name: "field number", src: "^XA^FN1^FS^XZ", want: []FieldKind{FieldOther}},
		{name: "font only", src: "^XA^A0N,30^FS^XZ", want: []FieldKind{FieldOther}},
		{name: "lone caret", src: "^XA^FO0,0^^FDa^FS^XZ", want: []FieldKind{FieldText}},
		{name: "kind does not carry over", src: "^XA^FO0,0^GB10,10,2^FS^FO0,20^FDA^FS^XZ", want: []FieldKind{FieldGraphic, FieldText}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fields := mustParse(t, tt.src).Fields()
			got := make([]FieldKind, len(fields))
			for i, field := range fields {
				got[i] = field.Kind
				if i < len(tt.hasData) && field.HasData != tt.hasData[i] {
					t.Fatalf("field %d HasData %t, want %t", i, field.HasData, tt.hasData[i])
				}
			}
			if !slices.Equal(got, tt.want) {
				t.Fatalf("kinds %v, want %v\n%#v", got, tt.want, fields)
			}
		})
	}
}

func TestFieldKindString(t *testing.T) {
	tests := []struct {
		kind FieldKind
		want string
	}{
		{FieldOther, "other"},
		{FieldText, "text"},
		{FieldGraphic, "graphic"},
		{FieldBarcode, "barcode"},
		{FieldRFID, "RFID"},
		{FieldRFID + 1, "FieldKind(5)"},
	}
	for _, tt := range tests {
		if got := tt.kind.String(); got != tt.want {
			t.Errorf("FieldKind(%d).String() = %q, want %q", tt.kind, got, tt.want)
		}
	}
}

func TestFieldHasOrigin(t *testing.T) {
	tests := []struct {
		name      string
		src       string
		hasOrigin bool
		typeset   bool
		x, y      int
	}{
		{name: "^FO", src: "^XA^FO10,20^FS^XZ", hasOrigin: true, x: 10, y: 20},
		{name: "^FT", src: "^XA^FT30,40^FS^XZ", hasOrigin: true, typeset: true, x: 30, y: 40},
		{name: "justification", src: "^XA^FO10,20,1^FS^XZ", hasOrigin: true, x: 10, y: 20},
		{name: "^FO leaves x out", src: "^XA^FO,20^FS^XZ", hasOrigin: true, y: 20},
		{name: "^FO leaves both out", src: "^XA^FO^FS^XZ", hasOrigin: true},
		{name: "^FT leaves x out", src: "^XA^FT,40^FS^XZ", typeset: true, y: 40},
		{name: "^FT leaves y out", src: "^XA^FT30^FS^XZ", typeset: true, x: 30},
		{name: "^FT leaves both out", src: "^XA^FT^FS^XZ", typeset: true},
		{name: "^FT space for y", src: "^XA^FT30, ^FS^XZ", typeset: true, x: 30},
		{name: "^FT space for x", src: "^XA^FT ,40^FS^XZ", typeset: true, y: 40},
		{name: "^FT spaces around the numbers", src: "^XA^FT 30, 40^FS^XZ", hasOrigin: true, typeset: true, x: 30, y: 40},
		{name: "^FO then ^FT", src: "^XA^FO1,2^FT3,4^FS^XZ", hasOrigin: true, typeset: true, x: 3, y: 4},
		{name: "^FT then ^FO", src: "^XA^FT3,4^FO1,2^FS^XZ", hasOrigin: true, x: 1, y: 2},
		{name: "no origin command", src: "^XA^FDB^FS^XZ"},
		{name: "^FM", src: "^XA^FM10,10,10,200^B7N,5^FDABC^FS^XZ"},
		{name: "label home is not added", src: "^XA^LH100,100^FO10,20^FS^XZ", hasOrigin: true, x: 10, y: 20},
		{name: "line break in ^FO", src: "^XA^FO10,\r\n20^FS^XZ", hasOrigin: true, x: 10, y: 20},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			field := mustParse(t, tt.src).Fields()[0]
			if field.HasOrigin != tt.hasOrigin || field.Typeset != tt.typeset || field.X != tt.x || field.Y != tt.y {
				t.Fatalf("origin has %t typeset %t x %d y %d, want %t %t %d %d", field.HasOrigin, field.Typeset, field.X, field.Y, tt.hasOrigin, tt.typeset, tt.x, tt.y)
			}
		})
	}

	t.Run("a field does not take the one before it", func(t *testing.T) {
		fields := mustParse(t, "^XA^FO10,20^FDA^FS^FDB^FS^XZ").Fields()
		if len(fields) != 2 || fields[1].HasOrigin || fields[1].Typeset || fields[1].X != 0 || fields[1].Y != 0 {
			t.Fatalf("second field %#v", fields)
		}
	})
}

// A field's justification is its ^FO's or ^FT's own z, or the z of the last
// ^FW before that command, or left.
func TestFieldJustification(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want []Justification
	}{
		{"no z", "^XA^FO0,0^FDA^FS^XZ", []Justification{JustifyLeft}},
		{"^FO z 1", "^XA^FO0,0,1^FDA^FS^XZ", []Justification{JustifyRight}},
		{"^FT z 1", "^XA^FT0,30,1^FDA^FS^XZ", []Justification{JustifyRight}},
		{"z 0", "^XA^FO0,0,0^FDA^FS^XZ", []Justification{JustifyLeft}},
		{"z 2 is left", "^XA^FO0,0,2^FDA^FS^XZ", []Justification{JustifyLeft}},
		{"^FW z", "^XA^FW,1^FO0,0^FDA^FS^FT0,80^FDB^FS^XZ", []Justification{JustifyRight, JustifyRight}},
		{"own z beats ^FW", "^XA^FW,1^FO0,0,0^FDA^FS^FT0,80,2^FDB^FS^XZ", []Justification{JustifyLeft, JustifyLeft}},
		{"^FW with no z keeps it", "^XA^FW,1^FWR^FO0,0^FDA^FS^XZ", []Justification{JustifyRight}},
		{"a later ^FW", "^XA^FW,1^FO0,0^FDA^FS^FW,0^FO0,40^FDB^FS^XZ", []Justification{JustifyRight, JustifyLeft}},
		{"^FW after the field's ^FO", "^XA^FO0,0^FW,1^FDA^FS^FO0,40^FDB^FS^XZ", []Justification{JustifyLeft, JustifyRight}},
		{"a z that is none of the three", "^XA^FW,1^FO0,0,7^FDA^FS^XZ", []Justification{JustifyRight}},
		{"no ^FO and no ^FT", "^XA^FW,1^FDA^FS^XZ", []Justification{0}},
		{"the last ^FO or ^FT counts", "^XA^FO0,0,1^FT0,30^FDA^FS^XZ", []Justification{JustifyLeft}},
		{"another delimiter", "^XA^CD;^FW;1^FO0;0^FDA^FS^XZ", []Justification{JustifyRight}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fields := mustParse(t, tt.src).Fields()
			got := make([]Justification, len(fields))
			for i, field := range fields {
				got[i] = field.Justification
			}
			if !slices.Equal(got, tt.want) {
				t.Fatalf("justification %q, want %q", got, tt.want)
			}
		})
	}

	t.Run("^FW's z lasts for its own label", func(t *testing.T) {
		labels := mustParseAll(t, "^XA^FW,1^FO0,0^FDA^FS^XZ^XA^FO0,0^FDB^FS^XZ")
		if first, second := labels[0].Fields()[0].Justification, labels[1].Fields()[0].Justification; first != JustifyRight || second != JustifyLeft {
			t.Fatalf("justification %q then %q, want %q then %q", first, second, JustifyRight, JustifyLeft)
		}
	})
}

func TestFieldFont(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want []ScalableFont
	}{
		{"no font command", "^XA^FO0,0^FDA^FS^XZ", []ScalableFont{{Font0, OrientationNormal, 0, 0}}},

		{"^A", "^XA^FO0,0^A0R,40,50^FDA^FS^XZ", []ScalableFont{{Font0, OrientationRotated90, 40, 50}}},
		{"^A names no size", "^XA^CF0,60^FO0,0^A0N^FDA^FS^XZ", []ScalableFont{{Font0, OrientationNormal, 60, 0}}},
		{"^A names sizes of 0", "^XA^FO0,0^AFN,0,0^FDA^FS^XZ", []ScalableFont{{FontF, OrientationNormal, 0, 0}}},
		{"^A names only a height", "^XA^FO0,0^AEN,56^FDA^FS^XZ", []ScalableFont{{FontE, OrientationNormal, 56, 0}}},
		{"^A names only a width", "^XA^FO0,0^A0N,,40^FDA^FS^XZ", []ScalableFont{{Font0, OrientationNormal, 0, 40}}},
		{"indented ^A with no parameter", "^XA\n  ^FWR\n  ^FO0,0\n  ^A0\n  ^FDA^FS\n^XZ", []ScalableFont{{Font0, OrientationRotated90, 0, 0}}},
		{"the last ^A of a field", "^XA^FO0,0^A0N,20^A0N,50^FDa^FS^XZ", []ScalableFont{{Font0, OrientationNormal, 50, 0}}},
		{"a ^A after the text sizes it", "^XA^FO0,0^FDa^A0N,50^FS^XZ", []ScalableFont{{Font0, OrientationNormal, 50, 0}}},
		{"^A applies to its own field", "^XA^CF0,60^FO0,0^A0N,20,20^FDA^FS^FO0,40^FDB^FS^XZ", []ScalableFont{{Font0, OrientationNormal, 20, 20}, {Font0, OrientationNormal, 60, 0}}},
		{"^A with no font letter", "^XA^CFD,40^FO0,0^A,50,50^FDa^FS^XZ", []ScalableFont{{FontD, OrientationNormal, 50, 50}}},
		{"^A@", "^XA^CF0,40^FO0,0^A@R,50,50,E:F.TTF^FDa^FS^XZ", []ScalableFont{{'@', OrientationRotated90, 50, 50}}},
		{"^A@ under another delimiter", "^XA^CD;^CF0;40^FO0;0^A@R;50;50;E:F.TTF^FDa^FS^XZ", []ScalableFont{{'@', OrientationRotated90, 50, 50}}},
		{"^A@ where the delimiter is @", "^XA^CD@^CF0@40^FO0@0^A@R@50@50@E:F.TTF^FDa^FS^XZ", []ScalableFont{{'@', OrientationRotated90, 50, 50}}},

		{"^CF", "^XA^CFB,20,10^FO0,0^FDA^FS^XZ", []ScalableFont{{FontB, OrientationNormal, 20, 10}}},
		{"^CF with a lower-case letter", "^XA^CFd,36,20^FO0,0^FDA^FS^XZ", []ScalableFont{{FontD, OrientationNormal, 36, 20}}},
		{"indented ^CF, ^FW and ^TB with no parameter", "^XA\n  ^CFB,40,20\n  ^FWR\n  ^CF\n  ^FW\n  ^FO0,0\n  ^TB\n  ^FDA^FS\n^XZ", []ScalableFont{{FontB, OrientationRotated90, 40, 20}}},
		{"^CF inside a field", "^XA^FO0,0^CF0,50^FDa^FS^XZ", []ScalableFont{{Font0, OrientationNormal, 50, 0}}},
		{"a ^CF after the text sizes it", "^XA^FO0,0^FDa^CF0,50^FS^XZ", []ScalableFont{{Font0, OrientationNormal, 50, 0}}},
		{"^CF names only a font", "^XA^CF0,60,40^CFD^FO0,0^FDA^FS^XZ", []ScalableFont{{FontD, OrientationNormal, 60, 40}}},
		{"^CF names only a size", "^XA^CFB,40^CF,20^FO0,0^FDA^FS^XZ", []ScalableFont{{FontB, OrientationNormal, 20, 0}}},
		{"^CF names only a height", "^XA^CF0,60,40^CF0,50^FO0,0^FDA^FS^XZ", []ScalableFont{{Font0, OrientationNormal, 50, 0}}},
		{"^CF names only a width", "^XA^CF0,,60^FO0,0^FDA^FS^XZ", []ScalableFont{{Font0, OrientationNormal, 0, 60}}},
		{"^CF names sizes of 0", "^XA^CF,0,0,0^FO0,0^FDA^FS^XZ", []ScalableFont{{Font0, OrientationNormal, 0, 0}}},

		{"^FW", "^XA^FWR^FO0,0^FDA^FS^XZ", []ScalableFont{{Font0, OrientationRotated90, 0, 0}}},
		{"^FW and ^CF", "^XA^FWR^CF0,40^FO0,0^FDA^FS^XZ", []ScalableFont{{Font0, OrientationRotated90, 40, 0}}},
		{"^FW names no rotation", "^XA^FWR^FW,0^FO0,0^FDA^FS^XZ", []ScalableFont{{Font0, OrientationRotated90, 0, 0}}},
		{"^FW and ^A with no orientation", "^XA^FWR^FO0,0^A0,40^FDA^FS^XZ", []ScalableFont{{Font0, OrientationRotated90, 40, 0}}},
		{"^A names its orientation", "^XA^FWR^FO0,0^A0N,40^FDA^FS^XZ", []ScalableFont{{Font0, OrientationNormal, 40, 0}}},
		{"^FWB and ^A0I", "^XA^FWB^FO0,0^A0I,40^FDA^FS^XZ", []ScalableFont{{Font0, OrientationRotated180, 40, 0}}},
		{"lower-case rotation letters", "^XA^FWb^FO0,0^FDA^FS^FO0,20^A0r,40^FDB^FS^FO0,40^A0N,32^TBi,200,80^FDC^FS^XZ", []ScalableFont{{Font0, OrientationRotated270, 0, 0}, {Font0, OrientationRotated90, 40, 0}, {Font0, OrientationRotated180, 32, 0}}},
		{"^FW inside a field stays", "^XA^FO0,0^A0,30^FWR^FDa^FS^FO0,20^FDb^FS^XZ", []ScalableFont{{Font0, OrientationRotated90, 30, 0}, {Font0, OrientationRotated90, 0, 0}}},
		{"^FW after the field's ^A", "^XA^FO0,0^A0N,40^FWB^FDA^FS^FO0,50^FDB^FS^XZ", []ScalableFont{{Font0, OrientationRotated270, 40, 0}, {Font0, OrientationRotated270, 0, 0}}},
		{"^FW before the field's ^A", "^XA^FO0,0^FWB^A0N,40^FDA^FS^XZ", []ScalableFont{{Font0, OrientationNormal, 40, 0}}},
		{"^FW with no rotation after the field's ^A", "^XA^FWR^FO0,0^A0N,40^FW,0^FDA^FS^XZ", []ScalableFont{{Font0, OrientationNormal, 40, 0}}},
		{"^A names sizes of 0 under ^CF sizes of 0", "^XA^CF,0,0,0^FO0,0^AdN,0,0^FDA^FS^XZ", []ScalableFont{{FontD, OrientationNormal, 0, 0}}},
		{"^A with a size after one without", "^XA^CF0,60^FO0,0^A0N^A0N,,40^FDA^FS^XZ", []ScalableFont{{Font0, OrientationNormal, 0, 40}}},

		{"^TB names a rotation", "^XA^FO0,0^A0N,32^TBR,200,80^FDa^FS^FO0,90^FDb^FS^XZ", []ScalableFont{{Font0, OrientationRotated90, 32, 0}, {Font0, OrientationNormal, 0, 0}}},
		{"^TB names no rotation", "^XA^FO0,0^A0B,32^TB,200,80^FDa^FS^XZ", []ScalableFont{{Font0, OrientationRotated270, 32, 0}}},
		{"^CF after the field's ^A", "^XA^CF0,30,20^FO0,0^AEN^CFB,56,30^FDA^FS^XZ", []ScalableFont{{FontE, OrientationNormal, 56, 30}}},
		{"^CF sets sizes of 0", "^XA^CFD,60,40^CF,0,0^FO0,0^FDA^FS^XZ", []ScalableFont{{FontD, OrientationNormal, 0, 0}}},
		{"^FB after ^TB", "^XA^FO0,0^A0N,32^TBR,200,80^FB200,2^FDa^FS^XZ", []ScalableFont{{Font0, OrientationNormal, 32, 0}}},
		{"^TB after ^FB", "^XA^FO0,0^A0N,32^FB200,2^TBR,200,80^FDa^FS^XZ", []ScalableFont{{Font0, OrientationRotated90, 32, 0}}},
		{"the last ^TB of a field", "^XA^FO0,0^A0N,32^TBR,200,80^TB,200,80^FVA^XZ", []ScalableFont{{Font0, OrientationNormal, 32, 0}}},

		{"^SN", "^XA^FO0,0^A0R,40^SN001,1,Y^FS^XZ", []ScalableFont{{Font0, OrientationRotated90, 40, 0}}},
		{"barcode", "^XA^FO0,0^BCN,80^FD12345^FS^XZ", []ScalableFont{{Font0, OrientationNormal, 0, 0}}},
		{"no text", "^XA^FO0,0^A0N,30^FS^FO0,0^GB10,10,2^FS^XZ", []ScalableFont{{}, {}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fields := mustParse(t, tt.src).Fields()
			got := make([]ScalableFont, len(fields))
			for i, field := range fields {
				got[i] = field.Font
			}
			if !slices.Equal(got, tt.want) {
				t.Fatalf("fonts %+v, want %+v", got, tt.want)
			}
		})
	}

	t.Run("the second label starts again", func(t *testing.T) {
		labels := mustParseAll(t, "^XA^CF0,60^FWR^FO0,0^FDa^FS^XZ^XA^FO0,0^FDb^FS^XZ")
		if len(labels) != 2 || len(labels[1].Fields()) != 1 {
			t.Fatalf("labels %d", len(labels))
		}
		if got, want := labels[1].Fields()[0].Font, (ScalableFont{Font0, OrientationNormal, 0, 0}); got != want {
			t.Fatalf("font %+v, want %+v", got, want)
		}
	})
}

// An edit keeps the default font of the fields after it. DeleteField leaves
// the ^CF and the ^FW that were written inside the deleted field, and a field
// that InsertField adds has the default font in force where it goes.
func TestFieldFontAfterEdit(t *testing.T) {
	label := mustParse(t, "^XA^FO10,20^CF0,52^FWR^FDA^FS^FO30,40^FDB^XZ")
	want := ScalableFont{Font0, OrientationRotated90, 52, 0}

	if err := label.DeleteField(0); err != nil {
		t.Fatal(err)
	}
	fields := spanlessFields(t, label)
	if len(fields) != 1 || fields[0].Data != "B" || fields[0].Font != want {
		t.Fatalf("after DeleteField(0), %q has the fields %+v", label.ZPL(), fields)
	}

	if err := label.InsertField(0, NewFieldOrigin(1, 2), NewFieldData("Added")); err != nil {
		t.Fatal(err)
	}
	fields = spanlessFields(t, label)
	if len(fields) != 2 || fields[0].Data != "Added" || fields[0].Font != want || fields[1].Font != want {
		t.Fatalf("after InsertField(0), %q has the fields %+v", label.ZPL(), fields)
	}
}

// Fields reads where a field is and what font it has with the delimiter in
// force.
func TestFieldsAfterDelimiterChange(t *testing.T) {
	src := "^XA^CD;^CF0;40;20^FWR^CI27;1;2^FO10;20^A0N;30;25^FDa^FS^FT5;6^TBI;100;50^FDb^FS^FO7;8^FDc^FS^XZ"
	got, want := mustParse(t, src).Fields(), mustParse(t, strings.ReplaceAll(src, ";", ",")).Fields()
	for i := range got {
		got[i].ZPL = strings.ReplaceAll(got[i].ZPL, ";", ",")
	}
	if !slices.Equal(got, want) {
		t.Fatalf("fields\n got %#v\nwant %#v", got, want)
	}
	if len(got) != 3 {
		t.Fatalf("got %d fields, want 3", len(got))
	}
	if first := got[0]; first.X != 10 || first.Y != 20 || first.CharacterSet != 27 || first.Font != (ScalableFont{Font0, OrientationNormal, 30, 25}) {
		t.Errorf("first field %#v", first)
	}
}

// A caller lists the fields, finds a block of text by where it is, changes
// its data, and checks that every other field is as it was.
func TestFieldInventoryEdit(t *testing.T) {
	label := mustParse(t, `^XA
^CF0,28
^FO20,20^GB760,3,3^FS
^FT26,60^A0N,32,0^FDJane Roe^FS
^FT26,92^A0N,32,0^FD12 Elm St^FS
^FT26,124^A0N,32,0^FDSpringfield IL 62701^FS
^FO400,60^FDSHIP TO:^FS
^FO26,200^BCN,80^FD9400100000000000000000^FS
^FO600,200^BQN,2,4^FDMA,https://example.com^FS
^XZ`)
	before := label.Fields()
	column := make([]int, 0, len(before))
	for i, field := range before {
		if field.Kind == FieldText && field.HasOrigin && field.Typeset && field.X == 26 {
			column = append(column, i)
		}
	}
	if !slices.Equal(column, []int{1, 2, 3}) {
		t.Fatalf("the text fields at x 26 are %v, want fields 1, 2 and 3", column)
	}
	if got, want := before[1].Font, (ScalableFont{Font0, OrientationNormal, 32, 0}); got != want {
		t.Fatalf("the font of field 1 is %+v, want %+v", got, want)
	}
	if got, want := before[4].Font, (ScalableFont{Font0, OrientationNormal, 28, 0}); got != want {
		t.Fatalf("the font of field 4, which has no ^A, is %+v, want %+v", got, want)
	}

	lines := []string{"Ada Lovelace", "1 Code Ln", "London"}
	for n, i := range column {
		if err := label.SetFieldData(i, lines[n]); err != nil {
			t.Fatal(err)
		}
	}
	for i, field := range label.Fields() {
		if n := slices.Index(column, i); n >= 0 {
			if field.Data != lines[n] {
				t.Errorf("field %d holds %q, want %q", i, field.Data, lines[n])
			}
			continue
		}
		if field.ZPL != before[i].ZPL || field.Kind != before[i].Kind {
			t.Errorf("field %d is now the %s field %q: it was the %s field %q", i, field.Kind, field.ZPL, before[i].Kind, before[i].ZPL)
		}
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
		{"after the data", "^XA^FO0,0^FDa^CI27^FS^XZ", []int{27}},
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

// A built label reads back with the fields it was built with: each shape
// writes the ^FS that ends its field.
func TestBuiltShapesReadBackAsFields(t *testing.T) {
	textField := Field{
		ZPL: "^FO100,10\n^A0N,30,30\n^FDName^FS\n", X: 100, Y: 10, HasOrigin: true, Justification: JustifyLeft, Kind: FieldText,
		HasData: true, Data: "Name", CharacterSet: CharSetUTF8, Font: ScalableFont{Font0, OrientationNormal, 30, 30},
	}
	tests := []struct {
		name  string
		label *Label
		zpl   string
		want  []Field
	}{
		{
			name:  "box",
			label: NewLabel().Box(10, 20, 50, 60, 2).TextField(100, 10, Font0, 30, 30, "Name"),
			zpl:   "^XA\n^FO10,20\n^GB50,60,2,B,0^FS\n^FO100,10\n^A0N,30,30\n^FDName^FS\n^XZ\n",
			want:  []Field{{ZPL: "^FO10,20\n^GB50,60,2,B,0^FS\n", X: 10, Y: 20, HasOrigin: true, Justification: JustifyLeft, Kind: FieldGraphic}, textField},
		},
		{
			name:  "circle",
			label: NewLabel().Circle(10, 20, 50, 2).TextField(100, 10, Font0, 30, 30, "Name"),
			zpl:   "^XA\n^FO10,20\n^GC50,2,B^FS\n^FO100,10\n^A0N,30,30\n^FDName^FS\n^XZ\n",
			want:  []Field{{ZPL: "^FO10,20\n^GC50,2,B^FS\n", X: 10, Y: 20, HasOrigin: true, Justification: JustifyLeft, Kind: FieldGraphic}, textField},
		},
		{
			name:  "diagonal line",
			label: NewLabel().Add(NewFieldOrigin(10, 20)).Add(NewGraphicDiagonalLine(50, 60, 2)).TextField(100, 10, Font0, 30, 30, "Name"),
			zpl:   "^XA\n^FO10,20\n^GD50,60,2,B,R^FS\n^FO100,10\n^A0N,30,30\n^FDName^FS\n^XZ\n",
			want:  []Field{{ZPL: "^FO10,20\n^GD50,60,2,B,R^FS\n", X: 10, Y: 20, HasOrigin: true, Justification: JustifyLeft, Kind: FieldGraphic}, textField},
		},
		{
			name:  "ellipse",
			label: NewLabel().Add(NewFieldOrigin(10, 20)).Add(NewGraphicEllipse(50, 60, 2)).TextField(100, 10, Font0, 30, 30, "Name"),
			zpl:   "^XA\n^FO10,20\n^GE50,60,2,B^FS\n^FO100,10\n^A0N,30,30\n^FDName^FS\n^XZ\n",
			want:  []Field{{ZPL: "^FO10,20\n^GE50,60,2,B^FS\n", X: 10, Y: 20, HasOrigin: true, Justification: JustifyLeft, Kind: FieldGraphic}, textField},
		},
		{
			name: "a reversed circle between a box and text",
			label: NewLabel().
				Add(NewFieldOrigin(10, 10)).Add(NewGraphicBox(50, 50, 50)).
				Add(NewFieldOrigin(20, 20)).Add(NewFieldReverse()).Add(NewGraphicCircle(20, 2)).
				TextField(100, 10, Font0, 30, 30, "Name"),
			zpl: "^XA\n^FO10,10\n^GB50,50,50,B,0^FS\n^FO20,20\n^FR\n^GC20,2,B^FS\n^FO100,10\n^A0N,30,30\n^FDName^FS\n^XZ\n",
			want: []Field{
				{ZPL: "^FO10,10\n^GB50,50,50,B,0^FS\n", X: 10, Y: 10, HasOrigin: true, Justification: JustifyLeft, Kind: FieldGraphic},
				{ZPL: "^FO20,20\n^FR\n^GC20,2,B^FS\n", X: 20, Y: 20, HasOrigin: true, Justification: JustifyLeft, Kind: FieldGraphic},
				textField,
			},
		},
		{
			name:  "a shape as the last field",
			label: NewLabel().TextField(100, 10, Font0, 30, 30, "Name").Box(10, 20, 50, 60, 2),
			zpl:   "^XA\n^FO100,10\n^A0N,30,30\n^FDName^FS\n^FO10,20\n^GB50,60,2,B,0^FS\n^XZ\n",
			want:  []Field{textField, {ZPL: "^FO10,20\n^GB50,60,2,B,0^FS\n", X: 10, Y: 20, HasOrigin: true, Justification: JustifyLeft, Kind: FieldGraphic}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.label.ZPL(); got != tt.zpl {
				t.Errorf("ZPL\n got %q\nwant %q", got, tt.zpl)
			}
			parsed := mustParse(t, tt.label.ZPL())
			if got := spanlessFields(t, parsed); !slices.Equal(got, tt.want) {
				t.Errorf("fields\n got %#v\nwant %#v", got, tt.want)
			}
			// The parsed label has the commands it was built with.
			if got := parsed.generatedZPL(); got != tt.zpl {
				t.Errorf("the parsed label generates\n got %q\nwant %q", got, tt.zpl)
			}
			// The last field is closed, so a new field can follow it.
			if err := parsed.InsertField(len(tt.want), NewFieldOrigin(1, 2), NewFieldData("Z")); err != nil {
				t.Fatal(err)
			}
			if got := len(parsed.Fields()); got != len(tt.want)+1 {
				t.Errorf("fields after the insert: %d, want %d", got, len(tt.want)+1)
			}
		})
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
			name:  "field after a ^GF",
			src:   "^XA^FO0,0^FDa^GFA,1,1,1,FF^FDb^FS^XZ",
			index: 1,
			data:  "c",
			want:  "^XA^FO0,0^FDa^GFA,1,1,1,FF^FDc^FS^XZ",
		},
		{
			name: "data of a field that a ^GF ends",
			src:  "^XA^FO0,0^FDa^GFA,1,1,1,FF^FDb^FS^XZ",
			data: "c",
			want: "^XA^FO0,0^FDc^GFA,1,1,1,FF^FDb^FS^XZ",
		},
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
			wantErr: "cannot hold '!'",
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
			wantErr: "cannot hold '!'",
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
			wantErr: "would hold the caret '_'",
		},
		{
			name:    "escape would hold a caret that is a hex digit",
			src:     "^XA^CCAAFO0,0AFHAFDoldAFSAXZ",
			data:    "a\nb",
			wantErr: "would hold the caret 'A'",
		},
		{
			name: "no escape to write after ^CC made the caret the ^FH indicator",
			src:  "^XA^CC__FO0,0_FH_FDold_FS_XZ",
			data: "new",
			want: "^XA^CC__FO0,0_FH_FDnew_FS_XZ",
		},
		{
			name: "SI label",
			src:  "^XA^FO20,20^A0N,40^FDFirst\x0f^FO20,80^GB200,60,60\x0f^FO20,150^A0N,40^FDLast\x0f^XZ",
			data: "New",
			want: "^XA^FO20,20^A0N,40^FDNew\x0f^FO20,80^GB200,60,60\x0f^FO20,150^A0N,40^FDLast\x0f^XZ",
		},
		{
			name:    "STX without ^FH",
			src:     "^XA^FO0,0^FDA^FS^XZ",
			data:    "a\x02b",
			wantErr: `no ^FH, so its data cannot hold '\x02'`,
		},
		{
			name:    "ETX without ^FH",
			src:     "^XA^FO0,0^FDA^FS^XZ",
			data:    "a\x03b",
			wantErr: `no ^FH, so its data cannot hold '\x03'`,
		},
		{
			name:    "SI without ^FH",
			src:     "^XA^FO0,0^FDA^FS^XZ",
			data:    "a\x0fb",
			wantErr: `no ^FH, so its data cannot hold '\x0f'`,
		},
		{
			name: "STX, ETX and SI with ^FH, in a label that uses them",
			src:  "\x02^FO0,0^FH^FDA\x0f\x03",
			data: "a\x02b\x03c\x0f",
			want: "\x02^FO0,0^FH^FDa_02b_03c_0F\x0f\x03",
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
		{name: "field a ^GF ends", src: "^XA^FO0,0^GFA,1,1,1,FF^FDx^FS^XZ", index: 0, want: "^XA^FDx^FS^XZ"},
		{name: "field after a ^GF", src: "^XA^FO0,0^GFA,1,1,1,FF^FDx^FS^XZ", index: 1, want: "^XA^FO0,0^GFA,1,1,1,FF^XZ"},
		{name: "text after its ^FS goes with it", src: "^XA^CF0,30\n^FO0,0^FDA^FS // name\n  ^FO0,10^FDB^FS^XZ", index: 0, want: "^XA^CF0,30\n  ^FO0,10^FDB^FS^XZ"},
		{name: "its line goes with the spaces that end it", src: "^XA\n^FO0,0^FDA^FS  \n^FO0,10^FDB^FS\n^XZ", index: 0, want: "^XA\n^FO0,10^FDB^FS\n^XZ"},
		{name: "caret changed", src: "^XA^CC!!FO0,0!FDA!FS!FO0,10!FDB!FS!XZ", index: 1, want: "^XA^CC!!FO0,0!FDA!FS!XZ"},
		{name: "prefix change inside it stays", src: "^XA^FO0,0^CC!!FDA!FS!FO0,10!FDB!FS!XZ", index: 0, want: "^XA^CC!!FO0,10!FDB!FS!XZ"},
		{name: "binary graphic that holds ^ and ~", src: "^XA^FO0,0^GFB,4,4,1,A^~B^FS^FO0,20^FDName^FS^XZ", index: 0, want: "^XA^FO0,20^FDName^FS^XZ"},
		{name: "DataMatrix escape parameter, delimiter changed", src: "^XA^CD;^FO0;0^BXN;3;200;;;;~^FD1^FS^FO5;5^FDB^FS^XZ", index: 0, want: "^XA^CD;^FO5;5^FDB^FS^XZ"},
		{name: "SI ends the field", src: "^XA^FO20,20^A0N,40^FDFirst\x0f^FO20,80^GB200,60,60\x0f^FO20,150^A0N,40^FDLast\x0f^XZ", index: 0, want: "^XA^FO20,80^GB200,60,60\x0f^FO20,150^A0N,40^FDLast\x0f^XZ"},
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

// DeleteField refuses a field when the label would read what is left as other
// commands, and leaves the label as it is. Here ^CCG makes G the caret. The
// field is the box and the SI that ends it. A lone caret stands on each side
// of that SI, and with the SI gone the two would read as one command, GG.
func TestDeleteFieldRefused(t *testing.T) {
	const src = "\x02^GB^CCGG\x0fG"
	label := mustParse(t, src)
	if err := label.DeleteField(0); err == nil || !strings.Contains(err.Error(), "cannot be deleted") || label.ZPL() != src {
		t.Fatalf("DeleteField returned %v and left %q", err, label.ZPL())
	}

	// A lone caret beside a command reads the same with the field gone.
	label = mustParse(t, "^XA^FO0,0^FDA^^FS\n^FO0,9^FDB^FS^XZ")
	if err := label.DeleteField(0); err != nil || label.ZPL() != "^XA^^FO0,9^FDB^FS^XZ" {
		t.Fatalf("DeleteField returned %v and left %q", err, label.ZPL())
	}
}

// A ^CD inside the deleted field stays, so the field after it is read where
// it was.
func TestDeleteFieldKeepsDelimiterChange(t *testing.T) {
	label := mustParse(t, "^XA^FO0,0^CD;^FDA^FS^FO1;2^FDB^FS^XZ")
	if err := label.DeleteField(0); err != nil {
		t.Fatal(err)
	}
	fields := label.Fields()
	if label.ZPL() != "^XA^CD;^FO1;2^FDB^FS^XZ" || len(fields) != 1 || fields[0].X != 1 || fields[0].Y != 2 {
		t.Fatalf("after DeleteField %q, fields %#v", label.ZPL(), fields)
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
	want := []Field{{
		ZPL: "!FO0,10!FDB!FS", Pos: 18, End: 32, Kind: FieldText,
		Y: 10, HasOrigin: true, Justification: JustifyLeft,
		Data: "B", HasData: true, DataPos: 28, DataEnd: 29, CharacterSet: 28,
		Font: ScalableFont{Font0, OrientationNormal, 0, 0},
	}}
	if got := label.Fields(); !slices.Equal(got, want) {
		t.Errorf("fields\n got %#v\nwant %#v", got, want)
	}
}

func TestInsertField(t *testing.T) {
	src := "^XA^FO0,0^FDA^FS^FO0,10^FDB^FS^XZ"
	bang := "^XA^CC!!FO0,0!FDA!FS!XZ"
	semicolon := "^XA^CD;^FO0;0^FDA^FS^XZ"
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
			// The ^FS that InsertField adds is the graphic's: a ~ command
			// before it is no part of a field.
			name: "a graphic, a ~ command, and no ^FS",
			src:  "^XA^XZ",
			cmds: []Command{NewRawCommand("^GFA,1,1,1,FF~HS")},
			want: "^XA^GFA,1,1,1,FF~HS^FS^XZ",
		},
		{
			name: "a graphic, a ~ command, and its ^FS",
			src:  "^XA^XZ",
			cmds: []Command{NewRawCommand("^GFA,1,1,1,FF~HS^FS")},
			want: "^XA^GFA,1,1,1,FF~HS^FS^XZ",
		},
		{
			// A ^GF ends its field, so a field can go after it.
			name:  "after a field a ^GF ends",
			src:   "^XA^FO0,0^GFA,1,1,1,FF^XZ",
			index: 1,
			cmds:  text,
			want:  "^XA^FO0,0^GFA,1,1,1,FF^FO1,1^FDZ^FS^XZ",
		},
		{
			// The graphic writes the ^FS of its field, and the length of its
			// data as its first count, whatever DataBytes says.
			name:  "binary graphic",
			src:   src,
			index: 2,
			cmds:  []Command{NewFieldOrigin(1, 2), &GraphicField{Format: GraphicFieldBinary, DataBytes: 8, TotalBytes: 1, BytesPerRow: 1, BinaryData: []byte("X")}},
			want:  "^XA^FO0,0^FDA^FS^FO0,10^FDB^FS^FO1,2^GFB,1,1,1,X^FS^XZ",
		},
		{
			name:  "Code 128 with no data",
			src:   src,
			index: 2,
			cmds:  []Command{NewFieldOrigin(1, 2), NewBarcodeCode128("", 50)},
			want:  "^XA^FO0,0^FDA^FS^FO0,10^FDB^FS^FO1,2^BCN,50,Y,N,N,N^FD^FS^XZ",
		},
		{
			name:  "PDF417 with no data",
			src:   src,
			index: 2,
			cmds:  []Command{NewFieldOrigin(1, 2), NewBarcodePDF417("", 5)},
			want:  "^XA^FO0,0^FDA^FS^FO0,10^FDB^FS^FO1,2^B7N,5,0,0,0,N^FD^FS^XZ",
		},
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
			name:  "box",
			src:   src,
			index: 2,
			cmds:  box,
			want:  "^XA^FO0,0^FDA^FS^FO0,10^FDB^FS^FO8,9^GB4,5,1,B,0^FS^XZ",
		},
		{
			name:  "circle",
			src:   src,
			index: 2,
			cmds:  []Command{NewFieldOrigin(8, 9), NewGraphicCircle(4, 1)},
			want:  "^XA^FO0,0^FDA^FS^FO0,10^FDB^FS^FO8,9^GC4,1,B^FS^XZ",
		},
		{
			name:  "diagonal line",
			src:   src,
			index: 2,
			cmds:  []Command{NewFieldOrigin(8, 9), NewGraphicDiagonalLine(4, 5, 1)},
			want:  "^XA^FO0,0^FDA^FS^FO0,10^FDB^FS^FO8,9^GD4,5,1,B,R^FS^XZ",
		},
		{
			name:  "ellipse",
			src:   src,
			index: 2,
			cmds:  []Command{NewFieldOrigin(8, 9), NewGraphicEllipse(4, 5, 1)},
			want:  "^XA^FO0,0^FDA^FS^FO0,10^FDB^FS^FO8,9^GE4,5,1,B^FS^XZ",
		},
		{
			// The last command writes no ^FS, so InsertField adds it.
			name:  "a font with no data gets the separator",
			src:   src,
			index: 2,
			cmds:  []Command{NewFieldOrigin(8, 9), NewScalableFont(Font0, 30, 30)},
			want:  "^XA^FO0,0^FDA^FS^FO0,10^FDB^FS^FO8,9^A0N,30,30^FS^XZ",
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
			name:  "box, caret changed",
			src:   bang,
			index: 1,
			cmds:  box,
			want:  "^XA^CC!!FO0,0!FDA!FS!FO8,9!GB4,5,1,B,0!FS!XZ",
		},
		{
			name:  "a font with no data gets the separator, caret changed",
			src:   bang,
			index: 1,
			cmds:  []Command{NewFieldOrigin(8, 9), NewScalableFont(Font0, 30, 30)},
			want:  "^XA^CC!!FO0,0!FDA!FS!FO8,9!A0N,30,30!FS!XZ",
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
		{
			name:  "start, delimiter changed",
			src:   semicolon,
			index: 0,
			cmds:  text,
			want:  "^XA^CD;^FO1;1^FDZ^FS^FO0;0^FDA^FS^XZ",
		},
		{
			name:  "end, delimiter changed",
			src:   semicolon,
			index: 1,
			cmds:  text,
			want:  "^XA^CD;^FO0;0^FDA^FS^FO1;1^FDZ^FS^XZ",
		},
		{
			name:  "box, delimiter changed",
			src:   semicolon,
			index: 1,
			cmds:  box,
			want:  "^XA^CD;^FO0;0^FDA^FS^FO8;9^GB4;5;1;B;0^FS^XZ",
		},
		{
			name:  "field data keeps its commas, delimiter changed",
			src:   semicolon,
			index: 1,
			cmds:  []Command{NewFieldOrigin(1, 2), NewFieldData("a,b;c")},
			want:  "^XA^CD;^FO0;0^FDA^FS^FO1;2^FDa,b;c^FS^XZ",
		},
		{
			name:  "a QR code keeps the comma after its switches",
			src:   semicolon,
			index: 1,
			cmds:  []Command{NewFieldOrigin(1, 2), NewBarcodeQR("x", 3)},
			want:  "^XA^CD;^FO0;0^FDA^FS^FO1;2^BQN;2;3^FDMA,x^FS^XZ",
		},
		{
			name:  "an ASCII graphic keeps the commas in its data",
			src:   semicolon,
			index: 1,
			cmds:  []Command{NewFieldOrigin(8, 9), NewGraphicFieldASCII(2, "F,F,")},
			want:  "^XA^CD;^FO0;0^FDA^FS^FO8;9^GFA;2;2;2;F,F,^FS^XZ",
		},
		{
			name:  "a binary graphic keeps its bytes",
			src:   semicolon,
			index: 1,
			cmds:  []Command{NewFieldOrigin(8, 9), NewGraphicFieldBinary(1, []byte(",;"))},
			want:  "^XA^CD;^FO0;0^FDA^FS^FO8;9^GFB;2;2;1;,;^FS^XZ",
		},
		{
			name:  "a comment and a hex indicator keep their commas",
			src:   semicolon,
			index: 1,
			cmds:  []Command{NewFieldOrigin(1, 2), rawCommand("^FX a, b"), rawCommand("^FH,"), rawCommand("^FD,41")},
			want:  "^XA^CD;^FO0;0^FDA^FS^FO1;2^FX a, b^FH,^FD,41^FS^XZ",
		},
		{
			name:  "text after ^FS keeps its commas and the delimiter",
			src:   semicolon,
			index: 1,
			cmds:  []Command{NewFieldOrigin(1, 2), rawCommand("^FDZ^FS // a, b; c")},
			want:  "^XA^CD;^FO0;0^FDA^FS^FO1;2^FDZ^FS // a, b; c^XZ",
		},
		{
			name:  "a font file command keeps its @",
			src:   semicolon,
			index: 1,
			cmds:  []Command{NewFieldOrigin(1, 2), rawCommand("^A@N,30,30,E:F.TTF"), NewFieldData("Z")},
			want:  "^XA^CD;^FO0;0^FDA^FS^FO1;2^A@N;30;30;E:F.TTF^FDZ^FS^XZ",
		},
		{
			name:  "after a block that only changes the delimiter",
			src:   "^XA^CD;^XZ^XA^FO0;0^FDA^FS^XZ",
			index: 1,
			cmds:  text,
			want:  "^XA^CD;^XZ^XA^FO0;0^FDA^FS^FO1;1^FDZ^FS^XZ",
		},
		{
			name:  "all three characters changed",
			src:   "^XA^CC!!CT+!CD;!FO0;0!FDA!FS!XZ",
			index: 1,
			cmds:  box,
			want:  "^XA^CC!!CT+!CD;!FO0;0!FDA!FS!FO8;9!GB4;5;1;B;0!FS!XZ",
		},
		{
			name:  "block with no ^XZ after a delimiter change",
			src:   "^XA^FO0,0^FDA^FS^CD;",
			index: 1,
			cmds:  text,
			want:  "^XA^FO0,0^FDA^FS^CD;^FO1;1^FDZ^FS",
		},
		{
			name:  "before a field that changes the delimiter inside itself",
			src:   "^XA^FO0,0^CD;^FDA^FS^XZ",
			index: 0,
			cmds:  text,
			want:  "^XA^FO1,1^FDZ^FS^FO0,0^CD;^FDA^FS^XZ",
		},
		{
			name:  "after a field that changes the delimiter inside itself",
			src:   "^XA^FO0,0^CD;^FDA^FS^XZ",
			index: 1,
			cmds:  text,
			want:  "^XA^FO0,0^CD;^FDA^FS^FO1;1^FDZ^FS^XZ",
		},
		{
			name:  "before ETX",
			src:   "\x02^FO20,20^A0N,40^FDFirst^FS^FO20,80^GB200,60,60^FS^FO20,150^A0N,40^FDLast^FS\x03",
			index: 3,
			cmds:  text,
			want:  "\x02^FO20,20^A0N,40^FDFirst^FS^FO20,80^GB200,60,60^FS^FO20,150^A0N,40^FDLast^FS^FO1,1^FDZ^FS\x03",
		},
		{
			name:  "before the field after SI",
			src:   "^XA^FO20,20^A0N,40^FDFirst\x0f^FO20,80^GB200,60,60\x0f^FO20,150^A0N,40^FDLast\x0f^XZ",
			index: 1,
			cmds:  text,
			want:  "^XA^FO20,20^A0N,40^FDFirst\x0f^FO1,1^FDZ^FS^FO20,80^GB200,60,60\x0f^FO20,150^A0N,40^FDLast\x0f^XZ",
		},
		{
			name:  "an SI that ends the field stays SI",
			src:   "^XA^CC!!FO0,0!FDA!FS!XZ",
			index: 0,
			cmds:  []Command{NewFieldOrigin(1, 2), rawCommand("^GB10,10,10\x0f")},
			want:  "^XA^CC!!FO1,2!GB10,10,10\x0f!FO0,0!FDA!FS!XZ",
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
// Under another delimiter the label reads the same commands.
func TestInsertFieldReadsBack(t *testing.T) {
	src := "^XA^CF0,30^FO0,0^FDnext^FS^XZ"
	otherSrc := "^XA^CD;^CF0;30^FO0;0^FDnext^FS^XZ"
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
			other := mustParse(t, otherSrc)
			if err := other.InsertField(0, NewFieldOrigin(5, 5), tt.field); err != nil {
				t.Fatal(err)
			}
			// Each comma of the field is now the delimiter, but for the ones in
			// its data. The parser builds no command for some of these fields,
			// so only their text shows it.
			inserted := other.Fields()[0]
			if other.generatedZPL() != label.generatedZPL() || inserted.Data != tt.wantData ||
				strings.ReplaceAll(inserted.ZPL, ";", ",") != fields[0].ZPL || strings.Count(inserted.ZPL, ",") != strings.Count(tt.wantData, ",") {
				t.Fatalf("under another delimiter the field is %q with data %q, and the label generates %q, want %q", inserted.ZPL, inserted.Data, other.generatedZPL(), label.generatedZPL())
			}
			if err := label.DeleteField(0); err != nil {
				t.Fatal(err)
			}
			if err := other.DeleteField(0); err != nil {
				t.Fatal(err)
			}
			if got := label.ZPL(); got != src {
				t.Errorf("ZPL after the delete\n got %q\nwant %q", got, src)
			}
			if got := other.ZPL(); got != otherSrc {
				t.Errorf("ZPL after the delete\n got %q\nwant %q", got, otherSrc)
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

// InsertField writes a FieldGroup as one field, its commands and then one
// ^FS. A command of the caller's own is written whole: here its last three
// bytes are graphic data. The ^FR is before the ^GF, because a ^GF ends its
// field and a command after it would be a second field.
func TestInsertFieldWritesAFieldGroup(t *testing.T) {
	tests := []struct {
		name string
		cmds []Command
		want string
	}{
		{
			name: "a font after the field data",
			cmds: []Command{NewFieldGroup(NewFieldOrigin(1, 2), NewFieldData("x"), NewScalableFont(Font0, 50, 0))},
			want: "^FO1,2^FDx^A0N,50,0^FS",
		},
		{
			name: "a command of the caller's own",
			cmds: []Command{NewFieldGroup(NewFieldReverse(), rawCommand("^FO1,2^GFB,3,3,3,^FS"))},
			want: "^FR^FO1,2^GFB,3,3,3,^FS^FS",
		},
		{
			name: "a barcode with no data and field data after it",
			cmds: []Command{NewFieldGroup(NewFieldOrigin(1, 2), NewBarcodeCode128("", 50), NewFieldData("x"))},
			want: "^FO1,2^BCN,50,Y,N,N,N^FD^FDx^FS",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			label := mustParse(t, "^XA^FO0,0^FDA^FS^XZ")
			if err := label.InsertField(1, tt.cmds...); err != nil {
				t.Fatal(err)
			}
			if fields := label.Fields(); len(fields) != 2 || fields[1].ZPL != tt.want {
				t.Fatalf("label %q, want its second field to be %q", label.ZPL(), tt.want)
			}
		})
	}
}

func TestInsertFieldRefused(t *testing.T) {
	src := "^XA^FO0,0^FDA^FS^XZ"
	open := "^XA^FO0,0^FDopen^XZ"
	aztec := NewBarcodeAztec("1", 3)
	aztec.SymbolID = "a;b"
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
			// A command that fails to write is not left out: the insert fails.
			name:    "a group that fails to write",
			src:     src,
			cmds:    []Command{NewFieldOrigin(1, 2), NewFieldGroup(failingCommand{})},
			wantErr: errFailingCommand.Error(),
		},
		{
			// A ~ command after the field's ^FS is outside the field.
			name:    "a ~ command after the ^FS",
			src:     "^XA^XZ",
			cmds:    []Command{NewRawCommand("^GFA,1,1,1,FF^FS~HI")},
			wantErr: "exactly one field",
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
			// The box ends its field, so the data is a second field.
			name:    "field data after a shape",
			src:     src,
			cmds:    []Command{NewFieldOrigin(1, 2), NewGraphicBox(4, 5, 1), NewFieldData("x")},
			wantErr: "exactly one field",
		},
		{
			name:    "two shapes",
			src:     src,
			cmds:    []Command{NewFieldOrigin(1, 2), NewGraphicBox(4, 5, 1), NewGraphicCircle(4, 1)},
			wantErr: "exactly one field",
		},
		{
			// The barcode ends its field, with data or without.
			name:    "field data after a barcode with no data",
			src:     src,
			cmds:    []Command{NewFieldOrigin(1, 2), NewBarcodeCode128("", 50), NewFieldData("x")},
			wantErr: "exactly one field",
		},
		{
			name:    "a command that ends the block",
			src:     src,
			cmds:    []Command{NewFieldOrigin(0, 0), rawCommand("^FXend^XZ")},
			wantErr: "^XA or ^XZ",
		},
		{
			name:    "a command that ends the block with ETX",
			src:     src,
			cmds:    []Command{NewFieldOrigin(0, 0), rawCommand("^FDx\x03")},
			wantErr: "^XA or ^XZ",
		},
		{
			name:    "a caret that ^CC made SI, which still reads as ^FS",
			src:     "^XA^CC\x0f",
			cmds:    []Command{NewFieldOrigin(0, 0), NewFieldData("x")},
			wantErr: "would not read the new field",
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
			wantErr: "cannot hold '!'",
		},
		{
			name:    "data that holds the tilde in force",
			src:     "^XA^CC!!CT+!FO0,0!FDA!FS!XZ",
			index:   1,
			cmds:    []Command{NewFieldOrigin(1, 2), NewFieldData("Dock + 4")},
			wantErr: "cannot hold '+'",
		},
		{
			name:    "a hex escape that holds the caret in force",
			src:     "^XA^CCAAFO0,0AFDoldAFSAXZ",
			cmds:    []Command{NewFieldOrigin(0, 0), NewFieldData("a\nb")},
			wantErr: "cannot hold 'A'",
		},
		{
			name:    "a hex escape that holds the tilde in force",
			src:     "^XA^CT5^FO0,0^FDA^FS^XZ",
			cmds:    []Command{NewFieldOrigin(0, 0), NewFieldData("a^b")},
			wantErr: "cannot hold '5'",
		},
		{
			name:    "a command that changes the prefixes",
			src:     src,
			cmds:    []Command{NewFieldOrigin(0, 0), rawCommand("^FXx^CC!")},
			wantErr: "^CC, ^CT or ^CD",
		},
		{
			name:    "a command that changes the delimiter",
			src:     src,
			cmds:    []Command{NewFieldOrigin(0, 0), rawCommand("^FXx^CD;")},
			wantErr: "^CC, ^CT or ^CD",
		},
		{
			name:    "a command that changes the delimiter, by the control form",
			src:     src,
			cmds:    []Command{NewFieldOrigin(0, 0), rawCommand("^FXx~CD;")},
			wantErr: "^CC, ^CT or ^CD",
		},
		{
			name:    "a parameter that holds the delimiter in force",
			src:     "^XA^CD;^FO0;0^FDA^FS^XZ",
			cmds:    []Command{NewFieldOrigin(0, 0), aztec},
			wantErr: "a parameter of the new field, as written, cannot hold ';'",
		},
		{
			name:    "a number that holds the delimiter in force",
			src:     "^XA^CD1^FO0102^FDA^FS^XZ",
			cmds:    []Command{NewFieldOrigin(1, 2), NewFieldData("Z")},
			wantErr: "a parameter of the new field, as written, cannot hold '1'",
		},
		{
			name:    "a graphic header that holds the delimiter in force",
			src:     "^XA^CDA^FDx^FS^XZ",
			cmds:    []Command{NewFieldOrigin(1, 2), NewGraphicFieldASCII(1, "FF")},
			wantErr: "a parameter of the new field, as written, cannot hold 'A'",
		},
		{
			name:    "a delimiter that is the caret in force",
			src:     "^XA^CD^^FDA^FS^XZ",
			cmds:    []Command{NewFieldOrigin(1, 2), NewFieldData("Z")},
			wantErr: "would not read the new field",
		},
		{
			name:    "a delimiter that is the tilde in force",
			src:     "^XA^CD~^FDA^FS^XZ",
			cmds:    []Command{NewFieldOrigin(1, 2), NewFieldData("Z")},
			wantErr: "would not read the new field",
		},
		{
			name:    "a ^A with no font letter where the delimiter is @",
			src:     "^XA^CD@^FDx^FS^XZ",
			cmds:    []Command{rawCommand("^A,30,25^FDy^FS")},
			wantErr: "would not read the new field",
		},
		{
			name:    "a binary graphic where the delimiter is the caret in force",
			src:     "^XA^CD^^FDA^FS^XZ",
			cmds:    []Command{NewGraphicFieldBinary(1, []byte("AB"))},
			wantErr: "would not read the new field",
		},
		{
			name:    "after a ^CD that has no character yet",
			src:     "^XA^FO0,0^FDA^FS^CD",
			index:   1,
			cmds:    []Command{NewFieldOrigin(1, 2), NewFieldData("Z")},
			wantErr: "would not read the new field",
		},
		{
			// Its count would take the ^FS and the start of the next field
			// as data. A GraphicField writes the length of its data, so only
			// a caller's own command can write such a count.
			name:    "a graphic that counts more bytes than it holds",
			src:     src,
			cmds:    []Command{NewFieldOrigin(1, 2), rawCommand("^GFB,8,1,1,X")},
			wantErr: "would not read the new field",
		},
		{
			name:    "after a ^CC that has no character yet",
			src:     "^XA^FO0,0^FDA^FS^CC",
			index:   1,
			cmds:    []Command{NewFieldOrigin(1, 2), NewFieldData("Z")},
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
	f.Add("^XA^CD;^FO0;0^FDA^FS^XZ", "a;b,c", 1)                      // data that holds the delimiter in force and a comma
	f.Add("^XA^CD1^FO0102^FDA^FS^XZ", "x", 0)                         // a delimiter that the numbers of the new field hold
	f.Add("^XA^FO0,0^FDA^FS^CD", "x", 1)                              // a ^CD with no character yet
	f.Add("^XA^FO0,0^FDA\x0f\x03", "a\x0fb", 0)                       // SI ends the field, and data that holds SI
	f.Add("\x02^FO0,0^FH^FDA\x0f\x03", "a\x02b\x03", 0)               // STX and ETX around a field whose ^FH escapes them
	f.Add("^XA^FO0,0^GFA,1,1,1,FF^FDx^FS^FS^XZ", "x", 1)              // a ^FS left behind after a field that a ^GF ends
	f.Add("^XA^gF,,,,0^A^FS^FS", "0", 1)                              // the same, after a ^GF in small letters
	f.Add("^XA^FO0,0^GFA,1,1,1,FF^FDx^FS~HI^FS^XZ", "x", 1)           // the same, with a ~ command before the ^FS
	f.Add("\x02^GB^CCGG\x0fG", "0", 0)                                // two lone carets that only the deleted field keeps apart
	f.Fuzz(func(t *testing.T, src, data string, index int) {
		// Each edit starts from its own parse of the labels.
		labels, forDelete, forInsert := mustParseAll(t, src), mustParseAll(t, src), mustParseAll(t, src)
		for n, label := range labels {
			before, part := spanlessFields(t, label), label.ZPL()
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
					want, after := slices.Clone(before), spanlessFields(t, label)
					want[index].Data = data
					if len(after) == len(want) {
						want[index].ZPL = after[index].ZPL
					}
					if !slices.Equal(after, want) {
						t.Fatalf("SetFieldData(%d, %q) on %q left %q", index, data, part, label.ZPL())
					}
				}

				label = forDelete[n]
				gfEnded := index > 0 && label.parsed.fields[index-1].ends == fieldEndGF
				err := label.DeleteField(index)
				if err != nil && label.ZPL() != part {
					t.Fatalf("DeleteField(%d) on %q failed with %v and left %q", index, part, err, label.ZPL())
				}
				// White space left behind can become the end of the line of
				// the field before, and a ^FS left behind ends a field before
				// that a ^GF ended. Every other field keeps its exact text.
				want, after := slices.Delete(slices.Clone(before), index, index+1), spanlessFields(t, label)
				if index > 0 && len(after) == len(want) {
					grown, ok := strings.CutPrefix(after[index-1].ZPL, want[index-1].ZPL)
					_, characters := splitSourceCommands(want[index-1].ZPL, label.parsed.fields[index-1].characters)
					commands, _ := splitSourceCommands(grown, characters)
					leftFS := len(commands) > 0 && commands[len(commands)-1].code == "FS" && !slices.ContainsFunc(commands[:len(commands)-1], func(cmd sourceCommand) bool {
						return !strings.HasPrefix(cmd.code, "~")
					})
					if ok && (strings.Trim(grown, " \t\r\n") == "" || gfEnded && leftFS) {
						want[index-1].ZPL = after[index-1].ZPL
					}
				}
				if err == nil && !slices.Equal(after, want) {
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
			after := spanlessFields(t, label)
			if len(after) != len(before)+1 || !slices.Equal(slices.Delete(slices.Clone(after), index, index+1), before) {
				t.Fatalf("InsertField(%d, %q) on %q left %q", index, data, part, label.ZPL())
			}
			// The new field reads as it was written, but for its caret and its
			// delimiter. A command writes no other ^: one in its data is a hex
			// escape.
			field := after[index]
			caret := field.ZPL[:1]
			afterDelimiter := "2" + strings.ReplaceAll(NewFieldData(data).ZPL(), "^", caret)
			if rest, ok := strings.CutPrefix(field.ZPL, caret+"FO1"); !ok || rest == "" || rest[1:] != afterDelimiter || field.Data != data || field.X != 1 || field.Y != 2 {
				t.Fatalf("InsertField(%d, %q) on %q wrote the field as %q with data %q at %d,%d", index, data, part, field.ZPL, field.Data, field.X, field.Y)
			}
		}
	})
}
