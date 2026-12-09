package zpl

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
)

// FieldOrigin represents a ^FO command for positioning fields.
type FieldOrigin struct {
	X, Y          int
	Justification Justification // JustifyLeft or JustifyRight; zero leaves the z parameter out
}

// NewFieldOrigin creates a new field origin command.
func NewFieldOrigin(x, y int) *FieldOrigin {
	return &FieldOrigin{X: x, Y: y}
}

// WithJustification sets the field justification.
func (f *FieldOrigin) WithJustification(j Justification) *FieldOrigin {
	f.Justification = j
	return f
}

// ZPL returns the ZPL representation.
// The third parameter is the digit form of z: 1 right, 0 left.
func (f *FieldOrigin) ZPL() string {
	return fmt.Sprintf("^FO%d,%d%s", f.X, f.Y, fieldJustifyZPL(f.Justification))
}

// WriteTo writes the ZPL to the writer.
func (f *FieldOrigin) WriteTo(w io.Writer) (int64, error) {
	n, err := io.WriteString(w, f.ZPL())
	return int64(n), err
}

// FieldData represents a ^FD command containing field data.
//
// Data is the field's data, with no ^FH escapes in it. The ZPL method writes
// ^FD, Data and ^FS. When Data holds a control character, a ^ or a ~, it
// writes a ^FH first and those bytes as hex escapes, so no text in Data can
// start a command: "a^b" is written as ^FH^FDa_5Eb^FS.
type FieldData struct {
	Data string
}

// NewFieldData creates a new field data command.
func NewFieldData(data string) *FieldData {
	return &FieldData{Data: data}
}

// fieldDataZPL returns data as a ^FD command and the ^FS that ends its
// field. Field data cannot hold a control character, a ^ or a ~ as it is:
// data that holds one is written under a ^FH, as hex escapes.
func fieldDataZPL(data string) string {
	for i := 0; i < len(data); i++ {
		if needsHexEscape(data[i], defaultCharacters) {
			return "^FH^FD" + encodeHexEscapes(data, '_', defaultCharacters) + "^FS"
		}
	}
	return "^FD" + data + "^FS"
}

// ZPL returns the ZPL representation.
func (f *FieldData) ZPL() string {
	return fieldDataZPL(f.Data)
}

// WriteTo writes the ZPL to the writer.
func (f *FieldData) WriteTo(w io.Writer) (int64, error) {
	n, err := io.WriteString(w, f.ZPL())
	return int64(n), err
}

// FieldGroup is one field made of several commands, written with one ^FS at
// its end. A printer prints one thing for a field: the last of its barcode,
// symbol and shape commands, or its data as text, with its last ^FD or ^FV
// as the data. So one command of a group prints, unless a field ends before
// the group's end: at a FieldGroup inside it, at a command that writes a
// ^FS, or at a ^GF that the next command, other than a ~ command, is not the
// ^FS of. The renderer draws a label as its ZPL reads (see [Label.Parsed]).
// A parsed label holds a group for a field in which the parser turns a
// command of this package that would draw into a [RawCommand], because it
// prints nothing there, and for a field whose last command does not draw,
// such as a ^FH after its data. A command the parser never makes a command
// of its own from, such as a ^B3, is a RawCommand from the start, and leaves
// its field flat. A FieldGroup
// inside a FieldGroup writes its own ^FS, which ends the field that the
// commands before it are in.
type FieldGroup struct {
	Commands []Command
}

// NewFieldGroup creates one field of commands. It copies the slice, as
// [Label.AddAll] does.
func NewFieldGroup(commands ...Command) *FieldGroup {
	return &FieldGroup{Commands: slices.Clone(commands)}
}

// ZPL returns the ZPL representation that WriteTo writes. It is empty when
// WriteTo returns an error.
func (g *FieldGroup) ZPL() string {
	var b strings.Builder
	_, _ = g.WriteTo(&b)
	return b.String()
}

// WriteTo writes the ZPL representation: each command as its own WriteTo
// writes it, a command that draws without the ^FS it writes, and then the
// ^FS that ends the field. Any other command, such as a RawCommand or a
// command of the caller's own, is written whole: one whose text holds a ^FS
// ends the field there. A nil command, or a nil pointer inside the
// interface, is left out. WriteTo writes nothing, and returns the error, when
// a command fails to write, and when the group holds itself.
func (g *FieldGroup) WriteTo(w io.Writer) (int64, error) {
	if holdsItself(g, nil) {
		return 0, errors.New("zpl: the field group holds itself, as one of its commands or inside one")
	}
	var field bytes.Buffer
	for _, cmd := range g.Commands {
		if nilCommand(cmd) {
			continue
		}
		start := field.Len()
		if _, err := cmd.WriteTo(&field); err != nil {
			return 0, err
		}
		if draws(cmd) && bytes.HasSuffix(field.Bytes()[start:], []byte("^FS")) {
			field.Truncate(field.Len() - len("^FS"))
		}
	}
	field.WriteString("^FS")
	return field.WriteTo(w)
}

// RawCommand is a command as written, such as ^FN1 or ^XGR:LOGO.GRF,1,1. A
// parsed label holds one for each field command that this package makes no
// command of its own from: one it does not read, one that draws nothing, such
// as a ^GF with no data, and one that prints nothing in its field, such as a
// ^BQ with no ^FD or the first of two boxes, written as its own command
// writes it. Its field then stays a field, of its kind, when the label writes
// generated ZPL. A label is drawn as its ZPL reads (see [Label.Parsed]), so
// the renderer reads this text as Parse does. Text is written as it is: it
// starts with ^ and uses commas, as the commands of this package do.
type RawCommand struct {
	Text string
}

// NewRawCommand creates a command that writes text as it is.
func NewRawCommand(text string) *RawCommand {
	return &RawCommand{Text: text}
}

// ZPL returns Text.
func (c *RawCommand) ZPL() string {
	return c.Text
}

// WriteTo writes the ZPL to the writer.
func (c *RawCommand) WriteTo(w io.Writer) (int64, error) {
	n, err := io.WriteString(w, c.ZPL())
	return int64(n), err
}

// RFID is a ^RF command. The data of its field is written to an RFID tag, or
// read from one, and a Zebra prints nothing for it: no text and no barcode
// in its field takes the data. Params is kept as written, and nothing checks
// it.
type RFID struct {
	Params string // the parameters as written after ^RF, such as "W,H": the operation, the format and where on the tag
}

// NewRFID creates an RFID command with the parameters as written after ^RF.
func NewRFID(params string) *RFID {
	return &RFID{Params: params}
}

// ZPL returns the ZPL representation.
func (r *RFID) ZPL() string {
	return "^RF" + r.Params
}

// WriteTo writes the ZPL to the writer.
func (r *RFID) WriteTo(w io.Writer) (int64, error) {
	n, err := io.WriteString(w, r.ZPL())
	return int64(n), err
}

// EndsField reports whether a field ends at cmd, so that the commands after it
// belong to the next field. A FieldGroup ends its field, and so does a command
// that draws: field data, a box, a circle, a diagonal line, an ellipse, a
// graphic, a symbol and a barcode, with data or without. The renderer ends
// what a field set, such as its ^A and ^FR, and its position, at each of
// them. EndsField does not read a command's text: in the label that
// [Label.Parsed] returns, which the renderer draws, a RawCommand ends no
// field.
func EndsField(cmd Command) bool {
	_, ok := cmd.(*FieldGroup)
	return ok || draws(cmd)
}

// draws reports whether cmd is a command that draws: field data, a shape, a
// graphic, a symbol or a barcode, with or without data. Its ZPL ends with the
// ^FS that ends its field.
func draws(cmd Command) bool {
	switch cmd.(type) {
	case *FieldData, *GraphicBox, *GraphicCircle, *GraphicDiagonalLine, *GraphicEllipse, *GraphicField,
		*GraphicSymbol, *BarcodeCode128, *BarcodePDF417, *BarcodeQR, *BarcodeDataMatrix, *BarcodeAztec,
		*BarcodeMaxiCode, *BarcodeCode39, *BarcodeEAN13, *BarcodeUPCA, *BarcodeInterleaved2of5, *BarcodeCodabar:
		return true
	}
	return false
}

// FieldTypeset represents a ^FT command for baseline positioning.
type FieldTypeset struct {
	X, Y          int
	Justification Justification // JustifyLeft or JustifyRight; zero leaves the z parameter out
}

// NewFieldTypeset creates a new field typeset command.
func NewFieldTypeset(x, y int) *FieldTypeset {
	return &FieldTypeset{X: x, Y: y}
}

// WithJustification sets the field justification.
func (f *FieldTypeset) WithJustification(j Justification) *FieldTypeset {
	f.Justification = j
	return f
}

// ZPL returns the ZPL representation.
// The third parameter is the digit form of z: 1 right, 0 left.
func (f *FieldTypeset) ZPL() string {
	return fmt.Sprintf("^FT%d,%d%s", f.X, f.Y, fieldJustifyZPL(f.Justification))
}

// fieldJustifyZPL is the ^FO, ^FT and ^FW z parameter. Right is 1, left is 0,
// and every other value is omitted.
func fieldJustifyZPL(j Justification) string {
	switch j {
	case JustifyRight:
		return ",1"
	case JustifyLeft:
		return ",0"
	default:
		return ""
	}
}

// WriteTo writes the ZPL to the writer.
func (f *FieldTypeset) WriteTo(w io.Writer) (int64, error) {
	n, err := io.WriteString(w, f.ZPL())
	return int64(n), err
}

// FieldReverse represents a ^FR command for reverse printing.
type FieldReverse struct{}

// NewFieldReverse creates a new field reverse command.
func NewFieldReverse() *FieldReverse {
	return &FieldReverse{}
}

// ZPL returns the ZPL representation.
func (f *FieldReverse) ZPL() string {
	return "^FR"
}

// WriteTo writes the ZPL to the writer.
func (f *FieldReverse) WriteTo(w io.Writer) (int64, error) {
	n, err := io.WriteString(w, f.ZPL())
	return int64(n), err
}

// FieldDirection represents a ^FW command: the default rotation and
// justification of the fields after it. A zero Orientation names no rotation
// and keeps the one in force. A Justification other than JustifyLeft and
// JustifyRight names none and keeps the one in force. A ^FO or a ^FT with no
// z of its own takes the justification in force.
type FieldDirection struct {
	Orientation   Orientation
	Justification Justification // JustifyLeft or JustifyRight; zero leaves the z parameter out
}

// NewFieldDirection creates a new field direction command.
func NewFieldDirection(orientation Orientation) *FieldDirection {
	return &FieldDirection{Orientation: orientation}
}

// WithJustification sets the justification that a ^FO or a ^FT with no z of
// its own takes.
func (f *FieldDirection) WithJustification(j Justification) *FieldDirection {
	f.Justification = j
	return f
}

// ZPL returns the ZPL representation.
func (f *FieldDirection) ZPL() string {
	return fmt.Sprintf("^FW%s%s", f.Orientation, fieldJustifyZPL(f.Justification))
}

// WriteTo writes the ZPL to the writer.
func (f *FieldDirection) WriteTo(w io.Writer) (int64, error) {
	n, err := io.WriteString(w, f.ZPL())
	return int64(n), err
}

// FieldBlock represents a ^FB command for text block formatting.
type FieldBlock struct {
	Width         int // Block width in dots
	MaxLines      int
	LineSpacing   int // Dots added between lines
	Justification Justification
	HangingIndent int // Indent of the lines after the first, in dots; the renderer ignores it
}

// NewFieldBlock creates a field block that is width dots wide and holds one
// line of left-aligned text.
func NewFieldBlock(width int) *FieldBlock {
	return &FieldBlock{
		Width:         width,
		MaxLines:      1,
		LineSpacing:   0,
		Justification: JustifyLeft,
		HangingIndent: 0,
	}
}

// WithMaxLines sets the maximum number of lines.
func (f *FieldBlock) WithMaxLines(lines int) *FieldBlock {
	f.MaxLines = lines
	return f
}

// WithLineSpacing sets the line spacing adjustment.
func (f *FieldBlock) WithLineSpacing(spacing int) *FieldBlock {
	f.LineSpacing = spacing
	return f
}

// WithJustification sets the text justification.
func (f *FieldBlock) WithJustification(j Justification) *FieldBlock {
	f.Justification = j
	return f
}

// WithHangingIndent sets the hanging indent.
func (f *FieldBlock) WithHangingIndent(indent int) *FieldBlock {
	f.HangingIndent = indent
	return f
}

// ZPL returns the ZPL representation.
func (f *FieldBlock) ZPL() string {
	return fmt.Sprintf("^FB%d,%d,%d,%c,%d", f.Width, f.MaxLines, f.LineSpacing, f.Justification, f.HangingIndent)
}

// WriteTo writes the ZPL to the writer.
func (f *FieldBlock) WriteTo(w io.Writer) (int64, error) {
	n, err := io.WriteString(w, f.ZPL())
	return int64(n), err
}

// TextBlock represents a ^TB command for a text block.
// Orientation empty means the field keeps its own orientation.
type TextBlock struct {
	Orientation Orientation
	Width       int
	Height      int
}

// NewTextBlock creates a text block of the given width and height in dots.
func NewTextBlock(width, height int) *TextBlock {
	return &TextBlock{Width: width, Height: height}
}

// WithOrientation sets the block orientation. Empty keeps the field's own.
func (t *TextBlock) WithOrientation(o Orientation) *TextBlock {
	t.Orientation = o
	return t
}

// ZPL returns the ZPL representation.
func (t *TextBlock) ZPL() string {
	return fmt.Sprintf("^TB%s,%d,%d", t.Orientation, t.Width, t.Height)
}

// WriteTo writes the ZPL to the writer.
func (t *TextBlock) WriteTo(w io.Writer) (int64, error) {
	n, err := io.WriteString(w, t.ZPL())
	return int64(n), err
}

// Comment represents a ^FX command for adding comments.
type Comment struct {
	Text string
}

// NewComment creates a new comment command.
func NewComment(text string) *Comment {
	return &Comment{Text: text}
}

// commandStartToSpace writes a space for each byte that starts a command: ^,
// ~, STX, ETX and SI. A comment and a command's parameters have no escape for
// them, and each would end them.
var commandStartToSpace = strings.NewReplacer("^", " ", "~", " ", "\x02", " ", "\x03", " ", "\x0f", " ")

// ZPL returns the ZPL representation. It writes a space in place of each ^
// and ~ in Text, and of each STX, ETX and SI.
func (c *Comment) ZPL() string {
	return "^FX " + commandStartToSpace.Replace(c.Text)
}

// WriteTo writes the ZPL to the writer.
func (c *Comment) WriteTo(w io.Writer) (int64, error) {
	n, err := io.WriteString(w, c.ZPL())
	return int64(n), err
}
