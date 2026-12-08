package zpl

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestParseFieldJustifyAndTextBlock(t *testing.T) {
	for _, field := range []string{"^FO780,280,1", "^FT10,20,1", "^TBR,310,20", "^FO780,280,0", "^FT10,20,0", "^FW,1", "^FWR,0"} {
		t.Run(field, func(t *testing.T) {
			label, err := Parse("^XA" + field + "^FDX^FS^XZ")
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			if got := label.generatedZPL(); !strings.Contains(got, field) {
				t.Errorf("parsed label generates %q, want it to keep %s", got, field)
			}
		})
	}
}

// A ^FO or a ^FT keeps its own z: 1 is right, and 0 or 2 is left. A z left
// out, and a z that is none of the three, is none.
func TestParseFieldJustification(t *testing.T) {
	tests := []struct {
		command string
		want    Command
	}{
		{"^FO1,2,1", &FieldOrigin{X: 1, Y: 2, Justification: JustifyRight}},
		{"^FO1,2,0", &FieldOrigin{X: 1, Y: 2, Justification: JustifyLeft}},
		{"^FO1,2,2", &FieldOrigin{X: 1, Y: 2, Justification: JustifyLeft}},
		{"^FO1,2", &FieldOrigin{X: 1, Y: 2}},
		{"^FO1,2,9", &FieldOrigin{X: 1, Y: 2}},
		{"^FT1,2,1", &FieldTypeset{X: 1, Y: 2, Justification: JustifyRight}},
		{"^FT1,2,2", &FieldTypeset{X: 1, Y: 2, Justification: JustifyLeft}},
		{"^FT1,2", &FieldTypeset{X: 1, Y: 2}},
	}
	for _, tt := range tests {
		t.Run(tt.command, func(t *testing.T) {
			if got := mustParse(t, "^XA"+tt.command+"^FDX^FS^XZ").Commands()[0]; !reflect.DeepEqual(got, tt.want) {
				t.Errorf("command %#v, want %#v", got, tt.want)
			}
		})
	}
}

// The white space around a number or a letter parameter is not part of it,
// so the indent of the next line is not the rotation of a ^A. A font letter
// reads the same in either case. A part a ^A leaves out is left out: no
// orientation letter, and a size of 0.
func TestParseFontCommands(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string // a command of the ZPL that the parsed label generates
	}{
		{"indented ^A with no parameter", "^XA\n  ^FO0,0\n  ^A0\n  ^FDX^FS\n^XZ", "^A0,0,0"},
		{"white space around the parameters of a ^A", "^XA^FO0,0^A0 R , 40 , 50 ^FDX^FS^XZ", "^A0R,40,50"},
		{"indented ^FO with a justification", "^XA\n  ^FO780,280,1\n  ^FDX^FS\n^XZ", "^FO780,280,1"},
		{"^A with only a height", "^XA^FO0,0^AEN,56^FDX^FS^XZ", "^AEN,56,0"},
		{"^A with sizes of 0", "^XA^FO0,0^AfN,0,0^FDX^FS^XZ", "^AFN,0,0"},
		{"lower-case ^CF letter", "^XA^CFd,36,20^FO0,0^FDX^FS^XZ", "^CFD,36,20"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := mustParse(t, tt.src).generatedZPL(); !strings.Contains(got, tt.want) {
				t.Errorf("parsed label generates %q, want it to hold %s", got, tt.want)
			}
		})
	}
}

// A font command is read as it is written: a part it leaves out is zero, and
// a ^CF that names no height and no width sets OmitSize. Its ZPL reads back
// the same. A field whose ^A draws nothing is one FieldGroup, so the ^A does
// not reach the next field. A field that a ^XZ ends is one too.
func TestParseReadsFontCommandsAsWritten(t *testing.T) {
	tests := []struct {
		src  string
		want []Command
	}{
		{"^XA^A0,30^XZ", []Command{NewFieldGroup(&ScalableFont{Font: Font0, Height: 30})}},
		{"^XA^AEN,56^XZ", []Command{NewFieldGroup(&ScalableFont{Font: FontE, Orientation: OrientationNormal, Height: 56})}},
		{"^XA^AdN^XZ", []Command{NewFieldGroup(&ScalableFont{Font: FontD, Orientation: OrientationNormal})}},
		{"^XA^CF0^XZ", []Command{&ChangeFont{Font: Font0, OmitSize: true}}},
		{"^XA^CF,60^XZ", []Command{&ChangeFont{Height: 60}}},
		{"^XA^CF,0,0,0^XZ", []Command{&ChangeFont{}}},
		{"^XA^CFB,,20^XZ", []Command{&ChangeFont{Font: FontB, Width: 20}}},
		{"^XA^FW,1^XZ", []Command{&FieldDirection{Justification: JustifyRight}}},
		{"^XA^FWr^XZ", []Command{NewFieldDirection(OrientationRotated90)}},
		{"^XA^FWR,0^XZ", []Command{NewFieldDirection(OrientationRotated90).WithJustification(JustifyLeft)}},
		{"^XA^FWB,2^XZ", []Command{NewFieldDirection(OrientationRotated270).WithJustification(JustifyLeft)}},
		{"^XA^FW,7^XZ", []Command{&FieldDirection{}}},
		{"^XA^FO10,10^A0N,20^FS^XZ", []Command{NewFieldGroup(NewFieldOrigin(10, 10), NewScalableFont(Font0, 20, 0))}},
	}
	for _, tt := range tests {
		t.Run(tt.src, func(t *testing.T) {
			if got := mustParse(t, tt.src).Commands(); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("commands %#v, want %#v", got, tt.want)
			}
			written := "^XA"
			for _, cmd := range tt.want {
				written += cmd.ZPL()
			}
			if got := mustParse(t, written+"^XZ").Commands(); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("%s reads back as %#v", written, got)
			}
		})
	}
}

// Two parameters are text, and keep the white space they are written with:
// the escape character of ^BX, which can be a space, and the ID of ^BO.
func TestParseKeepsLiteralParams(t *testing.T) {
	label := mustParse(t, "^XA^FO0,0^BXN,4,200,0,0,6, ,1^FD 1010^FS^FO0,90^BON,3,N,0,N,2,LOT42 ^FDpart1^FS^XZ")
	escapes, ids := make([]rune, 0, 1), make([]string, 0, 1)
	for _, cmd := range label.Commands() {
		switch barcode := cmd.(type) {
		case *BarcodeDataMatrix:
			escapes = append(escapes, barcode.EscapeChar)
		case *BarcodeAztec:
			ids = append(ids, barcode.SymbolID)
		}
	}
	if !slices.Equal(escapes, []rune{' '}) {
		t.Errorf("^BX escape characters %q, want one space", escapes)
	}
	if !slices.Equal(ids, []string{"LOT42 "}) {
		t.Errorf("^BO IDs %q, want %q", ids, "LOT42 ")
	}
}

// A ^BK reads as a BarcodeCodabar with its field data. A parameter it leaves
// out takes Zebra's default, and an orientation it leaves out stays unset, to
// follow the field direction.
func TestParseBarcodeCodabar(t *testing.T) {
	tests := []struct {
		src  string
		want *BarcodeCodabar
	}{
		{"^XA^BKN,N,100,N,N,B,D^FDB0000000000000430D^FS^XZ", NewBarcodeCodabar("B0000000000000430D", 100).WithInterpretation(false, false).WithStartStop('B', 'D')},
		{"^XA^BKN^FD123^FS^XZ", NewBarcodeCodabar("123", 0)},
		{"^XA^BK^FD123^FS^XZ", NewBarcodeCodabar("123", 0).WithOrientation(0)},
		{"^XA^BKr,N,50,Y,Y^FD123^FS^XZ", NewBarcodeCodabar("123", 50).WithOrientation(OrientationRotated90).WithInterpretation(true, true)},
	}
	for _, tt := range tests {
		t.Run(tt.src, func(t *testing.T) {
			if got := mustParse(t, tt.src).Commands(); !reflect.DeepEqual(got, []Command{tt.want}) {
				t.Errorf("commands %#v, want one %+v", got, tt.want)
			}
		})
	}
	// A block prints when its Codabar has data.
	if n := len(mustParseAll(t, "^XA^BKN^FD123^FS^XZ^XA^BKN^FD^FS^XZ")); n != 1 {
		t.Errorf("ParseAll returned %d labels, want the one whose Codabar has data", n)
	}
}

// The format letter of ^GF reads the same in either case, so binary data
// that holds a command is still skipped by its byte count: the first ^FS
// here is the three bytes of the graphic.
func TestParseLowerCaseGraphicFormat(t *testing.T) {
	for _, format := range []string{"b", "c"} {
		t.Run(format, func(t *testing.T) {
			label := mustParse(t, "^XA^GF"+format+",3,3,1,^FS^FS^FO1,2^FDOK^FS^XZ")
			graphic, ok := label.Commands()[0].(*GraphicField)
			if !ok || string(graphic.BinaryData) != "^FS" {
				t.Fatalf("the first command is %#v, want a graphic that holds ^FS", label.Commands()[0])
			}
			fields := label.Fields()
			if len(fields) != 2 || fields[0].Kind != FieldGraphic || fields[1].Kind != FieldText || fields[1].Data != "OK" {
				t.Errorf("fields %+v, want a graphic and the text OK", fields)
			}
		})
	}
}

// A barcode that names no orientation keeps none, so that it follows ^FW,
// and one that names an orientation keeps that one. Each label here generates
// its barcode command as want, and that ZPL parses to the same commands. A
// QR code that names none is upright: ^FW does not turn it.
func TestParseBarcodeOrientation(t *testing.T) {
	tests := []struct {
		command string
		want    string
	}{
		{"^BC,50", "^BC,50,"},
		{"^BCN,50", "^BCN,50,"},
		{"^BCR,50", "^BCR,50,"},
		{"^BCI,50", "^BCI,50,"},
		{"^BCB,50", "^BCB,50,"},
		{"^BX,4,200", "^BX,4,200,"},
		{"^BXR,4,200", "^BXR,4,200,"},
		{"^B7,5,2", "^B7,5,2,"},
		{"^B7I,5,2", "^B7I,5,2,"},
		{"^BO,4", "^BO,4,"},
		{"^BOB,4", "^BOB,4,"},
		{"^BQ,2,4", "^BQN,2,4"},
	}
	for _, tt := range tests {
		t.Run(tt.command, func(t *testing.T) {
			got := mustParse(t, "^XA^FO0,0"+tt.command+"^FD1^FS^XZ").generatedZPL()
			if !strings.Contains(got, tt.want) {
				t.Errorf("parsed label generates %q, want it to hold %q", got, tt.want)
			}
			if again := mustParse(t, got).generatedZPL(); again != got {
				t.Errorf("%q parses to a label that generates %q", got, again)
			}
		})
	}
}

// A letter parameter reads the same in either case: each label here parses
// to what its upper-case form parses to.
func TestParseLetterParams(t *testing.T) {
	for _, src := range []string{
		"^XA^FWr^FO0,0^FD1^FS^XZ",
		"^XA^POi^FO0,0^FD1^FS^XZ",
		"^XA^CFd,36,20^FO0,0^FD1^FS^XZ",
		"^XA^FO0,0^A0r,30,20^FD1^FS^XZ",
		"^XA^FO0,0^FB200,2,0,c,0^FD1^FS^XZ",
		"^XA^FO0,0^TBr,200,80^FD1^FS^XZ",
		"^XA^FO0,0^BCr,80,n,y,y,a^FD1^FS^XZ",
		"^XA^FO0,0^BQr,2,4^FD1^FS^XZ",
		"^XA^FO0,0^BXr,4,200^FD1^FS^XZ",
		"^XA^FO0,0^B7r,5,0,0,0,y^FD1^FS^XZ",
		"^XA^FO0,0^BOr,4,y,0,y^FD1^FS^XZ",
		"^XA^FO0,0^GB10,10,2,w^FS^XZ",
		"^XA^FO0,0^GC10,2,w^FS^XZ",
		"^XA^FO0,0^GD10,10,2,w,l^FS^XZ",
		"^XA^FO0,0^GE10,10,2,w^FS^XZ",
		"^XA^FO0,0^GFa,2,2,1,FFFF^FS^XZ",
	} {
		t.Run(src, func(t *testing.T) {
			upper := strings.ToUpper(src)
			got, want := mustParse(t, src).generatedZPL(), mustParse(t, upper).generatedZPL()
			if got != want {
				t.Errorf("parsed label generates %q, want what %s generates: %q", got, upper, want)
			}
		})
	}
}

// labelFile is one label file the repository keeps.
type labelFile struct {
	path string
	zpl  string
}

// fixtureLabels returns every label file the repository keeps, in the same
// order on every run.
func fixtureLabels(t testing.TB) []labelFile {
	t.Helper()
	glob := func(pattern string) []string {
		paths, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatal(err)
		}
		if len(paths) == 0 {
			t.Fatalf("no label files match %s", pattern)
		}
		return paths
	}
	paths := slices.Concat(glob("testdata/*.zpl"), glob("testdata/visual/*/label.zpl"), glob("site/static/examples/*.zpl"))

	labels := make([]labelFile, len(paths))
	for i, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		labels[i] = labelFile{path: path, zpl: string(raw)}
	}
	return labels
}

func TestParseRoundTripFixtures(t *testing.T) {
	for _, label := range fixtureLabels(t) {
		t.Run(label.path, func(t *testing.T) {
			checkRoundTrip(t, label.zpl)
		})
	}
}

func TestParseRoundTripInputs(t *testing.T) {
	for _, src := range roundTripInputs() {
		t.Run(fmt.Sprintf("%.30q", src), func(t *testing.T) {
			checkRoundTrip(t, src)
		})
	}
}

func TestParseRoundTripParts(t *testing.T) {
	src := "AA^XA^FO0,0^FDA^FS^XZ\n^XA^FO0,0^FDB^FS^XZBB"
	labels := mustParseAll(t, src)
	if len(labels) != 2 {
		t.Fatalf("labels: %d", len(labels))
	}
	if got := labels[0].ZPL() + labels[1].ZPL(); got != src {
		t.Fatalf("joined %q", got)
	}
	if labels[0].ZPL() != "AA^XA^FO0,0^FDA^FS^XZ\n" {
		t.Fatalf("first %q", labels[0].ZPL())
	}
	if labels[1].ZPL() != "^XA^FO0,0^FDB^FS^XZBB" {
		t.Fatalf("second %q", labels[1].ZPL())
	}
	if labels[0].Fields()[0].Data != "A" || labels[1].Fields()[0].Data != "B" {
		t.Fatalf("fields %#v %#v", labels[0].Fields(), labels[1].Fields())
	}

	// Parse keeps the first label's part only.
	if got := mustParse(t, src).ZPL(); got != labels[0].ZPL() {
		t.Errorf("Parse ZPL %q, want the first label's part", got)
	}

	// An edit of the second label leaves its own part, with the edit.
	if err := labels[1].SetFieldData(0, "C"); err != nil {
		t.Fatal(err)
	}
	if got := labels[1].ZPL(); got != "^XA^FO0,0^FDC^FS^XZBB" {
		t.Errorf("edited second label %q", got)
	}
}

func TestParseWithoutPrintableBlock(t *testing.T) {
	// No block prints, so Parse reads the first block, and ParseAll skips it.
	src := "^XA^PW400^FO10,10^FD^FS^XZ\n"
	label := mustParse(t, src)
	if got := label.ZPL(); got != src {
		t.Errorf("ZPL %q, want the source", got)
	}
	if label.Width() != 400 || len(label.Fields()) != 1 {
		t.Errorf("width %d, fields %d, want the block's own", label.Width(), len(label.Fields()))
	}
	if labels := mustParseAll(t, src); len(labels) != 0 {
		t.Errorf("ParseAll returned %d labels, want none", len(labels))
	}
	// A QR code with its switches and no data prints nothing. The graphic with
	// no dots ends its field, so ^FDMA, is a field of its own and prints MA,
	// as text. The block prints.
	if labels := mustParseAll(t, "^XA^FO10,10^BQN,2,3^GFA,0,0,1,^FDMA,^FS^XZ"); len(labels) != 1 {
		t.Errorf("ParseAll returned %d labels, want the one whose ^FD prints", len(labels))
	}

	// No ^XA at all: the label has no commands and no fields, and keeps the text.
	download := "~DGR:LOGO.GRF,1,1,FF"
	label = mustParse(t, download)
	if got := label.ZPL(); got != download {
		t.Errorf("ZPL %q, want the source", got)
	}
	if len(label.Commands()) != 0 || len(label.Fields()) != 0 {
		t.Errorf("commands %d, fields %d, want none", len(label.Commands()), len(label.Fields()))
	}
	err := label.InsertField(0, NewFieldOrigin(1, 1), NewFieldData("A"))
	if err == nil || !strings.Contains(err.Error(), "no ^XA block") || label.ZPL() != download {
		t.Errorf("InsertField error %v, ZPL %q: want a refusal and the source", err, label.ZPL())
	}
}

// A block whose only field is a compressed binary graphic prints, so
// ParseAll returns it as a label of its own.
func TestParseAllReturnsCompressedGraphicLabel(t *testing.T) {
	src := "^XA^FO0,0^GFC,4,8,1,A^~B^FS^XZ^XA^FO0,0^FDX^FS^XZ"
	labels := mustParseAll(t, src)
	if len(labels) != 2 {
		t.Fatalf("labels: %d", len(labels))
	}
	if got := labels[0].ZPL(); got != "^XA^FO0,0^GFC,4,8,1,A^~B^FS^XZ" {
		t.Fatalf("first %q", got)
	}
	if got := labels[1].ZPL(); got != "^XA^FO0,0^FDX^FS^XZ" {
		t.Fatalf("second %q", got)
	}

	// A label that generates its ZPL from its commands still writes the graphic.
	labels[0].Add(NewComment("x"))
	if got := labels[0].ZPL(); !strings.Contains(got, "^GFC,4,8,1,A^~B") {
		t.Errorf("generated %q", got)
	}
}

// A ^FH stays in force past another command, until the field's data.
func TestFieldHexStaysInForce(t *testing.T) {
	label := mustParse(t, "^XA^BC^FH_^BY2^FD_41^FS^XZ")
	want := []string{"BarcodeDefault", "BarcodeCode128:A"}
	if got := commandKinds(label.Commands()); !slices.Equal(got, want) {
		t.Errorf("commands %q, want %q", got, want)
	}
}

// A barcode takes its field's last ^FD. A command written before the
// barcode stays before it, as it does in the twin.
func TestBarcodeFieldDataAfterOtherCommands(t *testing.T) {
	tests := []struct {
		name string
		src  string
		twin string
	}{
		{
			name: "QR code",
			src:  "^XA^FO0,0^BQN,2,4^BY2^FDMA,PARCEL^FS^XZ",
			twin: "^XA^FO0,0^BY2^BQN,2,4^FDMA,PARCEL^FS^XZ",
		},
		{
			name: "DataMatrix",
			src:  "^XA^FO0,0^BXN,4,200^BY2^FDPARCEL^FS^XZ",
			twin: "^XA^FO0,0^BY2^BXN,4,200^FDPARCEL^FS^XZ",
		},
		{
			name: "Aztec",
			src:  "^XA^FO0,0^BON,4^BY2^FDPARCEL^FS^XZ",
			twin: "^XA^FO0,0^BY2^BON,4^FDPARCEL^FS^XZ",
		},
		{
			name: "MaxiCode",
			src:  "^XA^FO0,0^BD4^BY2^FDPARCEL^FS^XZ",
			twin: "^XA^FO0,0^BY2^BD4^FDPARCEL^FS^XZ",
		},
		{
			name: "PDF417",
			src:  "^XA^FO0,0^B7N,5,2^BY2^FDPARCEL^FS^XZ",
			twin: "^XA^FO0,0^BY2^B7N,5,2^FDPARCEL^FS^XZ",
		},
		{
			name: "a comment and a control command on the way",
			src:  "^XA^FO0,0^BQN,2,4^FX note~HI^FDMA,PARCEL^FS^XZ",
			twin: "^XA^FO0,0^FX note^BQN,2,4^FDMA,PARCEL^FS^XZ",
		},
		{
			name: "a prefix change on the way",
			src:  "^XA^FO0,0^BQN,2,4^CC!!FDMA,PAR^CEL!FS!XZ",
			twin: "^XA^FO0,0^BQN,2,4^FH^FDMA,PAR_5ECEL^FS^XZ",
		},
		{
			name: "field commands on the way",
			src:  "^XA^FO0,0^BQN,2,4^FR^FN1^FO5,5^FDMA,PARCEL^FS^XZ",
			twin: "^XA^FO0,0^FR^FN1^FO5,5^BQN,2,4^FDMA,PARCEL^FS^XZ",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, want := mustParse(t, tt.src).generatedZPL(), mustParse(t, tt.twin).generatedZPL(); got != want {
				t.Errorf("generated\n got %q\nwant %q", got, want)
			}
		})
	}

	// A ^GF ends its field, so the barcode command prints nothing and the ^FD
	// after the graphic is a text field with no origin.
	for _, barcode := range []string{"^BCN,50", "^B7N,5,2", "^BQN,2,4", "^BXN,4,200", "^BON,4", "^BD4", "^BKN,N,50"} {
		src := "^XA^FO0,0" + barcode + "^GFA,1,1,1,F0^FDMA,123^FS^XZ"
		fields := mustParse(t, src).Fields()
		if len(fields) != 2 || fields[0].Kind != FieldGraphic || fields[1].Kind != FieldText || fields[1].HasOrigin {
			t.Errorf("%s: fields %#v, want a graphic and a text field with no origin", src, fields)
		}
	}

	// The last of the field's barcodes, symbols and shapes prints. A box
	// after a barcode prints as a line and takes no data. A ^GS prints the
	// data as text. A ^RF keeps the data for the tag. A command kept as
	// written makes the field one group.
	for src, want := range map[string][]string{
		"^XA^FO0,0^BCN,50^GB9,9,2^FD123^FS^XZ":  {"FieldGroup[FieldOrigin RawCommand:^BCN,50,Y,N,N,N RawCommand:^FD123 GraphicBox]"},
		"^XA^FO0,0^BCN,50^BCN,60^FD123^FS^XZ":   {"FieldGroup[FieldOrigin RawCommand:^BCN,50,Y,N,N,N BarcodeCode128:123]"},
		"^XA^FO0,0^BQN,2,3^GSN,30,30^FDA^FS^XZ": {"FieldGroup[FieldOrigin RawCommand:^BQN,2,3 RawCommand:^GSN,30,30 FieldData:A]"},
		"^XA^FO0,0^BCN,50^GSN,30,30^FDA^FS^XZ":  {"FieldGroup[FieldOrigin RawCommand:^BCN,50,Y,N,N,N RawCommand:^GSN,30,30 FieldData:A]"},
		"^XA^FO0,0^BCN,50^RFW,H^FD4142^FS^XZ":   {"FieldGroup[FieldOrigin RawCommand:^BCN,50,Y,N,N,N RFID:W,H FieldData:4142]"},
		"^XA^FO0,0^BQN,2,3^GB2,2,1^RFW,H^FD4142^FS^XZ": {
			"FieldGroup[FieldOrigin RawCommand:^BQN,2,3 RFID:W,H RawCommand:^FD4142 GraphicBox]",
		},
	} {
		if got := commandKinds(mustParse(t, src).Commands()); !slices.Equal(got, want) {
			t.Errorf("%s: commands %q, want %q", src, got, want)
		}
	}
}

// A ^FH whose field has no data ends with that field. The field draws
// nothing, so it is one FieldGroup, and it keeps the ^FH as written.
func TestFieldHexEndsWithItsField(t *testing.T) {
	label := mustParse(t, "^XA^FO0,0^FH^FS^FO0,20^FD_41^FS^XZ")
	want := []string{"FieldGroup[FieldOrigin RawCommand:^FH]", "FieldOrigin", "FieldData:_41"}
	if got := commandKinds(label.Commands()); !slices.Equal(got, want) {
		t.Errorf("commands %q, want %q", got, want)
	}
	if got := label.Fields()[1].Data; got != "_41" {
		t.Errorf("second field data %q, want it as written", got)
	}
}

// A ^GF ends its field. The ^FD after it is a field of its own, with no origin.
// A ^GF followed by its ^FS keeps that ^FS. A ^FH before the graphic ends with
// the graphic, so the data after it stays as written.
func TestGraphicFieldEndsItsField(t *testing.T) {
	label := mustParse(t, "^XA^FO0,0^GFA,1,1,1,F0^FDx^FS^XZ")
	fields := label.Fields()
	if len(fields) != 2 || fields[0].Kind != FieldGraphic || fields[0].ZPL != "^FO0,0^GFA,1,1,1,F0" || fields[1].Kind != FieldText || fields[1].HasOrigin || fields[1].Data != "x" {
		t.Fatalf("fields %#v", fields)
	}

	label = mustParse(t, "^XA^FO0,0^GFA,1,1,1,F0^FS^XZ")
	fields = label.Fields()
	if len(fields) != 1 || fields[0].Kind != FieldGraphic || fields[0].ZPL != "^FO0,0^GFA,1,1,1,F0^FS" {
		t.Fatalf("fields %#v", fields)
	}

	// A ~ command is no part of a field: the ^GF before it still ends its
	// field at a ^FD, and still waits for a ^FS.
	label = mustParse(t, "^XA^FO0,0^GFA,1,1,1,F0~HI^FDx^FS^XZ")
	fields = label.Fields()
	if len(fields) != 2 || fields[0].ZPL != "^FO0,0^GFA,1,1,1,F0" || fields[1].Data != "x" {
		t.Fatalf("fields %#v", fields)
	}
	label = mustParse(t, "^XA^FO0,0^GFA,1,1,1,F0~HI^FS^XZ")
	fields = label.Fields()
	if len(fields) != 1 || fields[0].ZPL != "^FO0,0^GFA,1,1,1,F0~HI^FS" {
		t.Fatalf("fields %#v", fields)
	}

	// SI is a ^FS: the ^GF before it keeps it.
	label = mustParse(t, "^XA^FO0,0^GFA,1,1,1,F0\x0f^FO0,9^FDx^FS^XZ")
	fields = label.Fields()
	if len(fields) != 2 || fields[0].ZPL != "^FO0,0^GFA,1,1,1,F0\x0f" || !fields[1].HasOrigin {
		t.Fatalf("fields %#v", fields)
	}

	label = mustParse(t, "^XA^FO0,0^FH^GFA,1,1,1,F0^FD_41^FS^XZ")
	fields = label.Fields()
	if len(fields) != 2 || fields[1].Kind != FieldText || fields[1].Data != "_41" || fields[1].HasOrigin {
		t.Fatalf("fields %#v", fields)
	}
}

// A barcode whose field has an empty ^FD has no data. One whose field has no
// ^FD is kept as its command, in a FieldGroup. The next field's text stays
// text.
func TestBarcodeWithEmptyFieldData(t *testing.T) {
	for _, tt := range []struct {
		barcode string
		want    []string
	}{
		{"^BCN,40^FD^FS", []string{"FieldOrigin", "BarcodeCode128:", "FieldOrigin", "FieldData:Name"}},
		{"^B7N,5,2^FD^FS", []string{"FieldOrigin", "BarcodePDF417:", "FieldOrigin", "FieldData:Name"}},
		{"^BCN,40^FS", []string{"FieldGroup[FieldOrigin RawCommand:^BCN,40,Y,N,N,N]", "FieldOrigin", "FieldData:Name"}},
		{"^B7N,5,2^FS", []string{"FieldGroup[FieldOrigin RawCommand:^B7N,5,2,0,0,N]", "FieldOrigin", "FieldData:Name"}},
		{"^BCN,40\x0f", []string{"FieldGroup[FieldOrigin RawCommand:^BCN,40,Y,N,N,N]", "FieldOrigin", "FieldData:Name"}},
	} {
		t.Run(tt.barcode, func(t *testing.T) {
			label := mustParse(t, "^XA^FO0,0"+tt.barcode+"^FO0,60^FDName^FS^XZ")
			if got := commandKinds(label.Commands()); !slices.Equal(got, tt.want) {
				t.Errorf("commands %q, want %q", got, tt.want)
			}
		})
	}
}

// The field's last ^FD or ^FV is its data, and a barcode takes it, empty or
// not. A box after a barcode prints as a line and takes no data. A barcode
// with no ^FD is kept as its command.
func TestBarcodeFieldDataOrder(t *testing.T) {
	tests := []struct {
		src  string
		want []string
	}{
		{
			src:  "^XA^FO0,0^BCN,50^FR^FDx^FS^XZ",
			want: []string{"FieldOrigin", "FieldReverse", "BarcodeCode128:x"},
		},
		{
			src:  "^XA^FO0,0^BCN,50^FR^GB1,1,1^FDx^FS^XZ",
			want: []string{"FieldGroup[FieldOrigin RawCommand:^BCN,50,Y,N,N,N FieldReverse RawCommand:^FDx GraphicBox]"},
		},
		{
			src:  "^XA^FO0,0^BCN,50^FR^FD^FS^XZ",
			want: []string{"FieldOrigin", "FieldReverse", "BarcodeCode128:"},
		},
		{
			src:  "^XA^FO0,0^BCN,50^FV^FS^XZ",
			want: []string{"FieldOrigin", "BarcodeCode128:"},
		},
		{
			src:  "^XA^FO0,0^BCN,50^FH^FD^FS^XZ",
			want: []string{"FieldOrigin", "BarcodeCode128:"},
		},
		{
			src:  "^XA^FO0,0^BCN,50^FH^FR^FDa_5Eb^FS^XZ",
			want: []string{"FieldOrigin", "FieldReverse", "BarcodeCode128:a^b"},
		},
		{
			src:  "^XA^FO0,0^BCN,50^XGR:LOGO.GRF,1,1^FD123^FS^XZ",
			want: []string{"FieldOrigin", "RawCommand:^XGR:LOGO.GRF,1,1", "BarcodeCode128:123"},
		},
		{
			src:  "^XA^FO0,0^BCN,50^FD^FDx^FS^XZ",
			want: []string{"FieldGroup[FieldOrigin RawCommand:^FD BarcodeCode128:x]"},
		},
		{
			src:  "^XA^FO0,0^BQN,2,3^FR^XZ",
			want: []string{"FieldGroup[FieldOrigin RawCommand:^BQN,2,3 FieldReverse]"},
		},
		{
			src:  "^XA^FO0,0^BCN,50^FR",
			want: []string{"FieldGroup[FieldOrigin RawCommand:^BCN,50,Y,N,N,N FieldReverse]"},
		},
		{
			src:  "^XA^FO0,0^BCN,50^XZ^FDx",
			want: []string{"FieldGroup[FieldOrigin RawCommand:^BCN,50,Y,N,N,N]"},
		},
		{
			src:  "^XA^FO0,0^BCN,50^XA^FO0,0^FDx^FS^XZ",
			want: []string{"FieldOrigin", "FieldData:x"},
		},
		{
			src:  "^XA^FO0,0^BQN,2,3^FD^FS^XZ",
			want: []string{"FieldOrigin", "BarcodeQR"},
		},
		{
			src:  "^XA^FO0,0^BQN,2,3^FR^FS^XZ",
			want: []string{"FieldGroup[FieldOrigin RawCommand:^BQN,2,3 FieldReverse]"},
		},
		{
			src:  "^XA^FO0,0^BXN,3^FR^FD^FS^XZ",
			want: []string{"FieldOrigin", "FieldReverse", "BarcodeDataMatrix"},
		},
		{
			src:  "^XA^FO0,0^BQN,2,3^FDMA,^FS^XZ",
			want: []string{"FieldOrigin", "BarcodeQR"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.src, func(t *testing.T) {
			if got := commandKinds(mustParse(t, tt.src).Commands()); !slices.Equal(got, tt.want) {
				t.Errorf("commands %q, want %q", got, tt.want)
			}
		})
	}
}

func TestBarcodeTakesFieldData(t *testing.T) {
	label := mustParse(t, "^XA^FO0,0^BCN,40^FH_^FD_41^FS^XZ")
	var barcode string
	var fieldData int
	for _, cmd := range label.Commands() {
		switch v := cmd.(type) {
		case *FieldData:
			fieldData++
		case *BarcodeCode128:
			barcode = v.Data
		}
	}
	if barcode != "A" || fieldData != 0 {
		t.Fatalf("barcode %q field-data commands %d", barcode, fieldData)
	}
}

func TestParseGraphicField(t *testing.T) {
	var compressed bytes.Buffer
	zw := zlib.NewWriter(&compressed)
	if _, err := zw.Write([]byte{0xff, 0x00}); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	z64 := ":Z64:" + base64.StdEncoding.EncodeToString(compressed.Bytes()) + ":ABCD"

	tests := []struct {
		name   string
		src    string
		want   *GraphicField // nil when the command builds no graphic
		fields []string      // the ZPL of each field of the label; checked when set
	}{
		{
			name: "no bytes per row means one",
			src:  "^XA^GFA,2,2,,FF00^FS^XZ",
			want: &GraphicField{Format: GraphicFieldASCII, DataBytes: 2, TotalBytes: 2, BytesPerRow: 1, Data: "FF00"},
		},
		{
			name: "base64 data keeps the header's counts",
			src:  "^XA^GFA,2,2,1,:B64:/wA=:0000^FS^XZ",
			want: &GraphicField{Format: GraphicFieldASCII, DataBytes: 2, TotalBytes: 2, BytesPerRow: 1, Data: "FF00"},
		},
		{
			name: "binary data stops at its count",
			src:  "^XA^GFB,2,2,1,AB\n^FS^XZ",
			want: &GraphicField{Format: GraphicFieldBinary, DataBytes: 2, TotalBytes: 2, BytesPerRow: 1, BinaryData: []byte("AB")},
		},
		{
			name: "compressed binary data is kept as it was sent",
			src:  "^XA^GFC,4,8,1,A^~\xff\n^FS^XZ",
			want: &GraphicField{Format: GraphicFieldCompressed, DataBytes: 4, TotalBytes: 8, BytesPerRow: 1, BinaryData: []byte{'A', '^', '~', 0xff}},
		},
		{name: "binary with a count of zero", src: "^XA^GFB,0,2,1,^FS^FO0,0^FDx^FS^XZ"},
		{name: "compressed binary with a count of zero", src: "^XA^GFC,0,8,1,^FS^FO0,0^FDx^FS^XZ"},
		{name: "no data", src: "^XA^GFA,2,2,1,^FS^FO0,0^FDx^FS^XZ"},
		{name: "data that expands to nothing", src: "^XA^GFA,2,2,1,G^FS^FO0,0^FDx^FS^XZ"},
		{
			name: "z64 data keeps the header's counts",
			src:  "^XA^GFA,9,4,1," + z64 + "^FS^XZ",
			want: &GraphicField{Format: GraphicFieldASCII, DataBytes: 9, TotalBytes: 4, BytesPerRow: 1, Data: "FF00"},
		},
		{
			name: "base64 that does not decode is kept as it was sent",
			src:  "^XA^GFA,4,4,1,:B64:!!!!:0000^FS^FO0,0^FDx^FS^XZ",
			want: &GraphicField{Format: GraphicFieldASCII, DataBytes: 4, TotalBytes: 4, BytesPerRow: 1, Data: ":B64:!!!!:0000"},
		},
		{
			name: "z64 that is not zlib is kept as it was sent",
			src:  "^XA^GFA,4,4,1,\n:Z64:AAAA:54AD\n^FS^FO0,0^FDx^FS^XZ",
			want: &GraphicField{Format: GraphicFieldASCII, DataBytes: 4, TotalBytes: 4, BytesPerRow: 1, Data: "\n:Z64:AAAA:54AD\n"},
		},
		{
			name: "text that does not decode keeps a header with no counts",
			src:  "^XA^GFA,,,1,:B64:!!!!:0000^FS^XZ",
			want: &GraphicField{Format: GraphicFieldASCII, BytesPerRow: 1, Data: ":B64:!!!!:0000"},
		},
		{name: "base64 of nothing", src: "^XA^GFA,2,2,1,:B64::0000^FS^FO0,0^FDx^FS^XZ"},
		{
			name:   "binary data holds STX, ETX, SI, a caret and a tilde",
			src:    "^XA^FO0,0^GFB,5,5,1,\x02\x03\x0f^~^FS^XZ",
			want:   &GraphicField{Format: GraphicFieldBinary, DataBytes: 5, TotalBytes: 5, BytesPerRow: 1, BinaryData: []byte("\x02\x03\x0f^~")},
			fields: []string{"^FO0,0^GFB,5,5,1,\x02\x03\x0f^~^FS"},
		},
		{
			name:   "a line break before binary data that ends with SI's byte is no data",
			src:    "^XA^FO0,0^GFB,2,2,1,\n\xff\x0f^FS^FO0,20^FDName^FS^XZ",
			want:   &GraphicField{Format: GraphicFieldBinary, DataBytes: 2, TotalBytes: 2, BytesPerRow: 1, BinaryData: []byte("\xff\x0f")},
			fields: []string{"^FO0,0^GFB,2,2,1,\n\xff\x0f^FS", "^FO0,20^FDName^FS"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			label := mustParse(t, tt.src)
			var got *GraphicField
			for _, cmd := range label.Commands() {
				if gf, ok := cmd.(*GraphicField); ok {
					got = gf
				}
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("graphic field %+v, want %+v", got, tt.want)
			}
			if tt.fields != nil {
				read := label.Fields()
				fields := make([]string, len(read))
				for i := range read {
					fields[i] = read[i].ZPL
				}
				if !slices.Equal(fields, tt.fields) {
					t.Errorf("fields %q, want %q", fields, tt.fields)
				}
			}
		})
	}
}

// commandKinds names each command, with its data where it has some, so a test
// can compare the whole list. A FieldGroup names the commands it holds.
func commandKinds(commands []Command) []string {
	kinds := make([]string, len(commands))
	for i, cmd := range commands {
		kinds[i] = strings.TrimPrefix(fmt.Sprintf("%T", cmd), "*zpl.")
		switch v := cmd.(type) {
		case *FieldData:
			kinds[i] += ":" + v.Data
		case *BarcodeCode128:
			kinds[i] += ":" + v.Data
		case *BarcodePDF417:
			kinds[i] += ":" + v.Data
		case *FieldGroup:
			kinds[i] = "FieldGroup[" + strings.Join(commandKinds(v.Commands), " ") + "]"
		case *RawCommand:
			kinds[i] += ":" + v.Text
		case *RFID:
			kinds[i] += ":" + v.Params
		}
	}
	return kinds
}

func TestParseFieldsThatDrawNothing(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want []string
	}{
		{
			name: "reverse print with nothing to draw is one field group",
			src:  "^XA^FO0,0^FR^FN1^FS^FO0,60^FDName^FS^XZ",
			want: []string{"FieldGroup[FieldOrigin FieldReverse RawCommand:^FN1]", "FieldOrigin", "FieldData:Name"},
		},
		{
			name: "field block with nothing to draw is one field group",
			src:  "^XA^FO0,0^FB20,1^FN1^FS^FO0,60^FDName^FS^XZ",
			want: []string{"FieldGroup[FieldOrigin FieldBlock RawCommand:^FN1]", "FieldOrigin", "FieldData:Name"},
		},
		{
			name: "text block with nothing to draw is one field group",
			src:  "^XA^FO0,0^TBN,20,20^FN1^FS^FO0,60^FDName^FS^XZ",
			want: []string{"FieldGroup[FieldOrigin TextBlock RawCommand:^FN1]", "FieldOrigin", "FieldData:Name"},
		},
		{
			name: "a barcode command at the end of the input is kept as its command",
			src:  "^XA^FO0,0^BCN,50",
			want: []string{"FieldGroup[FieldOrigin RawCommand:^BCN,50,Y,N,N,N]"},
		},
		{
			name: "MaxiCode with no field data is kept as its command",
			src:  "^XA^FO0,0^BD2^FS^FO0,60^FDName^FS^XZ",
			want: []string{"FieldGroup[FieldOrigin RawCommand:^BD2,1,1]", "FieldOrigin", "FieldData:Name"},
		},
		{
			name: "a field of a lone ^FH keeps it",
			src:  "^XA^FH^FS^FO0,60^FDName^FS^XZ",
			want: []string{"FieldGroup[RawCommand:^FH]", "FieldOrigin", "FieldData:Name"},
		},
		{
			name: "a ^FH before a command that opens no field is kept",
			src:  "^XA^FH^CF0,30^FS^FO0,60^FDx^FS^XZ",
			want: []string{"FieldGroup[RawCommand:^FH ChangeFont]", "FieldOrigin", "FieldData:x"},
		},
		{
			name: "a ^FH after the field data is kept",
			src:  "^XA^FO0,0^FDa^FH^FS^XZ",
			want: []string{"FieldGroup[FieldOrigin FieldData:a RawCommand:^FH]"},
		},
		{
			name: "each ^FH before the field data is used up by it",
			src:  "^XA^FO0,0^FH_^FH#^FDa#41^FS^XZ",
			want: []string{"FieldOrigin", "FieldData:aA"},
		},
		{
			name: "a ^FH keeps an indicator that is the delimiter in force",
			src:  "^XA^CD_^FH_^FS^XZ",
			want: []string{"FieldGroup[RawCommand:^FH_]"},
		},
		{
			name: "a field of a graphic with no data keeps it",
			src:  "^XA^GFA,0,0,1,^FS^XZ",
			want: []string{"FieldGroup[RawCommand:^GFA,0,0,1,]"},
		},
		{
			name: "a binary graphic that counts no bytes is kept",
			src:  "^XA^GFB,0,0,1,^FS^XZ",
			want: []string{"FieldGroup[RawCommand:^GFB,0,0,1,]"},
		},
		{
			name: "a graphic in a format that is none of A, B and C is kept",
			src:  "^XA^GFX,1,1,1,FF^FS^XZ",
			want: []string{"FieldGroup[RawCommand:^GFX,1,1,1,FF]"},
		},
		{
			name: "a binary graphic cut off before its data adds no command",
			src:  "^XA^GFB,5,5,1,",
			want: []string{},
		},
		{
			name: "a caret at the end of a command is left out",
			src:  "^XA^CC!!FO0,0!FN1^!FDa!FS!XZ",
			want: []string{"FieldOrigin", "RawCommand:^FN1", "FieldData:a"},
		},
		{
			name: "a caret that a ^CC made text is written as a space",
			src:  "^XA^CC!!FO0,0!FN1^FS!FDa!FS!XZ",
			want: []string{"FieldOrigin", "RawCommand:^FN1 FS", "FieldData:a"},
		},
		{
			name: "a font after the field data stays in its field",
			src:  "^XA^FO0,0^FDa^A0N,50^FS^FO0,80^FDb^FS^XZ",
			want: []string{"FieldOrigin", "ScalableFont", "FieldData:a", "FieldOrigin", "FieldData:b"},
		},
		{
			name: "SI ends a field that goes on after its data",
			src:  "^XA^FO0,0^FDa^FR\x0f^XZ",
			want: []string{"FieldOrigin", "FieldReverse", "FieldData:a"},
		},
		{
			name: "a field with only an origin",
			src:  "^XA^FO0,0^FS^XZ",
			want: []string{"FieldGroup[FieldOrigin]"},
		},
		{
			name: "a field with no ^FS ends with its block",
			src:  "^XA^FO0,0^FDa^A0N,50^XZ",
			want: []string{"FieldOrigin", "ScalableFont", "FieldData:a"},
		},
		{
			name: "a comment between fields opens no field",
			src:  "^XA^FO0,0^FDa^FS^FX note^FS^XZ",
			want: []string{"FieldOrigin", "FieldData:a", "Comment"},
		},
		{
			name: "a field of a command the parser does not read stays a field",
			src:  "^XA^FO0,0^FDa^FS^FN1^FS^XZ",
			want: []string{"FieldOrigin", "FieldData:a", "FieldGroup[RawCommand:^FN1]"},
		},
		{
			name: "a barcode command with no ^FD is kept as its command",
			src:  "^XA^FO0,0^BCN,50^FS^XZ",
			want: []string{"FieldGroup[FieldOrigin RawCommand:^BCN,50,Y,N,N,N]"},
		},
		{
			name: "a field that draws nothing after a field that draws",
			src:  "^XA^FO0,0^FDa^FS^FO0,60^FN1^FS^XZ",
			want: []string{"FieldOrigin", "FieldData:a", "FieldGroup[FieldOrigin RawCommand:^FN1]"},
		},
		{
			name: "a comment between those fields stays between them",
			src:  "^XA^FO0,0^FDa^FS^FX note^FO0,60^FN1^FS^XZ",
			want: []string{"FieldOrigin", "FieldData:a", "Comment", "FieldGroup[FieldOrigin RawCommand:^FN1]"},
		},
		{
			name: "two field groups in a row",
			src:  "^XA^FO0,0^FR^FS^FO0,60^FN1^FS^XZ",
			want: []string{"FieldGroup[FieldOrigin FieldReverse]", "FieldGroup[FieldOrigin RawCommand:^FN1]"},
		},
		{
			name: "a barcode followed by a box in a field with no field data: the box prints",
			src:  "^XA^FO0,0^BCN,50^GB1,1,1^FS^FO0,60^FDx^FS^XZ",
			want: []string{"FieldGroup[FieldOrigin RawCommand:^BCN,50,Y,N,N,N GraphicBox]", "FieldOrigin", "FieldData:x"},
		},
		{
			name: "a barcode, a box and data: the box prints as a line",
			src:  "^XA^FO0,0^BCN,50^GB1,1,1^FDx^FS^XZ",
			want: []string{"FieldGroup[FieldOrigin RawCommand:^BCN,50,Y,N,N,N RawCommand:^FDx GraphicBox]"},
		},
		{
			name: "a box and text in one field: the box prints",
			src:  "^XA^FO0,0^GB10,10,1^FO20,20^FDa^FS^FO0,60^FDb^FS^XZ",
			want: []string{"FieldGroup[FieldOrigin FieldOrigin RawCommand:^FDa GraphicBox]", "FieldOrigin", "FieldData:b"},
		},
		{
			name: "an RFID command is a field setting",
			src:  "^XA^FO0,0^RFW,H^FD1234^FS^XZ",
			want: []string{"FieldOrigin", "RFID:W,H", "FieldData:1234"},
		},
		{
			name: "a field command the parser does not read keeps its text, with commas",
			src:  "^XA^CD;^FO0;0^XGR:LOGO.GRF;1;1 ^FS^XZ",
			want: []string{"FieldGroup[FieldOrigin RawCommand:^XGR:LOGO.GRF,1,1]"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := commandKinds(mustParse(t, tt.src).Commands()); !slices.Equal(got, tt.want) {
				t.Errorf("commands %q, want %q", got, tt.want)
			}
		})
	}
}

func TestGraphicFieldDataIsBounded(t *testing.T) {
	var zeros bytes.Buffer
	zw := zlib.NewWriter(&zeros)
	if _, err := zw.Write(make([]byte, 3*maxGraphicFieldBytes)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		src  string
	}{
		{name: "bytes per row", src: "^XA^GF,,,080000000000,000;0000}0000!"},
		{name: "bytes per row past int", src: "^XA^GFA,,,9000000000000000000,00!^FS^XZ"},
		{name: "repeated rows", src: "^XA^GFA,,,1000," + strings.Repeat("z", 200) + ":^FS^XZ"},
		// The count is 2,147,484,000, past the largest 32-bit int.
		{name: "repeated digit", src: "^XA^GFA,,,1000," + strings.Repeat("z", 5_368_710) + "F^FS^XZ"},
		{name: "zlib", src: "^XA^GFA,,,1000,:Z64:" + base64.StdEncoding.EncodeToString(zeros.Bytes()) + ":0000^FS^XZ"},
		{name: "base64", src: "^XA^GFA,,,1000,:B64:" + base64.StdEncoding.EncodeToString(make([]byte, maxGraphicFieldBytes+1)) + ":0000^FS^XZ"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			label := mustParse(t, tt.src)
			if got := label.ZPL(); got != tt.src {
				t.Errorf("ZPL is not the source")
			}
			var graphic *GraphicField
			for _, cmd := range label.Commands() {
				if gf, ok := cmd.(*GraphicField); ok {
					graphic = gf
				}
			}
			if graphic == nil {
				t.Fatal("no graphic field")
			}
			if len(graphic.Data) != 2*maxGraphicFieldBytes {
				t.Errorf("graphic holds %d hex digits, want it cut at %d", len(graphic.Data), 2*maxGraphicFieldBytes)
			}
		})
	}
}

func TestSplitSourceCommands(t *testing.T) {
	bang := commandCharacters{caret: '!', tilde: '~', delimiter: ','}
	semicolon := commandCharacters{caret: '^', tilde: '~', delimiter: ';'}
	// inForce writes the caret and the tilde, and then the delimiter when it
	// is not a comma: "^~" and "^~;".
	inForce := func(characters commandCharacters) string {
		if characters.delimiter == ',' {
			return fmt.Sprintf("%c%c", characters.caret, characters.tilde)
		}
		return fmt.Sprintf("%c%c%c", characters.caret, characters.tilde, characters.delimiter)
	}
	tests := []struct {
		name       string
		characters commandCharacters // in force where src starts; the default ones when not set
		src        string
		want       []string // each command after the characters it was read with, then the characters in force where src ends
	}{
		{
			name: "binary graphic data ends by its count",
			src:  "^FO0,0^GFB,4,4,1,A^~B^FS",
			want: []string{`^~ FO "0,0"`, `^~ GF "B,4,4,1,A^~B"`, `^~ FS ""`, `^~`},
		},
		{
			name: "compressed binary graphic data ends by its count",
			src:  "^FO0,0^GFC,4,8,1,A^~B^FS",
			want: []string{`^~ FO "0,0"`, `^~ GF "C,4,8,1,A^~B"`, `^~ FS ""`, `^~`},
		},
		{
			name: "a tilde in field data is data",
			src:  "^FD~10^FS^FVa~b^FS",
			want: []string{`^~ FD "~10"`, `^~ FS ""`, `^~ FV "a~b"`, `^~ FS ""`, `^~`},
		},
		{
			name: "a tilde ends a comment",
			src:  "junk^FX 50~60 lb^FO0,0",
			want: []string{`^~ FX " 50"`, `^~ ~60 " lb"`, `^~ FO "0,0"`, `^~`},
		},
		{
			name: "a ^FH applies to the next data command of its field",
			src:  "^FH^BY2^FD_41^FD_42^FS^FH#^FS^FD#41^FS",
			want: []string{`^~ FH ""`, `^~ BY "2"`, `^~ FD "_41" hex _`, `^~ FD "_42"`, `^~ FS ""`, `^~ FH "#"`, `^~ FS ""`, `^~ FD "#41"`, `^~ FS ""`, `^~`},
		},
		{
			name: "DataMatrix escape parameter",
			src:  "^BXN,3,200,,,,~^FD1^FS",
			want: []string{`^~ BX "N,3,200,,,,~"`, `^~ FD "1"`, `^~ FS ""`, `^~`},
		},
		{
			name: "^CC changes the caret",
			src:  "^CC!!FO1,2!FDa^b!FS",
			want: []string{`^~ CC "!"`, `!~ FO "1,2"`, `!~ FD "a^b"`, `!~ FS ""`, `!~`},
		},
		{
			name: "~CC changes the caret",
			src:  "~CC!!XZ",
			want: []string{`^~ ~CC "!"`, `!~ XZ ""`, `!~`},
		},
		{
			name: "^CT changes the tilde",
			src:  "^CT+^FDa~b^FS+HI~HS^XZ",
			want: []string{`^~ CT "+"`, `^+ FD "a~b"`, `^+ FS ""`, `^+ ~HI "~HS"`, `^+ XZ ""`, `^+`},
		},
		{
			name: "~CT changes the tilde",
			src:  "~CT++HI",
			want: []string{`^~ ~CT "+"`, `^+ ~HI ""`, `^+`},
		},
		{
			name: "lower case",
			src:  "^cc!!xz",
			want: []string{`^~ CC "!"`, `!~ XZ ""`, `!~`},
		},
		{
			name: "a line break is not the new prefix",
			src:  "^CC\r\n!!XZ",
			want: []string{`^~ CC "\r\n!"`, `!~ XZ ""`, `!~`},
		},
		{
			name: "no character to take",
			src:  "^XA^CC",
			want: []string{`^~ XA ""`, `^~ CC ""`, `^~`},
		},
		{
			name: "only a line break to take",
			src:  "^CT\n",
			want: []string{`^~ CT "\n"`, `^~`},
		},
		{
			name: "characters set to what they are",
			src:  "~CT~~CD,~CC^~CT~^XA",
			want: []string{`^~ ~CT "~"`, `^~ ~CD ","`, `^~ ~CC "^"`, `^~ ~CT "~"`, `^~ XA ""`, `^~`},
		},
		{
			name: "the caret wins when one character is both",
			src:  "^CT^^XA^FDa^FS",
			want: []string{`^~ CT "^"`, `^^ XA ""`, `^^ FD "a"`, `^^ FS ""`, `^^`},
		},
		{
			name:       "binary graphic data under a new caret",
			characters: bang,
			src:        "!GFB,2,2,1,!^!FS",
			want:       []string{`!~ GF "B,2,2,1,!^"`, `!~ FS ""`, `!~`},
		},
		{
			name:       "a graphic count ends at the caret in force",
			characters: bang,
			src:        "!GFB,2!FS",
			want:       []string{`!~ GF "B,2!FS"`, `!~`},
		},
		{
			name:       "a line break that is binary data, under a new caret",
			characters: bang,
			src:        "!GFB,2,2,1,\nA!FS",
			want:       []string{`!~ GF "B,2,2,1,\nA"`, `!~ FS ""`, `!~`},
		},
		{
			name:       "DataMatrix escape parameter under a new tilde",
			characters: commandCharacters{caret: '^', tilde: '+', delimiter: ','},
			src:        "^BXN,3,200,,,,+^FD1^FS+HI",
			want:       []string{`^+ BX "N,3,200,,,,+"`, `^+ FD "1"`, `^+ FS ""`, `^+ ~HI ""`, `^+`},
		},
		{
			name: "^CD changes the delimiter",
			src:  "^CD;^FO1;2^FDa,b;c^FS",
			want: []string{`^~ CD ";"`, `^~; FO "1;2"`, `^~; FD "a,b;c"`, `^~; FS ""`, `^~;`},
		},
		{
			name: "~CD changes the delimiter",
			src:  "~CD;^FO1;2",
			want: []string{`^~ ~CD ";"`, `^~; FO "1;2"`, `^~;`},
		},
		{
			name: "a line break is not the new delimiter",
			src:  "^CD\r\n;^FO1;2",
			want: []string{`^~ CD "\r\n;"`, `^~; FO "1;2"`, `^~;`},
		},
		{
			name: "no delimiter to take",
			src:  "^CD;^XA^CD",
			want: []string{`^~ CD ";"`, `^~; XA ""`, `^~; CD ""`, `^~;`},
		},
		{
			name: "a letter that is the delimiter is part of the code after ^A",
			src:  "^CDx^Ax30x25^FDa",
			want: []string{`^~ CD "x"`, `^~x AX "30x25"`, `^~x FD "a"`, `^~x`},
		},
		{
			name: "the delimiter set back",
			src:  "^CD;^FO1;2^CD,^FO3,4",
			want: []string{`^~ CD ";"`, `^~; FO "1;2"`, `^~; CD ","`, `^~ FO "3,4"`, `^~`},
		},
		{
			name: "a prefix wins when the delimiter is the same character",
			src:  "^CD^^FO1^2",
			want: []string{`^~ CD "^"`, `^~^ FO "1"`, `^~^ 2 ""`, `^~^`},
		},
		{
			name:       "DataMatrix escape parameter after six of the delimiter in force",
			characters: semicolon,
			src:        "^BXN;3;200;;;;~^FD1^FS",
			want:       []string{`^~; BX "N;3;200;;;;~"`, `^~; FD "1"`, `^~; FS ""`, `^~;`},
		},
		{
			name:       "six commas are not six delimiters",
			characters: semicolon,
			src:        "^BXN,3,200,,,,~HI^FD1^FS",
			want:       []string{`^~; BX "N,3,200,,,,"`, `^~; ~HI ""`, `^~; FD "1"`, `^~; FS ""`, `^~;`},
		},
		{
			name:       "binary graphic data ends by its count under a new delimiter",
			characters: semicolon,
			src:        "^GFB;4;4;1;A^~B^FS",
			want:       []string{`^~; GF "B;4;4;1;A^~B"`, `^~; FS ""`, `^~;`},
		},
		{
			name:       "a comma ends no graphic count under a new delimiter",
			characters: semicolon,
			src:        "^GFB,4,4,1,A^~B^FS",
			want:       []string{`^~; GF "B,4,4,1,A"`, `^~;  ""`, `^~; ~B ""`, `^~; FS ""`, `^~;`},
		},
		{
			name:       "compressed binary graphic data ends by its count under a new delimiter",
			characters: semicolon,
			src:        "^GFC;4;8;1;A^~B^FS",
			want:       []string{`^~; GF "C;4;8;1;A^~B"`, `^~; FS ""`, `^~;`},
		},
		{
			name:       "a prefix wins in a graphic header when the delimiter is the same character",
			characters: commandCharacters{caret: '^', tilde: '~', delimiter: '^'},
			src:        "^GFB^2^2^1^AB^FS",
			want:       []string{`^~^ GF "B"`, `^~^ 2 ""`, `^~^ 2 ""`, `^~^ 1 ""`, `^~^ AB ""`, `^~^ FS ""`, `^~^`},
		},
		{
			name: "the @ of a font file command is part of its code",
			src:  "^A@N,30,30,E:F.TTF^FDa",
			want: []string{`^~ A@ "N,30,30,E:F.TTF"`, `^~ FD "a"`, `^~`},
		},
		{
			name:       "the @ of a font file command is no delimiter",
			characters: commandCharacters{caret: '^', tilde: '~', delimiter: '@'},
			src:        "^A@N@30@25^FDa",
			want:       []string{`^~@ A@ "N@30@25"`, `^~@ FD "a"`, `^~@`},
		},
		{
			name:       "an @ that is the caret starts the next command after ^A",
			characters: commandCharacters{caret: '@', tilde: '~', delimiter: ','},
			src:        "@A@FDa",
			want:       []string{`@~ A ""`, `@~ FD "a"`, `@~`},
		},
		{
			name:       "an @ that is the tilde starts the next command after ^A",
			characters: commandCharacters{caret: '^', tilde: '@', delimiter: ','},
			src:        "^A@HI",
			want:       []string{`^@ A ""`, `^@ ~HI ""`, `^@`},
		},
		{
			name: "the tilde wins when the delimiter is the same character",
			src:  "^CD~^FO1~2",
			want: []string{`^~ CD "~"`, `^~~ FO "1"`, `^~~ ~2 ""`, `^~~`},
		},
		{
			name: "a line break before the DataMatrix escape parameter",
			src:  "^BXN,3,200,,,,\n~,2^FD1",
			want: []string{`^~ BX "N,3,200,,,,\n~,2"`, `^~ FD "1"`, `^~`},
		},
		{
			name: "STX, SI and ETX are ^XA, ^FS and ^XZ",
			src:  "\x02^FO0,0^FDA\x0f\x03",
			want: []string{`^~ XA ""`, `^~ FO "0,0"`, `^~ FD "A"`, `^~ FS ""`, `^~ XZ ""`, `^~`},
		},
		{
			name: "field data ends at STX, ETX and SI, and a tilde in it stays data",
			src:  "^FDa~b\x0fc^FDd\x02^FDe\x03",
			want: []string{`^~ FD "a~b"`, `^~ FS "c"`, `^~ FD "d"`, `^~ XA ""`, `^~ FD "e"`, `^~ XZ ""`, `^~`},
		},
		{
			name: "a compressed graphic's counted data holds STX, ETX and SI",
			src:  "^GFC,5,8,1,\x02\x03\x0f^~\x0f",
			want: []string{`^~ GF "C,5,8,1,\x02\x03\x0f^~"`, `^~ FS ""`, `^~`},
		},
		{
			name: "^CT takes ETX as the tilde, and ETX is still ^XZ",
			src:  "^CT\x03^FDa\x03",
			want: []string{"^~ CT \"\\x03\"", "^\x03 FD \"a\"", "^\x03 XZ \"\"", "^\x03"},
		},
		{
			name: "^CD takes SI as the delimiter, and SI is still ^FS",
			src:  "^CD\x0f^FO1\x0f2",
			want: []string{"^~ CD \"\\x0f\"", "^~\x0f FO \"1\"", "^~\x0f FS \"2\"", "^~\x0f"},
		},
		{
			name: "STX, ETX and SI still start commands after ^CC",
			src:  "^CC!!FDa\x0f\x03",
			want: []string{`^~ CC "!"`, `!~ FD "a"`, `!~ FS ""`, `!~ XZ ""`, `!~`},
		},
		{
			name: "^CC takes SI as the caret, and the next SI is still ^FS",
			src:  "^CC\x0f\x0fFDa",
			want: []string{"^~ CC \"\\x0f\"", "\x0f~ FS \"FDa\"", "\x0f~"},
		},
		{
			name: "SI after six delimiters of ^BX ends the field",
			src:  "^BXN,3,200,,,,\x0f",
			want: []string{`^~ BX "N,3,200,,,,"`, `^~ FS ""`, `^~`},
		},
		{
			name: "an ^FX comment ends at SI",
			src:  "^FX note\x0f^FS",
			want: []string{`^~ FX " note"`, `^~ FS ""`, `^~ FS ""`, `^~`},
		},
		{
			name: "a raw SI after ^FH ends the field, and a hex escape stays data",
			src:  "^FH^FDa_0Fb\x0f",
			want: []string{`^~ FH ""`, `^~ FD "a_0Fb" hex _`, `^~ FS ""`, `^~`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.characters == (commandCharacters{}) {
				tt.characters = defaultCharacters
			}
			commands, characters := splitSourceCommands(tt.src, tt.characters)
			got := make([]string, 0, len(commands)+1)
			// Each command starts where the one before it ends, and the last
			// one ends with the input.
			end := len(tt.src)
			if len(commands) > 0 {
				end = commands[0].start
			}
			for _, cmd := range commands {
				read := fmt.Sprintf("%s %s %q", inForce(cmd.characters), cmd.code, cmd.text)
				if cmd.hexIndicator != 0 {
					read += fmt.Sprintf(" hex %c", cmd.hexIndicator)
				}
				got = append(got, read)
				// A one-byte command has no code letters after its byte.
				written := strings.TrimPrefix(cmd.code, "~") + cmd.text
				if oneByteCode(tt.src[cmd.start]) != "" {
					written = cmd.text
				}
				if cmd.start != end || !strings.EqualFold(tt.src[cmd.start+1:cmd.end], written) {
					t.Errorf("command %s spans %d to %d, %q, after a command that ends at %d", cmd.code, cmd.start, cmd.end, tt.src[cmd.start:cmd.end], end)
				}
				end = cmd.end
			}
			got = append(got, inForce(characters))
			if !slices.Equal(got, tt.want) || end != len(tt.src) {
				t.Errorf("commands end at %d of %d\n got %q\nwant %q", end, len(tt.src), got, tt.want)
			}
		})
	}
}

// STX, ETX and SI are the one-byte forms of ^XA, ^XZ and ^FS. A label that
// uses them reads as the same commands and fields as its twin written with
// carets, and writes its own bytes back.
func TestParseOneByteCommands(t *testing.T) {
	twin := mustParse(t, "^XA^FO20,20^A0N,40^FDFirst^FS^FO20,80^GB200,60,60^FS^FO20,150^A0N,40^FDLast^FS^XZ")
	// fields returns what Fields says of each field but its text, which the
	// one-byte forms change, and where it is.
	fields := func(label *Label) []Field {
		got := spanlessFields(t, label)
		for i := range got {
			got[i].ZPL = ""
		}
		return got
	}
	want := fields(twin)
	if len(want) != 3 || want[0].Data != "First" || want[1].Kind != FieldGraphic || want[2].Data != "Last" {
		t.Fatalf("the twin reads as %#v", want)
	}

	tests := []struct {
		name string
		src  string
	}{
		{name: "SI", src: "^XA^FO20,20^A0N,40^FDFirst\x0f^FO20,80^GB200,60,60\x0f^FO20,150^A0N,40^FDLast\x0f^XZ"},
		{name: "STX and ETX", src: "\x02^FO20,20^A0N,40^FDFirst^FS^FO20,80^GB200,60,60^FS^FO20,150^A0N,40^FDLast^FS\x03"},
		{name: "all three", src: "\x02^FO20,20^A0N,40^FDFirst\x0f^FO20,80^GB200,60,60^FS^FO20,150^A0N,40^FDLast\x0f\x03"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			labels := mustParseAll(t, tt.src)
			if len(labels) != 1 {
				t.Fatalf("ParseAll reads %d labels", len(labels))
			}
			for _, label := range []*Label{labels[0], mustParse(t, tt.src)} {
				if label.ZPL() != tt.src {
					t.Fatalf("ZPL\n got %q\nwant %q", label.ZPL(), tt.src)
				}
				if !reflect.DeepEqual(label.Commands(), twin.Commands()) {
					t.Fatalf("commands\n got %q\nwant %q", label.generatedZPL(), twin.generatedZPL())
				}
				if got := fields(label); !slices.Equal(got, want) {
					t.Fatalf("fields\n got %#v\nwant %#v", got, want)
				}
			}
		})
	}

	// ETX and STX split two labels as ^XZ and ^XA do.
	labels := mustParseAll(t, "\x02^FO0,0^FDA\x0f\x03\n\x02^FO0,0^FDB\x0f\x03")
	if len(labels) != 2 || labels[0].ZPL() != "\x02^FO0,0^FDA\x0f\x03\n" || labels[1].Fields()[0].Data != "B" {
		t.Fatalf("ParseAll reads %d labels", len(labels))
	}
}

// A label that changes its prefixes builds the commands its twin builds with
// ^ and ~.
func TestParsePrefixChange(t *testing.T) {
	tests := []struct {
		name string
		src  string
		twin string
	}{
		{
			name: "caret",
			src:  "^XA^CC!!FO10,20!A0N,30,30!FDHello!FS!XZ",
			twin: "^XA^FO10,20^A0N,30,30^FDHello^FS^XZ",
		},
		{
			name: "caret by the control form",
			src:  "^XA~CC!!FO10,20!FDHello!FS!XZ",
			twin: "^XA^FO10,20^FDHello^FS^XZ",
		},
		{
			name: "tilde",
			src:  "^XA^CT+^FO10,20^FDa~b^FS+HI^XZ",
			twin: "^XA^FO10,20^FDa~b^FS^XZ",
		},
		{
			name: "caret set back",
			src:  "^XA^CC!!FO1,1!FDa!FS!CC^^FO2,2^FDb^FS^XZ",
			twin: "^XA^FO1,1^FDa^FS^FO2,2^FDb^FS^XZ",
		},
		{
			name: "before the label",
			src:  "^CC!!XA!FO1,1!FDa!FS!XZ",
			twin: "^XA^FO1,1^FDa^FS^XZ",
		},
		{
			name: "binary graphic",
			src:  "^XA^CC!!FO0,0!GFB,2,2,1,!^!FS!XZ",
			twin: "^XA^FO0,0^GFB,2,2,1,!^^FS^XZ",
		},
		{
			name: "DataMatrix escape parameter",
			src:  "^XA^CT+^FO0,0^BXN,3,200,,,,+^FD123^FS^XZ",
			twin: "^XA^FO0,0^BXN,3,200,,,,+^FD123^FS^XZ",
		},
		{
			name: "characters set to what they are first",
			src:  "~CT~~CD,~CC^~CT~\r\n^XA^FO1,1^FDa^FS^XZ",
			twin: "^XA^FO1,1^FDa^FS^XZ",
		},
		{
			name: "the same prologue with no prefix on its first command",
			src:  "CT~~CD,~CC^~CT~\r\n^XA^FO1,1^FDa^FS^XZ",
			twin: "^XA^FO1,1^FDa^FS^XZ",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, want := mustParse(t, tt.src).generatedZPL(), mustParse(t, tt.twin).generatedZPL(); got != want {
				t.Errorf("generated\n got %q\nwant %q", got, want)
			}
		})
	}
}

// A label that changes its delimiter builds the commands its twin builds with
// commas.
func TestParseDelimiterChange(t *testing.T) {
	everyCommand := "^XA^CD;^PW400^LL600^LH10;20^PQ2;0;0;N^POI^CI27;1;2^CF0;40;20^FWR;1" +
		"^FO10;20;1^A0N;30;25^FB200;2;3;C;4^FDa^FS" +
		"^FT30;40;0^AAR;18;10^TBI;100;50^FDb^FS" +
		"^BY3;2.5;80^FO0;0^BCR;100;N;Y;Y;A^FD12^FS" +
		"^FO0;0^BQN;2;5^FDHA,q^FS" +
		"^FO0;0^BXI;4;200;10;10;6;_;2^FDd^FS" +
		"^FO0;0^B7B;5;2;4;10;Y^FDp^FS" +
		"^FO0;0^BOR;3;Y;23;Y;2;id^FDz^FS" +
		"^FO0;0^BD4;2;3^FDm^FS" +
		"^FO0;0^GB30;40;5;W;2^FS" +
		"^FO0;0^GC50;3;W^FS" +
		"^FO0;0^GD10;20;3;W;L^FS" +
		"^FO0;0^GE30;40;5;W^FS" +
		"^FO0;0^GFA;2;2;1;FF00^FS^XZ"
	tests := []struct {
		name string
		src  string
		twin string
	}{
		{
			name: "delimiter",
			src:  "^XA^CD;^FO10;20^GB30;40;5^FS^XZ",
			twin: "^XA^FO10,20^GB30,40,5^FS^XZ",
		},
		{
			name: "delimiter by the control form",
			src:  "^XA~CD;^FO10;20^FDHello^FS^XZ",
			twin: "^XA^FO10,20^FDHello^FS^XZ",
		},
		{
			name: "lower case",
			src:  "^XA^cd;^fo1;2^fda^fs^xz",
			twin: "^XA^FO1,2^FDa^FS^XZ",
		},
		{
			name: "delimiter set back",
			src:  "^XA^CD;^FO1;1^FDa^FS^CD,^FO2,2^FDb^FS^XZ",
			twin: "^XA^FO1,1^FDa^FS^FO2,2^FDb^FS^XZ",
		},
		{
			name: "before the label",
			src:  "^CD;^XA^FO1;1^FDa^FS^XZ",
			twin: "^XA^FO1,1^FDa^FS^XZ",
		},
		{
			name: "in a block that prints nothing",
			src:  "^XA^CD;^XZ^XA^FO1;2^FDa^FS^XZ",
			twin: "^XA^FO1,2^FDa^FS^XZ",
		},
		{
			name: "a ^A with no font letter where @ is the caret",
			src:  "^XA^CD;^CC@@FO10;20@A@FDhello@FS@XZ",
			twin: "^XA^FO10,20^A^FDhello^FS^XZ",
		},
		{
			name: "a line break before the delimiter",
			src:  "^XA^CD\r\n;^FO1;2^FDa^FS^XZ",
			twin: "^XA^FO1,2^FDa^FS^XZ",
		},
		{
			name: "a comma separates nothing after the change",
			src:  "^XA^CD;^FO10,20^FDa^FS^XZ",
			twin: "^XA^FO^FDa^FS^XZ",
		},
		{
			name: "field data keeps its commas and the delimiter",
			src:  "^XA^CD;^FO1;1^FDa,b;c^FS^XZ",
			twin: "^XA^FO1,1^FDa,b;c^FS^XZ",
		},
		{
			name: "the switches of a QR code end with a comma",
			src:  "^XA^CD;^FO1;1^BQN;2;5^FDHA,x;y^FS^XZ",
			twin: "^XA^FO1,1^BQN,2,5^FDHA,x;y^FS^XZ",
		},
		{
			name: "a comma in ASCII graphic data fills its row",
			src:  "^XA^CD;^FO0;0^GFA;4;4;2;F,F,^FS^XZ",
			twin: "^XA^FO0,0^GFA,4,4,2,F,F,^FS^XZ",
		},
		{
			name: "the delimiter in ASCII graphic data fills no row",
			src:  "^XA^CD;^FO0;0^GFA;2;2;1;F;F;^FS^XZ",
			twin: "^XA^FO0,0^GFA,2,2,1,FF^FS^XZ",
		},
		{
			name: "binary graphic data keeps its bytes",
			src:  "^XA^CD;^FO0;0^GFB;2;2;1;,;^FS^XZ",
			twin: "^XA^FO0,0^GFB,2,2,1,,;^FS^XZ",
		},
		{
			name: "DataMatrix escape parameter",
			src:  "^XA^CD;^FO0;0^BXN;3;200;;;;~^FD123^FS^XZ",
			twin: "^XA^FO0,0^BXN,3,200,,,,~^FD123^FS^XZ",
		},
		{
			name: "a delimiter that is a space",
			src:  "^XA^CD ^FO10 20^A0N 30 30^FDa^FS^XZ",
			twin: "^XA^FO10,20^A0N,30,30^FDa^FS^XZ",
		},
		{
			name: "a delimiter outside ASCII",
			src:  "^XA^CD\xe9^FO10\xe920^FDa^FS^XZ",
			twin: "^XA^FO10,20^FDa^FS^XZ",
		},
		{
			name: "every command that takes parameters",
			src:  everyCommand,
			twin: strings.ReplaceAll(everyCommand, ";", ","),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, want := mustParse(t, tt.src).generatedZPL(), mustParse(t, tt.twin).generatedZPL(); got != want {
				t.Errorf("generated\n got %q\nwant %q", got, want)
			}
		})
	}
}

func TestParseAllPrefixChangeLasts(t *testing.T) {
	src := "^XA^CC!!FO0,0!FDA!FS!XZ\n!XA!FO0,0!FDB!FS!XZ"
	labels := mustParseAll(t, src)
	if len(labels) != 2 {
		t.Fatalf("labels: %d", len(labels))
	}
	if got := labels[0].ZPL() + labels[1].ZPL(); got != src {
		t.Fatalf("joined %q", got)
	}
	second := labels[1]
	if second.ZPL() != "!XA!FO0,0!FDB!FS!XZ" || second.Fields()[0].Data != "B" {
		t.Fatalf("second label %q, fields %#v", second.ZPL(), second.Fields())
	}

	// Each edit reads the second label's part with the caret the first one set.
	if err := second.SetFieldData(0, "C"); err != nil {
		t.Fatal(err)
	}
	if second.ZPL() != "!XA!FO0,0!FDC!FS!XZ" || second.Fields()[0].Data != "C" {
		t.Fatalf("after SetFieldData %q, fields %#v", second.ZPL(), second.Fields())
	}
	if err := second.InsertField(1, NewFieldOrigin(5, 5), NewFieldData("N")); err != nil {
		t.Fatal(err)
	}
	if got := second.ZPL(); got != "!XA!FO0,0!FDC!FS!FO5,5!FDN!FS!XZ" {
		t.Fatalf("after InsertField %q", got)
	}
	if err := second.DeleteField(0); err != nil {
		t.Fatal(err)
	}
	fields := second.Fields()
	if second.ZPL() != "!XA!FO5,5!FDN!FS!XZ" || len(fields) != 1 || fields[0].Data != "N" {
		t.Fatalf("after DeleteField %q, fields %#v", second.ZPL(), fields)
	}
}

func TestParseAllDelimiterChangeLasts(t *testing.T) {
	src := "^XA^CD;^FO1;2^FDA^FS^XZ\n^XA^FO3;4^FDB^FS^XZ"
	labels := mustParseAll(t, src)
	if len(labels) != 2 {
		t.Fatalf("labels: %d", len(labels))
	}
	if got := labels[0].ZPL() + labels[1].ZPL(); got != src {
		t.Fatalf("joined %q", got)
	}
	second := labels[1]
	fields := second.Fields()
	if second.ZPL() != "^XA^FO3;4^FDB^FS^XZ" || fields[0].X != 3 || fields[0].Y != 4 || fields[0].Data != "B" {
		t.Fatalf("second label %q, fields %#v", second.ZPL(), fields)
	}

	// Each edit reads the second label's part with the delimiter the first one set.
	if err := second.SetFieldData(0, "C;D,E"); err != nil {
		t.Fatal(err)
	}
	fields = second.Fields()
	if second.ZPL() != "^XA^FO3;4^FDC;D,E^FS^XZ" || fields[0].X != 3 || fields[0].Y != 4 || fields[0].Data != "C;D,E" {
		t.Fatalf("after SetFieldData %q, fields %#v", second.ZPL(), fields)
	}
	if err := second.InsertField(1, NewFieldOrigin(5, 6), NewGraphicBox(7, 8, 1)); err != nil {
		t.Fatal(err)
	}
	if got := second.ZPL(); got != "^XA^FO3;4^FDC;D,E^FS^FO5;6^GB7;8;1;B;0^FS^XZ" {
		t.Fatalf("after InsertField %q", got)
	}
	if err := second.DeleteField(0); err != nil {
		t.Fatal(err)
	}
	fields = second.Fields()
	if second.ZPL() != "^XA^FO5;6^GB7;8;1;B;0^FS^XZ" || len(fields) != 1 || fields[0].X != 5 || fields[0].Y != 6 || fields[0].Kind != FieldGraphic {
		t.Fatalf("after DeleteField %q, fields %#v", second.ZPL(), fields)
	}
}

func FuzzParseRoundTrip(f *testing.F) {
	for _, src := range roundTripInputs() {
		f.Add(src)
	}
	for _, label := range fixtureLabels(f) {
		f.Add(label.zpl)
	}
	f.Fuzz(checkRoundTrip)
}

func roundTripInputs() []string {
	payload := []byte{'A', '^', '~', 0x02, 0x03, 0x0f, 'B'}
	var gfb strings.Builder
	fmt.Fprintf(&gfb, "^XA^GFB,%d,%d,1,", len(payload), len(payload))
	gfb.Write(payload)
	gfb.WriteString("^FS^XZ")
	// A built label with every shape, one of them reversed.
	shapes := NewLabel().
		Box(10, 10, 50, 50, 50).
		ReverseField().Circle(20, 20, 20, 2).
		Add(NewFieldOrigin(30, 30)).Add(NewGraphicDiagonalLine(10, 10, 2)).
		Add(NewFieldOrigin(40, 40)).Add(NewGraphicEllipse(10, 20, 2)).
		TextField(100, 10, Font0, 30, 30, "Name")
	return []string{
		"^XA^MD30^FO0,0^FDX^FS^XZ",
		"^XA^FO0,0^FVName^FS^XZ",
		"^XA^BY3^FO0,0^BC^FD1^FS^XZ",
		"^XA^FO0,0^FH^FD_41^FS^XZ",
		"^XA\r\n^FO0,0^FDX^FS\r\n^XZ",
		"^XA~HI^FO0,0^FDX^FS^XZ",
		gfb.String(),
		"^XA^FO20,20^A0N,40^FDFirst\x0f^FO20,80^GB200,60,60\x0f^XZ",
		"\x02^FO20,20^A0N,40^FDFirst^FS^FO20,80^GB200,60,60^FS\x03",
		"\x02^FO0,0^FDA\x0f\x03\n\x02^FO0,0^FDB\x0f\x03",
		"^XA^FO0,0^FH^FDa_0Fb\x0f^XZ",
		"^XA^FO0,0^FDHi^FS",
		"^XA^PW10^XZ^XA^FO0,0^FDHi^FS^XZ^XA^LL10^XZ",
		"^XA^PW400^XZ",
		"~DGR:LOGO.GRF,1,1,FF",
		"",
		"hello^XA^FO0,0^FDX^FS^XZ",
		"AA^XA^FO0,0^FDA^FS^XZ\n^XA^FO0,0^FDB^FS^XZBB",
		"^XA^CC!!FO0,0!FDa^b!FS!XZ",
		"^XA^CT+^FO0,0^FDX^FS+HI^XZ",
		"^XA^CC!!FO0,0!FDA!FS!XZ\n!XA!FO0,0!FDB!FS!XZ",
		"~CT~~CD,~CC^~CT~\r\n^XA^FO0,0^FDX^FS^XZ",
		"^XA^CC",
		"^XA^FO0,0^GFC,4,8,1,^XZ~^FS^FO0,20^FDX^FS^XZ",
		"^XA^CD;^FO10;20^GB30;40;5^FS^XZ",
		"^XA^CD;^FO0;0^FDA^FS^XZ\n^XA^FO0;0^FDB^FS^XZ",
		"~CD;^XA^FO0;0^GFB;4;4;1;A^~B^FS^BXN;3;200;;;;~^FD1^FS^XZ",
		"^XA^GFA,2,2,1,:B64:/wA=:0000^FS^XZ",
		"^XA^GFA,4,4,1,:Z64:AAAA:54AD^FS^XZ",
		"^XA^GFA,4,4,1,:B64:!!!!:0000^FS^FO0,0^FDx^FS^XZ",
		"^XA^CD",
		"^XA^CD\xe9^FO1\xe92^FDA^FS^XZ",
		"^XA^CD^^FO1^2^FDA^FS^XZ",
		"^XA^CF0^CF,60^FWR^FW,1^FO0,0^A0,30^FDX^FS^FO0,40^A0N,20^FS^XZ",
		"^XA^FWR,1^FO400,10^FDA^FS^FO400,40,0^FDB^FS^FW,2^FT400,80^FDC^FS^XZ",
		"^XA^FO0,0^FDa^A0N,50^FS^FO0,80^FDb^FS^XZ",
		"^XA^FO0,0^FDa^FS^FX n^FO0,60^FN1^FS^XZ",
		"^XA^FO0,0^BCN,50^GB1,1,1^FX n^FS^FO0,60^FDx^FS^XZ",
		"^XA^GFA,1,1,1,FF^FO20,20^FDx^FS^XZ",
		"^XA^FH^FS^FO0,0^BD2^FS^CC!!FO0,0!FN1^FS!FDa!FS!XZ",
		"^XA^FH^CF0,30^FS^FO0,0^FDa^FH^FS^GFB,5,5,1,",
		"^XA^FO0,0^BCN,50^XZ^FDx",
		"^XA^FO0,0^BCN,50^XA^FO0,0^FDx^FS^XZ",
		shapes.ZPL(),
	}
}

func checkRoundTrip(t *testing.T, src string) {
	t.Helper()
	labels := mustParseAll(t, src)
	// A parsed graphic gives its dots, and no more of them than its count.
	// The hex digits the parser stored read back as themselves, so Bitmap
	// decodes them a second time safely. A graphic in a FieldGroup is
	// checked too.
	var checkGraphics func([]Command)
	checkGraphics = func(commands []Command) {
		for _, cmd := range commands {
			switch v := cmd.(type) {
			case *FieldGroup:
				checkGraphics(v.Commands)
			case *GraphicField:
				if dots := v.Bitmap(); v.TotalBytes > 0 && len(dots) > v.TotalBytes {
					t.Fatalf("a graphic of %d bytes has a bitmap of %d", v.TotalBytes, len(dots))
				}
				if digits, ok := graphicFieldHex(v.Data, v.BytesPerRow); v.Format == GraphicFieldASCII && ok && digits != v.Data {
					t.Fatalf("the data of a parsed graphic, %d digits, reads back as %d digits", len(v.Data), len(digits))
				}
			}
		}
	}
	for _, label := range labels {
		checkGraphics(label.Commands())
	}
	if len(labels) > 0 {
		if got := joinZPL(labels); got != src {
			t.Fatalf("joined ZPL mismatch\n got %q\nwant %q", got, src)
		}
	}
	// With several labels, Parse keeps the first one's part only.
	if len(labels) > 1 {
		return
	}
	label := mustParse(t, src)
	if label.ZPL() != src {
		t.Fatalf("Parse ZPL %q", label.ZPL())
	}
	if string(label.Bytes()) != src {
		t.Fatal("Bytes mismatch")
	}
	text, err := label.MarshalText()
	if err != nil {
		t.Fatal(err)
	}
	if string(text) != src {
		t.Fatal("MarshalText mismatch")
	}
	var buf bytes.Buffer
	n, err := label.WriteTo(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if n != int64(len(src)) || buf.String() != src {
		t.Fatalf("WriteTo %d %q", n, buf.String())
	}
}

func TestCommentReadsBack(t *testing.T) {
	label := mustParse(t, "^XA^FX note\n^FO0,0^FDx^FS^XZ")
	comment, ok := label.Commands()[0].(*Comment)
	if !ok || comment.Text != "note" {
		t.Fatalf("first command %#v", label.Commands()[0])
	}

	label = mustParse(t, "^XA^CC!!FX a^b!FO0,0!FDx!FS!XZ")
	label.Add(NewComment("c"))
	again := mustParse(t, label.ZPL())
	var texts []string
	for _, cmd := range again.Commands() {
		if c, ok := cmd.(*Comment); ok {
			texts = append(texts, c.Text)
		}
	}
	if !slices.Equal(texts, []string{"a b", "c"}) {
		t.Fatalf("comments %q", texts)
	}
	fields := again.Fields()
	if len(fields) != 1 || fields[0].Data != "x" {
		t.Fatalf("fields %#v", fields)
	}
}

func mustParse(t *testing.T, src string) *Label {
	t.Helper()
	label, err := Parse(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return label
}

func mustParseAll(t *testing.T, src string) []*Label {
	t.Helper()
	labels, err := ParseAll(src)
	if err != nil {
		t.Fatalf("parse all: %v", err)
	}
	return labels
}

func joinZPL(labels []*Label) string {
	var b strings.Builder
	for _, label := range labels {
		b.WriteString(label.ZPL())
	}
	return b.String()
}
