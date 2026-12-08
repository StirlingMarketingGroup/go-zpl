package zpl

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"strings"
)

// GraphicBox represents a ^GB command for drawing boxes/rectangles. The ZPL
// method writes the command and the ^FS that ends its field.
type GraphicBox struct {
	Width        int // In dots
	Height       int // In dots
	Thickness    int // Line thickness in dots
	Color        LineColor
	CornerRadius int // Corner rounding, 0 to 8; the renderer ignores it
}

// NewGraphicBox creates a new graphic box command.
func NewGraphicBox(width, height, thickness int) *GraphicBox {
	return &GraphicBox{
		Width:        width,
		Height:       height,
		Thickness:    thickness,
		Color:        LineColorBlack,
		CornerRadius: 0,
	}
}

// WithColor sets the line color.
func (g *GraphicBox) WithColor(color LineColor) *GraphicBox {
	g.Color = color
	return g
}

// WithCornerRadius sets the corner rounding. ZPL takes 0 (square) to 8 (the
// most rounded), and WithCornerRadius does not check the value. The renderer
// ignores it and draws square corners.
func (g *GraphicBox) WithCornerRadius(radius int) *GraphicBox {
	g.CornerRadius = radius
	return g
}

// ZPL returns the ZPL representation.
func (g *GraphicBox) ZPL() string {
	return fmt.Sprintf("^GB%d,%d,%d,%c,%d^FS", g.Width, g.Height, g.Thickness, g.Color, g.CornerRadius)
}

// WriteTo writes the ZPL to the writer.
func (g *GraphicBox) WriteTo(w io.Writer) (int64, error) {
	n, err := io.WriteString(w, g.ZPL())
	return int64(n), err
}

// GraphicCircle represents a ^GC command for drawing circles. The ZPL method
// writes the command and the ^FS that ends its field.
type GraphicCircle struct {
	Diameter  int
	Thickness int
	Color     LineColor
}

// NewGraphicCircle creates a new graphic circle command.
func NewGraphicCircle(diameter, thickness int) *GraphicCircle {
	return &GraphicCircle{
		Diameter:  diameter,
		Thickness: thickness,
		Color:     LineColorBlack,
	}
}

// WithColor sets the line color.
func (g *GraphicCircle) WithColor(color LineColor) *GraphicCircle {
	g.Color = color
	return g
}

// ZPL returns the ZPL representation.
func (g *GraphicCircle) ZPL() string {
	return fmt.Sprintf("^GC%d,%d,%c^FS", g.Diameter, g.Thickness, g.Color)
}

// WriteTo writes the ZPL to the writer.
func (g *GraphicCircle) WriteTo(w io.Writer) (int64, error) {
	n, err := io.WriteString(w, g.ZPL())
	return int64(n), err
}

// DiagonalOrientation represents the lean direction of a diagonal line.
type DiagonalOrientation rune

const (
	// DiagonalRightLeaning draws from lower-left to upper-right, as "/".
	DiagonalRightLeaning DiagonalOrientation = 'R'
	// DiagonalLeftLeaning draws from upper-left to lower-right, as "\".
	DiagonalLeftLeaning DiagonalOrientation = 'L'
)

// GraphicDiagonalLine represents a ^GD command for drawing diagonal lines.
// The ZPL method writes the command and the ^FS that ends its field.
type GraphicDiagonalLine struct {
	Width       int
	Height      int
	Thickness   int
	Color       LineColor
	Orientation DiagonalOrientation
}

// NewGraphicDiagonalLine creates a new graphic diagonal line command.
func NewGraphicDiagonalLine(width, height, thickness int) *GraphicDiagonalLine {
	return &GraphicDiagonalLine{
		Width:       width,
		Height:      height,
		Thickness:   thickness,
		Color:       LineColorBlack,
		Orientation: DiagonalRightLeaning,
	}
}

// WithColor sets the line color.
func (g *GraphicDiagonalLine) WithColor(color LineColor) *GraphicDiagonalLine {
	g.Color = color
	return g
}

// WithLeftLeaning sets the diagonal to lean left.
func (g *GraphicDiagonalLine) WithLeftLeaning() *GraphicDiagonalLine {
	g.Orientation = DiagonalLeftLeaning
	return g
}

// WithRightLeaning sets the diagonal to lean right.
func (g *GraphicDiagonalLine) WithRightLeaning() *GraphicDiagonalLine {
	g.Orientation = DiagonalRightLeaning
	return g
}

// ZPL returns the ZPL representation.
func (g *GraphicDiagonalLine) ZPL() string {
	return fmt.Sprintf("^GD%d,%d,%d,%c,%c^FS", g.Width, g.Height, g.Thickness, g.Color, g.Orientation)
}

// WriteTo writes the ZPL to the writer.
func (g *GraphicDiagonalLine) WriteTo(w io.Writer) (int64, error) {
	n, err := io.WriteString(w, g.ZPL())
	return int64(n), err
}

// GraphicEllipse represents a ^GE command for drawing ellipses. The ZPL
// method writes the command and the ^FS that ends its field.
type GraphicEllipse struct {
	Width     int
	Height    int
	Thickness int
	Color     LineColor
}

// NewGraphicEllipse creates a new graphic ellipse command.
func NewGraphicEllipse(width, height, thickness int) *GraphicEllipse {
	return &GraphicEllipse{
		Width:     width,
		Height:    height,
		Thickness: thickness,
		Color:     LineColorBlack,
	}
}

// WithColor sets the line color.
func (g *GraphicEllipse) WithColor(color LineColor) *GraphicEllipse {
	g.Color = color
	return g
}

// ZPL returns the ZPL representation.
func (g *GraphicEllipse) ZPL() string {
	return fmt.Sprintf("^GE%d,%d,%d,%c^FS", g.Width, g.Height, g.Thickness, g.Color)
}

// WriteTo writes the ZPL to the writer.
func (g *GraphicEllipse) WriteTo(w io.Writer) (int64, error) {
	n, err := io.WriteString(w, g.ZPL())
	return int64(n), err
}

// GraphicSymbol represents a ^GS command for printing symbols. The ZPL method
// writes the command, the symbol as its field data and the ^FS that ends its
// field. The renderer does not draw it yet.
type GraphicSymbol struct {
	Orientation Orientation
	Height      int
	Width       int
	Symbol      rune
}

// Predefined symbols for ^GS command.
const (
	SymbolRegisteredTrademark = 'A'
	SymbolCopyright           = 'B'
	SymbolTrademark           = 'C'
	SymbolUnderwritersLab     = 'D'
	SymbolCanadianStandards   = 'E'
)

// NewGraphicSymbol creates a new graphic symbol command.
func NewGraphicSymbol(symbol rune, height, width int) *GraphicSymbol {
	return &GraphicSymbol{
		Orientation: OrientationNormal,
		Height:      height,
		Width:       width,
		Symbol:      symbol,
	}
}

// WithOrientation sets the symbol orientation.
func (g *GraphicSymbol) WithOrientation(o Orientation) *GraphicSymbol {
	g.Orientation = o
	return g
}

// ZPL returns the ZPL representation.
func (g *GraphicSymbol) ZPL() string {
	return fmt.Sprintf("^GS%s,%d,%d", g.Orientation, g.Height, g.Width) + fieldDataZPL(string(g.Symbol))
}

// WriteTo writes the ZPL to the writer.
func (g *GraphicSymbol) WriteTo(w io.Writer) (int64, error) {
	n, err := io.WriteString(w, g.ZPL())
	return int64(n), err
}

// GraphicFieldFormat represents the compression format for ^GF commands.
type GraphicFieldFormat rune

const (
	// GraphicFieldASCII is ASCII hexadecimal format (^GFA).
	GraphicFieldASCII GraphicFieldFormat = 'A'
	// GraphicFieldBinary is binary format (^GFB).
	GraphicFieldBinary GraphicFieldFormat = 'B'
	// GraphicFieldCompressed is compressed binary format (^GFC). Zebra has
	// not published its compression, so a parsed graphic keeps its bytes as
	// they were sent, in BinaryData, and the renderer draws nothing for it
	// (issue 86).
	GraphicFieldCompressed GraphicFieldFormat = 'C'
)

// GraphicField represents a ^GF command for embedding bitmap graphics.
//
// The ZPL method writes the command, its data and the ^FS that ends its
// field. Binary data ends by its count, so for the binary formats the first
// count it writes is the length of BinaryData, whatever DataBytes holds.
type GraphicField struct {
	Format      GraphicFieldFormat
	DataBytes   int    // The first count of the ASCII format, which Zebra's guide wants to match TotalBytes; the binary formats write the length of BinaryData
	TotalBytes  int    // Total bytes comprising the graphic
	BytesPerRow int    // Number of bytes per row
	Data        string // The data of the ASCII format, in any form that ^GFA takes; Bitmap reads it
	BinaryData  []byte // The bytes as sent (for the binary and compressed binary formats)
}

// NewGraphicFieldASCII creates a new graphic field with ASCII hex data. It
// takes the two counts from the length of data, so data is plain hex digits:
// for another form of ^GFA data, set the fields of a GraphicField.
func NewGraphicFieldASCII(bytesPerRow int, data string) *GraphicField {
	return &GraphicField{
		Format:      GraphicFieldASCII,
		DataBytes:   len(data) / 2, // 2 hex chars per byte
		TotalBytes:  len(data) / 2,
		BytesPerRow: bytesPerRow,
		Data:        data,
	}
}

// NewGraphicFieldBinary creates a new graphic field with binary data.
func NewGraphicFieldBinary(bytesPerRow int, data []byte) *GraphicField {
	return &GraphicField{
		Format:      GraphicFieldBinary,
		DataBytes:   len(data),
		TotalBytes:  len(data),
		BytesPerRow: bytesPerRow,
		BinaryData:  data,
	}
}

// Bitmap returns the graphic's dots, row after row. A row is BytesPerRow
// bytes, or one byte when BytesPerRow is 0 or less. A byte is eight dots from
// left to right, and a set bit is a black dot.
//
// The data of the ASCII format (^GFA) can be hex digits, Zebra's compressed
// hex, or :B64: or :Z64: text, and Bitmap reads each. A byte is two hex
// digits: a last digit alone is left out. For the binary format (^GFB) the
// dots are BinaryData, and the slice that Bitmap returns shares its bytes.
// Bitmap returns no dots for the compressed binary format (^GFC), whose
// compression Zebra has not published (issue 86), for :B64: or :Z64: text
// that does not decode, and for a Format that is none of the three constants.
//
// The graphic is TotalBytes bytes long: a printer ignores the data after
// them, and Bitmap leaves it out. A TotalBytes of 0 or less sets no length.
// The data of the ASCII format is read up to 16 MiB of dots.
func (g *GraphicField) Bitmap() []byte {
	var bitmap []byte
	switch g.Format {
	case GraphicFieldASCII:
		// Text that does not decode gives no digits. The digits are hex, so
		// the decode gives every whole byte, and its one error is for a last
		// digit alone.
		digits, _ := graphicFieldHex(g.Data, g.BytesPerRow)
		bitmap, _ = hex.DecodeString(digits)
	case GraphicFieldBinary:
		bitmap = g.BinaryData
	}
	if g.TotalBytes > 0 && len(bitmap) > g.TotalBytes {
		bitmap = bitmap[:g.TotalBytes]
	}
	return bitmap
}

// ZPL returns the ZPL representation.
func (g *GraphicField) ZPL() string {
	dataBytes, data := g.DataBytes, g.Data
	switch g.Format {
	case GraphicFieldBinary, GraphicFieldCompressed:
		// Binary data ends by its count, so the count is its length.
		dataBytes, data = len(g.BinaryData), string(g.BinaryData)
	}
	return fmt.Sprintf("^GF%c,%d,%d,%d,%s^FS", g.Format, dataBytes, g.TotalBytes, g.BytesPerRow, data)
}

// WriteTo writes the ZPL to the writer.
func (g *GraphicField) WriteTo(w io.Writer) (int64, error) {
	n, err := io.WriteString(w, g.ZPL())
	return int64(n), err
}

// maxGraphicFieldBytes is the most dots, in bytes, that the data of one ^GF
// field is read to. A few bytes of compressed data can claim any size, so the
// data is cut here. No label comes near it: a graphic that covers a 4 by 6
// inch label at 600 dpi is about 1 MB.
const maxGraphicFieldBytes = 16 << 20

// graphicFieldHex returns the dots of ^GFA data as plain hex digits: two for
// each byte, and a last one alone when the data ends in the middle of a
// byte. data is the text after the command's header, in any form that ^GFA
// takes, and bytesPerRow is the header's.
//
// Data that starts with :B64: or :Z64: is Base64 text, of zlib data under
// :Z64:, and a colon and a CRC end it. The CRC is not checked (issue 103).
// Such data is never read as hex: when it does not decode, ok is false. Any
// other data is hex digits, which Zebra's compression may have shortened.
func graphicFieldHex(data string, bytesPerRow int) (digits string, ok bool) {
	text := strings.TrimSpace(data)
	encoded, inflate := strings.CutPrefix(text, ":Z64:")
	if !inflate {
		var isBase64 bool
		if encoded, isBase64 = strings.CutPrefix(text, ":B64:"); !isBase64 {
			return decompressGraphicFieldASCII(data, bytesPerRow), true
		}
	}
	if i := strings.LastIndexByte(encoded, ':'); i >= 0 {
		encoded = encoded[:i]
	}

	bitmap, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		// Base64 text with its padding left out is read too.
		bitmap, err = base64.RawStdEncoding.DecodeString(encoded)
	}
	if err != nil {
		return "", false
	}
	if inflate {
		zr, err := zlib.NewReader(bytes.NewReader(bitmap))
		if err != nil {
			return "", false
		}
		// One byte past the limit: data that ends at the limit is then read
		// to its end, where zlib checks it.
		bitmap, err = io.ReadAll(io.LimitReader(zr, maxGraphicFieldBytes+1))
		_ = zr.Close()
		if err != nil {
			return "", false
		}
	}
	// Longer data is cut, as hex digits are.
	bitmap = bitmap[:min(len(bitmap), maxGraphicFieldBytes)]
	var out strings.Builder
	out.Grow(len(bitmap) * 2)
	for _, b := range bitmap {
		out.WriteByte(hexDigits[b>>4])
		out.WriteByte(hexDigits[b&0x0F])
	}
	return out.String(), true
}

// decompressGraphicFieldASCII expands Zebra's alternative data-compression scheme
// used in ^GFA fields into plain hex nibbles. Plain hex digits keep their case,
// whitespace is ignored, and the output stops at twice maxGraphicFieldBytes digits.
//
// Rules (row length = bytesPerRow*2 nibbles):
//   - whitespace: ignore
//   - hex digit 0-9A-Fa-f: emit it count times (count defaults to 1); reset count
//   - uppercase G..Z: count += (ch - 'F')      // G=1 … Z=20; consecutive accumulate
//   - lowercase g..z: count += 20 * (ch - 'f') // g=20 … z=400
//   - ',' : fill remainder of current row with '0'
//   - '!' : fill remainder of current row with 'F'
//   - ':' : emit a copy of the previous complete row (or a row of '0' if none yet)
func decompressGraphicFieldASCII(data string, bytesPerRow int) string {
	if bytesPerRow <= 0 {
		bytesPerRow = 1
	}
	rowLen := min(bytesPerRow, maxGraphicFieldBytes) * 2
	maxLen := maxGraphicFieldBytes * 2

	var out strings.Builder
	out.Grow(min(len(data), maxGraphicFieldBytes) * 2)

	// write adds hex digits to the output, up to the limit. Each loop below
	// stops when the output is full.
	write := func(digits []byte) {
		out.Write(digits[:min(len(digits), maxLen-out.Len())])
	}

	var row []byte
	var prevRow []byte
	count := 0

	emitNibble := func(ch byte, n int) {
		for i := 0; i < n && out.Len() < maxLen; i++ {
			row = append(row, ch)
			if len(row) == rowLen {
				write(row)
				prevRow = append(prevRow[:0], row...)
				row = row[:0]
			}
		}
	}

	fillRest := func(fill byte) {
		for i := len(row); i < rowLen; i++ {
			row = append(row, fill)
		}
		write(row)
		prevRow = append(prevRow[:0], row...)
		row = row[:0]
		count = 0
	}

	for i := 0; i < len(data) && out.Len() < maxLen; i++ {
		ch := data[i]
		switch {
		case ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n':
			// ignore whitespace
		case (ch >= '0' && ch <= '9') || (ch >= 'A' && ch <= 'F') || (ch >= 'a' && ch <= 'f'):
			n := count
			if n == 0 {
				n = 1
			}
			// Hex digits keep their case.
			emitNibble(ch, n)
			count = 0
		case ch >= 'G' && ch <= 'Z':
			count = min(count+int(ch-'F'), maxLen)
		case ch >= 'g' && ch <= 'z':
			count = min(count+20*int(ch-'f'), maxLen)
		case ch == ',':
			fillRest('0')
		case ch == '!':
			fillRest('F')
		case ch == ':':
			if prevRow == nil {
				prevRow = bytes.Repeat([]byte{'0'}, rowLen)
			}
			n := count
			if n == 0 {
				n = 1
			}
			for j := 0; j < n && out.Len() < maxLen; j++ {
				write(prevRow)
			}
			row = row[:0]
			count = 0
		default:
			// Unknown character — ignore
		}
	}

	// Append any incomplete trailing row
	write(row)

	return out.String()
}
