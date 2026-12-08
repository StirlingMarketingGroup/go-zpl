package zpl

import (
	"io"
	"reflect"
	"slices"
)

// Command represents a single ZPL command that can be serialized to ZPL format.
type Command interface {
	// ZPL returns the ZPL representation of this command.
	ZPL() string

	// WriteTo writes the ZPL representation to the given writer.
	WriteTo(w io.Writer) (int64, error)
}

// nilCommand reports whether cmd is no command: nil, or a nil pointer inside
// the interface, which has no ZPL to write.
func nilCommand(cmd Command) bool {
	v := reflect.ValueOf(cmd)
	return cmd == nil || v.Kind() == reflect.Pointer && v.IsNil()
}

// holdsItself reports whether cmd, a label or a field group, holds itself,
// directly or through the labels and groups in it: writing it would never
// end. inside are the labels and groups that cmd is in.
func holdsItself(cmd Command, inside []Command) bool {
	if nilCommand(cmd) {
		return false
	}
	var commands []Command
	switch v := cmd.(type) {
	case *Label:
		commands = v.commands
	case *FieldGroup:
		commands = v.Commands
	default:
		return false
	}
	if slices.Contains(inside, cmd) {
		return true
	}
	inside = append(inside, cmd)
	return slices.ContainsFunc(commands, func(c Command) bool { return holdsItself(c, inside) })
}

// Orientation represents the rotation of an element.
// The zero Orientation names none. A ^A or a ^FW with it leaves the rotation
// to the one in force. A Code 128, Codabar, DataMatrix, PDF417 or Aztec
// barcode with it follows the field direction (^FW).
type Orientation rune

const (
	// OrientationNormal is 0° rotation (normal).
	OrientationNormal Orientation = 'N'
	// OrientationRotated90 is 90° clockwise rotation.
	OrientationRotated90 Orientation = 'R'
	// OrientationRotated180 is 180° rotation (inverted).
	OrientationRotated180 Orientation = 'I'
	// OrientationRotated270 is 270° clockwise rotation.
	OrientationRotated270 Orientation = 'B'
)

// String returns the letter that a command writes for the orientation. It is
// empty for the zero Orientation, which names none.
func (o Orientation) String() string {
	if o == 0 {
		return ""
	}
	return string(o)
}

// Justification is the alignment of text in a ^FB field block.
// [FieldOrigin], [FieldTypeset] and [FieldDirection] take [JustifyLeft] or
// [JustifyRight] as their z parameter, and leave the parameter out for any
// other value.
type Justification rune

const (
	// JustifyLeft aligns text to the left.
	JustifyLeft Justification = 'L'
	// JustifyCenter centers the text.
	JustifyCenter Justification = 'C'
	// JustifyRight aligns text to the right.
	JustifyRight Justification = 'R'
	// JustifyJustified stretches text to fill the width.
	JustifyJustified Justification = 'J'
)

// PrintOrientation represents the label print orientation.
type PrintOrientation rune

const (
	// PrintOrientationNormal prints the label normally.
	PrintOrientationNormal PrintOrientation = 'N'
	// PrintOrientationInverted prints the label inverted (180°).
	PrintOrientationInverted PrintOrientation = 'I'
)

// Unit represents a unit of measurement.
type Unit int

const (
	// UnitDots represents raw printer dots.
	UnitDots Unit = iota
	// UnitInches represents inches.
	UnitInches
	// UnitMillimeters represents millimeters.
	UnitMillimeters
	// UnitCentimeters represents centimeters.
	UnitCentimeters
)

// DPI represents the printer resolution in dots per inch.
type DPI int

const (
	// DPI203 is 203 dots per inch (8 dots/mm), the most common resolution.
	DPI203 DPI = 203
	// DPI300 is 300 dots per inch (12 dots/mm).
	DPI300 DPI = 300
	// DPI600 is 600 dots per inch (24 dots/mm).
	DPI600 DPI = 600
)

// ToDots converts a measurement in the given unit to dots at the specified DPI.
// It drops any fraction of a dot.
func ToDots(value float64, unit Unit, dpi DPI) int {
	switch unit {
	case UnitDots:
		return int(value)
	case UnitInches:
		return int(value * float64(dpi))
	case UnitMillimeters:
		return int(value * float64(dpi) / 25.4)
	case UnitCentimeters:
		return int(value * float64(dpi) / 2.54)
	default:
		return int(value)
	}
}

// LineColor represents the color of lines and shapes.
type LineColor rune

const (
	// LineColorBlack draws in black.
	LineColorBlack LineColor = 'B'
	// LineColorWhite draws in white (erases).
	LineColorWhite LineColor = 'W'
)
