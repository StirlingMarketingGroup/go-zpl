// Package zpl builds, parses and edits ZPL (Zebra Programming Language)
// labels for thermal printers.
//
// Everything runs in your program: the package calls no web service. It is a
// local replacement for services like Labelary, and a render that differs
// from what a Zebra printer prints is a bug.
//
// # Basic Usage
//
// [NewLabel] starts an empty label. Each builder method returns the label,
// so calls chain:
//
//	label := zpl.NewLabel().
//		SetDPI(zpl.DPI203).
//		SetSize(4, 6, zpl.UnitInches).
//		TextField(50, 50, zpl.Font0, 30, 30, "Hello, World!").
//		Code128(50, 150, "123456789", 100)
//
//	fmt.Println(label)
//
// # Parsing
//
// [Parse] reads the first label in a ZPL string. [ParseAll] reads every
// label, for ZPL that holds several, such as a USPS APO label with its
// continuation sheets. Both pass over a ^XA...^XZ block that holds nothing
// this package draws, such as a setup-only block. A last block needs no ^XZ:
//
//	label, err := zpl.Parse(onePage)
//	labels, err := zpl.ParseAll(multiPage)
//	fmt.Println(len(labels))
//
// A parsed label writes its source back: [Label.ZPL] returns the text it was
// parsed from, with the commands the parser does not model and every line
// break. [Label.Fields] lists its fields, and [Label.SetFieldData],
// [Label.DeleteField] and [Label.InsertField] change one field and leave
// every other byte as it is:
//
//	for i, field := range label.Fields() {
//		fmt.Println(i, field.Data)
//	}
//	if err := label.SetFieldData(0, "new text"); err != nil {
//		return err
//	}
//
// This holds for as long as the label's commands generate what they
// generated when it was parsed. When a builder method ([Label.Add],
// [Label.SetSize], and the rest) or a change to a command value makes them
// generate something else, [Label.ZPL] writes what the commands generate,
// the edit methods return an error, and [Label.Fields] returns nil. What the
// commands generate holds the commands the parser reads, and each field
// command it makes no command of its own from, such as ^B3, ^FN or a ^BQ with
// no ^FD, as a [RawCommand]. Another command it does not read, such as ^MD,
// is left out.
//
// A [Field] says what it is and where it is. [Field.Kind] is text, a
// graphic, a barcode, RFID data or none of them, whether or not the parser
// models the field's commands. [Field.Pos] and [Field.End] are its place in
// the label's text. [Field.X] and [Field.Y] are its place on the label when
// [Field.HasOrigin] is true: a field with no ^FO and no ^FT does not say
// where it is. [Field.Justification] is the side of the field that its ^FO
// or ^FT places: the command's own z, or the last ^FW's. [Field.Font] is the
// font its text is drawn in: its own ^A, or the ^CF and the ^FW in force. So
// a caller can find the text fields of one column, change them with
// [Label.SetFieldData], and check that every barcode and graphic is still as
// it was.
//
// The data of a text field is bytes in the character set that the label's
// ^CI selects. [Field.CharacterSet] is the set in force where a field ends,
// and [CharacterSetEncoding] gives the encoding that turns the data into
// text and text into data. Its encoder returns an error for a character the set
// has no byte for. The data of a barcode field is what the barcode takes:
// the renderer does not convert it.
//
//	textEncoding, err := zpl.CharacterSetEncoding(field.CharacterSet)
//	if err != nil {
//		return err // the package has no encoding for the set
//	}
//	text, err := textEncoding.NewDecoder().String(field.Data)
//	data, err := textEncoding.NewEncoder().String("Zoë")
//
// # Rendering
//
// The [github.com/StirlingMarketingGroup/go-zpl/render] package draws a
// [Label] as an image:
//
//	err := render.New(zpl.DPI203).RenderPNG(label, w)
//
// Its overview lists the known gaps: what it does not draw yet.
//
// # Units and DPI
//
// [Label.SetDPI] sets the printer resolution that unit conversion uses: 203,
// 300 or 600 dots per inch. Call it first: [Label.SetSize], [Label.SetHome]
// and the At helpers ([Label.TextFieldAt], [Label.Code128At],
// [Label.QRCodeAt], [Label.BoxAt]) convert to dots with [ToDots] when they
// are called. The At helpers convert x and y, and BoxAt also converts the
// width and the height. Font sizes, barcode heights and line thickness are
// always in dots. [Label.SetSizeDots] and the helpers without At take
// positions and sizes in dots:
//
//	label.SetDPI(zpl.DPI203).SetSize(4, 6, zpl.UnitInches)
//	label.TextFieldAt(0.5, 0.5, zpl.UnitInches, zpl.Font0, 30, 30, "Text")
//	dots := zpl.ToDots(1, zpl.UnitInches, zpl.DPI203) // 203
//
// # Images
//
// [ImageConverter] turns an [image.Image] into a ^GF graphic field. Set the
// threshold, the dithering and the inversion, then add the result to a
// label:
//
//	gf := zpl.NewImageConverter().WithThreshold(128).Convert(img)
//	label.Add(gf)
//
// [GraphicField.Bitmap] returns the dots a graphic holds, whatever form its
// data is in.
//
// # Low-Level Commands
//
// [Label.Add] and [Label.AddAll] append commands built by constructors such
// as [NewFieldOrigin], [NewScalableFont], and [NewFieldData].
// [Label.Commands] returns the commands of a built or parsed label, in a new
// slice:
//
//	label.Add(zpl.NewFieldOrigin(100, 200)).
//		Add(zpl.NewScalableFont(zpl.FontE, 50, 40).WithOrientation(zpl.OrientationRotated90)).
//		Add(zpl.NewFieldData("Rotated Text"))
//	cmds := label.Commands()
//
// Each command that draws writes the ^FS that ends its field: field data, a
// barcode, a box, a circle, a diagonal line, an ellipse, a symbol and a
// graphic. Give each one its own [NewFieldOrigin] or [NewFieldTypeset]: a
// field with neither prints at 0,0.
// A [FieldGroup] is one field of several commands, written with one ^FS: use
// one for a field whose own commands, such as a ^A or a ^FR, come after the
// command that draws it. A graphic ends its field where it stands, so put a
// [GraphicField] last in its group.
//
// # Command-Line Tools
//
//	go install github.com/StirlingMarketingGroup/go-zpl/cmd/zplrender@latest
//
// zplrender renders ZPL files to PNG or JPEG, one image for each label.
// zplprint sends ZPL to a USB Zebra printer on macOS. libzpl builds a C
// shared library for FFI.
//
// # Security
//
// Text from a user cannot add a command to a built label when it goes in
// field data or in a comment. [FieldData] and the barcode commands write a ^,
// a ~ and a control character in their data as ^FH hex escapes, and a
// [Comment] writes a space for a ^, a ~, an STX, an ETX and an SI:
//
//	label.TextField(x, y, zpl.Font0, 30, 30, userInput)
//
// In a parsed label, [Label.InsertField] writes the field data of its
// commands the same way. [Label.SetFieldData] writes the escapes only in a
// field that has a ^FH. In a field with none it returns an error for the
// caret, STX, ETX and SI, and writes a ~ and any other control character as
// they are. For text from a user, write a ^FH before the ^FD of the field in
// the ZPL. Or put a new field in its place: insert it with
// [Label.InsertField], and when that succeeds, delete the old one with
// [Label.DeleteField].
//
// A command writes its other values as they are given, such as the font of a
// [ScalableFont] and the data of a [GraphicField]. Do not put text from a
// user there.
//
// ZPL also sets the size of its label, with ^PW and ^LL, and a render makes
// an image of that size. The render package returns an error for an image of
// more than render.MaxDots dots (its width times its height) and does not
// make it. A render takes 4 bytes for each dot, and a PNG one more: about
// 500 MB for the largest image. A program that renders ZPL it did not write
// can hold a render to less: set both the width and the height with the
// renderer's WithSize, which the ZPL cannot change.
//
// Such a program should also limit how much ZPL it takes, and how many of
// its labels it renders at once: the renderer's RenderAll holds one image
// for each label. And a field can ask for a font or a barcode far larger
// than its label. The size limit does not cover a field: see Label Size in
// the render package's overview.
//
// # Thread Safety
//
// A [Label] is not safe for concurrent use while it is built or edited: give
// each goroutine its own label, or guard the label with a lock. Rendering is
// safe from several goroutines at once: a render reads its label and writes
// each of its commands, and every command of this package can be written by
// several goroutines at once. A command of the caller's own must be too: see
// [Label]. A render.Renderer is safe for concurrent use once it is
// configured.
package zpl
