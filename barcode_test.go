package zpl

import (
	"bytes"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestBarcodeCode128(t *testing.T) {
	bc := NewBarcodeCode128("ABC123", 100)
	zpl := bc.ZPL()

	if !strings.Contains(zpl, "^BC") {
		t.Error("should contain ^BC command")
	}
	if !strings.Contains(zpl, "^FDABC123^FS") {
		t.Error("should contain data")
	}
	if !strings.Contains(zpl, ",100,") {
		t.Error("should contain height")
	}
}

func TestBarcodeCode128WithOptions(t *testing.T) {
	bc := NewBarcodeCode128("TEST", 80).
		WithOrientation(OrientationRotated90).
		WithInterpretation(false, false).
		WithMode(Code128SubsetB)

	zpl := bc.ZPL()

	if !strings.HasPrefix(zpl, "^BCR") {
		t.Errorf("should start with ^BCR for rotated, got: %s", zpl)
	}
	if !strings.Contains(zpl, ",N,N,") {
		t.Error("should have interpretation disabled")
	}
}

func TestBarcodeCodabar(t *testing.T) {
	tests := []struct {
		name string
		bc   *BarcodeCodabar
		want string
	}{
		{"defaults", NewBarcodeCodabar("123456", 50), "^BKN,N,50,Y,N,A,A^FD123456^FS"},
		{"line above", NewBarcodeCodabar("123456", 50).WithInterpretation(true, true), "^BKN,N,50,Y,Y,A,A^FD123456^FS"},
		{"no line, turned, start B and stop D", NewBarcodeCodabar("123456", 50).WithInterpretation(false, false).WithStartStop('B', 'D').WithOrientation(OrientationRotated90), "^BKR,N,50,N,N,B,D^FD123456^FS"},
		{"no orientation", NewBarcodeCodabar("123456", 50).WithOrientation(0), "^BK,N,50,Y,N,A,A^FD123456^FS"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.bc.ZPL(); got != tt.want {
				t.Errorf("ZPL() = %q, want %q", got, tt.want)
			}
			var buf bytes.Buffer
			n, err := tt.bc.WriteTo(&buf)
			if err != nil || n != int64(len(tt.want)) || buf.String() != tt.want {
				t.Errorf("WriteTo wrote %q, n %d, err %v", buf.String(), n, err)
			}
		})
	}
}

func TestBarcodeCode39(t *testing.T) {
	bc := NewBarcodeCode39("HELLO123", 75)
	zpl := bc.ZPL()

	if !strings.Contains(zpl, "^B3") {
		t.Error("should contain ^B3 command")
	}
	if !strings.Contains(zpl, "^FDHELLO123^FS") {
		t.Error("should contain data")
	}
}

func TestBarcodeCode39WithCheckDigit(t *testing.T) {
	bc := NewBarcodeCode39("ABC", 75).WithCheckDigit(true)
	zpl := bc.ZPL()

	if !strings.Contains(zpl, ",Y,") {
		t.Error("should have check digit enabled")
	}
}

func TestBarcodeQR(t *testing.T) {
	bc := NewBarcodeQR("https://example.com", 5)
	zpl := bc.ZPL()

	if !strings.Contains(zpl, "^BQ") {
		t.Error("should contain ^BQ command")
	}
	if !strings.Contains(zpl, "^FDMA,https://example.com^FS") {
		t.Errorf("should contain QR data with error correction, got: %s", zpl)
	}
}

func TestBarcodeQRWithOptions(t *testing.T) {
	bc := NewBarcodeQR("DATA", 10).
		WithModel(QRCodeModel1).
		WithErrorCorrection(QRCodeECHigh)

	zpl := bc.ZPL()

	if !strings.Contains(zpl, "^BQN,1,10") {
		t.Errorf("should have model 1 and magnification 10, got: %s", zpl)
	}
	if !strings.Contains(zpl, "^FDHA,DATA") {
		t.Error("should have high error correction")
	}
}

// The switches of a QR code are read from the field data and written back
// with it.
func TestBarcodeQRDataInput(t *testing.T) {
	tests := []struct {
		fieldData   string
		manualInput bool
		data        string
		mixedMode   *QRMixedMode
	}{
		{"MA,AC-42", false, "AC-42", nil},
		{"QM,AAC-42", true, "AAC-42", nil},
		{"MM,B0004ABCD", true, "B0004ABCD", nil},
		{"D03048F,LM,N0123456789,A12AABB,B0006qrcode", true, "N0123456789,A12AABB,B0006qrcode", &QRMixedMode{Code: 3, Divisions: 4, Parity: 0x8F}},
		{"D03040C,LA,012345678912AABBqrcode", false, "012345678912AABBqrcode", &QRMixedMode{Code: 3, Divisions: 4, Parity: 0x0C}},
	}
	for _, tt := range tests {
		t.Run(tt.fieldData, func(t *testing.T) {
			label := mustParse(t, "^XA^FO0,0^BQN,2,5^FD"+tt.fieldData+"^FS^XZ")
			qr, ok := label.Commands()[1].(*BarcodeQR)
			if !ok || qr.ManualInput != tt.manualInput || qr.Data != tt.data || !reflect.DeepEqual(qr.MixedMode, tt.mixedMode) {
				t.Fatalf("parsed %#v, want manual input %t, data %q and mixed mode %#v", label.Commands()[1], tt.manualInput, tt.data, tt.mixedMode)
			}
			if got, want := qr.ZPL(), "^BQN,2,5^FD"+tt.fieldData+"^FS"; got != want {
				t.Errorf("ZPL() = %q, want %q", got, want)
			}
		})
	}
}

// A Zebra takes the first three characters of a QR code's field data, after
// any mixed mode switch, as its error correction level, its data input and a
// comma, whatever they are: it prints ^FDAC-42 as 42
// (testdata/visual/qr_switches). A letter that is no level is level M, and
// one that is not M is automatic input. The ZPL method writes the characters
// back as they were, and empty field data as MA, which draws nothing too.
func TestBarcodeQRSwitchesAreTheFirstThreeCharacters(t *testing.T) {
	tests := []struct {
		fieldData   string
		level       QRCodeErrorCorrection
		manualInput bool
		data        string
		mixedMode   *QRMixedMode
		zpl         string
	}{
		{"AC-42", QRCodeECMedium, false, "42", nil, "AC-42"},
		{"HM;N1", QRCodeECHigh, true, "N1", nil, "HM;N1"},
		{"D03048F,AC-42", QRCodeECMedium, false, "42", &QRMixedMode{Code: 3, Divisions: 4, Parity: 0x8F}, "D03048F,AC-42"},
		{"LA", QRCodeECLow, false, "", nil, "LA"},
		{"Q", QRCodeECQuartile, false, "", nil, "Q"},
		{"", QRCodeECMedium, false, "", nil, ""},
		// Not a mixed mode switch, so "D0X" are the switches.
		{"D0X048F,LA,X", QRCodeECMedium, false, "048F,LA,X", nil, "D0X048F,LA,X"},
		{"D03X48F,LA,X", QRCodeECMedium, false, "X48F,LA,X", nil, "D03X48F,LA,X"},
		{"D03048G,LA,X", QRCodeECMedium, false, "048G,LA,X", nil, "D03048G,LA,X"},
		{"D03048F;LA,X", QRCodeECMedium, false, "048F;LA,X", nil, "D03048F;LA,X"},
		{"D+3048F,LA,X", QRCodeECMedium, false, "048F,LA,X", nil, "D+3048F,LA,X"},
		{"D0304", QRCodeECMedium, false, "04", nil, "D0304"},
	}
	for _, tt := range tests {
		t.Run(tt.fieldData, func(t *testing.T) {
			label := mustParse(t, "^XA^FO0,0^BQN,2,5^FD"+tt.fieldData+"^FS^XZ")
			qr, ok := label.Commands()[1].(*BarcodeQR)
			if !ok || qr.ErrorCorrection != tt.level || qr.ManualInput != tt.manualInput || qr.Data != tt.data || !reflect.DeepEqual(qr.MixedMode, tt.mixedMode) {
				t.Fatalf("parsed %#v, want level %c, manual input %t, data %q and mixed mode %#v", label.Commands()[1], tt.level, tt.manualInput, tt.data, tt.mixedMode)
			}
			if got, want := qr.ZPL(), "^BQN,2,5^FD"+tt.zpl+"^FS"; got != want {
				t.Errorf("ZPL() = %q, want %q", got, want)
			}
		})
	}

	t.Run("standard switches", func(t *testing.T) {
		qr, ok := mustParse(t, "^XA^FO0,0^BQN,2,5^FDHM,N1^FS^XZ").Commands()[1].(*BarcodeQR)
		if !ok || qr.RawSwitches != "" {
			t.Errorf("parsed %#v, want no RawSwitches", qr)
		}
	})
}

// The mixed mode switch is written with two digits for each number and the
// parity in upper case. A number that two digits cannot hold is written as
// the nearest they can, which reads back as a switch that is still out of
// range.
func TestBarcodeQRMixedModeZPL(t *testing.T) {
	tests := []struct {
		mixedMode QRMixedMode
		want      string
	}{
		{QRMixedMode{Code: 3, Divisions: 4, Parity: 0x8f}, "D03048F,MA,X"},
		{QRMixedMode{Code: 16, Divisions: 16, Parity: 0x0c}, "D16160C,MA,X"},
		{QRMixedMode{Code: 100, Divisions: 2}, "D990200,MA,X"},
		{QRMixedMode{Code: -10, Divisions: 2}, "D000200,MA,X"},
		{QRMixedMode{Code: 1, Divisions: 100}, "D019900,MA,X"},
		{QRMixedMode{Code: 1, Divisions: -1}, "D010000,MA,X"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			qr := NewBarcodeQR("X", 5)
			qr.MixedMode = &tt.mixedMode
			if got, want := qr.ZPL(), "^BQN,2,5^FD"+tt.want+"^FS"; got != want {
				t.Fatalf("ZPL() = %q, want %q", got, want)
			}
			parsed, ok := mustParse(t, "^XA^FO0,0"+qr.ZPL()+"^XZ").Commands()[1].(*BarcodeQR)
			if !ok || parsed.MixedMode == nil || parsed.Data != "X" {
				t.Errorf("%q reads back as %#v, want a mixed mode switch and the data X", qr.ZPL(), parsed)
			}
		})
	}

	t.Run("lower case parity", func(t *testing.T) {
		qr, ok := mustParse(t, "^XA^FO0,0^BQN,2,5^FDD03048f,LA,X^FS^XZ").Commands()[1].(*BarcodeQR)
		if !ok {
			t.Fatal("parsed no QR code")
		}
		if got, want := qr.ZPL(), "^BQN,2,5^FDD03048F,LA,X^FS"; got != want {
			t.Errorf("ZPL() = %q, want %q", got, want)
		}
	})
}

// A ^BQ with no magnification leaves it to the printer: it is read as 0 and
// written back without one.
func TestBarcodeQRNoMagnification(t *testing.T) {
	const src = "^BQN,2^FDMA,X^FS"
	label := mustParse(t, "^XA^FO0,0"+src+"^XZ")
	qr, ok := label.Commands()[1].(*BarcodeQR)
	if !ok || qr.MagnificationFactor != 0 {
		t.Fatalf("parsed %#v, want magnification 0", label.Commands()[1])
	}
	if got := qr.ZPL(); got != src {
		t.Errorf("ZPL() = %q, want %q", got, src)
	}
}

// The ZPL method writes field data that reads back as the barcode. It writes
// RawSwitches, the switch characters as a label wrote them, only while they
// do, and the standard switches otherwise, with M for a level that is none
// of the four.
func TestBarcodeQRFieldDataReadsBack(t *testing.T) {
	mixedMode := &QRMixedMode{Code: 3, Divisions: 4, Parity: 0x8F}
	tests := []struct {
		name  string
		qr    BarcodeQR
		want  string
		level QRCodeErrorCorrection // the level the field data reads back as
	}{
		{"raw switches", BarcodeQR{ErrorCorrection: 'M', RawSwitches: "AC-", Data: "42"}, "AC-42", 'M'},
		{"raw switches of another level", BarcodeQR{ErrorCorrection: 'H', RawSwitches: "AC-", Data: "42"}, "HA,42", 'H'},
		{"raw switches of another data input", BarcodeQR{ErrorCorrection: 'M', ManualInput: true, RawSwitches: "AC-", Data: "N1"}, "MM,N1", 'M'},
		{"one raw switch and no data", BarcodeQR{ErrorCorrection: 'Q', RawSwitches: "Q"}, "Q", 'Q'},
		{"one raw switch and data", BarcodeQR{ErrorCorrection: 'Q', RawSwitches: "Q", Data: "N123"}, "QA,N123", 'Q'},
		{"two raw switches and data", BarcodeQR{ErrorCorrection: 'L', RawSwitches: "LA", Data: "HELLO"}, "LA,HELLO", 'L'},
		{"raw switches longer than three", BarcodeQR{ErrorCorrection: 'M', RawSwitches: "MA,EXTRA", Data: "HELLO"}, "MA,HELLO", 'M'},
		{"raw switches that make a mixed mode switch", BarcodeQR{ErrorCorrection: 'M', RawSwitches: "D03", Data: "048F,LA,X"}, "MA,048F,LA,X", 'M'},
		{"raw switches that read back after the mixed mode switch they make", BarcodeQR{ErrorCorrection: 'M', RawSwitches: "D03", Data: "0480,D03rest"}, "MA,0480,D03rest", 'M'},
		{"the same after a mixed mode switch", BarcodeQR{ErrorCorrection: 'M', MixedMode: mixedMode, RawSwitches: "D01", Data: "02AB,X"}, "D03048F,D0102AB,X", 'M'},
		{"no level", BarcodeQR{Data: "42"}, "MA,42", 'M'},
		{"no data", BarcodeQR{ErrorCorrection: 'M'}, "MA,", 'M'},
		{"no switches", BarcodeQR{ErrorCorrection: 'M', OmitSwitches: true}, "", 'M'},
		{"no switches after a mixed mode switch", BarcodeQR{ErrorCorrection: 'M', MixedMode: mixedMode, OmitSwitches: true}, "D03048F,", 'M'},
		{"no switches and data", BarcodeQR{ErrorCorrection: 'M', OmitSwitches: true, Data: "42"}, "MA,42", 'M'},
		{"no switches at another level", BarcodeQR{ErrorCorrection: 'H', OmitSwitches: true}, "HA,", 'H'},
		{"no switches with manual input", BarcodeQR{ErrorCorrection: 'M', ManualInput: true, OmitSwitches: true}, "MM,", 'M'},
		{"a level that is no letter", BarcodeQR{ErrorCorrection: 'é', ManualInput: true, Data: "N42"}, "MM,N42", 'M'},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			qr := tt.qr
			qr.Orientation, qr.Model, qr.MagnificationFactor = OrientationNormal, QRCodeModel2, 5
			if got, want := qr.ZPL(), "^BQN,2,5^FD"+tt.want+"^FS"; got != want {
				t.Fatalf("ZPL() = %q, want %q", got, want)
			}
			back, ok := mustParse(t, "^XA^FO0,0"+qr.ZPL()+"^XZ").Commands()[1].(*BarcodeQR)
			if !ok || back.ErrorCorrection != tt.level || back.ManualInput != qr.ManualInput ||
				back.Data != qr.Data || !reflect.DeepEqual(back.MixedMode, qr.MixedMode) {
				t.Errorf("%q reads back as %#v, want level %c and the rest of %#v", qr.ZPL(), back, tt.level, qr)
			}
		})
	}
}

// A parsed QR code writes its source as it was, until a builder method
// changes the label. Then the label is written from its commands, and each
// QR code reads back as the same barcode.
func TestBarcodeQRRewrite(t *testing.T) {
	tests := []string{
		"AC-42",
		"",
		"D03048F,AC-42",
		"D03048F,",
		"MA,",
		"MA,AC-42",
		"D03048F,LM,N0123456789,A12AABB,B0006qrcode",
		"D0X048F,LA,X",
	}
	for _, fieldData := range tests {
		t.Run(fieldData, func(t *testing.T) {
			src := "^XA^FO0,0^BQN,2,5^FD" + fieldData + "^FS^XZ"
			label := mustParse(t, src)
			if got := label.ZPL(); got != src {
				t.Fatalf("unchanged, the label writes %q, want its source %q", got, src)
			}
			parsed := label.Commands()[1]
			label.SetSizeDots(400, 300)
			rewritten := mustParse(t, label.ZPL())
			if rewritten.Height() != 300 {
				t.Fatalf("%q is not written from the commands: it has no size", label.ZPL())
			}
			if got := rewritten.Commands()[len(rewritten.Commands())-1]; !reflect.DeepEqual(got, parsed) {
				t.Errorf("%q reads back as %#v, want %#v", label.ZPL(), got, parsed)
			}
			if got := rewritten.Fields()[0].Data; got != fieldData {
				t.Errorf("%q reads back with the field data %q, want %q", label.ZPL(), got, fieldData)
			}
		})
	}
}

func TestBarcodeDataMatrix(t *testing.T) {
	bc := NewBarcodeDataMatrix("TEST123", 4)
	zpl := bc.ZPL()

	if !strings.Contains(zpl, "^BX") {
		t.Error("should contain ^BX command")
	}
	if !strings.Contains(zpl, "^FDTEST123^FS") {
		t.Error("should contain data")
	}
}

func TestBarcodePDF417(t *testing.T) {
	bc := NewBarcodePDF417("TESTDATA", 10)
	zpl := bc.ZPL()

	if !strings.Contains(zpl, "^B7") {
		t.Error("should contain ^B7 command")
	}
	if !strings.Contains(zpl, "^FDTESTDATA^FS") {
		t.Error("should contain data")
	}
}

func TestBarcodePDF417WithOptions(t *testing.T) {
	bc := NewBarcodePDF417("DATA", 8).
		WithSecurityLevel(5).
		WithColumns(3).
		WithTruncation(true)

	zpl := bc.ZPL()

	if !strings.Contains(zpl, ",5,3,") {
		t.Error("should have security level and columns")
	}
	if !strings.Contains(zpl, ",Y^FD") {
		t.Error("should have truncation enabled")
	}
}

func TestBarcodeEAN13(t *testing.T) {
	bc := NewBarcodeEAN13("5901234123457", 100)
	zpl := bc.ZPL()

	if !strings.Contains(zpl, "^BE") {
		t.Error("should contain ^BE command")
	}
	if !strings.Contains(zpl, "^FD5901234123457^FS") {
		t.Error("should contain data")
	}
}

func TestBarcodeUPCA(t *testing.T) {
	bc := NewBarcodeUPCA("012345678905", 100)
	zpl := bc.ZPL()

	if !strings.Contains(zpl, "^BU") {
		t.Error("should contain ^BU command")
	}
	if !strings.Contains(zpl, "^FD012345678905^FS") {
		t.Error("should contain data")
	}
}

func TestBarcodeInterleaved2of5(t *testing.T) {
	bc := NewBarcodeInterleaved2of5("12345678", 80)
	zpl := bc.ZPL()

	if !strings.Contains(zpl, "^B2") {
		t.Error("should contain ^B2 command")
	}
	if !strings.Contains(zpl, "^FD12345678^FS") {
		t.Error("should contain data")
	}
}

func TestBarcodeDefault(t *testing.T) {
	bc := NewBarcodeDefault(2, 3.0, 100)
	zpl := bc.ZPL()

	if zpl != "^BY2,3.0,100" {
		t.Errorf("expected ^BY2,3.0,100, got: %s", zpl)
	}
}

func TestFieldDataOfEveryCommand(t *testing.T) {
	const data = "a^b~c_d\x1e"
	const escaped = "^FH^FDa_5Eb_7Ec_5Fd_1E^FS"
	tests := []struct {
		name string
		cmd  Command
		want string
		data string
	}{
		{"Code 128", NewBarcodeCode128(data, 50), "^BCN,50,Y,N,N,N" + escaped, data},
		{"Code 39", NewBarcodeCode39(data, 50), "^B3N,N,50,Y,N" + escaped, data},
		{"QR", NewBarcodeQR(data, 5), "^BQN,2,5^FH^FDMA,a_5Eb_7Ec_5Fd_1E^FS", "MA," + data},
		{"DataMatrix", NewBarcodeDataMatrix(data, 4), "^BXN,4,200,0,0,6,~,1" + escaped, data},
		{"PDF417", NewBarcodePDF417(data, 5), "^B7N,5,0,0,0,N" + escaped, data},
		{"Aztec", NewBarcodeAztec(data, 4), "^BON,4,N,0,N,1," + escaped, data},
		{"EAN-13", NewBarcodeEAN13(data, 50), "^BEN,50,Y,N" + escaped, data},
		{"UPC-A", NewBarcodeUPCA(data, 50), "^BUN,50,Y,N,Y" + escaped, data},
		{"Interleaved 2 of 5", NewBarcodeInterleaved2of5(data, 50), "^B2N,50,Y,N,N" + escaped, data},
		{"MaxiCode", NewBarcodeMaxiCode(data, MaxiCodeMode2), "^BD2,1,1" + escaped, data},
		{"MaxiCode, HexIndicator set", NewBarcodeMaxiCode(data, MaxiCodeMode2).WithHexIndicator('#'), "^BD2,1,1" + escaped, data},
		{"symbol", NewGraphicSymbol('^', 10, 10), "^GSN,10,10^FH^FD_5E^FS", "^"},
		{"field data", NewFieldData(data), escaped, data},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.cmd.ZPL(); got != tt.want {
				t.Fatalf("ZPL() = %q, want %q", got, tt.want)
			}
			fields := mustParse(t, NewLabel().Add(NewFieldOrigin(0, 0)).Add(tt.cmd).ZPL()).Fields()
			if len(fields) != 1 || fields[0].Data != tt.data {
				t.Fatalf("fields %#v, want data %q", fields, tt.data)
			}
		})
	}
}

// A built barcode reads back as the fields it writes, with and without data,
// and with field data after it or not. Changed and written again, the label
// reads back with the same fields.
func TestBuiltBarcodeReadsBack(t *testing.T) {
	barcodes := []struct {
		name   string
		make   func(data string) Command
		data   string
		prefix string // what its ^FD holds before its data
	}{
		{"Code 128", func(d string) Command { return NewBarcodeCode128(d, 50) }, "12345", ""},
		{"Code 39", func(d string) Command { return NewBarcodeCode39(d, 50) }, "ABC123", ""},
		{"QR", func(d string) Command { return NewBarcodeQR(d, 3) }, "hello", "MA,"},
		{"DataMatrix", func(d string) Command { return NewBarcodeDataMatrix(d, 3) }, "hello", ""},
		{"PDF417", func(d string) Command { return NewBarcodePDF417(d, 5) }, "hello", ""},
		{"Aztec", func(d string) Command { return NewBarcodeAztec(d, 3) }, "hello", ""},
		{"EAN-13", func(d string) Command { return NewBarcodeEAN13(d, 50) }, "123456789012", ""},
		{"UPC-A", func(d string) Command { return NewBarcodeUPCA(d, 50) }, "12345678901", ""},
		{"Interleaved 2 of 5", func(d string) Command { return NewBarcodeInterleaved2of5(d, 50) }, "1234", ""},
		{"MaxiCode", func(d string) Command { return NewBarcodeMaxiCode(d, MaxiCodeMode4) }, "123", ""},
		{"Codabar", func(d string) Command { return NewBarcodeCodabar(d, 50) }, "123", ""},
	}
	for _, b := range barcodes {
		for _, data := range []string{"", b.data} {
			for _, then := range []bool{false, true} {
				name := b.name
				if data == "" {
					name += ", no data"
				}
				if then {
					name += ", then field data"
				}
				t.Run(name, func(t *testing.T) {
					label := NewLabel().AddAll(NewFieldOrigin(20, 20), b.make(data))
					want := []fieldSummary{{FieldBarcode, true, b.prefix + data}}
					if then {
						label.Add(NewFieldData("123"))
						want = append(want, fieldSummary{FieldText, true, "123"})
					}

					parsed := mustParse(t, label.ZPL())
					if got := fieldSummaries(parsed); !slices.Equal(got, want) {
						t.Fatalf("ZPL %q reads back with fields %+v, want %+v", label.ZPL(), got, want)
					}

					before := textlessFields(t, parsed)
					parsed.Add(NewComment("edited"))
					if after := textlessFields(t, mustParse(t, parsed.ZPL())); !slices.Equal(after, before) {
						t.Errorf("changed, ZPL %q reads back with fields %#v, want %#v", parsed.ZPL(), after, before)
					}
				})
			}
		}
	}
}

// fieldSummary is what the barcode tests compare of a field.
type fieldSummary struct {
	Kind    FieldKind
	HasData bool
	Data    string
}

// fieldSummaries returns the kind and the data of each field of a parsed label.
func fieldSummaries(label *Label) []fieldSummary {
	fields := label.Fields()
	summaries := make([]fieldSummary, len(fields))
	for i := range fields {
		summaries[i] = fieldSummary{fields[i].Kind, fields[i].HasData, fields[i].Data}
	}
	return summaries
}

// A parsed barcode's data can be set and cleared, and the field keeps its bounds.
func TestParsedBarcodeDataChanges(t *testing.T) {
	check := func(t *testing.T, label *Label, want ...fieldSummary) {
		t.Helper()
		if got := fieldSummaries(mustParse(t, label.ZPL())); !slices.Equal(got, want) {
			t.Fatalf("ZPL %q reads back with fields %+v, want %+v", label.ZPL(), got, want)
		}
	}

	code128 := mustParse(t, "^XA^FO0,0^BCN,50^FD^FS^XZ")
	bc, ok := code128.Commands()[1].(*BarcodeCode128)
	if !ok {
		t.Fatalf("commands %q", commandKinds(code128.Commands()))
	}
	bc.Data = "123"
	check(t, code128, fieldSummary{FieldBarcode, true, "123"})

	dataMatrix := mustParse(t, "^XA^FO0,0^BXN,5,200^FD^FS^XZ")
	dm, ok := dataMatrix.Commands()[1].(*BarcodeDataMatrix)
	if !ok {
		t.Fatalf("commands %q", commandKinds(dataMatrix.Commands()))
	}
	dm.Data = "123"
	check(t, dataMatrix, fieldSummary{FieldBarcode, true, "123"})

	cleared := mustParse(t, "^XA^FO0,0^BCN,50^FD123^FS^FO0,80^FDtext^FS^XZ")
	bc, ok = cleared.Commands()[1].(*BarcodeCode128)
	if !ok {
		t.Fatalf("commands %q", commandKinds(cleared.Commands()))
	}
	bc.Data = ""
	check(t, cleared, fieldSummary{FieldBarcode, true, ""}, fieldSummary{FieldText, true, "text"})

	pdf := mustParse(t, "^XA^FO0,0^B7N,5^FD123^FS^FO0,80^FDtext^FS^XZ")
	b7, ok := pdf.Commands()[1].(*BarcodePDF417)
	if !ok {
		t.Fatalf("commands %q", commandKinds(pdf.Commands()))
	}
	b7.Data = ""
	check(t, pdf, fieldSummary{FieldBarcode, true, ""}, fieldSummary{FieldText, true, "text"})
}

// A barcode helper adds one field, so the text added after it is a field of
// its own, even when the helper is given no data.
func TestBarcodeHelperEndsItsField(t *testing.T) {
	helpers := []struct {
		name string
		add  func(l *Label) *Label
	}{
		{"Code128", func(l *Label) *Label { return l.Code128(50, 150, "", 100) }},
		{"Code39", func(l *Label) *Label { return l.Code39(50, 150, "", 100) }},
		{"QRCode", func(l *Label) *Label { return l.QRCode(50, 150, "", 3) }},
		{"DataMatrix", func(l *Label) *Label { return l.DataMatrix(50, 150, "", 3) }},
		{"PDF417", func(l *Label) *Label { return l.PDF417(50, 150, "", 5) }},
		{"EAN13", func(l *Label) *Label { return l.EAN13(50, 150, "", 100) }},
		{"UPCA", func(l *Label) *Label { return l.UPCA(50, 150, "", 100) }},
	}
	for _, h := range helpers {
		t.Run(h.name, func(t *testing.T) {
			label := h.add(NewLabel()).TextField(50, 300, Font0, 30, 30, "Ship to: A")
			fields := mustParse(t, label.ZPL()).Fields()
			if len(fields) != 2 || fields[0].Kind != FieldBarcode ||
				fields[1].Kind != FieldText || fields[1].Data != "Ship to: A" {
				t.Errorf("ZPL %q reads back with fields %#v", label.ZPL(), fields)
			}
		})
	}
}
