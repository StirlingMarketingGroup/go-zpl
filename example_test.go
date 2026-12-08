package zpl_test

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"

	zpl "github.com/StirlingMarketingGroup/go-zpl"
)

// ExampleNewLabel builds a 4×6 inch label with text, Code 128, and a QR code.
func ExampleNewLabel() {
	label := zpl.NewLabel().
		SetDPI(zpl.DPI203).
		SetSize(4, 6, zpl.UnitInches).
		TextField(50, 50, zpl.Font0, 30, 30, "Hello, World!").
		Code128(50, 150, "123456789", 100).
		QRCode(50, 300, "https://example.com", 5)
	fmt.Println(label)
	// Output:
	// ^XA
	// ^PW812
	// ^LL1218
	// ^FO50,50
	// ^A0N,30,30
	// ^FDHello, World!^FS
	// ^FO50,150
	// ^BCN,100,Y,N,N,N^FD123456789^FS
	// ^FO50,300
	// ^BQN,2,5^FDMA,https://example.com^FS
	// ^XZ
}

// ExampleLabel_TextBlock wraps text in a centered field block.
func ExampleLabel_TextBlock() {
	label := zpl.NewLabel().
		TextBlock(50, 50, zpl.Font0, 30, 30, 300, 3, zpl.JustifyCenter, "This text wraps and is centered.")
	fmt.Println(label)
	// Output:
	// ^XA
	// ^FO50,50
	// ^A0N,30,30
	// ^FB300,3,0,C,0
	// ^FDThis text wraps and is centered.^FS
	// ^XZ
}

// ExampleLabel_TextFieldAt converts inch positions to printer dots.
func ExampleLabel_TextFieldAt() {
	label := zpl.NewLabel().
		SetDPI(zpl.DPI203).
		TextFieldAt(0.5, 0.5, zpl.UnitInches, zpl.Font0, 30, 30, "Text")
	fmt.Println(label)
	// Output:
	// ^XA
	// ^FO101,101
	// ^A0N,30,30
	// ^FDText^FS
	// ^XZ
}

// ExampleToDots converts inches and millimeters to dots at a given DPI.
func ExampleToDots() {
	fmt.Println(zpl.ToDots(1, zpl.UnitInches, zpl.DPI203))
	fmt.Println(zpl.ToDots(25.4, zpl.UnitMillimeters, zpl.DPI300))
	// Output:
	// 203
	// 300
}

// ExampleLabel_Add uses command constructors for rotated text.
func ExampleLabel_Add() {
	label := zpl.NewLabel().
		Add(zpl.NewFieldOrigin(100, 200)).
		Add(zpl.NewScalableFont(zpl.FontE, 50, 40).WithOrientation(zpl.OrientationRotated90)).
		Add(zpl.NewFieldData("Rotated Text"))
	fmt.Println(label)
	// Output:
	// ^XA
	// ^FO100,200
	// ^AER,50,40
	// ^FDRotated Text^FS
	// ^XZ
}

// ExampleLabel_Box draws a box and a line across it. Each shape is a field
// of its own.
func ExampleLabel_Box() {
	label := zpl.NewLabel().
		Box(10, 10, 380, 280, 2).
		HorizontalLine(10, 150, 380, 2)
	fmt.Println(label)
	// Output:
	// ^XA
	// ^FO10,10
	// ^GB380,280,2,B,0^FS
	// ^FO10,150
	// ^GB380,2,2,B,0^FS
	// ^XZ
}

// ExampleLabel_SetFieldData lists fields and replaces one field's data.
func ExampleLabel_SetFieldData() {
	src := "^XA^FO50,50^A0N,30,30^FDHello^FS^XZ"
	label, err := zpl.Parse(src)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(label.Fields()[0].Data)
	if err := label.SetFieldData(0, "World"); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(label.ZPL())
	// Output:
	// Hello
	// ^XA^FO50,50^A0N,30,30^FDWorld^FS^XZ
}

// ExampleLabel_Fields lists the fields of a parsed label: what each one is,
// and for a text field where it is and how its text is drawn.
func ExampleLabel_Fields() {
	src := `^XA
^CF0,40
^FO20,20^GB760,3,3^FS
^FO50,50^FDWidget^FS
^FT50,140^A0R,30,30^FDTurned^FS
^FO50,200^BCN,80^FD12345^FS
^XZ`
	label, err := zpl.Parse(src)
	if err != nil {
		fmt.Println(err)
		return
	}
	fields := label.Fields()
	for i := range fields {
		field := &fields[i]
		if field.Kind != zpl.FieldText {
			fmt.Printf("%d %s\n", i, field.Kind)
			continue
		}
		// Each text field here has a ^FO or a ^FT, so its HasOrigin is true,
		// and X and Y say where it is.
		fmt.Printf("%d %s %q at %d,%d, %d dots high, orientation %c\n", i, field.Kind, field.Data, field.X, field.Y, field.Font.Height, field.Font.Orientation)
	}
	// Output:
	// 0 graphic
	// 1 text "Widget" at 50,50, 40 dots high, orientation N
	// 2 text "Turned" at 50,140, 30 dots high, orientation R
	// 3 barcode
}

// ExampleLabel_InsertField adds a text field after the last field of a parsed
// label. InsertField writes no line break after the field, so ^XZ follows it
// on the same line.
func ExampleLabel_InsertField() {
	label, err := zpl.Parse("^XA\n^FO50,50^A0N,30,30^FDFirst^FS\n^XZ")
	if err != nil {
		fmt.Println(err)
		return
	}
	err = label.InsertField(1,
		zpl.NewFieldOrigin(50, 100),
		zpl.NewScalableFont(zpl.Font0, 30, 30),
		zpl.NewFieldData("Second"))
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(label.ZPL())
	// Output:
	// ^XA
	// ^FO50,50^A0N,30,30^FDFirst^FS
	// ^FO50,100^A0N,30,30^FDSecond^FS^XZ
}

// ExampleLabel_DeleteField removes one field and leaves the rest of the label as it was.
func ExampleLabel_DeleteField() {
	label, err := zpl.Parse("^XA\n^FO50,50^A0N,30,30^FDKeep^FS\n^FO50,100^A0N,30,30^FDRemove^FS\n^XZ")
	if err != nil {
		fmt.Println(err)
		return
	}
	if err := label.DeleteField(1); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(label.ZPL())
	// Output:
	// ^XA
	// ^FO50,50^A0N,30,30^FDKeep^FS
	// ^XZ
}

// ExampleParse parses a ZPL string into a Label.
func ExampleParse() {
	src := `^XA
^FO50,50^A0N,30,30^FDHello World^FS
^FO50,100^BQN,2,5^FDMA,https://example.com^FS
^XZ`
	label, err := zpl.Parse(src)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(len(label.Commands()))
	// Output:
	// 5
}

// ExampleParseAll parses multi-page ZPL into one Label per printable block.
func ExampleParseAll() {
	src := "^XA^FO0,0^FDPage 1^FS^XZ\n^XA^FO0,0^FDPage 2^FS^XZ"
	labels, err := zpl.ParseAll(src)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(len(labels))
	// Output:
	// 2
}

// ExampleNewFieldData shows that text in field data cannot start a command.
func ExampleNewFieldData() {
	fmt.Println(zpl.NewFieldData("50% off ^FS~HS").ZPL())
	// Output:
	// ^FH^FD50% off _5EFS_7EHS^FS
}

// ExampleCharacterSetEncoding reads the text of a field under the ^CI set in
// force, and writes new text into the field.
func ExampleCharacterSetEncoding() {
	label, err := zpl.Parse("^XA^CI27^FO20,20^A0N,30^FDCaf\xe9^FS^XZ")
	if err != nil {
		fmt.Println(err)
		return
	}
	field := label.Fields()[0]
	textEncoding, err := zpl.CharacterSetEncoding(field.CharacterSet)
	if err != nil {
		fmt.Println(err)
		return
	}

	text, err := textEncoding.NewDecoder().String(field.Data)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(text)

	data, err := textEncoding.NewEncoder().String("Zoë")
	if err != nil {
		fmt.Println(err)
		return
	}
	if err := label.SetFieldData(0, data); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Printf("%q\n", label.ZPL())

	// Set 27, Windows-1252, has no byte for Ł.
	if _, err := textEncoding.NewEncoder().String("Łódź"); err != nil {
		fmt.Printf("set %d cannot hold Łódź\n", field.CharacterSet)
	}
	// Output:
	// Café
	// "^XA^CI27^FO20,20^A0N,30^FDZo\xeb^FS^XZ"
	// set 27 cannot hold Łódź
}

// ExampleImageConverter converts an 8×8 image into a ^GF graphic field.
func ExampleImageConverter() {
	img := image.NewGray(image.Rect(0, 0, 8, 8))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(0, 0, 4, 4), image.Black, image.Point{}, draw.Src)
	gf := zpl.NewImageConverter().WithThreshold(128).Convert(img)
	label := zpl.NewLabel().Add(gf)
	fmt.Println(label)
	// Output:
	// ^XA
	// ^GFA,8,8,1,F0F0F0F000000000^FS
	// ^XZ
}

// ExampleLabel_WriteTo writes ZPL to an io.Writer.
func ExampleLabel_WriteTo() {
	label := zpl.NewLabel().TextField(10, 10, zpl.Font0, 20, 20, "Hi")
	var buf bytes.Buffer
	n, err := label.WriteTo(&buf)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(n)
	fmt.Print(buf.String())
	// Output:
	// 37
	// ^XA
	// ^FO10,10
	// ^A0N,20,20
	// ^FDHi^FS
	// ^XZ
}
