package zpl

import (
	"fmt"
	"io"
	"strconv"
)

// BarcodeDefault represents a ^BY command for barcode field defaults.
type BarcodeDefault struct {
	ModuleWidth       int     // Width of narrow bar in dots (1-10)
	WideToNarrowRatio float64 // Ratio of wide to narrow bars (2.0-3.0)
	Height            int     // Barcode height in dots
}

// NewBarcodeDefault creates a new barcode default command.
func NewBarcodeDefault(moduleWidth int, ratio float64, height int) *BarcodeDefault {
	return &BarcodeDefault{
		ModuleWidth:       moduleWidth,
		WideToNarrowRatio: ratio,
		Height:            height,
	}
}

// ZPL returns the ZPL representation.
func (b *BarcodeDefault) ZPL() string {
	return fmt.Sprintf("^BY%d,%.1f,%d", b.ModuleWidth, b.WideToNarrowRatio, b.Height)
}

// WriteTo writes the ZPL to the writer.
func (b *BarcodeDefault) WriteTo(w io.Writer) (int64, error) {
	n, err := io.WriteString(w, b.ZPL())
	return int64(n), err
}

// Code128Mode is the mode parameter of ^BC.
type Code128Mode rune

// The ^BC modes. ZPL defines N, U, A and D. A constant's name does not
// always say what its mode does: read its comment. In every mode, data that
// holds > escapes is encoded as they say.
const (
	// Code128Auto is mode N, no mode. The data is encoded in subset B.
	Code128Auto Code128Mode = 'N'
	// Code128UCC is mode U, UCC case mode. The renderer draws it as mode N.
	Code128UCC Code128Mode = 'U'
	// Code128SubsetA is mode A, automatic. The renderer encodes in subset C
	// each run of four or more digits, and two digits that start the data.
	Code128SubsetA Code128Mode = 'A'
	// Code128SubsetB writes B, which is not a ZPL mode. The renderer draws
	// it as mode N.
	Code128SubsetB Code128Mode = 'B'
	// Code128SubsetC writes C, which is not a ZPL mode. The renderer encodes
	// an even number of digits in subset C, and draws any other data as
	// mode N.
	Code128SubsetC Code128Mode = 'C'
	// Code128SubsetD is mode D, UCC/EAN mode. The renderer draws it as mode N.
	Code128SubsetD Code128Mode = 'D'
)

// barcodeCommand is a barcode that the parser reads: a command that writes
// its command and then its field data.
type barcodeCommand interface {
	Command
	command() string
}

// BarcodeCode128 represents a ^BC command for Code 128 barcodes.
//
// Data is what the barcode encodes. With no data it writes ^FD^FS and draws
// nothing, and a [FieldData] added to the label after it is a field of its
// own, which draws as text: put the data in the barcode.
type BarcodeCode128 struct {
	Orientation         Orientation // 0 follows the field direction (^FW)
	Height              int         // Bar height in dots; 0 uses the ^BY height
	PrintInterpretation bool        // Print human-readable text below
	InterpretationAbove bool        // Print text above barcode
	CheckDigit          bool        // UCC check digit
	Mode                Code128Mode
	Data                string
}

// NewBarcodeCode128 creates an upright Code 128 barcode in mode N, with the
// interpretation line below the bars.
func NewBarcodeCode128(data string, height int) *BarcodeCode128 {
	return &BarcodeCode128{
		Orientation:         OrientationNormal,
		Height:              height,
		PrintInterpretation: true,
		InterpretationAbove: false,
		CheckDigit:          false,
		Mode:                Code128Auto,
		Data:                data,
	}
}

// WithOrientation sets the barcode orientation.
func (b *BarcodeCode128) WithOrientation(o Orientation) *BarcodeCode128 {
	b.Orientation = o
	return b
}

// WithInterpretation sets whether to print human-readable text.
func (b *BarcodeCode128) WithInterpretation(printText, above bool) *BarcodeCode128 {
	b.PrintInterpretation = printText
	b.InterpretationAbove = above
	return b
}

// WithMode sets the Code 128 mode.
func (b *BarcodeCode128) WithMode(mode Code128Mode) *BarcodeCode128 {
	b.Mode = mode
	return b
}

// WithUCCCheckDigit enables UCC check digit.
func (b *BarcodeCode128) WithUCCCheckDigit(enabled bool) *BarcodeCode128 {
	b.CheckDigit = enabled
	return b
}

// command returns the barcode's command and its parameters: what it writes
// before its field data.
func (b *BarcodeCode128) command() string {
	printInterp := 'Y'
	if !b.PrintInterpretation {
		printInterp = 'N'
	}
	interpAbove := 'N'
	if b.InterpretationAbove {
		interpAbove = 'Y'
	}
	checkDigit := 'N'
	if b.CheckDigit {
		checkDigit = 'Y'
	}
	return fmt.Sprintf("^BC%s,%d,%c,%c,%c,%c",
		b.Orientation, b.Height, printInterp, interpAbove, checkDigit, b.Mode)
}

// ZPL returns the ZPL representation.
func (b *BarcodeCode128) ZPL() string {
	return b.command() + fieldDataZPL(b.Data)
}

// WriteTo writes the ZPL to the writer.
func (b *BarcodeCode128) WriteTo(w io.Writer) (int64, error) {
	n, err := io.WriteString(w, b.ZPL())
	return int64(n), err
}

// BarcodeCode39 represents a ^B3 command for Code 39 barcodes.
// The renderer does not draw it yet.
type BarcodeCode39 struct {
	Orientation         Orientation
	CheckDigit          bool // Mod 43 check digit
	Height              int
	PrintInterpretation bool
	InterpretationAbove bool
	Data                string
}

// NewBarcodeCode39 creates a new Code 39 barcode command.
func NewBarcodeCode39(data string, height int) *BarcodeCode39 {
	return &BarcodeCode39{
		Orientation:         OrientationNormal,
		CheckDigit:          false,
		Height:              height,
		PrintInterpretation: true,
		InterpretationAbove: false,
		Data:                data,
	}
}

// WithOrientation sets the barcode orientation.
func (b *BarcodeCode39) WithOrientation(o Orientation) *BarcodeCode39 {
	b.Orientation = o
	return b
}

// WithCheckDigit enables Mod 43 check digit.
func (b *BarcodeCode39) WithCheckDigit(enabled bool) *BarcodeCode39 {
	b.CheckDigit = enabled
	return b
}

// WithInterpretation sets whether to print human-readable text.
func (b *BarcodeCode39) WithInterpretation(printText, above bool) *BarcodeCode39 {
	b.PrintInterpretation = printText
	b.InterpretationAbove = above
	return b
}

// ZPL returns the ZPL representation.
func (b *BarcodeCode39) ZPL() string {
	checkDigit := 'N'
	if b.CheckDigit {
		checkDigit = 'Y'
	}
	printInterp := 'Y'
	if !b.PrintInterpretation {
		printInterp = 'N'
	}
	interpAbove := 'N'
	if b.InterpretationAbove {
		interpAbove = 'Y'
	}
	return fmt.Sprintf("^B3%s,%c,%d,%c,%c",
		b.Orientation, checkDigit, b.Height, printInterp, interpAbove) + fieldDataZPL(b.Data)
}

// WriteTo writes the ZPL to the writer.
func (b *BarcodeCode39) WriteTo(w io.Writer) (int64, error) {
	n, err := io.WriteString(w, b.ZPL())
	return int64(n), err
}

// QRCodeModel represents the QR code model.
type QRCodeModel int

// QR code models.
const (
	QRCodeModel1 QRCodeModel = 1
	QRCodeModel2 QRCodeModel = 2 // Recommended
)

// QRCodeErrorCorrection represents the error correction level.
type QRCodeErrorCorrection rune

// QR code error correction levels.
const (
	QRCodeECHigh     QRCodeErrorCorrection = 'H' // ~30% recovery
	QRCodeECQuartile QRCodeErrorCorrection = 'Q' // ~25% recovery
	QRCodeECMedium   QRCodeErrorCorrection = 'M' // ~15% recovery
	QRCodeECLow      QRCodeErrorCorrection = 'L' // ~7% recovery
)

// QRMixedMode is the mixed mode switch (D) of a QR code's field data: the
// symbol holds one part of a message that is split over several symbols.
// The QR standard calls this structured append. The switch gives Code and
// Divisions two digits each, so the ZPL method writes a value below 0 as 00
// and one above 99 as 99: both are still out of range, and the renderer draws
// nothing for a Code or Divisions out of its range.
type QRMixedMode struct {
	Code      int  // this symbol's number, from 1 to Divisions
	Divisions int  // how many symbols hold the message, from 2 to 16
	Parity    byte // every byte of the whole message, XORed together
}

// BarcodeQR represents a ^BQ command for QR codes.
//
// Data is what the barcode encodes. With no data it writes its switches
// alone, as in ^FDMA,^FS, and draws nothing, and a [FieldData] added to the
// label after it is a field of its own, which draws as text: put the data in
// the barcode.
type BarcodeQR struct {
	// The renderer does not turn a QR code: Zebra's guide gives ^BQ only normal.
	Orientation Orientation
	Model       QRCodeModel
	// MagnificationFactor is the size of one module in dots, from 1 to 10.
	// Zebra's guide allows up to 100; the UPS ZP230d we printed on prints a
	// larger one at 10, and the renderer does the same. At 0 or less the
	// printer picks: 2 dots at 203 dpi, 3 at 300 and 6 at 600.
	MagnificationFactor int
	ErrorCorrection     QRCodeErrorCorrection
	MaskValue           int // 0-7, default 7; neither the ZPL method nor the renderer uses it
	Data                string
	// ManualInput is the data input switch that the ZPL method writes before
	// Data: M, manual input, when it is true, and A, automatic input, when it
	// is false. With manual input, Data is one or more parts separated by
	// commas, each starting with its character mode: N, A, K, or B and four
	// digits. A B part holds that many bytes, commas included:
	// N0123456789,A12AABB,B0006qrcode. A Zebra reads any other first byte, a
	// comma too, as A. It reads a small letter in an A part as its capital
	// and any other byte outside the 45 as 0, each byte of an N part as its
	// value less '0', a byte count past the data as the bytes left, and a
	// part with no data as an empty one. The renderer does the same. It draws
	// nothing for no Data at all, for a byte count that is not four digits,
	// for a byte part that is not followed by a comma or the end, or for a K
	// part that is odd or has a byte pair outside the QR standard's Kanji
	// ranges.
	ManualInput bool
	// MixedMode is the mixed mode switch (D) that the ZPL method writes
	// first, before the error correction level. It is nil when the field
	// has none.
	MixedMode *QRMixedMode
	// RawSwitches is the error correction level, the data input and the
	// comma as the field data wrote them, when the ZPL method would write
	// them otherwise: AC- in ^FDAC-42. A Zebra takes the first three
	// characters as these switches whatever they are, and prints ^FDAC-42
	// as 42. The ZPL method writes RawSwitches only while the field data
	// they make reads back as this barcode, as url.URL writes its RawPath
	// only while it decodes to Path. Otherwise it writes the level, A or M,
	// and a comma, with M for a level that is none of the four.
	RawSwitches string
	// OmitSwitches says the field data wrote no switches: an empty ^FD, or
	// nothing after a mixed mode switch. The ZPL method then writes none, as
	// url.URL writes no host under OmitHost. It does so only while the field
	// data reads back as this barcode: with no Data, at level M and with
	// automatic input. Otherwise, and by default, it writes the switches, so
	// a QR code with no data writes ^FDMA,.
	OmitSwitches bool
}

// readQRFieldData splits a QR code's field data as a Zebra reads it: any
// mixed mode switch, the three switch characters, and the data. The mixed
// mode switch is D, this symbol's number, how many symbols hold the message,
// the parity byte in hex and a comma, as in D03048F,. The next three
// characters are the error correction level, the data input and a comma,
// whatever they are.
func readQRFieldData(fieldData string) (mixedMode *QRMixedMode, switches, data string) {
	if len(fieldData) >= 8 && fieldData[0] == 'D' && fieldData[7] == ',' {
		code, codeErr := strconv.ParseUint(fieldData[1:3], 10, 8)
		divisions, divisionsErr := strconv.ParseUint(fieldData[3:5], 10, 8)
		parity, parityErr := strconv.ParseUint(fieldData[5:7], 16, 8)
		if codeErr == nil && divisionsErr == nil && parityErr == nil {
			mixedMode = &QRMixedMode{Code: int(code), Divisions: int(divisions), Parity: byte(parity)}
			fieldData = fieldData[8:]
		}
	}
	switches = fieldData[:min(len(fieldData), 3)]
	return mixedMode, switches, fieldData[len(switches):]
}

// normalized returns the level a QR code is drawn at: the level itself, or M
// for a level that is none of the four.
func (ec QRCodeErrorCorrection) normalized() QRCodeErrorCorrection {
	switch ec {
	case QRCodeECHigh, QRCodeECQuartile, QRCodeECMedium, QRCodeECLow:
		return ec
	}
	return QRCodeECMedium
}

// readQRSwitches reads the error correction level and the data input from a
// QR code's switch characters: a letter that is no level is level M, and one
// that is not M is automatic input.
func readQRSwitches(switches string) (level QRCodeErrorCorrection, manualInput bool) {
	if switches != "" {
		level = QRCodeErrorCorrection(switches[0])
	}
	return level.normalized(), len(switches) >= 2 && switches[1] == 'M'
}

// standardSwitches returns the error correction level, the data input and
// the comma as Zebra's guide writes them. A level that is none of the four
// is written as M, which is how it is read.
func (b *BarcodeQR) standardSwitches() string {
	dataInput := 'A'
	if b.ManualInput {
		dataInput = 'M'
	}
	return fmt.Sprintf("%c%c,", b.ErrorCorrection.normalized(), dataInput)
}

// fieldData returns the field data that the ZPL method writes: any mixed
// mode switch, the switches and Data.
func (b *BarcodeQR) fieldData() string {
	var mixedMode string
	if m := b.MixedMode; m != nil {
		mixedMode = fmt.Sprintf("D%02d%02d%02X,", min(max(m.Code, 0), 99), min(max(m.Divisions, 0), 99), m.Parity)
	}
	if b.RawSwitches != "" || b.OmitSwitches {
		raw := mixedMode + b.RawSwitches + b.Data
		_, switches, data := readQRFieldData(raw)
		level, manualInput := readQRSwitches(switches)
		if switches == b.RawSwitches && data == b.Data && level == b.ErrorCorrection && manualInput == b.ManualInput {
			return raw
		}
	}
	return mixedMode + b.standardSwitches() + b.Data
}

// NewBarcodeQR creates a model 2 QR code with medium error correction.
// Magnification is the size of one module in dots, from 1 to 10, or 0 for
// the printer's own.
func NewBarcodeQR(data string, magnification int) *BarcodeQR {
	return &BarcodeQR{
		Orientation:         OrientationNormal,
		Model:               QRCodeModel2,
		MagnificationFactor: magnification,
		ErrorCorrection:     QRCodeECMedium,
		MaskValue:           7,
		Data:                data,
	}
}

// WithOrientation sets the QR code orientation.
func (b *BarcodeQR) WithOrientation(o Orientation) *BarcodeQR {
	b.Orientation = o
	return b
}

// WithModel sets the QR code model.
func (b *BarcodeQR) WithModel(model QRCodeModel) *BarcodeQR {
	b.Model = model
	return b
}

// WithErrorCorrection sets the error correction level.
func (b *BarcodeQR) WithErrorCorrection(ec QRCodeErrorCorrection) *BarcodeQR {
	b.ErrorCorrection = ec
	return b
}

// command returns the barcode's command and its parameters: what it writes
// before its field data.
func (b *BarcodeQR) command() string {
	// ^BQo,m,s - o=orientation, m=model, s=magnification, left out at 0
	out := fmt.Sprintf("^BQ%s,%d", b.Orientation, b.Model)
	if b.MagnificationFactor != 0 {
		out += fmt.Sprintf(",%d", b.MagnificationFactor)
	}
	return out
}

// ZPL returns the ZPL representation.
func (b *BarcodeQR) ZPL() string {
	// ^FD mixed mode, error correction, data input, a comma, data
	return b.command() + fieldDataZPL(b.fieldData())
}

// WriteTo writes the ZPL to the writer.
func (b *BarcodeQR) WriteTo(w io.Writer) (int64, error) {
	n, err := io.WriteString(w, b.ZPL())
	return int64(n), err
}

// BarcodeDataMatrix represents a ^BX command for DataMatrix barcodes.
//
// Data is what the barcode encodes. With no data it writes ^FD^FS and draws
// nothing, and a [FieldData] added to the label after it is a field of its
// own, which draws as text: put the data in the barcode.
type BarcodeDataMatrix struct {
	Orientation  Orientation
	Height       int // Module size (height of individual cells)
	QualityLevel int // 0, 50, 80, 100, 140, 200
	Columns      int // Number of columns (even, 10-144)
	Rows         int // Number of rows (even, 10-144)
	FormatID     int // Format identifier
	EscapeChar   rune
	AspectRatio  int // 1 = square, 2 = rectangular
	Data         string
}

// NewBarcodeDataMatrix creates a new DataMatrix barcode command.
func NewBarcodeDataMatrix(data string, height int) *BarcodeDataMatrix {
	return &BarcodeDataMatrix{
		Orientation:  OrientationNormal,
		Height:       height,
		QualityLevel: 200,
		Columns:      0, // Auto
		Rows:         0, // Auto
		FormatID:     6, // ECC 200
		EscapeChar:   '~',
		AspectRatio:  1,
		Data:         data,
	}
}

// WithOrientation sets the DataMatrix orientation.
func (b *BarcodeDataMatrix) WithOrientation(o Orientation) *BarcodeDataMatrix {
	b.Orientation = o
	return b
}

// WithQualityLevel sets the quality level.
func (b *BarcodeDataMatrix) WithQualityLevel(level int) *BarcodeDataMatrix {
	b.QualityLevel = level
	return b
}

// WithSize sets the explicit size (columns and rows).
func (b *BarcodeDataMatrix) WithSize(columns, rows int) *BarcodeDataMatrix {
	b.Columns = columns
	b.Rows = rows
	return b
}

// WithRectangular sets the aspect ratio to rectangular.
func (b *BarcodeDataMatrix) WithRectangular() *BarcodeDataMatrix {
	b.AspectRatio = 2
	return b
}

// command returns the barcode's command and its parameters: what it writes
// before its field data.
func (b *BarcodeDataMatrix) command() string {
	return fmt.Sprintf("^BX%s,%d,%d,%d,%d,%d,%c,%d",
		b.Orientation, b.Height, b.QualityLevel, b.Columns, b.Rows,
		b.FormatID, b.EscapeChar, b.AspectRatio)
}

// ZPL returns the ZPL representation.
func (b *BarcodeDataMatrix) ZPL() string {
	return b.command() + fieldDataZPL(b.Data)
}

// WriteTo writes the ZPL to the writer.
func (b *BarcodeDataMatrix) WriteTo(w io.Writer) (int64, error) {
	n, err := io.WriteString(w, b.ZPL())
	return int64(n), err
}

// BarcodePDF417 represents a ^B7 command for PDF417 barcodes.
//
// Data is what the barcode encodes. With no data it writes ^FD^FS and draws
// nothing, and a [FieldData] added to the label after it is a field of its
// own, which draws as text: put the data in the barcode.
type BarcodePDF417 struct {
	Orientation   Orientation
	Height        int  // Height of one row in dots; under 1, the renderer uses three times the module width
	SecurityLevel int  // 0-8
	DataColumns   int  // 1-30; 0 = automatic
	Rows          int  // 3-90; 0 = automatic
	Truncate      bool // Truncated PDF417
	Data          string
}

// NewBarcodePDF417 creates a new PDF417 barcode command.
func NewBarcodePDF417(data string, height int) *BarcodePDF417 {
	return &BarcodePDF417{
		Orientation:   OrientationNormal,
		Height:        height,
		SecurityLevel: 0,
		DataColumns:   0, // Auto
		Rows:          0, // Auto
		Truncate:      false,
		Data:          data,
	}
}

// WithOrientation sets the PDF417 orientation.
func (b *BarcodePDF417) WithOrientation(o Orientation) *BarcodePDF417 {
	b.Orientation = o
	return b
}

// WithSecurityLevel sets the error correction level.
func (b *BarcodePDF417) WithSecurityLevel(level int) *BarcodePDF417 {
	b.SecurityLevel = level
	return b
}

// WithColumns sets the number of data columns.
func (b *BarcodePDF417) WithColumns(columns int) *BarcodePDF417 {
	b.DataColumns = columns
	return b
}

// WithRows sets the number of rows.
func (b *BarcodePDF417) WithRows(rows int) *BarcodePDF417 {
	b.Rows = rows
	return b
}

// WithTruncation enables truncated PDF417.
func (b *BarcodePDF417) WithTruncation(truncate bool) *BarcodePDF417 {
	b.Truncate = truncate
	return b
}

// command returns the barcode's command and its parameters: what it writes
// before its field data.
func (b *BarcodePDF417) command() string {
	truncate := 'N'
	if b.Truncate {
		truncate = 'Y'
	}
	return fmt.Sprintf("^B7%s,%d,%d,%d,%d,%c",
		b.Orientation, b.Height, b.SecurityLevel, b.DataColumns, b.Rows, truncate)
}

// ZPL returns the ZPL representation.
func (b *BarcodePDF417) ZPL() string {
	return b.command() + fieldDataZPL(b.Data)
}

// WriteTo writes the ZPL to the writer.
func (b *BarcodePDF417) WriteTo(w io.Writer) (int64, error) {
	n, err := io.WriteString(w, b.ZPL())
	return int64(n), err
}

// BarcodeAztec represents a ^BO command for Aztec barcodes.
//
// Data is what the barcode encodes. With no data it writes ^FD^FS and draws
// nothing, and a [FieldData] added to the label after it is a field of its
// own, which draws as text: put the data in the barcode.
type BarcodeAztec struct {
	Orientation     Orientation
	Magnification   int  // 1-10, size of each module
	ECICEnabled     bool // Extended Channel Interpretation
	ECINumber       int  // ECI code page number; neither the ZPL method nor the renderer uses it
	ErrorCorrection int  // Error correction percentage (0=default, 1-99=%, 101-104=layers, 201-232=size, 300=compact)
	MenuSymbol      bool // Menu symbol (for mobile device linking)
	SymbolCount     int  // Number of symbols for structured append
	SymbolID        string
	Data            string
}

// NewBarcodeAztec creates a new Aztec barcode command.
func NewBarcodeAztec(data string, magnification int) *BarcodeAztec {
	return &BarcodeAztec{
		Orientation:     OrientationNormal,
		Magnification:   magnification,
		ECICEnabled:     false,
		ECINumber:       0,
		ErrorCorrection: 0, // Default
		MenuSymbol:      false,
		SymbolCount:     1,
		SymbolID:        "",
		Data:            data,
	}
}

// WithOrientation sets the Aztec barcode orientation.
func (b *BarcodeAztec) WithOrientation(o Orientation) *BarcodeAztec {
	b.Orientation = o
	return b
}

// WithMagnification sets the magnification (module size).
func (b *BarcodeAztec) WithMagnification(m int) *BarcodeAztec {
	if m < 1 {
		m = 1
	}
	if m > 10 {
		m = 10
	}
	b.Magnification = m
	return b
}

// WithErrorCorrection sets the error correction level.
func (b *BarcodeAztec) WithErrorCorrection(ec int) *BarcodeAztec {
	b.ErrorCorrection = ec
	return b
}

// command returns the barcode's command and its parameters: what it writes
// before its field data.
func (b *BarcodeAztec) command() string {
	ecic := 'N'
	if b.ECICEnabled {
		ecic = 'Y'
	}
	menu := 'N'
	if b.MenuSymbol {
		menu = 'Y'
	}
	return fmt.Sprintf("^BO%s,%d,%c,%d,%c,%d,%s",
		b.Orientation, b.Magnification, ecic, b.ErrorCorrection, menu, b.SymbolCount, b.SymbolID)
}

// ZPL returns the ZPL representation.
func (b *BarcodeAztec) ZPL() string {
	return b.command() + fieldDataZPL(b.Data)
}

// WriteTo writes the ZPL to the writer.
func (b *BarcodeAztec) WriteTo(w io.Writer) (int64, error) {
	n, err := io.WriteString(w, b.ZPL())
	return int64(n), err
}

// BarcodeEAN13 represents a ^BE command for EAN-13 barcodes.
// The renderer does not draw it yet.
type BarcodeEAN13 struct {
	Orientation         Orientation
	Height              int
	PrintInterpretation bool
	InterpretationAbove bool
	Data                string
}

// NewBarcodeEAN13 creates a new EAN-13 barcode command.
func NewBarcodeEAN13(data string, height int) *BarcodeEAN13 {
	return &BarcodeEAN13{
		Orientation:         OrientationNormal,
		Height:              height,
		PrintInterpretation: true,
		InterpretationAbove: false,
		Data:                data,
	}
}

// WithOrientation sets the barcode orientation.
func (b *BarcodeEAN13) WithOrientation(o Orientation) *BarcodeEAN13 {
	b.Orientation = o
	return b
}

// WithInterpretation sets whether to print human-readable text.
func (b *BarcodeEAN13) WithInterpretation(printText, above bool) *BarcodeEAN13 {
	b.PrintInterpretation = printText
	b.InterpretationAbove = above
	return b
}

// ZPL returns the ZPL representation.
func (b *BarcodeEAN13) ZPL() string {
	printInterp := 'Y'
	if !b.PrintInterpretation {
		printInterp = 'N'
	}
	interpAbove := 'N'
	if b.InterpretationAbove {
		interpAbove = 'Y'
	}
	return fmt.Sprintf("^BE%s,%d,%c,%c",
		b.Orientation, b.Height, printInterp, interpAbove) + fieldDataZPL(b.Data)
}

// WriteTo writes the ZPL to the writer.
func (b *BarcodeEAN13) WriteTo(w io.Writer) (int64, error) {
	n, err := io.WriteString(w, b.ZPL())
	return int64(n), err
}

// BarcodeUPCA represents a ^BU command for UPC-A barcodes.
// The renderer does not draw it yet.
type BarcodeUPCA struct {
	Orientation         Orientation
	Height              int
	PrintInterpretation bool
	InterpretationAbove bool
	CheckDigit          bool
	Data                string
}

// NewBarcodeUPCA creates a new UPC-A barcode command.
func NewBarcodeUPCA(data string, height int) *BarcodeUPCA {
	return &BarcodeUPCA{
		Orientation:         OrientationNormal,
		Height:              height,
		PrintInterpretation: true,
		InterpretationAbove: false,
		CheckDigit:          true,
		Data:                data,
	}
}

// WithOrientation sets the barcode orientation.
func (b *BarcodeUPCA) WithOrientation(o Orientation) *BarcodeUPCA {
	b.Orientation = o
	return b
}

// WithInterpretation sets whether to print human-readable text.
func (b *BarcodeUPCA) WithInterpretation(printText, above bool) *BarcodeUPCA {
	b.PrintInterpretation = printText
	b.InterpretationAbove = above
	return b
}

// WithCheckDigit enables check digit printing.
func (b *BarcodeUPCA) WithCheckDigit(enabled bool) *BarcodeUPCA {
	b.CheckDigit = enabled
	return b
}

// ZPL returns the ZPL representation.
func (b *BarcodeUPCA) ZPL() string {
	printInterp := 'Y'
	if !b.PrintInterpretation {
		printInterp = 'N'
	}
	interpAbove := 'N'
	if b.InterpretationAbove {
		interpAbove = 'Y'
	}
	checkDigit := 'Y'
	if !b.CheckDigit {
		checkDigit = 'N'
	}
	return fmt.Sprintf("^BU%s,%d,%c,%c,%c",
		b.Orientation, b.Height, printInterp, interpAbove, checkDigit) + fieldDataZPL(b.Data)
}

// WriteTo writes the ZPL to the writer.
func (b *BarcodeUPCA) WriteTo(w io.Writer) (int64, error) {
	n, err := io.WriteString(w, b.ZPL())
	return int64(n), err
}

// BarcodeInterleaved2of5 represents a ^B2 command for Interleaved 2 of 5 barcodes.
// The renderer does not draw it yet.
type BarcodeInterleaved2of5 struct {
	Orientation         Orientation
	Height              int
	PrintInterpretation bool
	InterpretationAbove bool
	CheckDigit          bool
	Data                string
}

// NewBarcodeInterleaved2of5 creates a new Interleaved 2 of 5 barcode command.
func NewBarcodeInterleaved2of5(data string, height int) *BarcodeInterleaved2of5 {
	return &BarcodeInterleaved2of5{
		Orientation:         OrientationNormal,
		Height:              height,
		PrintInterpretation: true,
		InterpretationAbove: false,
		CheckDigit:          false,
		Data:                data,
	}
}

// WithOrientation sets the barcode orientation.
func (b *BarcodeInterleaved2of5) WithOrientation(o Orientation) *BarcodeInterleaved2of5 {
	b.Orientation = o
	return b
}

// WithInterpretation sets whether to print human-readable text.
func (b *BarcodeInterleaved2of5) WithInterpretation(printText, above bool) *BarcodeInterleaved2of5 {
	b.PrintInterpretation = printText
	b.InterpretationAbove = above
	return b
}

// WithCheckDigit enables Mod 10 check digit.
func (b *BarcodeInterleaved2of5) WithCheckDigit(enabled bool) *BarcodeInterleaved2of5 {
	b.CheckDigit = enabled
	return b
}

// ZPL returns the ZPL representation.
func (b *BarcodeInterleaved2of5) ZPL() string {
	checkDigit := 'N'
	if b.CheckDigit {
		checkDigit = 'Y'
	}
	printInterp := 'Y'
	if !b.PrintInterpretation {
		printInterp = 'N'
	}
	interpAbove := 'N'
	if b.InterpretationAbove {
		interpAbove = 'Y'
	}
	return fmt.Sprintf("^B2%s,%d,%c,%c,%c",
		b.Orientation, b.Height, printInterp, interpAbove, checkDigit) + fieldDataZPL(b.Data)
}

// WriteTo writes the ZPL to the writer.
func (b *BarcodeInterleaved2of5) WriteTo(w io.Writer) (int64, error) {
	n, err := io.WriteString(w, b.ZPL())
	return int64(n), err
}

// MaxiCodeMode represents the MaxiCode encoding mode.
type MaxiCodeMode int

// MaxiCode modes.
const (
	MaxiCodeMode2 MaxiCodeMode = 2 // Structured Carrier Message (US)
	MaxiCodeMode3 MaxiCodeMode = 3 // Structured Carrier Message (International)
	MaxiCodeMode4 MaxiCodeMode = 4 // Standard Symbol (full ECC)
	MaxiCodeMode5 MaxiCodeMode = 5 // Full ECC (secure data)
	MaxiCodeMode6 MaxiCodeMode = 6 // Reader Programming
)

// BarcodeMaxiCode represents a ^BD command for MaxiCode 2D barcodes.
// MaxiCode is a fixed-size 2D barcode primarily used by UPS for package tracking.
//
// Data is what the barcode encodes. With no data it writes ^FD^FS and draws
// nothing, and a [FieldData] added to the label after it is a field of its
// own, which draws as text: put the data in the barcode.
type BarcodeMaxiCode struct {
	Mode         MaxiCodeMode
	SymbolNumber int // Symbol number for structured append (1-8)
	SymbolCount  int // Total symbols in structured append (1-8)
	Data         string
	// HexIndicator has no effect.
	//
	// Deprecated: the ZPL method ignores HexIndicator. It writes the hex
	// escapes that Data needs itself, so Data holds none.
	HexIndicator rune
}

// NewBarcodeMaxiCode creates a new MaxiCode barcode command.
// Valid modes are 2-6; invalid modes default to mode 4 (standard symbol).
func NewBarcodeMaxiCode(data string, mode MaxiCodeMode) *BarcodeMaxiCode {
	// Validate mode range (2-6 are valid MaxiCode modes)
	if mode < MaxiCodeMode2 || mode > MaxiCodeMode6 {
		mode = MaxiCodeMode4 // Default to standard symbol mode
	}
	return &BarcodeMaxiCode{
		Mode:         mode,
		SymbolNumber: 1,
		SymbolCount:  1,
		Data:         data,
	}
}

// WithStructuredAppend sets the structured append parameters.
func (b *BarcodeMaxiCode) WithStructuredAppend(symbolNumber, symbolCount int) *BarcodeMaxiCode {
	b.SymbolNumber = symbolNumber
	b.SymbolCount = symbolCount
	return b
}

// WithHexIndicator sets HexIndicator.
//
// Deprecated: the ZPL method ignores HexIndicator. Pass the data with no hex
// escapes in it: the ZPL method writes them itself.
func (b *BarcodeMaxiCode) WithHexIndicator(indicator rune) *BarcodeMaxiCode {
	b.HexIndicator = indicator
	return b
}

// command returns the barcode's command and its parameters: what it writes
// before its field data.
func (b *BarcodeMaxiCode) command() string {
	return fmt.Sprintf("^BD%d,%d,%d", b.Mode, b.SymbolNumber, b.SymbolCount)
}

// ZPL returns the ZPL representation.
func (b *BarcodeMaxiCode) ZPL() string {
	return b.command() + fieldDataZPL(b.Data)
}

// WriteTo writes the ZPL to the writer.
func (b *BarcodeMaxiCode) WriteTo(w io.Writer) (int64, error) {
	n, err := io.WriteString(w, b.ZPL())
	return int64(n), err
}

// BarcodeCodabar represents a ^BK command for an ANSI Codabar barcode.
//
// Start and Stop are the start and stop characters, A, B, C or D. When Data
// starts and ends with one of them, as carriers write it, Data holds its own,
// and the renderer does not add Start and Stop.
//
// With no data it writes ^FD^FS and draws nothing, and a [FieldData] added
// to the label after it is a field of its own, which draws as text: put the
// data in the barcode.
type BarcodeCodabar struct {
	Orientation         Orientation // 0 follows the field direction (^FW)
	Height              int         // Bar height in dots; 0 uses the ^BY height
	PrintInterpretation bool        // Human-readable line
	InterpretationAbove bool        // Print the line above the barcode
	Start, Stop         rune
	Data                string
}

// NewBarcodeCodabar creates an upright Codabar barcode with start and stop
// character A and the interpretation line below the bars.
func NewBarcodeCodabar(data string, height int) *BarcodeCodabar {
	return &BarcodeCodabar{
		Orientation:         OrientationNormal,
		Height:              height,
		PrintInterpretation: true,
		Start:               'A',
		Stop:                'A',
		Data:                data,
	}
}

// WithOrientation sets the barcode orientation.
func (b *BarcodeCodabar) WithOrientation(o Orientation) *BarcodeCodabar {
	b.Orientation = o
	return b
}

// WithInterpretation sets whether to print human-readable text.
func (b *BarcodeCodabar) WithInterpretation(printText, above bool) *BarcodeCodabar {
	b.PrintInterpretation = printText
	b.InterpretationAbove = above
	return b
}

// WithStartStop sets the start and stop characters.
func (b *BarcodeCodabar) WithStartStop(start, stop rune) *BarcodeCodabar {
	b.Start = start
	b.Stop = stop
	return b
}

// command returns the barcode's command and its parameters: what it writes
// before its field data.
func (b *BarcodeCodabar) command() string {
	printInterp := 'Y'
	if !b.PrintInterpretation {
		printInterp = 'N'
	}
	interpAbove := 'N'
	if b.InterpretationAbove {
		interpAbove = 'Y'
	}
	return fmt.Sprintf("^BK%s,N,%d,%c,%c,%c,%c",
		b.Orientation, b.Height, printInterp, interpAbove, b.Start, b.Stop)
}

// ZPL returns the ZPL representation. The check digit parameter is N, the
// only value Zebra takes.
func (b *BarcodeCodabar) ZPL() string {
	return b.command() + fieldDataZPL(b.Data)
}

// WriteTo writes the ZPL to the writer.
func (b *BarcodeCodabar) WriteTo(w io.Writer) (int64, error) {
	n, err := io.WriteString(w, b.ZPL())
	return int64(n), err
}
