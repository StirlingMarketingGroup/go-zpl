package zpl

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Label represents a ZPL label with all its commands.
// It implements fmt.Stringer, io.WriterTo, and encoding.TextMarshaler.
//
// A Label is not safe for concurrent use while it is built or edited.
// Several goroutines can render the same label at once: a render reads it,
// and writes each of its commands through the command's WriteTo. Every
// command of this package can be written by several goroutines at once. A
// command of the caller's own must be too, or be written once: call
// [Label.Parsed] once and share the label it returns.
type Label struct {
	commands []Command

	// Label dimensions in dots
	widthDots  int
	heightDots int

	// Configuration
	dpi              DPI
	homeX, homeY     int
	printOrientation PrintOrientation
	printQuantity    int
	pauseAndCut      int
	replicates       int
	overridePause    bool

	// parsed is the text the label was parsed from. It is nil for a built label.
	parsed *parsedSource
}

// NewLabel returns an empty label set to 203 DPI, normal print orientation
// and one copy.
func NewLabel() *Label {
	return &Label{
		commands:         make([]Command, 0),
		dpi:              DPI203,
		printOrientation: PrintOrientationNormal,
		printQuantity:    1,
	}
}

// SetDPI sets the printer resolution that unit conversion uses. The default
// is [DPI203]. SetDPI does not change a size or a position that is already
// set, so call it before [Label.SetSize], [Label.SetHome] and the At helpers.
func (l *Label) SetDPI(dpi DPI) *Label {
	l.dpi = dpi
	return l
}

// SetSize sets the label's width and height. It converts them to dots with
// the DPI set when it is called.
func (l *Label) SetSize(width, height float64, unit Unit) *Label {
	l.widthDots = ToDots(width, unit, l.dpi)
	l.heightDots = ToDots(height, unit, l.dpi)
	return l
}

// SetSizeDots sets the label dimensions in dots.
func (l *Label) SetSizeDots(width, height int) *Label {
	l.widthDots = width
	l.heightDots = height
	return l
}

// SetHome sets the label home position (^LH). It converts x and y to dots
// with the DPI set when it is called.
func (l *Label) SetHome(x, y float64, unit Unit) *Label {
	l.homeX = ToDots(x, unit, l.dpi)
	l.homeY = ToDots(y, unit, l.dpi)
	return l
}

// SetHomeDots sets the label home position in dots (^LH).
func (l *Label) SetHomeDots(x, y int) *Label {
	l.homeX = x
	l.homeY = y
	return l
}

// SetPrintOrientation sets the print orientation (^PO).
func (l *Label) SetPrintOrientation(orientation PrintOrientation) *Label {
	l.printOrientation = orientation
	return l
}

// SetPrintQuantity sets the print quantity (^PQ):
//
//   - quantity is the total number of labels to print.
//   - pauseAndCut is the number of labels the printer prints before it
//     pauses and cuts. Zero means no pause.
//   - replicates is the number of copies of each serial number.
//   - When overridePause is true, the printer cuts without pausing.
func (l *Label) SetPrintQuantity(quantity, pauseAndCut, replicates int, overridePause bool) *Label {
	l.printQuantity = quantity
	l.pauseAndCut = pauseAndCut
	l.replicates = replicates
	l.overridePause = overridePause
	return l
}

// Add appends a command to the label.
// Panics if cmd is nil.
func (l *Label) Add(cmd Command) *Label {
	if cmd == nil {
		panic("zpl: cannot add nil command to label")
	}
	l.commands = append(l.commands, cmd)
	return l
}

// AddAll appends multiple commands to the label.
// Panics if any command is nil.
func (l *Label) AddAll(cmds ...Command) *Label {
	for i, cmd := range cmds {
		if cmd == nil {
			panic(fmt.Sprintf("zpl: cannot add nil command at index %d to label", i))
		}
	}
	l.commands = append(l.commands, cmds...)
	return l
}

// Width returns the label width in dots.
func (l *Label) Width() int {
	return l.widthDots
}

// Height returns the label height in dots.
func (l *Label) Height() int {
	return l.heightDots
}

// DPISetting returns the configured DPI.
func (l *Label) DPISetting() DPI {
	return l.dpi
}

// PrintOrientationSetting returns the configured print orientation.
func (l *Label) PrintOrientationSetting() PrintOrientation {
	return l.printOrientation
}

// Home returns the label home offset in dots (^LH).
func (l *Label) Home() (x, y int) {
	return l.homeX, l.homeY
}

// PrintQuantity returns the print quantity (^PQ) - how many copies to print.
func (l *Label) PrintQuantity() int {
	if l.printQuantity < 1 {
		return 1
	}
	return l.printQuantity
}

// Commands returns the label's commands in a new slice. The slice is the
// caller's to change. The commands in it are the label's own: setting a field
// of one changes the label.
func (l *Label) Commands() []Command {
	result := make([]Command, len(l.commands))
	copy(result, l.commands)
	return result
}

// Parsed returns a new label: l as [Parse] reads its ZPL, with l's DPI
// setting. A parsed label whose commands still write its source is read from
// that source, with the command characters in force where its part of the
// source starts. Any other label is read from the ZPL it writes. Parsed
// returns the error of a command that fails to write its ZPL. A printer
// prints one thing for each field, and Parse works out which: see
// [FieldGroup]. The renderer draws this label, so a label draws as its ZPL
// prints, whatever command values write that ZPL.
//
// Parsed writes each of the label's commands once, through its WriteTo. A
// command of the caller's own that gives its text only once, as a reader
// does, is used up by that write. To ask more than one thing of such a
// label, call Parsed once and ask the label it returns.
func (l *Label) Parsed() (*Label, error) {
	text, source, err := l.written()
	if err != nil {
		return nil, err
	}
	// The label's own source is read as its block or, when it has no ^XA
	// block, as all of it.
	if source {
		if format := l.parsed.block(text, l.dpi); format != nil {
			return format, nil
		}
	}
	read, _ := Parse(text)
	read.dpi = l.dpi
	return read, nil
}

// HasDrawableContent reports whether the label, as its ZPL reads (see
// [Label.Parsed]), holds a graphic, field data that is not empty, or a Code
// 128, QR, DataMatrix, PDF417, Aztec, MaxiCode or Codabar barcode with data.
// A command that only sets state, such as a font, a field origin or a
// comment, does not count, and a label with a command that fails to write
// its ZPL has none. It writes the label's commands, as [Label.Parsed] does.
// [ParseAll] returns only the blocks for which HasDrawableContent is true.
func (l *Label) HasDrawableContent() bool {
	if l == nil {
		return false
	}
	read, err := l.Parsed()
	return err == nil && drawable(read.commands)
}

// drawable reports whether commands hold what HasDrawableContent counts.
func drawable(commands []Command) bool {
	for _, cmd := range commands {
		switch v := cmd.(type) {
		case *FieldData:
			if v.Data != "" {
				return true
			}
		case *GraphicBox, *GraphicCircle, *GraphicDiagonalLine, *GraphicEllipse, *GraphicField:
			return true
		case *BarcodeCode128:
			if v.Data != "" {
				return true
			}
		case *BarcodeQR:
			if v.Data != "" {
				return true
			}
		case *BarcodeDataMatrix:
			if v.Data != "" {
				return true
			}
		case *BarcodePDF417:
			if v.Data != "" {
				return true
			}
		case *BarcodeAztec:
			if v.Data != "" {
				return true
			}
		case *BarcodeMaxiCode:
			if v.Data != "" {
				return true
			}
		case *BarcodeCodabar:
			if v.Data != "" {
				return true
			}
		case *FieldGroup:
			if drawable(v.Commands) {
				return true
			}
		}
	}
	return false
}

// String returns the complete ZPL code for this label.
// Implements fmt.Stringer.
func (l *Label) String() string {
	var buf strings.Builder
	_, _ = l.WriteTo(&buf)
	return buf.String()
}

// ZPL returns the complete ZPL code for this label.
// This is an alias for String() for API consistency.
func (l *Label) ZPL() string {
	return l.String()
}

// WriteTo writes the complete ZPL code to the given writer.
// Implements io.WriterTo.
//
// A parsed label writes the text it was parsed from, for as long as its
// commands generate the text they generated when it was parsed. After a
// builder method (Add, SetSize, and the rest) or a change to a command value
// alters that text, WriteTo generates it from the commands, as it does for a
// built label. WriteTo returns the error of a command that fails to write,
// after the text written before it.
func (l *Label) WriteTo(w io.Writer) (int64, error) {
	if l.parsed == nil {
		return l.writeGenerated(w)
	}
	text, _, generateErr := l.written()
	n, err := strings.NewReader(text).WriteTo(w)
	if err != nil {
		return n, err
	}
	return n, generateErr
}

// writesSource reports whether the label is a parsed label whose commands
// still generate what they generated when it was parsed. A label with a
// command that fails to write does not.
func (l *Label) writesSource() bool {
	if l.parsed == nil {
		return false
	}
	_, source, _ := l.written()
	return source
}

// written returns the text the label writes, with each command written once.
// For a parsed label whose commands still generate what they generated when
// it was parsed, that is its own source, and source is true. For any other
// label it is the ZPL generated from its commands, up to a command that
// fails to write, with that command's error.
func (l *Label) written() (text string, source bool, err error) {
	var generated strings.Builder
	_, err = l.writeGenerated(&generated)
	if err == nil && l.parsed != nil && generated.String() == l.parsed.generated {
		return l.parsed.text[l.parsed.partStart:l.parsed.partEnd], true, nil
	}
	return generated.String(), false, err
}

// generatedZPL returns the ZPL generated from the label's commands.
func (l *Label) generatedZPL() string {
	var buf strings.Builder
	_, _ = l.writeGenerated(&buf)
	return buf.String()
}

// writeGenerated writes the ZPL generated from the label's commands.
func (l *Label) writeGenerated(w io.Writer) (int64, error) {
	// A *Label is a Command, and a builder method returns its label, so
	// l.Add(l.TextField(...)) adds the label to itself.
	if holdsItself(l, nil) {
		return 0, errors.New("zpl: the label holds itself, as one of its commands or inside one")
	}
	var total int64

	// Start format
	n, err := io.WriteString(w, "^XA\n")
	total += int64(n)
	if err != nil {
		return total, err
	}

	// Print width (^PW)
	if l.widthDots > 0 {
		n, err = fmt.Fprintf(w, "^PW%d\n", l.widthDots)
		total += int64(n)
		if err != nil {
			return total, err
		}
	}

	// Label length (^LL)
	if l.heightDots > 0 {
		n, err = fmt.Fprintf(w, "^LL%d\n", l.heightDots)
		total += int64(n)
		if err != nil {
			return total, err
		}
	}

	// Label home (^LH)
	if l.homeX != 0 || l.homeY != 0 {
		n, err = fmt.Fprintf(w, "^LH%d,%d\n", l.homeX, l.homeY)
		total += int64(n)
		if err != nil {
			return total, err
		}
	}

	// Print orientation (^PO)
	if l.printOrientation != PrintOrientationNormal {
		n, err = fmt.Fprintf(w, "^PO%c\n", l.printOrientation)
		total += int64(n)
		if err != nil {
			return total, err
		}
	}

	// Write all commands
	for i, cmd := range l.commands {
		if nilCommand(cmd) {
			return total, fmt.Errorf("zpl: command %d of the label is a nil %T", i, cmd)
		}
		written, err := cmd.WriteTo(w)
		total += written
		if err != nil {
			return total, err
		}
		n, err = io.WriteString(w, "\n")
		total += int64(n)
		if err != nil {
			return total, err
		}
	}

	// Print quantity (^PQ)
	if l.printQuantity > 1 || l.pauseAndCut > 0 || l.replicates > 0 || l.overridePause {
		override := 'N'
		if l.overridePause {
			override = 'Y'
		}
		n, err = fmt.Fprintf(w, "^PQ%d,%d,%d,%c\n", l.printQuantity, l.pauseAndCut, l.replicates, override)
		total += int64(n)
		if err != nil {
			return total, err
		}
	}

	// End format
	n, err = io.WriteString(w, "^XZ\n")
	total += int64(n)
	if err != nil {
		return total, err
	}

	return total, nil
}

// MarshalText returns the ZPL code as a byte slice.
// Implements encoding.TextMarshaler.
func (l *Label) MarshalText() ([]byte, error) {
	var buf bytes.Buffer
	_, err := l.WriteTo(&buf)
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Bytes returns the ZPL code as a byte slice.
func (l *Label) Bytes() []byte {
	text, _ := l.MarshalText()
	return text
}
