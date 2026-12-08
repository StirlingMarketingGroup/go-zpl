// Package zpl provides a native Go library for generating and parsing ZPL
// (Zebra Programming Language) labels for thermal printers.
//
// This is a production-grade, local replacement for services like Labelary.
// Rendering differences from real printers are bugs, not features.
//
// # Basic Usage
//
// Create a label using the fluent builder API:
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
// Parse reads one label. ParseAll returns one Label per printable ^XA...^XZ
// block — setup-only blocks are skipped and a final block missing its ^XZ is
// kept — which is how multi-page ZPL such as USPS APO continuation sheets is
// handled:
//
//	label, err := zpl.Parse(onePage)
//	labels, err := zpl.ParseAll(multiPage)
//	fmt.Println(len(labels))
//
// A parsed label writes its source back: ZPL returns the text it was parsed
// from, with the commands the parser does not model and every line break.
// Fields lists its fields, and SetFieldData, DeleteField and InsertField
// change one field and leave every other byte as it is:
//
//	for i, field := range label.Fields() {
//		fmt.Println(i, field.Data)
//	}
//	if err := label.SetFieldData(0, "new text"); err != nil {
//		return err
//	}
//
// This holds for as long as the label's commands generate the text they
// generated when it was parsed. After a builder method (Add, SetSize, and the
// rest) or a change to a command value alters that text, ZPL generates it
// from the commands and the edit methods refuse the label.
//
// # Rendering
//
// The [github.com/StirlingMarketingGroup/go-zpl/render] package turns a Label
// into an image:
//
//	err := render.New(zpl.DPI203).RenderPNG(label, w)
//
// # Units and DPI
//
// SetDPI selects the printer resolution used by unit conversion (203, 300, or
// 600). SetSize takes physical units; SetSizeDots takes raw dots. The *At
// helpers (TextFieldAt, Code128At, QRCodeAt, BoxAt) convert positions with
// ToDots:
//
//	label.SetDPI(zpl.DPI203).SetSize(4, 6, zpl.UnitInches)
//	label.TextFieldAt(0.5, 0.5, zpl.UnitInches, zpl.Font0, 30, 30, "Text")
//	dots := zpl.ToDots(1, zpl.UnitInches, zpl.DPI203) // 203
//
// # Images
//
// ImageConverter turns an image.Image into a ^GF graphic field. Configure
// threshold, dithering, and invert, then Add the result to a label:
//
//	gf := zpl.NewImageConverter().WithThreshold(128).Convert(img)
//	label.Add(gf)
//
// # Low-Level Commands
//
// Add and AddAll append commands built by constructors such as NewFieldOrigin,
// NewScalableFont, and NewFieldData. Commands returns a copy of a parsed or
// built label's command list:
//
//	label.Add(zpl.NewFieldOrigin(100, 200)).
//		Add(zpl.NewScalableFont(zpl.FontE, 50, 40).WithOrientation(zpl.OrientationRotated90)).
//		Add(zpl.NewFieldData("Rotated Text"))
//	cmds := label.Commands()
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
// When using untrusted input (e.g., user-provided text), use EscapeFieldData
// to prevent ZPL injection:
//
//	label.TextField(x, y, zpl.Font0, 30, 30, zpl.EscapeFieldData(userInput))
//
// # Thread Safety
//
// A Label is not safe for concurrent use while it is built or edited: give
// each goroutine its own label, or guard the label with a lock. Rendering is
// safe from several goroutines at once: a render only reads its label, and a
// render.Renderer is safe for concurrent use once it is configured.
package zpl
