package zpl

import (
	"errors"
	"fmt"
	"strings"
)

// parsedSource is what a parsed label remembers about the text it came from.
//
// A parsed label writes text back. The edit methods change text and parse it
// again, so the commands always agree with it.
type parsedSource struct {
	text      string        // the whole input after a parse; the label's own part after an edit
	partStart int           // the label's part of text is text[partStart:partEnd];
	partEnd   int           // ZPL returns it
	generated string        // what the commands generated right after the parse
	fields    []sourceField // the fields of the label's own ^XA...^XZ block, in order
	xaStart   int           // offset of the block's ^XA in text; -1 when the text has no block
	xzStart   int           // offset of its ^XZ; len(text) when the block has none
	xzEnd     int           // end of the ^XZ command; len(text) when the block has none
}

var errNotParsed = errors.New("zpl: the label has no source to edit: it was built, or it was changed after it was parsed")

// Field is one field of a parsed label: the commands from its first field
// command through ^FS.
type Field struct {
	// ZPL is the field as written, with the line break after its ^FS.
	ZPL string
	// Data is the text of the field's ^FD or ^FV command, with ^FH escapes
	// decoded. For a QR code it includes the switches before the comma.
	Data string
	// HasData reports whether the field has a ^FD or ^FV command. A ^GB box
	// has none.
	HasData bool
}

// Fields returns the fields of a parsed label in source order. The index of a
// field is what SetFieldData, DeleteField and InsertField take.
//
// A command that sets printer state (^CF, ^BY, ^CI) between two fields is in
// neither. One written inside a field, after its ^FO, is part of that field's
// ZPL. A built label, and a parsed label changed through the builder, has no
// fields.
func (l *Label) Fields() []Field {
	if !l.writesSource() {
		return nil
	}
	fields := make([]Field, len(l.parsed.fields))
	for i, field := range l.parsed.fields {
		fields[i].ZPL = l.parsed.text[field.start:field.end]
		if !field.hasData {
			continue
		}
		fields[i].HasData = true
		fields[i].Data = l.parsed.text[field.dataStart:field.dataEnd]
		if field.hexIndicator != 0 {
			fields[i].Data = decodeHexEscapes(fields[i].Data, field.hexIndicator)
		}
	}
	return fields
}

// SetFieldData replaces the data of the field's ^FD or ^FV command and leaves
// every other byte of the label as it is. An empty string blanks the field:
// it keeps its commands and prints nothing.
//
// When the field has a ^FH, control characters, ^, ~ and the ^FH indicator in
// data are written as hex escapes, so data read from Fields can be written
// back. When it has none, data that holds ^ is an error: the caret would
// start a command.
//
// Data is the whole text of the data command, as Fields returns it. For a QR
// code it starts with the switches and a comma: "MA,https://example.com".
func (l *Label) SetFieldData(index int, data string) error {
	if !l.writesSource() {
		return errNotParsed
	}
	if index < 0 || index >= len(l.parsed.fields) {
		return fmt.Errorf("zpl: field index %d is out of range: the label has %d fields", index, len(l.parsed.fields))
	}
	field := l.parsed.fields[index]
	if !field.hasData {
		return fmt.Errorf("zpl: field %d has no ^FD or ^FV to hold data", index)
	}

	if field.hexIndicator == 0 {
		if strings.Contains(data, "^") {
			return fmt.Errorf("zpl: field %d has no ^FH, so its data cannot hold ^", index)
		}
		return l.spliceSource(field.dataStart, field.dataEnd, data)
	}

	var escaped strings.Builder
	for i := 0; i < len(data); i++ {
		if data[i] < 0x20 || data[i] == 0x7f || data[i] == '^' || data[i] == '~' || data[i] == field.hexIndicator {
			escaped.WriteByte(field.hexIndicator)
			escaped.WriteByte(hexDigits[data[i]>>4])
			escaped.WriteByte(hexDigits[data[i]&0x0F])
			continue
		}
		escaped.WriteByte(data[i])
	}
	return l.spliceSource(field.dataStart, field.dataEnd, escaped.String())
}

// DeleteField removes the field's own commands from the label, from its first
// field command through ^FS and the line break after it. A command inside the
// field that sets printer state for later fields (^BY, ^CF, ^CI) stays.
func (l *Label) DeleteField(index int) error {
	if !l.writesSource() {
		return errNotParsed
	}
	if index < 0 || index >= len(l.parsed.fields) {
		return fmt.Errorf("zpl: field index %d is out of range: the label has %d fields", index, len(l.parsed.fields))
	}
	field := l.parsed.fields[index]

	text := l.parsed.text[field.start:field.end]
	var kept strings.Builder
	for _, cmd := range splitSourceCommands(text) {
		if !isFieldCommand(cmd.code) && cmd.code != "FS" {
			kept.WriteString(text[cmd.start:cmd.end])
		}
	}
	return l.spliceSource(field.start, field.end, kept.String())
}

// InsertField writes commands into the label as one new field, before the
// field at index. An index equal to the number of fields puts it last, before
// ^XZ.
//
// The commands must make exactly one field, such as NewFieldOrigin,
// NewScalableFont and NewFieldData. When the last command does not write ^FS,
// as the graphic commands do not, InsertField adds it. Each command is
// written as its ZPL, as Add writes it: field data must hold no ^.
func (l *Label) InsertField(index int, commands ...Command) error {
	if !l.writesSource() {
		return errNotParsed
	}
	if l.parsed.xaStart < 0 {
		return errors.New("zpl: the label has no ^XA block to insert a field into")
	}
	fields := l.parsed.fields
	if index < 0 || index > len(fields) {
		return fmt.Errorf("zpl: field index %d is out of range: the label has %d fields", index, len(fields))
	}
	// Text written after a field with no ^FS would become part of that field.
	if index == len(fields) && index > 0 && !fields[index-1].closed {
		return fmt.Errorf("zpl: the label's last field has no ^FS, so the new field must go before it: use index %d", index-1)
	}

	var text strings.Builder
	for i, cmd := range commands {
		if cmd == nil {
			return fmt.Errorf("zpl: cannot insert nil command at index %d", i)
		}
		text.WriteString(cmd.ZPL())
	}
	written := splitSourceCommands(text.String())
	for _, cmd := range written {
		if cmd.code == "XA" || cmd.code == "XZ" {
			return errors.New("zpl: the commands of a field cannot hold ^XA or ^XZ")
		}
	}
	made := sourceFields(written, text.Len())
	if len(made) != 1 || made[0].start != 0 || made[0].end != text.Len() {
		return errors.New("zpl: the commands must make exactly one field, with no command before or after it")
	}
	if !made[0].closed {
		text.WriteString("^FS")
	}

	at := l.parsed.xzStart
	if index < len(fields) {
		at = fields[index].start
	}
	return l.spliceSource(at, at, text.String())
}

// spliceSource replaces text[start:end] of the label's source with insert,
// then parses the label's part again and makes the label what the parser read.
func (l *Label) spliceSource(start, end int, insert string) error {
	source := l.parsed
	text := source.text[source.partStart:start] + insert + source.text[end:source.partEnd]
	// An edit is always after the block's ^XA, so the block is found where it was.
	for _, format := range parseFormats(text) {
		if format.parsed.xaStart == source.xaStart-source.partStart {
			format.dpi = l.dpi
			*l = *format
			return nil
		}
	}
	return errors.New("zpl: the edited source has no ^XA where the label's block starts")
}
