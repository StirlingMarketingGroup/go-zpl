package zpl

import (
	"strings"
	"testing"
)

func TestFieldOrigin(t *testing.T) {
	tests := []struct {
		name    string
		field   *FieldOrigin
		wantZPL string
	}{
		{
			name:    "basic origin",
			field:   NewFieldOrigin(50, 100),
			wantZPL: "^FO50,100",
		},
		{
			name:    "origin with justification",
			field:   NewFieldOrigin(50, 100).WithJustification(JustifyRight),
			wantZPL: "^FO50,100,1",
		},
		{
			name:    "origin at zero",
			field:   NewFieldOrigin(0, 0),
			wantZPL: "^FO0,0",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.field.ZPL(); got != tt.wantZPL {
				t.Errorf("ZPL() = %s, want %s", got, tt.wantZPL)
			}
		})
	}
}

func TestFieldData(t *testing.T) {
	tests := []struct {
		name    string
		data    string
		wantZPL string
	}{
		{"simple text", "Hello", "^FDHello^FS"},
		{"with numbers", "Order #12345", "^FDOrder #12345^FS"},
		{"empty", "", "^FD^FS"},
		{"caret", "a^b", "^FH^FDa_5Eb^FS"},
		{"tilde", "a~b", "^FH^FDa_7Eb^FS"},
		{"control", "a\x1eb", "^FH^FDa_1Eb^FS"},
		{"delete", "a\x7fb", "^FH^FDa_7Fb^FS"},
		{"underscore", "a_b", "^FDa_b^FS"},
		{"underscore and caret", "a_b^", "^FH^FDa_5Fb_5E^FS"},
		{"byte above ASCII", "caf\xe9", "^FDcaf\xe9^FS"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			field := NewFieldData(tt.data)
			if got := field.ZPL(); got != tt.wantZPL {
				t.Errorf("ZPL() = %s, want %s", got, tt.wantZPL)
			}
		})
	}
}

func TestFieldTypeset(t *testing.T) {
	tests := []struct {
		name    string
		field   *FieldTypeset
		wantZPL string
	}{
		{
			name:    "basic typeset",
			field:   NewFieldTypeset(100, 200),
			wantZPL: "^FT100,200",
		},
		{
			name:    "typeset with left justification",
			field:   NewFieldTypeset(100, 200).WithJustification(JustifyLeft),
			wantZPL: "^FT100,200,0",
		},
		{
			name:    "typeset with center justification",
			field:   NewFieldTypeset(100, 200).WithJustification(JustifyCenter),
			wantZPL: "^FT100,200",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.field.ZPL(); got != tt.wantZPL {
				t.Errorf("ZPL() = %s, want %s", got, tt.wantZPL)
			}
		})
	}
}

func TestFieldDirection(t *testing.T) {
	if got := NewFieldDirection(OrientationRotated90).ZPL(); got != "^FWR" {
		t.Errorf("ZPL() = %s, want ^FWR", got)
	}
	if got := (&FieldDirection{}).ZPL(); got != "^FW" {
		t.Errorf("ZPL() = %s, want ^FW", got)
	}
}

func TestFieldReverse(t *testing.T) {
	fr := NewFieldReverse()
	if got := fr.ZPL(); got != "^FR" {
		t.Errorf("ZPL() = %s, want ^FR", got)
	}
}

func TestFieldBlock(t *testing.T) {
	tests := []struct {
		name    string
		block   *FieldBlock
		wantZPL string
	}{
		{
			name:    "basic block",
			block:   NewFieldBlock(400),
			wantZPL: "^FB400,1,0,L,0",
		},
		{
			name:    "multi-line centered",
			block:   NewFieldBlock(300).WithMaxLines(5).WithJustification(JustifyCenter),
			wantZPL: "^FB300,5,0,C,0",
		},
		{
			name:    "with line spacing and indent",
			block:   NewFieldBlock(500).WithMaxLines(3).WithLineSpacing(5).WithHangingIndent(20),
			wantZPL: "^FB500,3,5,L,20",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.block.ZPL(); got != tt.wantZPL {
				t.Errorf("ZPL() = %s, want %s", got, tt.wantZPL)
			}
		})
	}
}

func TestComment(t *testing.T) {
	tests := []struct {
		name string
		text string
		want string
	}{
		{"plain text", "This is a test comment", "^FX This is a test comment"},
		{"caret and tilde", "a~b^c", "^FX a b c"},
		{"one-byte commands", "a\x02b\x03c\x0fd", "^FX a b c d"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NewComment(tt.text).ZPL(); got != tt.want {
				t.Errorf("ZPL() = %s, want %s", got, tt.want)
			}
		})
	}
}

// FuzzFieldDataReadsBack checks that field data reads back as it was given:
// through the hex escapes of any ^FH indicator, through a field that has that
// ^FH, and through the ZPL a command writes.
func FuzzFieldDataReadsBack(f *testing.F) {
	f.Add("Hello", byte('_'))
	f.Add("a^b~c_d", byte('_'))
	f.Add("[)>\x1e01\x1d96\x04", byte('#'))
	f.Add("_41", byte('4'))
	f.Add("caf\xe9 \x00\x7f", byte(0xe9))
	f.Fuzz(func(t *testing.T, data string, indicator byte) {
		escaped := encodeHexEscapes(data, indicator, defaultCharacters)
		if got := decodeHexEscapes(escaped, indicator); got != data {
			t.Fatalf("data %q with indicator %q is written as %q and reads back as %q", data, indicator, escaped, got)
		}

		// The same through a field that has a ^FH with that indicator. A
		// prefix, a one-byte command, a line break and a NUL cannot be one.
		// The field starts with an escape, so it reads as "A" only with that
		// indicator.
		if strings.IndexByte("^~\x02\x03\x0f\r\n\x00", indicator) < 0 {
			src := "^XA^FO1,2^FH" + string([]byte{indicator}) + "^FD" + string([]byte{indicator}) + "41^FS^XZ"
			label := mustParse(t, src)
			if fields := label.Fields(); len(fields) != 1 || fields[0].Data != "A" {
				t.Fatalf("%q reads as %#v", src, fields)
			}
			if err := label.SetFieldData(0, data); err != nil {
				t.Fatalf("SetFieldData(0, %q) on %q: %v", data, src, err)
			}
			if fields := label.Fields(); len(fields) != 1 || fields[0].Data != data {
				t.Fatalf("data %q set in %q is written as %q and reads back as %#v", data, src, label.ZPL(), fields)
			}
		}

		generated := NewLabel().Add(NewFieldOrigin(1, 2)).Add(NewFieldData(data)).ZPL()
		fields := mustParse(t, generated).Fields()
		if len(fields) != 1 || fields[0].Data != data {
			t.Fatalf("data %q is written as %q and reads back as %#v", data, generated, fields)
		}
	})
}
