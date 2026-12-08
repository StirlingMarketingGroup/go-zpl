package zpl

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"io"
	"strconv"
	"strings"
)

// Parse reads the first label in zpl: the first ^XA...^XZ block that prints,
// or the first block when none prints. ZPL with no ^XA gives a label with no
// commands. For ZPL with several labels, use ParseAll: Parse keeps only the
// first label's part of zpl, or all of zpl when no block prints.
//
// Parse leaves out a command it does not know, and reports no error for it.
//
// ^CC and ^CT change the characters a command starts with, and ^CD changes
// the delimiter, the character that separates a command's parameters. Parse
// reads every command after them with the new ones. The delimiter separates
// parameters only: a comma in field data stays a comma, and so do the comma
// after the switches of a QR code and a comma in the data of a ^GF graphic.
// Text generated from a label's commands is always written with ^, ~ and
// commas, and field data that holds a ^ or a ~ is written as ^FH hex escapes.
// A parameter has no escape: one that holds a comma, a ^ or a ~, such as the
// ID of a ^BO, is written as it is and reads back as something else (issue
// 100).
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
// ParseAll leaves out a command it does not know, and reports no error for
// it.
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
		if format.HasDrawableContent() {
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
	start int    // offset of the prefix character
	end   int    // offset of the next command's prefix, or len(input)
	code  string // the command in upper case without its caret: "FO", "A0", "A@"; a control command starts with ~, whatever tilde is in force: "~JA"
	text  string // what follows the code, up to end

	characters   commandCharacters // the characters the command was read with; a ^CC, ^CT or ^CD changes them for the next command
	hexIndicator byte              // the ^FH indicator a ^FD or ^FV is read with; 0 when it has none
}

// splitSourceCommands splits ZPL into its commands. Every byte from the first
// prefix character on belongs to exactly one command, and each command
// records what it was read with: the characters, and for field data the ^FH
// indicator. characters are the ones in force where input starts. The ones in
// force where it ends are returned with the commands.
func splitSourceCommands(input string, characters commandCharacters) ([]sourceCommand, commandCharacters) {
	var commands []sourceCommand
	var hexIndicator byte
	for start := nextPrefix(input, 0, characters); start < len(input); {
		// A code is up to two letters or digits.
		textStart := start + 1
		for textStart < start+3 && textStart < len(input) {
			ch := input[textStart]
			isLetterOrDigit := (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9')
			if !isLetterOrDigit {
				break
			}
			textStart++
		}
		code := strings.ToUpper(input[start+1 : textStart])
		// A ^A@ names a font file, and is a command of its own: its @ is part
		// of the code, whatever the delimiter is. An @ that is a prefix starts
		// the next command.
		if code == "A" && textStart < len(input) && input[textStart] == '@' && characters.caret != '@' && characters.tilde != '@' {
			code, textStart = "A@", textStart+1
		}
		if input[start] != characters.caret {
			code = "~" + code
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
			cmd.end = nextPrefix(input, at, characters)
		case "FD", "FV":
			// Field data runs to the next caret: a tilde in it is data.
			cmd.end = len(input)
			if i := strings.IndexByte(input[textStart:], characters.caret); i >= 0 {
				cmd.end = textStart + i
			}
		case "BX":
			// ^BX takes an escape character as its seventh parameter, and ~
			// is the default one. Written after the sixth delimiter, the tilde
			// in force is that parameter and starts no command. A line break
			// on the way is no part of a parameter.
			cmd.end = nextPrefix(input, textStart, characters)
			delimiter := string([]byte{characters.delimiter})
			if params := lineBreaks.Replace(input[textStart:cmd.end]); cmd.end < len(input) && input[cmd.end] != characters.caret && strings.HasSuffix(params, delimiter) && strings.Count(params, delimiter) == 6 {
				cmd.end = nextPrefix(input, cmd.end+1, characters)
			}
		case "GF":
			// Binary data, compressed or not, can contain the prefixes, so it
			// ends by its byte count.
			dataEnd := textStart
			if header, dataAt := readGraphicFieldHeader(input[textStart:], characters); (header.format == GraphicFieldBinary || header.format == GraphicFieldCompressed) && header.dataBytes > 0 {
				dataEnd = len(input)
				if dataStart := textStart + dataAt; header.dataBytes < len(input)-dataStart {
					dataEnd = dataStart + header.dataBytes
				}
			}
			cmd.end = nextPrefix(input, dataEnd, characters)
		default:
			cmd.end = nextPrefix(input, textStart, characters)
		}

		cmd.text = input[textStart:cmd.end]

		// A ^FH applies to the next ^FD or ^FV of its field.
		switch code {
		case "FH":
			hexIndicator = fieldHexIndicator(cmd.text)
		case "FD", "FV":
			cmd.hexIndicator, hexIndicator = hexIndicator, 0
		case "FS", "XA":
			hexIndicator = 0
		}

		commands = append(commands, cmd)
		start = cmd.end
	}
	return commands, characters
}

// nextPrefix returns the offset of the first caret or tilde at or after from,
// or len(input) when there is none.
func nextPrefix(input string, from int, characters commandCharacters) int {
	for i := from; i < len(input); i++ {
		if input[i] == characters.caret || input[i] == characters.tilde {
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
// command was read with. The header ends at the first prefix, as the
// parameters of every command do: only the data can hold one.
func readGraphicFieldHeader(text string, characters commandCharacters) (header graphicFieldHeader, dataAt int) {
	head := text[:nextPrefix(text, 0, characters)]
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
	// The count is compared with what is left so that a huge one cannot wrap.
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

// sourceField is one field in a label's source: its first field command
// through its ^FS, the text written after the ^FS, and the line break after
// that.
type sourceField struct {
	start, end         int          // span in the source text
	dataStart, dataEnd int          // the ^FD or ^FV data inside the span; set only when hasData
	hasData            bool         // the field has a ^FD or ^FV command
	closed             bool         // the field ends with ^FS
	hexIndicator       byte         // the ^FH indicator the data is read with; 0 when it has none
	characterSet       int          // the ^CI set in force where the data is read; set only when hasData
	kind               FieldKind    // what the field is
	hasOrigin, typeset bool         // as Field.HasOrigin and Field.Typeset
	x, y               int          // as Field.X and Field.Y
	font               ScalableFont // as Field.Font

	characters     commandCharacters // the characters in force at start
	dataCharacters commandCharacters // the characters the ^FD or ^FV was read with; set only when hasData
}

// sourceFields returns the fields of one ^XA...^XZ block. commands are the
// ones after its ^XA and before its ^XZ. blockEnd is where its ^XZ starts, or
// the end of the text when it has none.
//
// A field opens at its first field command and closes at ^FS. The other
// commands open no field, so the ones written between two fields belong to
// neither. A block starts at set 28, UTF-8, and at font 0, 30 dots high, in
// normal orientation, as the renderer does.
func sourceFields(commands []sourceCommand, blockEnd int) []sourceField {
	var fields []sourceField
	var field sourceField
	open := false
	characterSet := CharSetUTF8

	// The font of a field's text is decided where the text is read, from
	// three things. defaultFont is what ^CF and ^FW set, for every field
	// after them. The field's own ^A takes its place, and the rotation of
	// the field's own ^TB turns the text. Those two end with the field.
	defaultFont := ScalableFont{Font: Font0, Orientation: OrientationNormal, Height: 30}
	fontCommand := -1             // the index of the open field's ^A in commands; -1 when the field has none
	var blockRotation Orientation // the rotation that the open field's ^TB names; 0 when it names none

	for index, cmd := range commands {
		switch cmd.code {
		case "CI":
			characterSet = characterSetParam(cmd)
		case "CF":
			// A ^CF changes what it names. With no height and no width it
			// keeps both. With one of the two, the other follows it: 0.
			params := splitParams(cmd)
			defaultFont.Font = letterParam(params, 0, defaultFont.Font)
			height, width := strings.TrimSpace(getParam(params, 1)), strings.TrimSpace(getParam(params, 2))
			if height != "" || width != "" {
				defaultFont.Height, defaultFont.Width = parseInt(height, 0), parseInt(width, 0)
			}
		case "FW":
			defaultFont.Orientation = letterParam(splitParams(cmd), 0, defaultFont.Orientation)
		}
		if !open {
			if !isFieldCommand(cmd.code) {
				continue
			}
			open = true
			field = sourceField{start: cmd.start, characters: cmd.characters}
			fontCommand, blockRotation = -1, 0
		}

		// The kind that comes later in the FieldKind list wins.
		kind := FieldOther
		switch {
		case cmd.code == "RF":
			kind = FieldRFID
		case strings.HasPrefix(cmd.code, "B") && cmd.code != "BY":
			kind = FieldBarcode
		case strings.HasPrefix(cmd.code, "G"), cmd.code == "XG", cmd.code == "IM", cmd.code == "IL":
			kind = FieldGraphic
		case cmd.code == "FD", cmd.code == "FV", cmd.code == "SN":
			kind = FieldText
		}
		field.kind = max(field.kind, kind)

		// The font is the one in force where the text is read.
		switch {
		case strings.HasPrefix(cmd.code, "A"):
			fontCommand = index
		case cmd.code == "TB":
			blockRotation = letterParam(splitParams(cmd), 0, Orientation(0))
		case cmd.code == "FD", cmd.code == "FV", cmd.code == "SN":
			field.font = defaultFont
			if fontCommand >= 0 {
				field.font = scalableFont(commands[fontCommand], defaultFont.Font, defaultFont.Orientation)
			}
			if blockRotation != 0 {
				field.font.Orientation = blockRotation
			}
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
		case "FD", "FV":
			field.hasData = true
			field.dataStart = textStart
			field.dataEnd = cmd.end
			field.hexIndicator = cmd.hexIndicator
			field.dataCharacters = cmd.characters
			field.characterSet = characterSet
		case "FS":
			// Text after ^FS was read as part of it, so the field takes it up
			// to its last byte that is not white space: left behind, the
			// command before the field would read it. When a line break
			// follows, the field also takes the white space up to it and the
			// line break itself. A blank line or an indent after the line
			// break belongs to no field.
			rest := cmd.text[len(strings.TrimRight(cmd.text, " \t\r\n")):]
			field.end = cmd.end - len(rest)
			if i := strings.IndexAny(rest, "\r\n"); i >= 0 {
				field.end += i + 1
				if strings.HasPrefix(rest[i:], "\r\n") {
					field.end++
				}
			}
			field.closed = true
			fields = append(fields, field)
			open = false
		}
	}

	if open {
		field.end = blockEnd
		fields = append(fields, field)
	}
	return fields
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

// parser builds labels from source commands.
type parser struct {
	input      string
	characters commandCharacters // the characters in force where input starts
	commands   []sourceCommand
	next       int    // index of the next command to build
	label      *Label // the open ^XA block, nil outside one
	xaIndex    int    // index of the open block's ^XA command
	// fieldStart is where the open field's commands start in label.commands.
	fieldStart int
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
		p.fieldStart = 0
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

	switch cmd.code {
	case "FO":
		p.parseFieldOrigin(cmd)
	case "FT":
		p.parseFieldTypeset(cmd)
	case "FD", "FV": // FV is like FD but for variable data
		p.parseFieldData(cmd)
	case "FS":
		// The renderer ends a field when it draws it. A field that ends
		// with nothing drawn gets an empty field data, so that it ends too.
		if p.fieldDrawsNothing() {
			p.label.Add(NewFieldData(""))
		}
		p.fieldStart = len(p.label.commands)
	case "FR":
		p.label.Add(NewFieldReverse())
	case "FW":
		p.parseFieldDirection(cmd)
	case "A0", "A1", "A2", "A3", "A4", "A5", "A6", "A7", "A8", "A9",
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
	case "PQ":
		p.parsePrintQuantity(cmd)
	}
}

// fieldDrawsNothing reports whether the open field set something for itself,
// ^FR, ^FB, ^TB or a barcode that takes a later ^FD, and no command after
// that drew.
func (p *parser) fieldDrawsNothing() bool {
	for i := len(p.label.commands) - 1; i >= p.fieldStart; i-- {
		switch cmd := p.label.commands[i].(type) {
		case *FieldReverse, *FieldBlock, *TextBlock:
			return true
		case *BarcodeCode128:
			return cmd.Data == ""
		case *BarcodePDF417:
			return cmd.Data == ""
		case *FieldData, *GraphicBox, *GraphicCircle, *GraphicDiagonalLine, *GraphicEllipse, *GraphicField,
			*BarcodeMaxiCode, *BarcodeQR, *BarcodeDataMatrix, *BarcodeAztec:
			return false
		}
	}
	return false
}

// closeFormat ends the open block and keeps its label. inner are the block's
// commands between ^XA and ^XZ, and xzCharacters the characters in force at
// xzStart.
func (p *parser) closeFormat(inner []sourceCommand, xzStart, xzEnd int, xzCharacters commandCharacters) {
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

// fieldJustifyParam reads ^FO/^FT z. 1 is right; 0, 2, and empty stay unset.
func fieldJustifyParam(z string) Justification {
	if strings.TrimSpace(z) == "1" {
		return JustifyRight
	}
	return 0
}

func (p *parser) parseFieldDirection(cmd sourceCommand) {
	params := splitParams(cmd)
	orient := letterParam(params, 0, OrientationNormal)
	p.label.Add(NewFieldDirection(orient))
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
	// An empty ^FD is still a field: it uses up the ^FB, ^FR or barcode
	// command before it, which must not reach the next field.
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

// scalableFont reads a ^A command as it is written. defaultFont and
// orientation are what it takes when the command names none: ^A,30 names no
// font, and ^A0,30 no orientation. A ^A@ names a font file, and its font
// reads as '@'. A height or a width that the command does not give is 0.
func scalableFont(cmd sourceCommand, defaultFont Font, orientation Orientation) ScalableFont {
	font := defaultFont
	if len(cmd.code) > 1 {
		font = Font(cmd.code[1])
	}
	params := splitParams(cmd)
	return ScalableFont{
		Font:        font,
		Orientation: letterParam(params, 0, orientation),
		Height:      parseInt(getParam(params, 1), 0),
		Width:       parseInt(getParam(params, 2), 0),
	}
}

func (p *parser) parseScalableFont(cmd sourceCommand) {
	font := scalableFont(cmd, Font0, OrientationNormal)

	// Default sizes depend on font type
	// Bitmap fonts (A-Z) have specific default sizes
	defaultHeight := 30
	defaultWidth := 0
	if font.Font >= 'A' && font.Font <= 'Z' {
		// Bitmap font defaults (approximate Zebra standard sizes)
		switch font.Font {
		case 'A':
			defaultHeight, defaultWidth = 9, 5
		case 'B':
			defaultHeight, defaultWidth = 11, 7
		case 'C', 'D':
			// Spec says 18x10, but real Zebra output is wider (~18x20)
			// We also apply synthetic horizontal bold to thicken strokes
			defaultHeight, defaultWidth = 18, 20
		case 'E':
			defaultHeight, defaultWidth = 28, 15
		case 'F':
			defaultHeight, defaultWidth = 26, 13
		case 'G':
			defaultHeight, defaultWidth = 60, 40
		case 'H':
			defaultHeight, defaultWidth = 21, 13
		default:
			defaultHeight, defaultWidth = 18, 10
		}
	}

	// If height or width is 0, use defaults
	if font.Height == 0 {
		font.Height = defaultHeight
	}
	if font.Width == 0 {
		font.Width = defaultWidth
	}

	p.label.Add(&font)
}

func (p *parser) parseChangeFont(cmd sourceCommand) {
	params := splitParams(cmd)
	font := letterParam(params, 0, Font0)
	height := parseInt(getParam(params, 1), 30)
	width := parseInt(getParam(params, 2), 0)

	p.label.Add(NewChangeFont(font, height, width))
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

// readBarcodeFieldData takes the data of the barcode command just read: the
// next ^FD or ^FV of its field, hex-decoded when a ^FH comes before it. A
// command on the way, such as ^BY, ^FR or a comment, takes effect before the
// barcode. Another barcode or a graphic, which draws for itself, or the end
// of the field, ends the search and is left for the main loop.
func (p *parser) readBarcodeFieldData() (data string, ok bool) {
	for p.next < len(p.commands) {
		cmd := p.commands[p.next]

		switch {
		case cmd.code == "FD", cmd.code == "FV":
			p.next++
			return fieldData(cmd), true
		// The end of the field, another barcode (^BY is none) or a graphic.
		case cmd.code == "FS", cmd.code == "XA", cmd.code == "XZ",
			isFieldCommand(cmd.code) && (cmd.code[0] == 'B' || cmd.code[0] == 'G'):
			return "", false
		}
		p.next++
		p.parseCommand(cmd)
	}
	return "", false
}

func (p *parser) parseBarcodeCode128(cmd sourceCommand) {
	params := splitParams(cmd)
	orient := letterParam(params, 0, OrientationNormal)
	height := parseInt(getParam(params, 1), 0) // 0 means use ^BY height
	printInterp := letterParam(params, 2, 'Y') != 'N'
	interpAbove := letterParam(params, 3, 'N') == 'Y'
	checkDigit := letterParam(params, 4, 'N') == 'Y'
	mode := letterParam(params, 5, Code128Auto)

	// The data is the next ^FD or ^FV of the field. When another barcode or a
	// graphic comes first, the barcode has no data here, and the renderer
	// gives it the ^FD that is left in the field, if there is one.
	data, _ := p.readBarcodeFieldData()

	bc := NewBarcodeCode128(data, height).
		WithOrientation(orient).
		WithInterpretation(printInterp, interpAbove).
		WithUCCCheckDigit(checkDigit).
		WithMode(mode)

	p.label.Add(bc)
}

func (p *parser) parseBarcodeQR(cmd sourceCommand) {
	// ^BQ command for QR Code
	// Format: ^BQa,b,c where a=orientation, b=model (1-2), c=magnification (1-10)
	// Data format: ^FD[error_correction][mode],[data]^FS
	// e.g., ^FDMA,HelloWorld^FS means Medium error correction, Auto mode, data "HelloWorld"
	params := splitParams(cmd)
	orient := letterParam(params, 0, OrientationNormal)
	model := QRCodeModel(parseInt(getParam(params, 1), 2))
	magnification := parseInt(getParam(params, 2), 3)

	// Default error correction
	errorCorrection := QRCodeECMedium

	var data string
	var manualInput bool

	if fieldData, ok := p.readBarcodeFieldData(); ok {
		// Parse the QR data format: [error_correction][mode],[data]
		// e.g., "MA,HelloWorld" or "HA,https://example.com"
		if len(fieldData) >= 3 && fieldData[2] == ',' {
			// First char is error correction level
			switch fieldData[0] {
			case 'H':
				errorCorrection = QRCodeECHigh
			case 'Q':
				errorCorrection = QRCodeECQuartile
			case 'M':
				errorCorrection = QRCodeECMedium
			case 'L':
				errorCorrection = QRCodeECLow
			}
			// Second char is the data input: A is automatic, M is manual
			manualInput = fieldData[1] == 'M'
			// Data starts after the comma
			data = fieldData[3:]
		} else {
			// No prefix, use raw data
			data = fieldData
		}
	}

	bc := NewBarcodeQR(data, magnification).
		WithOrientation(orient).
		WithModel(model).
		WithErrorCorrection(errorCorrection)
	bc.ManualInput = manualInput

	p.label.Add(bc)
}

func (p *parser) parseBarcodeDataMatrix(cmd sourceCommand) {
	// ^BX command for DataMatrix barcode
	// Format: ^BXa,b,c,d,e,f,g,h where:
	// a=orientation, b=height (module size), c=quality level,
	// d=columns, e=rows, f=format ID, g=escape char, h=aspect ratio
	params := splitParams(cmd)

	orient := letterParam(params, 0, OrientationNormal)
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

	data, _ := p.readBarcodeFieldData()

	bc := NewBarcodeDataMatrix(data, height).
		WithOrientation(orient).
		WithQualityLevel(qualityLevel)
	if columns > 0 && rows > 0 {
		bc.WithSize(columns, rows)
	}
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

	orient := letterParam(params, 0, OrientationNormal)
	height := parseInt(getParam(params, 1), 50)       // Default height
	securityLevel := parseInt(getParam(params, 2), 0) // Default security 0
	dataColumns := parseInt(getParam(params, 3), 0)   // Auto
	rows := parseInt(getParam(params, 4), 0)          // Auto
	truncate := letterParam(params, 5, 'N') == 'Y'

	data, _ := p.readBarcodeFieldData()

	bc := NewBarcodePDF417(data, height).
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

	orient := letterParam(params, 0, OrientationNormal)
	magnification := parseInt(getParam(params, 1), 2)   // Default magnification 2
	ecic := letterParam(params, 2, 'N') == 'Y'          // Extended channel interpretation
	errorCorrection := parseInt(getParam(params, 3), 0) // Default auto
	menuSymbol := letterParam(params, 4, 'N') == 'Y'    // Menu symbol
	symbolCount := parseInt(getParam(params, 5), 1)     // Structured append count
	symbolID := getParam(params, 6)                     // Structured append ID

	data, _ := p.readBarcodeFieldData()

	bc := NewBarcodeAztec(data, magnification).
		WithOrientation(orient).
		WithErrorCorrection(errorCorrection)
	bc.ECICEnabled = ecic
	bc.MenuSymbol = menuSymbol
	bc.SymbolCount = symbolCount
	bc.SymbolID = symbolID

	p.label.Add(bc)
}

func (p *parser) parseMaxiCode(cmd sourceCommand) {
	// ^BD command for MaxiCode 2D barcode
	// Format: ^BDm,n,t where m=mode (2-6), n=symbol number, t=total symbols
	params := splitParams(cmd)
	mode := MaxiCodeMode(parseInt(getParam(params, 0), 2))
	symbolNumber := parseInt(getParam(params, 1), 1)
	symbolCount := parseInt(getParam(params, 2), 1)

	data, ok := p.readBarcodeFieldData()
	if !ok {
		// A MaxiCode with no field data is not added
		return
	}

	mc := NewBarcodeMaxiCode(data, mode).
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
			return
		}
		if len(data) > header.dataBytes {
			data = data[:header.dataBytes]
		}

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
		// ASCII format: ALL characters up to the next command (compression
		// count letters, ',', '!', ':', and Z64/B64 envelopes).
		if data == "" {
			return
		}

		// Handle :Z64: / :B64: envelopes (base64 [+ zlib] → expand to hex)
		if hex, ok := decompressZ64OrB64(data); ok {
			gf := NewGraphicFieldASCII(header.bytesPerRow, hex)
			if header.totalBytes > 0 {
				gf.TotalBytes = header.totalBytes
				gf.DataBytes = header.dataBytes
			}
			p.label.Add(gf)
			return
		}

		// Decompress Zebra alternative ASCII compression to plain hex
		hex := decompressGraphicFieldASCII(data, header.bytesPerRow)
		if hex == "" {
			return
		}
		gf := NewGraphicFieldASCII(header.bytesPerRow, hex)
		if header.totalBytes > 0 {
			gf.TotalBytes = header.totalBytes
			gf.DataBytes = header.dataBytes
		}
		p.label.Add(gf)
	}
}

const hexDigits = "0123456789ABCDEF"

// maxGraphicFieldBytes is the most graphic data the parser decompresses one
// ^GF field to. A few bytes of compressed data can claim any size, so the
// data is cut here. No label comes near it: a graphic that covers a 4 by 6
// inch label at 600 dpi is about 1 MB.
const maxGraphicFieldBytes = 16 << 20

// decompressZ64OrB64 expands a :Z64: or :B64: graphic-field envelope to plain hex.
// Format: :Z64:<base64>:<crc> (zlib-inflated) or :B64:<base64>:<crc> (raw).
// CRC is ignored. Returns ok=false if the data is not such an envelope.
func decompressZ64OrB64(data string) (hex string, ok bool) {
	trimmed := strings.TrimSpace(data)
	var compressed bool
	var rest string
	switch {
	case strings.HasPrefix(trimmed, ":Z64:"):
		compressed = true
		rest = trimmed[5:]
	case strings.HasPrefix(trimmed, ":B64:"):
		compressed = false
		rest = trimmed[5:]
	default:
		return "", false
	}

	// rest is <base64>:<crc> — CRC may be absent
	b64Part := rest
	if idx := strings.LastIndex(rest, ":"); idx >= 0 {
		b64Part = rest[:idx]
	}

	decoded, err := base64.StdEncoding.DecodeString(b64Part)
	if err != nil {
		// Try raw encoding without padding issues
		decoded, err = base64.RawStdEncoding.DecodeString(b64Part)
		if err != nil {
			return "", false
		}
	}

	var binary []byte
	if compressed {
		zr, err := zlib.NewReader(bytes.NewReader(decoded))
		if err != nil {
			return "", false
		}
		binary, err = io.ReadAll(io.LimitReader(zr, maxGraphicFieldBytes))
		_ = zr.Close()
		if err != nil {
			return "", false
		}
	} else {
		binary = decoded
	}

	var sb strings.Builder
	sb.Grow(len(binary) * 2)
	for _, b := range binary {
		sb.WriteByte(hexDigits[b>>4])
		sb.WriteByte(hexDigits[b&0x0F])
	}
	return sb.String(), true
}

// decompressGraphicFieldASCII expands Zebra's alternative data-compression scheme
// used in ^GFA fields into plain hex nibbles. Plain hex input (no compression chars)
// is returned byte-identical (aside from ignored whitespace).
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
	out.Grow(min(len(data)*2, maxLen))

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
		need := rowLen - len(row)
		if need <= 0 {
			need = rowLen
			row = row[:0]
		}
		for i := 0; i < need; i++ {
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
			count += int(ch - 'F')
		case ch >= 'g' && ch <= 'z':
			count += 20 * int(ch-'f')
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
