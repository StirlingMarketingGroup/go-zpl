package zpl

import (
	"fmt"
	"io"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
)

// Font represents a ZPL font identifier.
type Font rune

// Built-in ZPL fonts.
const (
	FontA Font = 'A' // 9x5 matrix
	FontB Font = 'B' // 11x7 matrix
	FontC Font = 'C' // 18x10 matrix
	FontD Font = 'D' // 18x10 matrix
	FontE Font = 'E' // 28x15 matrix (OCR-B)
	FontF Font = 'F' // 26x13 matrix
	FontG Font = 'G' // 60x40 matrix
	FontH Font = 'H' // 21x13 matrix (OCR-A)
	Font0 Font = '0' // 15x12 matrix (default)

	// Additional fonts
	FontP Font = 'P' // Standard font
	FontQ Font = 'Q' // Standard font
	FontR Font = 'R' // Standard font
	FontS Font = 'S' // Standard font (also used as symbol font)
	FontT Font = 'T' // Standard font
	FontU Font = 'U' // Standard font
	FontV Font = 'V' // Standard font
)

// ScalableFont represents a ^A command for selecting a font.
//
// A zero Font names none: the text takes the font of the last ^CF. A zero
// Orientation names none: the text follows ^FW. A Height or a Width of 0 is
// one the command does not give. With both 0 the text takes the height and
// the width of the last ^CF.
type ScalableFont struct {
	Font        Font
	Orientation Orientation
	Height      int // Character height in dots
	Width       int // Character width in dots
}

// NewScalableFont creates a new font selection command.
func NewScalableFont(font Font, height, width int) *ScalableFont {
	return &ScalableFont{
		Font:        font,
		Orientation: OrientationNormal,
		Height:      height,
		Width:       width,
	}
}

// WithOrientation sets the font orientation.
func (f *ScalableFont) WithOrientation(o Orientation) *ScalableFont {
	f.Orientation = o
	return f
}

// ZPL returns the ZPL representation. A zero Font writes no font letter, and
// the text takes the font of the last ^CF. ZPL has no form for an
// orientation with no font letter before it, so a zero Font with an
// Orientation writes a NUL where the letter goes, which Parse reads back.
func (f *ScalableFont) ZPL() string {
	if f.Font == 0 && f.Orientation == 0 {
		return fmt.Sprintf("^A,%d,%d", f.Height, f.Width)
	}
	return fmt.Sprintf("^A%c%s,%d,%d", f.Font, f.Orientation, f.Height, f.Width)
}

// WriteTo writes the ZPL to the writer.
func (f *ScalableFont) WriteTo(w io.Writer) (int64, error) {
	n, err := io.WriteString(w, f.ZPL())
	return int64(n), err
}

// ChangeFont represents a ^CF command for changing the default font.
// A zero Font names no font and keeps the one in force.
type ChangeFont struct {
	Font   Font
	Height int // Character height in dots
	Width  int // Character width in dots
	// OmitSize is set when the command names no height and no width, like
	// ^CF0: the ones in force stay, and ZPL writes neither. A Height or a
	// Width that is not 0 is named all the same.
	OmitSize bool
}

// NewChangeFont creates a new change font command.
func NewChangeFont(font Font, height, width int) *ChangeFont {
	return &ChangeFont{
		Font:   font,
		Height: height,
		Width:  width,
	}
}

// NamesSize reports whether the command names a height or a width, and so
// sets both.
func (f *ChangeFont) NamesSize() bool {
	return !f.OmitSize || f.Height != 0 || f.Width != 0
}

// ZPL returns the ZPL representation.
func (f *ChangeFont) ZPL() string {
	out := "^CF"
	if f.Font != 0 {
		out += string(f.Font)
	}
	if f.NamesSize() {
		out += fmt.Sprintf(",%d,%d", f.Height, f.Width)
	}
	return out
}

// WriteTo writes the ZPL to the writer.
func (f *ChangeFont) WriteTo(w io.Writer) (int64, error) {
	n, err := io.WriteString(w, f.ZPL())
	return int64(n), err
}

// CharacterSet represents a ^CI command for character set selection.
//
// The renderer reads the text of a field with [CharacterSetEncoding]. It
// reads the text as UTF-8 under a set that has no encoding there, and when
// the label has no ^CI. It does not convert barcode data.
type CharacterSet struct {
	CharSet int
}

// Common character sets.
const (
	CharSetUSA               = 0  // USA1
	CharSetUSA2              = 1  // USA2
	CharSetUK                = 2  // UK
	CharSetDutch             = 3  // Holland
	CharSetDanish            = 4  // Denmark
	CharSetSwedish           = 5  // Sweden
	CharSetGerman            = 6  // Germany
	CharSetFrench            = 7  // France1
	CharSetFrench2           = 8  // France2
	CharSetItalian           = 9  // Italy
	CharSetSpanish           = 10 // Spain
	CharSetJIS               = 12 // Japanese
	CharSetUTF8              = 28 // UTF-8
	CharSetUTF16BigEndian    = 29 // UTF-16 Big Endian
	CharSetUTF16LittleEndian = 30 // UTF-16 Little Endian
)

// NewCharacterSet creates a new character set command.
func NewCharacterSet(charSet int) *CharacterSet {
	return &CharacterSet{CharSet: charSet}
}

// ZPL returns the ZPL representation.
func (c *CharacterSet) ZPL() string {
	return fmt.Sprintf("^CI%d", c.CharSet)
}

// WriteTo writes the ZPL to the writer.
func (c *CharacterSet) WriteTo(w io.Writer) (int64, error) {
	n, err := io.WriteString(w, c.ZPL())
	return int64(n), err
}

// CharacterSetEncoding returns the encoding of the text in field data under
// ^CI characterSet: code page 850 for sets 0 to 13, Windows-1252 for set 27,
// and UTF-8 for set 28. Its decoder turns field data into text. Its encoder
// turns text into field data, and returns an error for a character the set
// has no byte for.
//
// UTF-8 is [encoding.Nop]: the data is the text, and bytes that are not UTF-8
// pass through as they are. Every other set is an error, because this package
// has no encoding for it. Sets 0 to 12 are code page 850 with a few
// characters replaced, and CharacterSetEncoding does not replace them.
func CharacterSetEncoding(characterSet int) (encoding.Encoding, error) {
	switch {
	case characterSet >= 0 && characterSet <= 13:
		return charmap.CodePage850, nil
	case characterSet == 27:
		return charmap.Windows1252, nil
	case characterSet == CharSetUTF8:
		return encoding.Nop, nil
	}
	return nil, fmt.Errorf("zpl: no encoding for character set %d", characterSet)
}
