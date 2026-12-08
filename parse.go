package zpl

import (
	"slices"
	"strconv"
	"strings"
)

// Parse reads the first label in zpl: the first ^XA...^XZ block that prints,
// or the first block when none prints. ZPL with no ^XA gives a label with no
// commands. For ZPL with several labels, use ParseAll: Parse keeps only the
// first label's part of zpl, or all of zpl when no block prints.
//
// Parse keeps a field command it makes no command of its own from, such as
// ^FN1 or a ^BQ with no ^FD, as a [RawCommand], and leaves out
// any other command it does not know. It reports no error for either.
//
// Parse gives the commands of a field as a printer acts on them, not as they
// are written: the field's other commands in their order, and then the one
// command that prints. A ^FH that no data follows comes after a command that
// writes field data, so that it cannot change how that data reads. A barcode
// that prints takes the field's last ^FD or ^FV as its Data; a QR code's Data
// is what follows the switches. A box that prints in a
// field with a barcode command has its thickness as its Height, because it
// prints as a line. See [FieldGroup].
//
// ^CC and ^CT change the characters a command starts with, and ^CD changes
// the delimiter, the character that separates a command's parameters. Parse
// reads every command after them with the new ones. The delimiter separates
// parameters only: a comma in field data stays a comma, and so do the comma
// after the switches of a QR code and a comma in the data of a ^GF graphic.
// Text generated from a label's commands is always written with ^, ~ and
// commas, and field data that holds a ^ or a ~ is written as ^FH hex escapes.
// A parameter has no escape: one that holds a comma, a ^, a ~, an STX, an ETX
// or an SI, such as the ID of a ^BO, is written as it is and reads back as
// something else (issue 100).
//
// Zebra's guide gives ^XA, ^XZ and ^FS a form of one control character each:
// STX (hex 02), ETX (hex 03) and SI (hex 0F). Parse reads each as its command
// wherever a command can start. Field data and a comment end at them. Two
// places hold them as bytes: the counted data of a binary or compressed ^GF
// graphic, and the character that a ^CC, ^CT or ^CD names. ^CC, ^CT and ^CD
// do not change them: after a ^CC that names SI, SI still reads as ^FS. A
// parsed label writes them back as they were.
//
// A parsed label writes its source back: ZPL returns the text the label was
// parsed from, and SetFieldData, DeleteField and InsertField change that
// text. This holds for as long as the label's commands generate the text they
// generated when it was parsed. After a builder method (Add, SetSize, and the
// rest) or a change to a command value alters that text, ZPL generates it
// from the commands and the edit methods return an error.
func Parse(zpl string) (*Label, error) {
	labels, err := ParseAll(zpl)
	if err != nil {
		return nil, err
	}
	if len(labels) > 0 {
		return labels[0], nil
	}
	if formats := parseFormats(zpl, defaultCharacters); len(formats) > 0 {
		return formats[0], nil
	}

	// No ^XA: the label has no block and no fields, and still writes zpl back.
	label := NewLabel()
	label.parsed = &parsedSource{
		text:      zpl,
		partEnd:   len(zpl),
		generated: label.generatedZPL(),
		xaStart:   -1,
		xzStart:   len(zpl),
		xzEnd:     len(zpl),
	}
	return label, nil
}

// ParseAll reads every ^XA...^XZ block that prints, in order. A block prints
// when it holds a graphic, field data that is not empty, or a barcode with
// data: see [Label.HasDrawableContent]. The other blocks, such as a
// setup-only block, are skipped. A final block missing its ^XZ is kept.
// ParseAll keeps a field command it makes no command of its own from, such as
// ^FN1 or a ^BQ with no ^FD, as a [RawCommand], and leaves out
// any other command it does not know. It reports no error for either. It
// gives the commands of a field as a printer acts on them, as [Parse] does.
//
// Each label keeps its part of zpl, so when at least one block prints, the
// ZPL of the returned labels, joined, equals zpl. A label's part ends with
// its ^XZ and the text up to the next command. A skipped block stays with the
// label that follows it, and what follows the last label stays with that one.
//
// A ^CC, ^CT or ^CD stays in force in the labels after it. Each label keeps
// its own bytes, so a label that relies on a ^CC, ^CT or ^CD before it reads
// differently when it is parsed alone.
func ParseAll(zpl string) ([]*Label, error) {
	labels := make([]*Label, 0)
	for _, format := range parseFormats(zpl, defaultCharacters) {
		if drawable(format.commands) {
			labels = append(labels, format)
		}
	}

	start, characters := 0, defaultCharacters
	for i, label := range labels {
		label.parsed.partStart, label.parsed.partCharacters = start, characters
		if i < len(labels)-1 {
			label.parsed.partEnd = label.parsed.xzEnd
		}
		start, characters = label.parsed.partEnd, label.parsed.xzCharacters
	}
	return labels, nil
}

// commandCharacters are the three characters a label can change. The caret
// starts a format command, the tilde starts a control command, and the
// delimiter separates a command's parameters. ^CC, ^CT and ^CD change them
// for every command that follows, in this label and in the labels after it.
type commandCharacters struct {
	caret, tilde, delimiter byte
}

var defaultCharacters = commandCharacters{caret: '^', tilde: '~', delimiter: ','}

// sourceCommand is one command as written in the source.
type sourceCommand struct {
	start int    // offset of the prefix character, or of the one-byte command
	end   int    // offset where the next command starts, or len(input)
	code  string // the command in upper case without its caret: "FO", "A0", "A@"; a control command starts with ~, whatever tilde is in force: "~JA". STX, ETX and SI read as "XA", "XZ" and "FS"
	text  string // what follows the code, up to end

	characters   commandCharacters // the characters the command was read with; a ^CC, ^CT or ^CD changes them for the next command
	hexIndicator byte              // the ^FH indicator a ^FD or ^FV is read with; 0 when it has none
	dataFollows  bool              // set on a ^FH: a ^FD or ^FV of its field comes after it
}

// splitSourceCommands splits ZPL into its commands. Every byte from the first
// command on belongs to exactly one command, and each command records what it
// was read with: the characters, and for field data the ^FH indicator.
// characters are the ones in force where input starts. The ones in force where
// it ends are returned with the commands.
func splitSourceCommands(input string, characters commandCharacters) ([]sourceCommand, commandCharacters) {
	var commands []sourceCommand
	var hexIndicator byte
	for start := nextCommandStart(input, 0, characters); start < len(input); {
		code, textStart := oneByteCode(input[start]), start+1
		if code == "" {
			// A code is up to two letters or digits.
			for textStart < start+3 && textStart < len(input) {
				ch := input[textStart]
				isLetterOrDigit := (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9')
				if !isLetterOrDigit {
					break
				}
				textStart++
			}
			code = strings.ToUpper(input[start+1 : textStart])
			// A ^A@ names a font file, and is a command of its own: its @ is part
			// of the code, whatever the delimiter is. An @ that is a prefix starts
			// the next command.
			if code == "A" && textStart < len(input) && input[textStart] == '@' && characters.caret != '@' && characters.tilde != '@' {
				code, textStart = "A@", textStart+1
			}
			if input[start] != characters.caret {
				code = "~" + code
			}
		}
		cmd := sourceCommand{start: start, code: code, characters: characters}

		switch code {
		case "CC", "~CC", "CT", "~CT", "CD", "~CD":
			// The next byte after any line breaks is the new character.
			at := textStart
			for at < len(input) && (input[at] == '\r' || input[at] == '\n') {
				at++
			}
			if at < len(input) {
				switch strings.TrimPrefix(code, "~") {
				case "CC":
					characters.caret = input[at]
				case "CT":
					characters.tilde = input[at]
				case "CD":
					characters.delimiter = input[at]
				}
				at++
			}
			cmd.end = nextCommandStart(input, at, characters)
		case "FD", "FV":
			// Field data runs to the next format command: a tilde in it is data.
			cmd.end = len(input)
			for i := textStart; i < len(input); i++ {
				if startsFormatCommand(input[i], characters) {
					cmd.end = i
					break
				}
			}
		case "BX":
			// ^BX takes an escape character as its seventh parameter, and ~
			// is the default one. Written after the sixth delimiter, the tilde
			// in force is that parameter and starts no command. A line break
			// on the way is no part of a parameter.
			cmd.end = nextCommandStart(input, textStart, characters)
			delimiter := string([]byte{characters.delimiter})
			if params := lineBreaks.Replace(input[textStart:cmd.end]); cmd.end < len(input) && !startsFormatCommand(input[cmd.end], characters) && strings.HasSuffix(params, delimiter) && strings.Count(params, delimiter) == 6 {
				cmd.end = nextCommandStart(input, cmd.end+1, characters)
			}
		case "GF":
			// Binary data, compressed or not, can hold any byte that starts a
			// command, so it ends by its byte count.
			dataEnd := textStart
			if header, dataAt := readGraphicFieldHeader(input[textStart:], characters); (header.format == GraphicFieldBinary || header.format == GraphicFieldCompressed) && header.dataBytes > 0 {
				dataEnd = len(input)
				if dataStart := textStart + dataAt; header.dataBytes < len(input)-dataStart {
					dataEnd = dataStart + header.dataBytes
				}
			}
			cmd.end = nextCommandStart(input, dataEnd, characters)
		default:
			cmd.end = nextCommandStart(input, textStart, characters)
		}

		cmd.text = input[textStart:cmd.end]

		// A ^FH applies to the next ^FD or ^FV of its field.
		switch code {
		case "FH":
			hexIndicator = fieldHexIndicator(cmd.text)
		case "FD", "FV":
			cmd.hexIndicator, hexIndicator = hexIndicator, 0
		case "FS", "XA", "GF":
			// A ^GF ends its field, as a ^FS does, so the indicator ends with it.
			hexIndicator = 0
		}

		commands = append(commands, cmd)
		start = cmd.end
	}

	// A ^FH with field data after it in its field is used up by that data.
	// One pass from the end finds each.
	dataFollows := false
	for i := len(commands) - 1; i >= 0; i-- {
		switch commands[i].code {
		case "FD", "FV":
			dataFollows = true
		case "FS", "XA", "XZ", "GF":
			// A ^GF ends its field, here or at the ^FS after it.
			dataFollows = false
		case "FH":
			commands[i].dataFollows = dataFollows
		}
	}
	return commands, characters
}

// oneByteCode returns the code of the command that b is on its own, or ""
// when b is none. Zebra's guide gives three commands a form of one control
// character: STX (hex 02) is ^XA, ETX (hex 03) is ^XZ and SI (hex 0F) is ^FS.
// They are no prefix, so ^CC, ^CT and ^CD do not change them.
func oneByteCode(b byte) string {
	switch b {
	case 0x02:
		return "XA"
	case 0x03:
		return "XZ"
	case 0x0f:
		return "FS"
	}
	return ""
}

// startsFormatCommand reports whether a format command starts at b, where a
// command can start: b is the caret, or a one-byte command.
func startsFormatCommand(b byte, characters commandCharacters) bool {
	return b == characters.caret || oneByteCode(b) != ""
}

// nextCommandStart returns the offset of the first byte at or after from that
// starts a command: the caret, the tilde or a one-byte command. It returns
// len(input) when there is none.
func nextCommandStart(input string, from int, characters commandCharacters) int {
	for i := from; i < len(input); i++ {
		if startsFormatCommand(input[i], characters) || input[i] == characters.tilde {
			return i
		}
	}
	return len(input)
}

// graphicFieldHeader is what a ^GF command says before its data.
type graphicFieldHeader struct {
	format      GraphicFieldFormat
	dataBytes   int
	totalBytes  int
	bytesPerRow int
}

// readGraphicFieldHeader reads the header from text, what follows "^GF". It
// also returns where the data starts in text. characters are the ones the
// command was read with. The header ends where the next command starts, as
// the parameters of every command do: only the data can hold such a byte.
func readGraphicFieldHeader(text string, characters commandCharacters) (header graphicFieldHeader, dataAt int) {
	head := text[:nextCommandStart(text, 0, characters)]
	header.format = GraphicFieldASCII
	i := 0
	if i < len(head) && head[i] != characters.delimiter {
		header.format = GraphicFieldFormat(upper(head[i]))
		i++
	}
	if i < len(head) && head[i] == characters.delimiter {
		i++
	}
	header.dataBytes, i = readGraphicFieldCount(head, i, characters.delimiter)
	if i < len(head) && head[i] == characters.delimiter {
		i++
	}
	header.totalBytes, i = readGraphicFieldCount(head, i, characters.delimiter)
	if i < len(head) && head[i] == characters.delimiter {
		i++
	}
	header.bytesPerRow, i = readGraphicFieldCount(head, i, characters.delimiter)
	if header.bytesPerRow == 0 {
		header.bytesPerRow = 1
	}
	if i < len(head) && head[i] == characters.delimiter {
		i++
	}

	// USPS Ship writes a line break between the header and binary data. The
	// break is not data: counted, the data would end short of the next command.
	// That command is the ^FS USPS Ship writes, so only the caret counts: STX,
	// ETX and SI are bytes a bitmap ends with too. The count is compared with
	// what is left so that a huge one cannot wrap.
	if header.format == GraphicFieldBinary && header.dataBytes > 0 {
		for header.dataBytes < len(text)-i && (text[i] == '\r' || text[i] == '\n') && text[i+header.dataBytes] != characters.caret {
			i++
		}
	}
	return header, i
}

// readGraphicFieldCount reads one number of a ^GF header, starting at i. The
// number ends at the delimiter or a line break. It returns 0 when the number
// is empty or invalid.
func readGraphicFieldCount(head string, i int, delimiter byte) (count, next int) {
	start := i
	for i < len(head) {
		ch := head[i]
		if ch == delimiter || ch == '\r' || ch == '\n' {
			break
		}
		i++
	}
	return parseInt(head[start:i], 0), i
}

var lineBreaks = strings.NewReplacer("\r", "", "\n", "")

// parameterList returns the part of a command's text that holds its
// parameters, which the delimiter the command was read with separates. Field
// data, a comment, the character that ^FH, ^CC, ^CT or ^CD takes and the text
// after ^FS are not parameters, and a ^GF has its data after its header.
func parameterList(cmd sourceCommand) string {
	switch cmd.code {
	case "FD", "FV", "FX", "FH", "FS", "CC", "~CC", "CT", "~CT", "CD", "~CD":
		return ""
	case "GF":
		_, dataAt := readGraphicFieldHeader(cmd.text, cmd.characters)
		return cmd.text[:dataAt]
	}
	return cmd.text
}

// splitParams splits a command's parameter list at the delimiter the command
// was read with. Line breaks are dropped, and an empty last parameter is left
// out. A parameter is kept as written otherwise: the reader of a number, a
// letter or a switch drops the white space around it, and two parameters are
// text that can hold a space (the escape character of ^BX and the ID of ^BO).
func splitParams(cmd sourceCommand) []string {
	params := strings.Split(lineBreaks.Replace(parameterList(cmd)), string([]byte{cmd.characters.delimiter}))
	if params[len(params)-1] == "" {
		params = params[:len(params)-1]
	}
	return params
}

// writtenText returns what follows cmd's code as a label writes it: its
// parameter list with commas in place of the delimiter in force, and without
// the white space after the command. A ^ or a ~ that the source holds as
// text, after a ^CC or ^CT changed the prefixes, becomes a space, as in a
// comment: written as it is, it would start a command. One at the end of the
// text is left out with the white space.
func writtenText(cmd sourceCommand) string {
	params := parameterList(cmd)
	text := strings.ReplaceAll(params, string([]byte{cmd.characters.delimiter}), ",") + cmd.text[len(params):]
	return strings.TrimRight(commandStartToSpace.Replace(text), " \t\r\n")
}

// fieldEnd is what ends a field in a label's source.
type fieldEnd uint8

const (
	fieldEndBlock fieldEnd = iota // nothing: the field runs to the end of its block
	fieldEndFS                    // its ^FS
	fieldEndGF                    // a ^GF that no ^FS follows
)

// sourceField is one field in a label's source: its first field command
// through what ends it. That is its ^FS with the text and the line break
// after it, a ^GF that no ^FS follows, or the end of its block.
type sourceField struct {
	start, end         int           // span in the source text
	dataStart, dataEnd int           // the ^FD or ^FV data inside the span; set only when hasData
	hasData            bool          // the field has a ^FD or ^FV command
	ends               fieldEnd      // what ends the field
	hexIndicator       byte          // the ^FH indicator the data is read with; 0 when it has none
	characterSet       int           // the ^CI set in force where the field ends; set only when hasData
	kind               FieldKind     // what the field is
	hasOrigin, typeset bool          // as Field.HasOrigin and Field.Typeset
	justification      Justification // as Field.Justification
	x, y               int           // as Field.X and Field.Y
	font               ScalableFont  // as Field.Font

	characters     commandCharacters // the characters in force at start
	dataCharacters commandCharacters // the characters the ^FD or ^FV was read with; set only when hasData
}

// sourceFields returns the fields of one ^XA...^XZ block. commands are the
// ones after its ^XA and before its ^XZ. blockEnd is where its ^XZ starts, or
// the end of the text when it has none.
//
// A field opens at its first field command and closes at ^FS, or after a ^GF
// graphic that no ^FS follows: a printer ends the field there. The other
// commands open no field, so the ones written between two fields belong to
// neither. A block starts at set 28, UTF-8, at font 0 with no size, in normal
// orientation, and left-justified, as the renderer does. The field's kind,
// font and character set are decided when it closes: a printer prints the
// field then.
func sourceFields(commands []sourceCommand, blockEnd int) []sourceField {
	var fields []sourceField
	var field sourceField
	var codes []string
	open := false
	characterSet := CharSetUTF8

	// defaultFont is the font, the height and the width that the last ^CF
	// set, and the rotation that the last ^FW set. It lasts until changed.
	// fieldFont is the open field's ^A, and it ends with the field. A part
	// of it that is zero takes the default's, so it is the zero ScalableFont
	// when the field has none. The field's ^TB turns the text when it names
	// a rotation. Both are read when the field closes.
	defaultFont := ScalableFont{Font: Font0, Orientation: OrientationNormal}
	// defaultJustify is the justification a ^FO or a ^FT with no z of its own
	// takes, which ^FW sets.
	defaultJustify := JustifyLeft
	var fieldFont ScalableFont
	var blockRotation Orientation // the rotation that the open field's last ^TB or ^FB names: 0 for a ^FB, and for a ^TB that names none

	// closeField ends the open field at end, for the reason ends, and records
	// what it prints, and the font and character set in force at its end. A
	// field with no data keeps the zero font and set, and a ^SN keeps the font
	// only.
	closeField := func(end int, ends fieldEnd) {
		field.end, field.ends = end, ends
		field.kind = fieldKind(codes)
		if field.hasData || slices.Contains(codes, "SN") {
			field.font = defaultFont
			if fieldFont.Font != 0 {
				field.font.Font = fieldFont.Font
			}
			if fieldFont.Orientation != 0 {
				field.font.Orientation = fieldFont.Orientation
			}
			if fieldFont.Height != 0 || fieldFont.Width != 0 {
				field.font.Height, field.font.Width = fieldFont.Height, fieldFont.Width
			}
			if blockRotation != 0 {
				field.font.Orientation = blockRotation
			}
		}
		if field.hasData {
			field.characterSet = characterSet
		}
		fields = append(fields, field)
		open = false
	}

	for i, cmd := range commands {
		switch cmd.code {
		case "CI":
			characterSet = characterSetParam(cmd)
		case "CF":
			// A ^CF changes what it names. With no height and no width it
			// keeps both. With one of the two, the other follows it: 0.
			cf := changeFont(cmd)
			if cf.Font != 0 {
				defaultFont.Font = cf.Font
			}
			if cf.NamesSize() {
				defaultFont.Height, defaultFont.Width = cf.Height, cf.Width
			}
		case "FW":
			fw := fieldDirection(cmd)
			if fw.Orientation != 0 {
				defaultFont.Orientation = fw.Orientation
				// A ^FW after the field's ^A turns the field: the later of
				// the two wins.
				fieldFont.Orientation = 0
			}
			if fw.Justification != 0 {
				defaultJustify = fw.Justification
			}
		}
		if !open {
			if !isFieldCommand(cmd.code) {
				continue
			}
			open = true
			field = sourceField{start: cmd.start, characters: cmd.characters}
			fieldFont, blockRotation = ScalableFont{}, 0
			codes = nil
		}
		codes = append(codes, cmd.code)

		switch {
		case strings.HasPrefix(cmd.code, "A"):
			fieldFont = scalableFont(cmd)
		case cmd.code == "TB":
			blockRotation = letterParam(splitParams(cmd), 0, Orientation(0))
		case cmd.code == "FB":
			// A field draws in its last block, and a ^FB turns nothing.
			blockRotation = 0
		}

		textStart := cmd.end - len(cmd.text)
		switch cmd.code {
		case "FO", "FT":
			params := splitParams(cmd)
			x, y := strings.TrimSpace(getParam(params, 0)), strings.TrimSpace(getParam(params, 1))
			field.x, field.y = parseInt(x, 0), parseInt(y, 0)
			field.typeset = cmd.code == "FT"
			// ^FO puts a coordinate it leaves out at 0. ^FT puts it after the
			// field before, and only a printer knows where that field ends.
			field.hasOrigin = !field.typeset || x != "" && y != ""
			field.justification = fieldJustifyParam(getParam(params, 2))
			if field.justification == 0 {
				field.justification = defaultJustify
			}
		case "FD", "FV":
			field.hasData = true
			field.dataStart = textStart
			field.dataEnd = cmd.end
			field.hexIndicator = cmd.hexIndicator
			field.dataCharacters = cmd.characters
		case "FS":
			// Text after ^FS was read as part of it, so the field takes it up
			// to its last byte that is not white space: left behind, the
			// command before the field would read it. When a line break
			// follows, the field also takes the white space up to it and the
			// line break itself. A blank line or an indent after the line
			// break belongs to no field.
			rest := cmd.text[len(strings.TrimRight(cmd.text, " \t\r\n")):]
			end := cmd.end - len(rest)
			if i := strings.IndexAny(rest, "\r\n"); i >= 0 {
				end += i + 1
				if strings.HasPrefix(rest[i:], "\r\n") {
					end++
				}
			}
			closeField(end, fieldEndFS)
		case "GF":
			if gfEndsField(commands, i) {
				closeField(cmd.end, fieldEndGF)
			}
		}
	}

	if open {
		closeField(blockEnd, fieldEndBlock)
	}
	return fields
}

// fieldKind is what a field with these command codes is: what a printer
// prints for it, as resolveField says.
func fieldKind(codes []string) FieldKind {
	if slices.Contains(codes, "RF") {
		return FieldRFID
	}
	// A ^XG, ^IM or ^IL draws itself, so a field with one is a graphic unless
	// a barcode prints. A ^GF prints as a shape does, through resolveField.
	image := slices.ContainsFunc(codes, func(code string) bool {
		return code == "XG" || code == "IM" || code == "IL"
	})
	what := "" // the code of the command that prints: a barcode, a shape, a symbol, or the data
	if fp := resolveField(codes); fp.what >= 0 {
		what = codes[fp.what]
	}
	switch {
	case strings.HasPrefix(what, "B"):
		return FieldBarcode
	case strings.HasPrefix(what, "G"), image:
		return FieldGraphic
	case what != "", slices.Contains(codes, "SN"):
		return FieldText
	}
	return FieldOther
}

// isFieldCommand reports whether a command belongs to one field: it places
// the field, formats it, or gives it its data. Every other command sets
// printer state that later fields read too (^CF, ^BY, ^CI), or is a comment
// or a ~ command.
func isFieldCommand(code string) bool {
	switch code {
	case "FO", "FT", "FM", "FB", "TB", "FC", "FD", "FE", "FV", "FH", "FN", "FP", "FR", "SN", "SF", "XG", "IL", "IM", "RF":
		return true
	case "", "BY":
		return false
	}
	// Fonts (^A), barcodes (^B) and graphics (^G).
	return code[0] == 'A' || code[0] == 'B' || code[0] == 'G'
}

// gfEndsField reports whether the ^GF at commands[i] ends its field: whether
// the next command that is not a ~ command, which a printer acts on at once,
// is something other than its ^FS.
func gfEndsField(commands []sourceCommand, i int) bool {
	for _, cmd := range commands[i+1:] {
		if strings.HasPrefix(cmd.code, "~") {
			continue
		}
		return cmd.code != "FS"
	}
	return true
}

// parser builds labels from source commands.
type parser struct {
	input      string
	characters commandCharacters // the characters in force where input starts
	commands   []sourceCommand
	next       int    // index of the next command to build
	label      *Label // the open ^XA block, nil outside one
	xaIndex    int    // index of the open block's ^XA command
	// fieldStart is where the open field's commands start in label.commands,
	// or -1 when no field is open. A field opens at its first field command,
	// as sourceFields reads it, and ends at its ^FS, after a ^GF that no ^FS
	// follows, or at the end of its block.
	fieldStart int
	// fieldCodes are the source codes of the commands the open field holds,
	// in order, one for each command in label.commands[fieldStart:].
	fieldCodes []string
	formats    []*Label // every block read so far, drawable or not
}

// parseFormats reads every ^XA block of input, drawable or not. Each label's
// part of the source is the whole input. characters are the ones in force
// where input starts.
func parseFormats(input string, characters commandCharacters) []*Label {
	commands, endCharacters := splitSourceCommands(input, characters)
	p := &parser{input: input, characters: characters, commands: commands}
	for p.next < len(p.commands) {
		cmd := p.commands[p.next]
		p.next++
		p.parseCommand(cmd)
	}

	// A final block missing its ^XZ ends where the input ends.
	if p.label != nil {
		p.closeFormat(p.commands[p.xaIndex+1:], len(input), len(input), endCharacters)
	}
	return p.formats
}

func (p *parser) parseCommand(cmd sourceCommand) {
	switch cmd.code {
	case "XA":
		// A block still open here never saw its ^XZ, and is dropped.
		p.label = NewLabel()
		p.fieldStart = -1
		p.fieldCodes = nil
		p.xaIndex = p.next - 1
		return
	case "XZ":
		if p.label != nil {
			p.closeFormat(p.commands[p.xaIndex+1:p.next-1], cmd.start, cmd.end, cmd.characters)
		}
		return
	}

	// Skip commands outside ^XA...^XZ block
	if p.label == nil {
		return
	}

	if p.fieldStart < 0 && isFieldCommand(cmd.code) {
		p.fieldStart = len(p.label.commands)
		p.fieldCodes = nil
	}
	before := len(p.label.commands)

	switch cmd.code {
	case "FO":
		p.parseFieldOrigin(cmd)
	case "FT":
		p.parseFieldTypeset(cmd)
	case "FD", "FV": // FV is like FD but for variable data
		p.parseFieldData(cmd)
	case "FS":
		p.endField()
	case "FH":
		// splitSourceCommands reads a ^FH with the next ^FD or ^FV of its
		// field. One with no data after it changes nothing, and is kept.
		if !cmd.dataFollows {
			p.keepAsWritten(cmd)
		}
	case "FR":
		p.label.Add(NewFieldReverse())
	case "FW":
		p.parseFieldDirection(cmd)
	// A ^A with no font letter has the code A: it takes the ^CF font.
	case "A", "A0", "A1", "A2", "A3", "A4", "A5", "A6", "A7", "A8", "A9",
		"AA", "AB", "AC", "AD", "AE", "AF", "AG", "AH", "AI", "AJ",
		"AK", "AL", "AM", "AN", "AO", "AP", "AQ", "AR", "AS", "AT",
		"AU", "AV", "AW", "AX", "AY", "AZ":
		p.parseScalableFont(cmd)
	case "CF":
		p.parseChangeFont(cmd)
	case "FB":
		p.parseFieldBlock(cmd)
	case "TB":
		p.parseTextBlock(cmd)
	case "BY":
		p.parseBarcodeDefault(cmd)
	case "BC":
		p.parseBarcodeCode128(cmd)
	case "GB":
		p.parseGraphicBox(cmd)
	case "GC":
		p.parseGraphicCircle(cmd)
	case "GD":
		p.parseGraphicDiagonalLine(cmd)
	case "GE":
		p.parseGraphicEllipse(cmd)
	case "GF":
		p.parseGraphicField(cmd)
	case "PO":
		p.parsePrintOrientation(cmd)
	case "PW":
		p.parsePrintWidth(cmd)
	case "LL":
		p.parseLabelLength(cmd)
	case "LH":
		p.parseLabelHome(cmd)
	case "CI":
		p.parseCharacterSet(cmd)
	case "FX":
		p.parseComment(cmd)
	case "BD":
		p.parseMaxiCode(cmd)
	case "BQ":
		p.parseBarcodeQR(cmd)
	case "BX":
		p.parseBarcodeDataMatrix(cmd)
	case "B7":
		p.parseBarcodePDF417(cmd)
	case "BO":
		p.parseBarcodeAztec(cmd)
	case "BK":
		p.parseBarcodeCodabar(cmd)
	case "PQ":
		p.parsePrintQuantity(cmd)
	case "RF":
		p.label.Add(NewRFID(writtenText(cmd)))
	default:
		if isFieldCommand(cmd.code) {
			p.keepAsWritten(cmd)
		}
	}
	if p.fieldStart >= 0 {
		// A command adds one command to the label or none.
		if len(p.label.commands) > before {
			p.fieldCodes = append(p.fieldCodes, cmd.code)
		}
		// p.next has already moved past cmd. A ^GF followed by its ^FS waits
		// for that ^FS, so the field keeps the ^FS in its span.
		if cmd.code == "GF" && gfEndsField(p.commands, p.next-1) {
			p.endField()
		}
	}
}

// keepAsWritten adds cmd as a RawCommand. It is for a field command that the
// parser makes no command of its own from: one it does not read, such as
// ^FN1, and one that draws nothing, such as a ^GF with no data.
func (p *parser) keepAsWritten(cmd sourceCommand) {
	p.label.Add(NewRawCommand("^" + cmd.code + writtenText(cmd)))
}

// endField ends the open field, at its ^FS, after a ^GF that no ^FS follows,
// or at the end of its block.
// resolveField says what the field prints, and placeField puts its commands
// as a Zebra acts on them. The field becomes one FieldGroup when placeField
// keeps a command that would draw as written, because the label writes a
// line break after each flat command and a printer reads one after a kept
// ^FD as its data, and when its last command does not draw, because nothing
// else writes its ^FS. Otherwise its commands stay flat.
func (p *parser) endField() {
	start, codes := p.fieldStart, p.fieldCodes
	p.fieldStart, p.fieldCodes = -1, nil
	if start < 0 || len(p.label.commands) == start {
		return
	}
	commands, kept := placeField(p.label.commands[start:], codes)
	if kept || !draws(commands[len(commands)-1]) {
		commands = []Command{NewFieldGroup(commands...)}
	}
	p.label.commands = append(p.label.commands[:start], commands...)
}

// fieldPrint is what a Zebra prints for one field. A printer prints one
// thing for a field, when the field ends. Each index is into the field's
// commands, or -1 for none.
type fieldPrint struct {
	what int  // the command that prints
	data int  // the field's data: its last ^FD or ^FV
	line bool // what prints is a box in a field with a barcode command: it prints as a line, its width by its thickness
}

// resolveField says what a Zebra prints for the field whose commands have
// these codes:
//
//   - The field's data is its last ^FD or ^FV.
//   - A barcode or a ^GS symbol takes the data, wherever they stand.
//   - A shape (^GB, ^GC, ^GD, ^GE) or a ^GF graphic takes no data, and prints alone.
//   - The last of the field's barcodes, symbols and shapes is what prints.
//     A ^A after the last shape leaves the shape out.
//   - A box that prints in a field with a barcode command prints as a line.
//   - With none of them, the data prints as text.
//   - In a field with a ^RF, the data is the tag's: no barcode or symbol
//     takes it. What prints is then a shape or the data, which stays a
//     FieldData that the renderer leaves out.
//
// A ^XG, ^IM or ^IL draws itself, and is no part of this.
func resolveField(codes []string) fieldPrint {
	data, taker, shape, font := -1, -1, -1, -1
	rfid, barcode := false, false
	for i, code := range codes {
		switch {
		case code == "FD", code == "FV":
			data = i
		case code == "GB", code == "GC", code == "GD", code == "GE", code == "GF":
			shape = i
		case code == "GS":
			taker = i
		case code == "RF":
			rfid = true
		case strings.HasPrefix(code, "A"):
			font = i
		case strings.HasPrefix(code, "B") && code != "BY":
			taker, barcode = i, true
		}
	}
	if font > shape {
		shape = -1
	}
	if rfid {
		taker = -1
	}
	switch {
	case shape > taker:
		return fieldPrint{what: shape, data: data, line: barcode && codes[shape] == "GB"}
	case taker >= 0:
		return fieldPrint{what: taker, data: data}
	}
	return fieldPrint{what: data, data: data}
}

// placeField returns the commands of a field as a Zebra acts on them: every
// command that does not print, in its order, and then the one that prints,
// so that every ^FO, ^A and ^FR of the field is read before it. A command
// that would draw and prints nothing here is kept as written, and kept
// reports that there is one. The command that prints is changed in place: a
// barcode takes the field's data, and that ^FD is left out, and a box that
// prints as a line gets its thickness as its height. codes are the source
// codes of commands.
//
// A ^FH the parser kept has no data after it. It goes after the command that
// prints only when that command writes field data, a barcode or a ^FD: read
// before the data, it would decode it. When a shape or a ^GF prints, the ^FH
// keeps its place among the other commands, so it does not land between the
// graphic and its ^FS.
func placeField(commands []Command, codes []string) (placed []Command, kept bool) {
	fp := resolveField(codes)
	// prints is the command that prints, at is its index, and taken is the
	// index of the field data a barcode takes.
	var prints Command
	at, taken := -1, -1
	if fp.what >= 0 {
		switch cmd := commands[fp.what].(type) {
		case barcodeCommand:
			// With no ^FD the barcode stays as written, because a barcode
			// always writes one.
			if fp.data >= 0 {
				takeFieldData(cmd, commands[fp.data].(*FieldData).Data)
				prints, at, taken = cmd, fp.what, fp.data
			}
		case *RawCommand:
			// A barcode or a symbol that the parser does not read: its
			// data draws as text (issues 44 to 47). A ^GF with no dots, or
			// in a format the parser does not read, draws nothing and takes
			// no data, so the field's data does not print either.
			if codes[fp.what] != "GF" && fp.data >= 0 {
				prints, at = commands[fp.data], fp.data
			}
		default:
			prints, at = cmd, fp.what
		}
	}
	if box, ok := prints.(*GraphicBox); ok && fp.line {
		box.Height = box.Thickness
	}

	writesData := false
	switch prints.(type) {
	case barcodeCommand, *FieldData:
		writesData = true
	}
	var hexIndicators []Command
	for i, cmd := range commands {
		if i == at || i == taken {
			continue
		}
		if writesData && codes[i] == "FH" {
			hexIndicators = append(hexIndicators, cmd)
			continue
		}
		switch v := cmd.(type) {
		case barcodeCommand:
			cmd, kept = NewRawCommand(v.command()), true
		case *FieldData, *GraphicBox, *GraphicCircle, *GraphicDiagonalLine, *GraphicEllipse:
			cmd, kept = NewRawCommand(strings.TrimSuffix(v.ZPL(), "^FS")), true
		}
		placed = append(placed, cmd)
	}
	if prints != nil {
		placed = append(placed, prints)
	}
	return append(placed, hexIndicators...), kept
}

// takeFieldData gives bc, the barcode a field prints, the field's data. A QR
// code's data starts with its switches, as in "MA,HelloWorld".
func takeFieldData(bc barcodeCommand, text string) {
	switch bc := bc.(type) {
	case *BarcodeCode128:
		bc.Data = text
	case *BarcodeDataMatrix:
		bc.Data = text
	case *BarcodePDF417:
		bc.Data = text
	case *BarcodeAztec:
		bc.Data = text
	case *BarcodeMaxiCode:
		bc.Data = text
	case *BarcodeCodabar:
		bc.Data = text
	case *BarcodeQR:
		mixedMode, switches, data := readQRFieldData(text)
		bc.ErrorCorrection, bc.ManualInput = readQRSwitches(switches)
		bc.MixedMode, bc.Data = mixedMode, data
		if switches != bc.standardSwitches() {
			bc.RawSwitches = switches
		}
		bc.OmitSwitches = switches == ""
	}
}

// closeFormat ends the open block and keeps its label. inner are the block's
// commands between ^XA and ^XZ, and xzCharacters the characters in force at
// xzStart.
func (p *parser) closeFormat(inner []sourceCommand, xzStart, xzEnd int, xzCharacters commandCharacters) {
	p.endField()
	p.label.parsed = &parsedSource{
		text:      p.input,
		partEnd:   len(p.input),
		generated: p.label.generatedZPL(),
		fields:    sourceFields(inner, xzStart),
		xaStart:   p.commands[p.xaIndex].start,
		xzStart:   xzStart,
		xzEnd:     xzEnd,

		partCharacters: p.characters,
		xzCharacters:   xzCharacters,
	}
	p.formats = append(p.formats, p.label)
	p.label = nil
}

func parseInt(s string, def int) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return def
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return v
}

func parseFloat(s string, def float64) float64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return def
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return def
	}
	return v
}

// letterParam returns the letter that the parameter at index names, in upper
// case: a printer reads a letter parameter in either case. It returns def
// when the parameter is left out. White space around the letter is not part
// of it, as parseInt drops it around a number: the indent of the next line
// is no parameter.
func letterParam[T ~rune](params []string, index int, def T) T {
	if param := strings.TrimSpace(getParam(params, index)); param != "" {
		return T(upper(param[0]))
	}
	return def
}

// upper returns a lower-case ASCII letter in upper case, and any other byte
// as it is.
func upper(c byte) byte {
	if 'a' <= c && c <= 'z' {
		c -= 'a' - 'A'
	}
	return c
}

// Command parsers

func (p *parser) parseFieldOrigin(cmd sourceCommand) {
	params := splitParams(cmd)
	x := parseInt(getParam(params, 0), 0)
	y := parseInt(getParam(params, 1), 0)
	p.label.Add(NewFieldOrigin(x, y).WithJustification(fieldJustifyParam(getParam(params, 2))))
}

func (p *parser) parseFieldTypeset(cmd sourceCommand) {
	params := splitParams(cmd)
	x := parseInt(getParam(params, 0), 0)
	y := parseInt(getParam(params, 1), 0)
	p.label.Add(NewFieldTypeset(x, y).WithJustification(fieldJustifyParam(getParam(params, 2))))
}

// fieldJustifyParam reads the z of ^FO, ^FT and ^FW. 1 is right. 0 is left,
// and so is 2, automatic justification, for the left-to-right text that the
// renderer draws. Any other value, and a z left out, gives none.
func fieldJustifyParam(z string) Justification {
	switch strings.TrimSpace(z) {
	case "1":
		return JustifyRight
	case "0", "2":
		return JustifyLeft
	}
	return 0
}

// fieldDirection reads a ^FW command as it is written. A rotation or a
// justification that it leaves out is zero.
func fieldDirection(cmd sourceCommand) FieldDirection {
	params := splitParams(cmd)
	return FieldDirection{
		Orientation:   letterParam(params, 0, Orientation(0)),
		Justification: fieldJustifyParam(getParam(params, 1)),
	}
}

func (p *parser) parseFieldDirection(cmd sourceCommand) {
	fw := fieldDirection(cmd)
	p.label.Add(&fw)
}

// fieldHexIndicator returns the indicator a ^FH command sets: the character
// after the command, or the default '_' when it has none. A line break after
// ^FH is not an indicator: a printer ignores line breaks between commands.
func fieldHexIndicator(text string) byte {
	if text == "" || text[0] == '\r' || text[0] == '\n' {
		return '_'
	}
	return text[0]
}

func (p *parser) parseFieldData(cmd sourceCommand) {
	// An empty ^FD is kept, so that endField can tell a field whose data is
	// empty from a field with no ^FD at all.
	p.label.Add(NewFieldData(fieldData(cmd)))
}

// fieldData returns the data of a ^FD or ^FV command, with the hex escapes
// decoded when a ^FH came before it.
func fieldData(cmd sourceCommand) string {
	if cmd.hexIndicator != 0 {
		return decodeHexEscapes(cmd.text, cmd.hexIndicator)
	}
	return cmd.text
}

func (p *parser) parsePrintQuantity(cmd sourceCommand) {
	params := splitParams(cmd)
	quantity := parseInt(getParam(params, 0), 1)
	if quantity < 1 {
		quantity = 1
	}
	p.label.SetPrintQuantity(quantity, 0, 0, false)
}

// scalableFont reads a ^A command as it is written. A part the command
// leaves out is zero: a ^A with no font letter has the zero Font. A ^A@
// names a font file, and its font reads as '@'.
func scalableFont(cmd sourceCommand) ScalableFont {
	var font Font
	if len(cmd.code) > 1 {
		font = Font(cmd.code[1])
	}
	params := splitParams(cmd)
	// A ScalableFont with no font and an orientation writes a NUL where the
	// font letter goes: the orientation is the letter after it.
	if font == 0 && len(params) > 0 {
		params[0] = strings.TrimPrefix(params[0], "\x00")
	}
	return ScalableFont{
		Font:        font,
		Orientation: letterParam(params, 0, Orientation(0)),
		Height:      parseInt(getParam(params, 1), 0),
		Width:       parseInt(getParam(params, 2), 0),
	}
}

// changeFont reads a ^CF command as it is written. A font it leaves out is
// zero. OmitSize is set when it names no height and no width.
func changeFont(cmd sourceCommand) ChangeFont {
	params := splitParams(cmd)
	height, width := strings.TrimSpace(getParam(params, 1)), strings.TrimSpace(getParam(params, 2))
	return ChangeFont{
		Font:     letterParam(params, 0, Font(0)),
		Height:   parseInt(height, 0),
		Width:    parseInt(width, 0),
		OmitSize: height == "" && width == "",
	}
}

func (p *parser) parseScalableFont(cmd sourceCommand) {
	font := scalableFont(cmd)
	p.label.Add(&font)
}

func (p *parser) parseChangeFont(cmd sourceCommand) {
	font := changeFont(cmd)
	p.label.Add(&font)
}

func (p *parser) parseFieldBlock(cmd sourceCommand) {
	params := splitParams(cmd)
	width := parseInt(getParam(params, 0), 0)
	maxLines := parseInt(getParam(params, 1), 1)
	lineSpacing := parseInt(getParam(params, 2), 0)
	justification := letterParam(params, 3, JustifyLeft)
	hangingIndent := parseInt(getParam(params, 4), 0)

	fb := NewFieldBlock(width).
		WithMaxLines(maxLines).
		WithLineSpacing(lineSpacing).
		WithJustification(justification).
		WithHangingIndent(hangingIndent)
	p.label.Add(fb)
}

func (p *parser) parseTextBlock(cmd sourceCommand) {
	params := splitParams(cmd)
	orient := letterParam(params, 0, Orientation(0))
	width := parseInt(getParam(params, 1), 0)
	height := parseInt(getParam(params, 2), 0)
	p.label.Add(NewTextBlock(width, height).WithOrientation(orient))
}

func (p *parser) parseBarcodeDefault(cmd sourceCommand) {
	params := splitParams(cmd)
	moduleWidth := parseInt(getParam(params, 0), 2)
	ratio := parseFloat(getParam(params, 1), 3.0)
	height := parseInt(getParam(params, 2), 10)

	p.label.Add(NewBarcodeDefault(moduleWidth, ratio, height))
}

func (p *parser) parseBarcodeCode128(cmd sourceCommand) {
	params := splitParams(cmd)
	orient := letterParam(params, 0, Orientation(0))
	height := parseInt(getParam(params, 1), 0) // 0 means use ^BY height
	printInterp := letterParam(params, 2, 'Y') != 'N'
	interpAbove := letterParam(params, 3, 'N') == 'Y'
	checkDigit := letterParam(params, 4, 'N') == 'Y'
	mode := letterParam(params, 5, Code128Auto)

	bc := NewBarcodeCode128("", height).
		WithOrientation(orient).
		WithInterpretation(printInterp, interpAbove).
		WithUCCCheckDigit(checkDigit).
		WithMode(mode)
	p.label.Add(bc)
}

func (p *parser) parseBarcodeQR(cmd sourceCommand) {
	// ^BQ command for QR Code
	// Format: ^BQa,b,c where a=orientation, b=model (1-2), c=magnification (1-10)
	params := splitParams(cmd)
	orient := letterParam(params, 0, OrientationNormal)
	model := QRCodeModel(parseInt(getParam(params, 1), 2))
	// With no magnification the printer picks one by its resolution, and 0
	// leaves the choice to the renderer.
	magnification := parseInt(getParam(params, 2), 0)

	bc := NewBarcodeQR("", magnification).
		WithOrientation(orient).
		WithModel(model)
	p.label.Add(bc)
}

func (p *parser) parseBarcodeDataMatrix(cmd sourceCommand) {
	// ^BX command for DataMatrix barcode
	// Format: ^BXa,b,c,d,e,f,g,h where:
	// a=orientation, b=height (module size), c=quality level,
	// d=columns, e=rows, f=format ID, g=escape char, h=aspect ratio
	params := splitParams(cmd)

	orient := letterParam(params, 0, Orientation(0))
	height := parseInt(getParam(params, 1), 3)         // Default module size 3
	qualityLevel := parseInt(getParam(params, 2), 200) // Default quality 200
	columns := parseInt(getParam(params, 3), 0)        // Auto
	rows := parseInt(getParam(params, 4), 0)           // Auto
	formatID := parseInt(getParam(params, 5), 6)       // ECC 200
	escapeChar := '~'
	if getParam(params, 6) != "" {
		escapeChar = rune(getParam(params, 6)[0])
	}
	aspectRatio := parseInt(getParam(params, 7), 1) // Square

	bc := NewBarcodeDataMatrix("", height).
		WithOrientation(orient).
		WithQualityLevel(qualityLevel).
		WithSize(columns, rows)
	bc.FormatID = formatID
	bc.EscapeChar = escapeChar
	bc.AspectRatio = aspectRatio
	p.label.Add(bc)
}

func (p *parser) parseBarcodePDF417(cmd sourceCommand) {
	// ^B7 command for PDF417 barcode
	// Format: ^B7o,h,s,c,r,t where:
	// o=orientation, h=height, s=security level (0-8),
	// c=data columns (1-30), r=rows (3-90), t=truncate (Y/N)
	params := splitParams(cmd)

	orient := letterParam(params, 0, Orientation(0))
	height := parseInt(getParam(params, 1), 50)       // Default height
	securityLevel := parseInt(getParam(params, 2), 0) // Default security 0
	dataColumns := parseInt(getParam(params, 3), 0)   // Auto
	rows := parseInt(getParam(params, 4), 0)          // Auto
	truncate := letterParam(params, 5, 'N') == 'Y'

	bc := NewBarcodePDF417("", height).
		WithOrientation(orient).
		WithSecurityLevel(securityLevel).
		WithTruncation(truncate)
	if dataColumns > 0 {
		bc.WithColumns(dataColumns)
	}
	if rows > 0 {
		bc.WithRows(rows)
	}
	p.label.Add(bc)
}

func (p *parser) parseBarcodeAztec(cmd sourceCommand) {
	// ^BO command for Aztec barcode
	// Format: ^BOa,b,c,d,e,f,g where:
	// a=orientation, b=magnification (1-10), c=extended channel (Y/N),
	// d=error correction/size, e=menu symbol (Y/N), f=symbols for append, g=ID
	params := splitParams(cmd)

	orient := letterParam(params, 0, Orientation(0))
	magnification := parseInt(getParam(params, 1), 2)   // Default magnification 2
	ecic := letterParam(params, 2, 'N') == 'Y'          // Extended channel interpretation
	errorCorrection := parseInt(getParam(params, 3), 0) // Default auto
	menuSymbol := letterParam(params, 4, 'N') == 'Y'    // Menu symbol
	symbolCount := parseInt(getParam(params, 5), 1)     // Structured append count
	symbolID := getParam(params, 6)                     // Structured append ID

	bc := NewBarcodeAztec("", magnification).
		WithOrientation(orient).
		WithErrorCorrection(errorCorrection)
	bc.ECICEnabled = ecic
	bc.MenuSymbol = menuSymbol
	bc.SymbolCount = symbolCount
	bc.SymbolID = symbolID
	p.label.Add(bc)
}

func (p *parser) parseBarcodeCodabar(cmd sourceCommand) {
	params := splitParams(cmd)
	bc := NewBarcodeCodabar("", parseInt(getParam(params, 2), 0)).
		WithOrientation(letterParam(params, 0, Orientation(0))).
		WithInterpretation(letterParam(params, 3, 'Y') != 'N', letterParam(params, 4, 'N') == 'Y').
		WithStartStop(letterParam(params, 5, 'A'), letterParam(params, 6, 'A'))
	p.label.Add(bc)
}

func (p *parser) parseMaxiCode(cmd sourceCommand) {
	// ^BD command for MaxiCode 2D barcode
	// Format: ^BDm,n,t where m=mode (2-6), n=symbol number, t=total symbols
	params := splitParams(cmd)
	mode := MaxiCodeMode(parseInt(getParam(params, 0), 2))
	symbolNumber := parseInt(getParam(params, 1), 1)
	symbolCount := parseInt(getParam(params, 2), 1)

	mc := NewBarcodeMaxiCode("", mode).
		WithStructuredAppend(symbolNumber, symbolCount)
	p.label.Add(mc)
}

// decodeHexEscapes converts hex escape sequences to their byte values.
// For example, with indicator '_': "_1E" becomes ASCII 30 (RS).
func decodeHexEscapes(data string, indicator byte) string {
	var result strings.Builder
	i := 0
	for i < len(data) {
		// Check if we have room for indicator + 2 hex chars (i+3 <= len)
		if i+3 <= len(data) && data[i] == indicator {
			// Try to parse next two characters as hex
			hexStr := data[i+1 : i+3]
			// Use ParseUint to handle full byte range 0x00-0xFF (ParseInt fails for > 0x7F)
			if val, err := strconv.ParseUint(hexStr, 16, 8); err == nil {
				result.WriteByte(byte(val))
				i += 3
				continue
			}
		}
		result.WriteByte(data[i])
		i++
	}
	return result.String()
}

// encodeHexEscapes is the reverse of decodeHexEscapes: it returns data as it
// is written under a ^FH with the given indicator. Each byte that
// needsHexEscape names, and the indicator itself, becomes the indicator and
// two hex digits.
func encodeHexEscapes(data string, indicator byte, characters commandCharacters) string {
	var escaped strings.Builder
	for i := 0; i < len(data); i++ {
		if needsHexEscape(data[i], characters) || data[i] == indicator {
			escaped.WriteByte(indicator)
			escaped.WriteByte(hexDigits[data[i]>>4])
			escaped.WriteByte(hexDigits[data[i]&0x0F])
			continue
		}
		escaped.WriteByte(data[i])
	}
	return escaped.String()
}

// needsHexEscape reports whether field data cannot hold b as it is: b is a
// control character, or the caret or the tilde in force. Zebra's guide allows
// field data "any printable character except those used as command prefixes".
func needsHexEscape(b byte, characters commandCharacters) bool {
	return b < 0x20 || b == 0x7f || b == characters.caret || b == characters.tilde
}

func (p *parser) parseGraphicBox(cmd sourceCommand) {
	params := splitParams(cmd)
	width := parseInt(getParam(params, 0), 1)
	height := parseInt(getParam(params, 1), 1)
	thickness := parseInt(getParam(params, 2), 1)
	lineColor := letterParam(params, 3, LineColorBlack)
	cornerRadius := parseInt(getParam(params, 4), 0)

	gb := NewGraphicBox(width, height, thickness).
		WithColor(lineColor).
		WithCornerRadius(cornerRadius)
	p.label.Add(gb)
}

func (p *parser) parseGraphicCircle(cmd sourceCommand) {
	params := splitParams(cmd)
	diameter := parseInt(getParam(params, 0), 1)
	thickness := parseInt(getParam(params, 1), 1)
	lineColor := letterParam(params, 2, LineColorBlack)

	gc := NewGraphicCircle(diameter, thickness).WithColor(lineColor)
	p.label.Add(gc)
}

func (p *parser) parseGraphicDiagonalLine(cmd sourceCommand) {
	params := splitParams(cmd)
	width := parseInt(getParam(params, 0), 1)
	height := parseInt(getParam(params, 1), 1)
	thickness := parseInt(getParam(params, 2), 1)
	lineColor := letterParam(params, 3, LineColorBlack)

	gd := NewGraphicDiagonalLine(width, height, thickness).WithColor(lineColor)
	if letterParam(params, 4, DiagonalRightLeaning) == DiagonalLeftLeaning {
		gd.WithLeftLeaning()
	}
	p.label.Add(gd)
}

func (p *parser) parseGraphicEllipse(cmd sourceCommand) {
	params := splitParams(cmd)
	width := parseInt(getParam(params, 0), 1)
	height := parseInt(getParam(params, 1), 1)
	thickness := parseInt(getParam(params, 2), 1)
	lineColor := letterParam(params, 3, LineColorBlack)

	ge := NewGraphicEllipse(width, height, thickness).WithColor(lineColor)
	p.label.Add(ge)
}

func (p *parser) parseGraphicField(cmd sourceCommand) {
	// The header reads the same from the command's own text as it did from
	// the rest of the input when the command was split off: the text holds
	// all of the command's data.
	header, dataAt := readGraphicFieldHeader(cmd.text, cmd.characters)
	data := cmd.text[dataAt:]

	switch header.format {
	case GraphicFieldBinary, GraphicFieldCompressed:
		// Binary format, compressed or not: exactly dataBytes of raw data.
		// What follows them, up to the next command, is not data.
		if header.dataBytes <= 0 {
			p.keepAsWritten(cmd)
			return
		}
		if len(data) > header.dataBytes {
			data = data[:header.dataBytes]
		}

		// A graphic that the input cuts off before its first byte adds no
		// command: kept as written, its count would take the text after it.
		if data != "" {
			gf := &GraphicField{
				Format:      header.format,
				DataBytes:   len(data),
				TotalBytes:  len(data),
				BytesPerRow: header.bytesPerRow,
				BinaryData:  []byte(data),
			}
			if header.totalBytes > 0 {
				gf.TotalBytes = header.totalBytes
			}
			p.label.Add(gf)
		}

	case GraphicFieldASCII:
		// ASCII format: all of the text up to the next command is data. A
		// graphic holds it as plain hex digits.
		hex, ok := graphicFieldHex(data, header.bytesPerRow)
		if !ok {
			// :B64: or :Z64: text that does not decode is kept as it was
			// sent, with its header's counts, as a ^GFC is. It draws
			// nothing.
			p.label.Add(&GraphicField{
				Format:      GraphicFieldASCII,
				DataBytes:   header.dataBytes,
				TotalBytes:  header.totalBytes,
				BytesPerRow: header.bytesPerRow,
				Data:        data,
			})
			return
		}
		if hex == "" {
			p.keepAsWritten(cmd)
			return
		}
		gf := NewGraphicFieldASCII(header.bytesPerRow, hex)
		if header.totalBytes > 0 {
			gf.TotalBytes = header.totalBytes
			gf.DataBytes = header.dataBytes
		}
		p.label.Add(gf)

	default:
		// A format that is none of A, B and C draws nothing.
		p.keepAsWritten(cmd)
	}
}

const hexDigits = "0123456789ABCDEF"

func (p *parser) parsePrintOrientation(cmd sourceCommand) {
	params := splitParams(cmd)
	if orient := letterParam(params, 0, PrintOrientation(0)); orient != 0 {
		p.label.SetPrintOrientation(orient)
	}
}

func (p *parser) parsePrintWidth(cmd sourceCommand) {
	params := splitParams(cmd)
	width := parseInt(getParam(params, 0), 0)
	if width > 0 {
		p.label.SetSizeDots(width, p.label.Height())
	}
}

func (p *parser) parseLabelLength(cmd sourceCommand) {
	params := splitParams(cmd)
	length := parseInt(getParam(params, 0), 0)
	if length > 0 {
		p.label.SetSizeDots(p.label.Width(), length)
	}
}

func (p *parser) parseLabelHome(cmd sourceCommand) {
	params := splitParams(cmd)
	x := parseInt(getParam(params, 0), 0)
	y := parseInt(getParam(params, 1), 0)
	p.label.SetHomeDots(x, y)
}

func (p *parser) parseCharacterSet(cmd sourceCommand) {
	p.label.Add(NewCharacterSet(characterSetParam(cmd)))
}

// characterSetParam returns the set a ^CI command selects: its first
// parameter, or 0 when it has none.
func characterSetParam(cmd sourceCommand) int {
	return parseInt(getParam(splitParams(cmd), 0), 0)
}

func (p *parser) parseComment(cmd sourceCommand) {
	if text := strings.TrimSpace(cmd.text); text != "" {
		p.label.Add(NewComment(text))
	}
}

func getParam(params []string, index int) string {
	if index < len(params) {
		return params[index]
	}
	return ""
}
