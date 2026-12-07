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
	for _, field := range []string{"^FO780,280,1", "^FT10,20,1", "^TBR,310,20"} {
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

func TestFieldHexStaysInForce(t *testing.T) {
	label := mustParse(t, "^XA^BC^FH_^BY2^FD_41^FS^XZ")
	var field, barcode string
	var sawField, sawBarcode bool
	for _, cmd := range label.Commands() {
		switch v := cmd.(type) {
		case *FieldData:
			sawField = true
			field = v.Data
		case *BarcodeCode128:
			sawBarcode = true
			barcode = v.Data
		}
	}
	if !sawField || field != "A" {
		t.Fatalf("field data %q, saw %v", field, sawField)
	}
	if !sawBarcode || barcode != "" {
		t.Fatalf("barcode data %q, saw %v", barcode, sawBarcode)
	}
}

// A barcode whose field has an empty ^FD, or none, has empty data. The next
// field's text stays text.
func TestBarcodeWithEmptyFieldData(t *testing.T) {
	for _, barcode := range []string{"^BCN,40^FD", "^B7N,5,2^FD", "^BCN,40", "^B7N,5,2"} {
		t.Run(barcode, func(t *testing.T) {
			label := mustParse(t, "^XA^FO0,0"+barcode+"^FS^FO0,60^FDName^FS^XZ")
			var got []string
			for _, cmd := range label.Commands() {
				switch v := cmd.(type) {
				case *BarcodeCode128:
					got = append(got, "barcode:"+v.Data)
				case *BarcodePDF417:
					got = append(got, "barcode:"+v.Data)
				case *FieldData:
					got = append(got, "data:"+v.Data)
				}
			}
			want := []string{"barcode:", "data:", "data:Name"}
			if !slices.Equal(got, want) {
				t.Errorf("commands %q, want %q", got, want)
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
	tests := []struct {
		name string
		src  string
		want *GraphicField // nil when the command builds no graphic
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
		{name: "binary with a count of zero", src: "^XA^GFB,0,2,1,^FS^FO0,0^FDx^FS^XZ"},
		{name: "no data", src: "^XA^GFA,2,2,1,^FS^FO0,0^FDx^FS^XZ"},
		{name: "data that expands to nothing", src: "^XA^GFA,2,2,1,G^FS^FO0,0^FDx^FS^XZ"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got *GraphicField
			for _, cmd := range mustParse(t, tt.src).Commands() {
				if gf, ok := cmd.(*GraphicField); ok {
					got = gf
				}
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("graphic field %+v, want %+v", got, tt.want)
			}
		})
	}
}

// commandKinds names each command of a parsed label, with its data where it
// has some, so a test can compare the whole list.
func commandKinds(label *Label) []string {
	commands := label.Commands()
	kinds := make([]string, len(commands))
	for i, cmd := range commands {
		kinds[i] = strings.TrimPrefix(fmt.Sprintf("%T", cmd), "*zpl.")
		switch v := cmd.(type) {
		case *FieldData:
			kinds[i] += ":" + v.Data
		case *BarcodeCode128:
			kinds[i] += ":" + v.Data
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
			name: "reverse print with nothing to draw gets an empty field data",
			src:  "^XA^FO0,0^FR^FN1^FS^FO0,60^FDName^FS^XZ",
			want: []string{"FieldOrigin", "FieldReverse", "FieldData:", "FieldOrigin", "FieldData:Name"},
		},
		{
			name: "field block with nothing to draw gets an empty field data",
			src:  "^XA^FO0,0^FB20,1^FN1^FS^FO0,60^FDName^FS^XZ",
			want: []string{"FieldOrigin", "FieldBlock", "FieldData:", "FieldOrigin", "FieldData:Name"},
		},
		{
			name: "text block with nothing to draw gets an empty field data",
			src:  "^XA^FO0,0^TBN,20,20^FN1^FS^FO0,60^FDName^FS^XZ",
			want: []string{"FieldOrigin", "TextBlock", "FieldData:", "FieldOrigin", "FieldData:Name"},
		},
		{
			name: "barcode at the end of the input has no data",
			src:  "^XA^FO0,0^BCN,50",
			want: []string{"FieldOrigin", "BarcodeCode128:"},
		},
		{
			name: "MaxiCode with no field data is not added",
			src:  "^XA^FO0,0^BD2^FS^FO0,60^FDName^FS^XZ",
			want: []string{"FieldOrigin", "FieldOrigin", "FieldData:Name"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := commandKinds(mustParse(t, tt.src)); !slices.Equal(got, tt.want) {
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
		{name: "repeated digit", src: "^XA^GFA,,,1000," + strings.Repeat("z", 200000) + "F^FS^XZ"},
		{name: "zlib", src: "^XA^GFA,,,1000,:Z64:" + base64.StdEncoding.EncodeToString(zeros.Bytes()) + ":0000^FS^XZ"},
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
	payload := []byte{'A', '^', '~', 'B'}
	var gfb strings.Builder
	fmt.Fprintf(&gfb, "^XA^GFB,%d,%d,1,", len(payload), len(payload))
	gfb.Write(payload)
	gfb.WriteString("^FS^XZ")
	return []string{
		"^XA^MD30^FO0,0^FDX^FS^XZ",
		"^XA^FO0,0^FVName^FS^XZ",
		"^XA^BY3^FO0,0^BC^FD1^FS^XZ",
		"^XA^FO0,0^FH^FD_41^FS^XZ",
		"^XA\r\n^FO0,0^FDX^FS\r\n^XZ",
		"^XA~HI^FO0,0^FDX^FS^XZ",
		gfb.String(),
		"^XA^FO0,0^FDHi^FS",
		"^XA^PW10^XZ^XA^FO0,0^FDHi^FS^XZ^XA^LL10^XZ",
		"^XA^PW400^XZ",
		"~DGR:LOGO.GRF,1,1,FF",
		"",
		"hello^XA^FO0,0^FDX^FS^XZ",
		"AA^XA^FO0,0^FDA^FS^XZ\n^XA^FO0,0^FDB^FS^XZBB",
	}
}

func checkRoundTrip(t *testing.T, src string) {
	t.Helper()
	labels := mustParseAll(t, src)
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
