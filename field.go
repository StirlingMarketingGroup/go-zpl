package zpl

import (
	"fmt"
	"io"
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

// fieldJustifyZPL is the ^FO/^FT z parameter. Right is 1, left is 0,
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

// FieldDirection represents a ^FW command for setting default field rotation.
// This affects all subsequent fields until changed. A zero Orientation names
// no rotation and keeps the one in force.
type FieldDirection struct {
	Orientation Orientation
}

// NewFieldDirection creates a new field direction command.
func NewFieldDirection(orientation Orientation) *FieldDirection {
	return &FieldDirection{Orientation: orientation}
}

// ZPL returns the ZPL representation.
func (f *FieldDirection) ZPL() string {
	return fmt.Sprintf("^FW%s", f.Orientation)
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
	orient := ""
	if t.Orientation != 0 {
		orient = string(t.Orientation)
	}
	return fmt.Sprintf("^TB%s,%d,%d", orient, t.Width, t.Height)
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

// commandStartToSpace writes a space for each byte of a comment that starts a
// command: ^, ~, STX, ETX and SI. A comment has no escape for them, and each
// would end it.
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
