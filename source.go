package zpl

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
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

	partPrefixes commandPrefixes // the prefixes in force at partStart
	xzPrefixes   commandPrefixes // the prefixes in force at xzStart
}

var errNotParsed = errors.New("zpl: the label has no source to edit: it was built, or it was changed after it was parsed")

// Field is one field of a parsed label: the commands from its first field
// command through ^FS.
type Field struct {
	// ZPL is the field as written: its commands through ^FS, and the text
	// after the ^FS up to its last byte that is not white space. When a line
	// break follows, ZPL also holds the spaces and tabs up to it and the line
	// break itself.
	ZPL string
	// Data is the text of the field's ^FD or ^FV command, with ^FH escapes
	// decoded. For a QR code it includes the switches before the comma.
	Data string
	// HasData reports whether the field has a ^FD or ^FV command. A ^GB box
	// has none.
	HasData bool
	// CharacterSet is the ^CI set in force where the field's data is read:
	// the one the last ^CI before it in the label selects, or 28, UTF-8, when
	// the label has none before it. A printer does not start at 28: it keeps
	// the set it was last given, and starts at 0. [CharacterSetEncoding]
	// gives the encoding that turns Data into text and text into data.
	// CharacterSet is 0 when HasData is false.
	CharacterSet int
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
		fields[i].CharacterSet = field.characterSet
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
// When the field has a ^FH, control characters, the caret, the tilde and the
// ^FH indicator in data are written as hex escapes, so data read from Fields
// can be written back. When it has none, data that holds the caret is an
// error: the caret would start a command. A tilde and a control character
// are written as they are there, so a field that takes data from a user
// needs a ^FH before its ^FD. The caret is ^ and the tilde is ~, unless a ^CC
// or ^CT before the data changed them. After a ^CC that made the caret the
// ^FH indicator or a hex digit, data whose escapes would hold the caret is an
// error too.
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
		if strings.IndexByte(data, field.dataPrefixes.caret) >= 0 {
			return fmt.Errorf("zpl: field %d has no ^FH, so its data cannot hold %c", index, field.dataPrefixes.caret)
		}
		l.spliceSource(field.dataStart, field.dataEnd, data)
		return nil
	}

	escaped := encodeHexEscapes(data, field.hexIndicator, field.dataPrefixes)
	// An escape is the indicator and two hex digits. A ^CC can make one of
	// them the caret, and the escape would then start a command.
	if strings.IndexByte(escaped, field.dataPrefixes.caret) >= 0 {
		return fmt.Errorf("zpl: field %d cannot hold this data: a ^FH escape would hold the caret %c", index, field.dataPrefixes.caret)
	}
	l.spliceSource(field.dataStart, field.dataEnd, escaped)
	return nil
}

// DeleteField removes the field's own commands from the label: the span that
// Field.ZPL holds, from the first field command through ^FS, the text after
// it and the line break. A command inside the field that sets printer state
// for later fields (^BY, ^CF, ^CI) stays.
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
	commands, _ := splitSourceCommands(text, field.prefixes)
	for _, cmd := range commands {
		if !isFieldCommand(cmd.code) && cmd.code != "FS" {
			kept.WriteString(text[cmd.start:cmd.end])
		}
	}
	l.spliceSource(field.start, field.end, kept.String())
	return nil
}

// InsertField writes commands into the label as one new field, before the
// field at index. An index equal to the number of fields puts it last, before
// ^XZ.
//
// The commands must make exactly one field, such as NewFieldOrigin,
// NewScalableFont and NewFieldData. When the last command does not write ^FS,
// as the graphic commands do not, InsertField adds it. The commands cannot
// hold ^CC or ^CT. Each command is written as its ZPL, as Add writes it, and
// each ^ and ~ that starts a command becomes the caret or the tilde in force
// where the field goes. The commands of this package write a ^ and a ~ in
// their field data as hex escapes. Field data that, as written, holds the
// caret or the tilde in force where the field goes is an error.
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
	at, prefixes := l.parsed.xzStart, l.parsed.xzPrefixes
	if index < len(fields) {
		at, prefixes = fields[index].start, fields[index].prefixes
	}

	var text strings.Builder
	for i, cmd := range commands {
		// A nil pointer inside the interface is no command either.
		if v := reflect.ValueOf(cmd); cmd == nil || v.Kind() == reflect.Pointer && v.IsNil() {
			return fmt.Errorf("zpl: cannot insert nil command at index %d", i)
		}
		text.WriteString(cmd.ZPL())
	}
	written, _ := splitSourceCommands(text.String(), defaultPrefixes)
	for _, cmd := range written {
		switch cmd.code {
		case "XA", "XZ":
			return errors.New("zpl: the commands of a field cannot hold ^XA or ^XZ")
		case "CC", "~CC", "CT", "~CT":
			return errors.New("zpl: the commands of a field cannot hold ^CC or ^CT")
		case "FD", "FV":
			// Field data cannot hold a prefix in force where the field goes.
			// The reread below would find the caret there, but not the tilde:
			// the parser reads a tilde in field data as data.
			for _, prefix := range []byte{prefixes.caret, prefixes.tilde} {
				if strings.IndexByte(cmd.text, prefix) >= 0 {
					return fmt.Errorf("zpl: the field data of the new field, as written, cannot hold %c: where the field goes, it starts a command", prefix)
				}
			}
		}
	}
	made := sourceFields(written, text.Len())
	if len(made) != 1 || made[0].start != 0 || made[0].end != text.Len() {
		return errors.New("zpl: the commands must make exactly one field, with no command before or after it")
	}
	// The ^FS that InsertField adds is one of the commands the label must
	// read. It is put on the list by hand: read back from the text, a graphic
	// that counts more bytes than it holds would take it as data unseen.
	if !made[0].closed {
		written = append(written, sourceCommand{start: text.Len(), code: "FS"})
		text.WriteString("^FS")
	}

	// A command writes ^ or ~, and the label reads the new field with the
	// prefixes in force where it goes.
	field := []byte(text.String())
	for _, cmd := range written {
		field[cmd.start] = prefixes.caret
		if strings.HasPrefix(cmd.code, "~") {
			field[cmd.start] = prefixes.tilde
		}
	}

	// The label must read the new field as the commands that were written, so
	// they must be the last commands of the text up to the field's end. The
	// field is read in its place, because a ^CC or ^CT before it can still
	// wait for its character, and would take the field's first byte.
	before := l.parsed.text[l.parsed.partStart:at]
	reread, _ := splitSourceCommands(before+string(field), l.parsed.partPrefixes)
	reread = reread[max(0, len(reread)-len(written)):]
	if !slices.EqualFunc(reread, written, func(a, b sourceCommand) bool { return a.start == len(before)+b.start && a.code == b.code }) {
		return fmt.Errorf("zpl: the label would not read the new field as the commands given: where the field goes, the caret is %c and the tilde is %c", prefixes.caret, prefixes.tilde)
	}
	l.spliceSource(at, at, string(field))
	return nil
}

// spliceSource replaces text[start:end] of the label's source with insert,
// then parses the label's part again and makes the label what the parser read.
func (l *Label) spliceSource(start, end int, insert string) {
	source := l.parsed
	text := source.text[source.partStart:start] + insert + source.text[end:source.partEnd]
	// An edit is always after the block's ^XA, so the block is found where it was.
	for _, format := range parseFormats(text, source.partPrefixes) {
		if format.parsed.xaStart == source.xaStart-source.partStart {
			format.dpi = l.dpi
			*l = *format
			return
		}
	}
}
