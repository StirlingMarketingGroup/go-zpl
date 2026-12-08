package zpl

import (
	"bytes"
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

// The data input switch of a QR code is read from the field data and written
// back with it.
func TestBarcodeQRDataInput(t *testing.T) {
	tests := []struct {
		fieldData   string
		manualInput bool
		data        string
	}{
		{"MA,AC-42", false, "AC-42"},
		{"QM,AAC-42", true, "AAC-42"},
		{"MM,B0004ABCD", true, "B0004ABCD"},
	}
	for _, tt := range tests {
		t.Run(tt.fieldData, func(t *testing.T) {
			label := mustParse(t, "^XA^FO0,0^BQN,2,5^FD"+tt.fieldData+"^FS^XZ")
			qr, ok := label.Commands()[1].(*BarcodeQR)
			if !ok || qr.ManualInput != tt.manualInput || qr.Data != tt.data {
				t.Fatalf("parsed %#v, want manual input %t and data %q", label.Commands()[1], tt.manualInput, tt.data)
			}
			if got, want := qr.ZPL(), "^BQN,2,5^FD"+tt.fieldData+"^FS"; got != want {
				t.Errorf("ZPL() = %q, want %q", got, want)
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
