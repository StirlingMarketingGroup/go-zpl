package zpl

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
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

	partCharacters commandCharacters // the characters in force at partStart
	xzCharacters   commandCharacters // the characters in force at xzStart
}

var errNotParsed = errors.New("zpl: the label has no source to edit: it was built, or it was changed after it was parsed")

// FieldKind says what a field of a parsed label is: what a printer prints
// for it. A printer prints one thing for a field: the last of its barcode,
// symbol and shape commands, or its data as text when it has none of them.
// A ^A after the last shape leaves the shape out. A ^RF makes the field RFID.
type FieldKind uint8

const (
	// FieldOther is a field with none of the commands that make another
	// kind, such as ^FO10,10^FS, or the ^FN1^FS that a stored format fills
	// in later.
	FieldOther FieldKind = iota
	// FieldText is a field whose data prints as text, or a field with a ^SN,
	// whose serial number Field.Data does not hold.
	FieldText
	// FieldGraphic is a field whose shape (^GB, ^GC, ^GD or ^GE), ^GF
	// graphic or ^GS symbol prints, or a field with a stored image (^XG, ^IM
	// or ^IL) and no barcode that prints. A shape and a graphic take no data.
	// A ^GS takes the field's data.
	FieldGraphic
	// FieldBarcode is a field whose barcode command prints, such as ^BC or
	// ^BQ. Its data is what the barcode reads: for a QR code, the switches
	// before what the symbol holds too. ^BY is not a barcode command: it
	// sets the defaults of the barcodes after it. When a shape prints in
	// its place, the field is a FieldGraphic, and a box prints as a line.
	FieldBarcode
	// FieldRFID is a field with a ^RF command. Its data is written to an RFID
	// tag or read from one, and does not print.
	FieldRFID
)

var fieldKindNames = [...]string{
	FieldOther:   "other",
	FieldText:    "text",
	FieldGraphic: "graphic",
	FieldBarcode: "barcode",
	FieldRFID:    "RFID",
}

// String returns the kind as a word: "text", "graphic", "barcode", "RFID" or
// "other". A value that is none of the kinds reads as "FieldKind(5)", with
// its own number.
func (k FieldKind) String() string {
	if int(k) < len(fieldKindNames) {
		return fieldKindNames[k]
	}
	return "FieldKind(" + strconv.Itoa(int(k)) + ")"
}

// Field is one field of a parsed label: the commands from its first field
// command through ^FS, through a ^GF graphic that no ^FS follows, or to the
// end of its ^XA block.
type Field struct {
	// ZPL is the field as written: its commands through ^FS, and the text
	// after the ^FS up to its last byte that is not white space. When a line
	// break follows, ZPL also holds the spaces and tabs up to it and the line
	// break itself. A field that a ^GF ends holds no ^FS: it ends with the
	// graphic and the text after it, up to the next command. A field with
	// neither runs to the ^XZ of its block, or to the end of the text when
	// the block has none.
	ZPL string
	// Pos and End are where ZPL is in the text that [Label.ZPL] returns, as
	// byte offsets: label.ZPL()[field.Pos:field.End] is field.ZPL. An edit
	// moves the fields after it, so read Fields again after one.
	Pos, End int
	// X and Y are the coordinates that the field's ^FO or ^FT gives, in dots.
	// They say where the field is only when HasOrigin is true. The label
	// home (^LH) is not added. A coordinate that the command leaves out is
	// 0. When the field has several of these commands, the last one counts.
	X, Y int
	// Typeset reports whether that command is a ^FT. A ^FO gives the top
	// left corner of the field. A ^FT gives the bottom left corner of a
	// barcode or a graphic, and the start of a baseline of text: of its one
	// line, or of the last line that its ^FB can hold. In a right-justified
	// field the command gives the right corner, and the end of the baseline:
	// see Justification.
	Typeset bool
	// Justification is the justification of the field's ^FO or ^FT:
	// JustifyLeft or JustifyRight. Right justification puts the right of
	// text that has no block, of a barcode and of a graphic at the point. A
	// ^FO then gives the top right corner of the field's box, turned or not.
	// A ^FT gives the end of the text's baseline, or the right end of the
	// base of a barcode or a graphic: a point that turns with the field. A
	// block stays where its ^FO or ^FT puts it: the lines of a ^TB end at
	// the block's far side, and a ^FB keeps its own alignment.
	//
	// It is the command's own third parameter, z: 1 is right, and 0 or 2,
	// automatic, is left. A command with no z, or with a z that is none of
	// the three, takes the z of the last ^FW before it in the label, and is
	// left when no ^FW gives one: a ^FW later in the field does not change
	// it. Zebra's guide says a printer keeps a ^FW until it is given another
	// or turned off: Fields starts each label at left, as the renderer does.
	// A field with no ^FO and no ^FT has none: 0.
	Justification Justification
	// HasOrigin reports whether the field's own commands say where it is. A
	// ^FO does: it puts a coordinate it leaves out at 0. A ^FT does when it
	// gives both coordinates: a printer puts a ^FT that leaves one out after
	// the field before it. A field with neither command, such as one that
	// starts with ^FM, has no origin, and its X and Y are 0.
	HasOrigin bool
	// Kind says what the field is: text, a graphic, a barcode, RFID data, or
	// none of them.
	Kind FieldKind
	// HasData reports whether the field has a ^FD or ^FV command, whether or
	// not it prints: in a field whose shape prints, the data does not.
	HasData bool
	// HexIndicator is the character that starts a hex escape in the data as
	// written: the one the field's ^FH names, or '_' when the ^FH names
	// none. It is 0 when the field has no data, and when the data has no ^FH
	// before it: [Label.SetFieldData] then returns an error for data that
	// holds the caret, STX, ETX or SI.
	HexIndicator byte
	// Data is the text of the field's ^FD or ^FV command, with ^FH escapes
	// decoded. For a QR code it includes the switches.
	Data string
	// DataPos and DataEnd are where the data is in the text that [Label.ZPL]
	// returns: label.ZPL()[field.DataPos:field.DataEnd] is the data as
	// written, with its ^FH escapes. Both are 0 when HasData is false. To
	// change the data, use [Label.SetFieldData].
	DataPos, DataEnd int
	// CharacterSet is the ^CI set in force when the field ends, for a field
	// with data: the last ^CI in the label before the field ends, or 28,
	// UTF-8, when the label has none. A printer does not start at 28: it keeps
	// the set it was last given, and starts at 0. [CharacterSetEncoding]
	// gives the encoding that turns Data into text and text into data.
	// CharacterSet is 0 when HasData is false.
	CharacterSet int
	// Font is the font in force when the field ends, as a ^A command, for a
	// field with a ^FD, a ^FV or a ^SN. The text of a FieldText is drawn in
	// it. A barcode and a ^GS symbol take their size from their own command.
	// A field with none of the three commands has the zero Font.
	//
	// A field with no ^A has the default font: the font,
	// the height and the width that ^CF set, and the orientation that ^FW
	// set. A ^CF that names no font keeps the font. One that names no
	// height and no width keeps both, and one that names either sets the
	// other to 0. A ^FW that names no rotation keeps the rotation. With no
	// ^CF and no ^FW, the default is font 0 with no size, in normal
	// orientation, as the renderer starts. A printer keeps the ^CF and the
	// ^FW it was last given.
	//
	// A field with a ^A has that font. A ^A applies to its own field only.
	// One that names no font has the default font, and one that names no
	// orientation has the one ^FW set. One that gives no height and no
	// width has the default height and width: a ^A gives a size of 0 as no
	// size. One that gives either has the height and the width as the ^A
	// gives them, and the other is 0. A ^FW after the field's ^A turns the
	// field: the later of the two wins. The font of a ^A@, which names a
	// font file, is '@': the file's name is in ZPL. A ^TB that names a
	// rotation turns the text of its field, so that rotation is the
	// Orientation, unless a ^FB after it takes its place.
	//
	// A size of 0 is one that no command gives, or that a ^CF gives as 0.
	// With both 0 the text is the font's standard size: 30 dots high for
	// font 0. A height of 0 follows the width, in the proportions of the
	// standard size. A width of 0 follows the height: the renderer draws
	// the font unstretched.
	//
	// The renderer does not read a ^A@ (issue 90).
	Font ScalableFont
}

// Fields returns the fields of a parsed label in source order. The index of a
// field is what SetFieldData, DeleteField and InsertField take. Each field
// says what it is, where it is in the label's text and on the label, how it
// is justified, and what font its text is drawn in.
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
		fields[i].Pos = field.start - l.parsed.partStart
		fields[i].End = field.end - l.parsed.partStart
		fields[i].X = field.x
		fields[i].Y = field.y
		fields[i].Typeset = field.typeset
		fields[i].Justification = field.justification
		fields[i].HasOrigin = field.hasOrigin
		fields[i].Kind = field.kind
		fields[i].Font = field.font
		if !field.hasData {
			continue
		}
		fields[i].HasData = true
		fields[i].CharacterSet = field.characterSet
		fields[i].Data = l.parsed.text[field.dataStart:field.dataEnd]
		if field.hexIndicator != 0 {
			fields[i].Data = decodeHexEscapes(fields[i].Data, field.hexIndicator)
		}
		fields[i].DataPos = field.dataStart - l.parsed.partStart
		fields[i].DataEnd = field.dataEnd - l.parsed.partStart
		fields[i].HexIndicator = field.hexIndicator
	}
	return fields
}

// SetFieldData replaces the data of the field's ^FD or ^FV command and leaves
// every other byte of the label as it is. An empty string blanks the field's
// data: the field keeps its commands, and prints nothing unless its shape
// prints.
//
// When the field has a ^FH, control characters, the caret, the tilde and the
// ^FH indicator in data are written as hex escapes, so data read from Fields
// can be written back. When it has none, data that holds the caret, STX, ETX
// or SI is an error: each would start a command. A tilde and any other
// control character are written as they are there, so a field that takes data
// from a user needs a ^FH before its ^FD. The caret is ^ and the tilde is ~,
// unless a ^CC or ^CT before the data changed them. After a ^CC that made the
// caret the ^FH indicator or a hex digit, data whose escapes would hold the
// caret is an error too.
//
// Data is the whole text of the data command, as Fields returns it. For a QR
// code it starts with the switches: any mixed mode switch, then three
// characters for the error correction level, the data input and a comma, as
// in "MA,https://example.com". That comma is part of the data: a ^CD does
// not change it.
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
		for i := 0; i < len(data); i++ {
			if startsFormatCommand(data[i], field.dataCharacters) {
				return fmt.Errorf("zpl: field %d has no ^FH, so its data cannot hold %q", index, data[i])
			}
		}
		l.spliceSource(field.dataStart, field.dataEnd, data)
		return nil
	}

	escaped := encodeHexEscapes(data, field.hexIndicator, field.dataCharacters)
	// An escape is the indicator and two hex digits. A ^CC can make one of
	// them the caret, and the escape would then start a command.
	if strings.IndexByte(escaped, field.dataCharacters.caret) >= 0 {
		return fmt.Errorf("zpl: field %d cannot hold this data: a ^FH escape would hold the caret %q", index, field.dataCharacters.caret)
	}
	l.spliceSource(field.dataStart, field.dataEnd, escaped)
	return nil
}

// DeleteField removes the field's own commands from the label: the span that
// Field.ZPL holds, from the first field command through the ^FS or ^GF that
// ends the field, and the text and the line break after a ^FS. A command
// inside the field that sets printer state for later fields (^BY, ^CF, ^CI)
// stays.
//
// DeleteField returns an error, and leaves the label as it is, when the label
// would read what is left as other commands than it reads there now: with
// the field's own commands gone, two of the others can join into one.
func (l *Label) DeleteField(index int) error {
	if !l.writesSource() {
		return errNotParsed
	}
	if index < 0 || index >= len(l.parsed.fields) {
		return fmt.Errorf("zpl: field index %d is out of range: the label has %d fields", index, len(l.parsed.fields))
	}
	source := l.parsed
	field := source.fields[index]
	part := source.text[source.partStart:source.partEnd]
	start, end := field.start-source.partStart, field.end-source.partStart

	// kept is what stays of the field's span, and stays are the commands of
	// the label's part that stay, each where it will start.
	var kept strings.Builder
	var stays []sourceCommand
	commands, _ := splitSourceCommands(part, source.partCharacters)
	for _, cmd := range commands {
		switch {
		case cmd.start < start:
		case cmd.start < end:
			if isFieldCommand(cmd.code) || cmd.code == "FS" {
				continue
			}
			text := part[cmd.start:cmd.end]
			cmd.start = start + kept.Len()
			kept.WriteString(text)
		default:
			cmd.start += kept.Len() - (end - start)
		}
		stays = append(stays, cmd)
	}

	// The label must read what is left as the commands that stay.
	reread, _ := splitSourceCommands(part[:start]+kept.String()+part[end:], source.partCharacters)
	if !slices.EqualFunc(reread, stays, func(a, b sourceCommand) bool { return a.start == b.start && a.code == b.code }) {
		return fmt.Errorf("zpl: field %d cannot be deleted: the label would read the text left behind as other commands", index)
	}
	l.spliceSource(field.start, field.end, kept.String())
	return nil
}

// InsertField writes commands into the label as one new field, before the
// field at index. An index equal to the number of fields puts it last, before
// ^XZ.
//
// The commands must make exactly one field, such as NewFieldOrigin,
// NewScalableFont and NewFieldData. A command that draws (field data, a
// barcode, a shape, a symbol or a graphic) writes the ^FS that ends its
// field, so it is the last command. When the last command writes no ^FS, as
// NewScalableFont does not, InsertField adds it. A [FieldGroup] is one field:
// a ^A or a ^FR after field data goes in one, and a ^GF ends its field: in a
// FieldGroup, only a ~ command comes after it. The commands cannot hold ^CC,
// ^CT or ^CD.
// Each command is written by its WriteTo, as Add writes it, and InsertField
// returns the error of one that fails to write.
// Each ^ and ~ that starts a command then becomes the caret or the tilde in
// force where the field goes, an SI stays as it is, and each comma of a
// command becomes the delimiter in force there. Four kinds of comma are
// not delimiters and stay: one in field data, one in a ^FX comment, one after
// ^FH or ^FS, and one in the data of a ^GF graphic. The commands of this
// package write a ^ and a ~ in their field data as hex escapes. Field data
// that, as written, holds the caret or the tilde in force where the field goes
// is an error, and so is a parameter that holds the delimiter in force there.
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
	// A field that nothing ends runs to the end of its block, so text written
	// after it would become part of it.
	if index == len(fields) && index > 0 && fields[index-1].ends == fieldEndBlock {
		return fmt.Errorf("zpl: the label's last field has no ^FS, so the new field must go before it: use index %d", index-1)
	}
	at, characters := l.parsed.xzStart, l.parsed.xzCharacters
	if index < len(fields) {
		at, characters = fields[index].start, fields[index].characters
	}

	var text strings.Builder
	for i, cmd := range commands {
		if nilCommand(cmd) {
			return fmt.Errorf("zpl: cannot insert nil command at index %d", i)
		}
		if _, err := cmd.WriteTo(&text); err != nil {
			return err
		}
	}
	written, _ := splitSourceCommands(text.String(), defaultCharacters)
	for _, cmd := range written {
		switch cmd.code {
		case "XA", "XZ":
			return errors.New("zpl: the commands of a field cannot hold ^XA or ^XZ")
		case "CC", "~CC", "CT", "~CT", "CD", "~CD":
			return errors.New("zpl: the commands of a field cannot hold ^CC, ^CT or ^CD")
		case "FD", "FV":
			// Field data cannot hold a prefix in force where the field goes.
			// The reread below would find the caret there, but not the tilde:
			// the parser reads a tilde in field data as data.
			for _, prefix := range []byte{characters.caret, characters.tilde} {
				if strings.IndexByte(cmd.text, prefix) >= 0 {
					return fmt.Errorf("zpl: the field data of the new field, as written, cannot hold %q: where the field goes, it starts a command", prefix)
				}
			}
		}
		// A parameter cannot hold the delimiter in force where the field goes:
		// there, it would end the parameter.
		if characters.delimiter != ',' && strings.IndexByte(parameterList(cmd), characters.delimiter) >= 0 {
			return fmt.Errorf("zpl: a parameter of the new field, as written, cannot hold %q: where the field goes, it separates parameters", characters.delimiter)
		}
	}
	// The field ends with a ^FS, and InsertField adds one when the last command
	// is not one. Where a ^GF's field ends depends on that ^FS, so the field is
	// checked with it. A ~ command after the field's own ^FS is outside the
	// field, and the check refuses it. The ^FS is put on the list by hand:
	// read back from the text, a command that counts more bytes than it holds,
	// as a caller's own ^GFB can, would take it as data unseen.
	if len(written) == 0 || written[len(written)-1].code != "FS" {
		written = append(written, sourceCommand{start: text.Len(), end: text.Len() + len("^FS"), code: "FS"})
		text.WriteString("^FS")
	}
	made := sourceFields(written, text.Len())
	if len(made) != 1 || made[0].start != 0 || made[0].end != text.Len() {
		return errors.New("zpl: the commands must make exactly one field, with no command before or after it")
	}

	// A command writes ^, ~ and commas, and the label reads the new field with
	// the characters in force where it goes. The delimiter separates a
	// command's parameters, so a comma outside its parameter list stays.
	field := []byte(text.String())
	for _, cmd := range written {
		switch field[cmd.start] {
		case '^':
			field[cmd.start] = characters.caret
		case '~':
			field[cmd.start] = characters.tilde
		}
		params, textStart := parameterList(cmd), cmd.end-len(cmd.text)
		for i := 0; i < len(params); i++ {
			if params[i] == ',' {
				field[textStart+i] = characters.delimiter
			}
		}
	}

	// The label must read the new field as the commands that were written, so
	// they must be the last commands of the text up to the field's end. The
	// field is read in its place, because a ^CC, ^CT or ^CD before it can
	// still wait for its character, and would take the field's first byte.
	before := l.parsed.text[l.parsed.partStart:at]
	reread, _ := splitSourceCommands(before+string(field), l.parsed.partCharacters)
	reread = reread[max(0, len(reread)-len(written)):]
	if !slices.EqualFunc(reread, written, func(a, b sourceCommand) bool { return a.start == len(before)+b.start && a.code == b.code }) {
		return fmt.Errorf("zpl: the label would not read the new field as the commands given: where the field goes, the caret is %q, the tilde is %q and the delimiter is %q", characters.caret, characters.tilde, characters.delimiter)
	}
	l.spliceSource(at, at, string(field))
	return nil
}

// spliceSource replaces text[start:end] of the label's source with insert,
// then parses the label's part again and makes the label what the parser read.
func (l *Label) spliceSource(start, end int, insert string) {
	source := l.parsed
	// An edit is always after the block's ^XA, so the block is found where it was.
	if format := source.block(source.text[source.partStart:start]+insert+source.text[end:source.partEnd], l.dpi); format != nil {
		*l = *format
	}
}

// block parses text as the label's part of its source, with the command
// characters in force where the part starts. It returns the block that
// starts where the label's block does, with dpi as its DPI setting, or nil
// when text has no such block.
func (source *parsedSource) block(text string, dpi DPI) *Label {
	for _, format := range parseFormats(text, source.partCharacters) {
		if format.parsed.xaStart == source.xaStart-source.partStart {
			format.dpi = dpi
			return format
		}
	}
	return nil
}
