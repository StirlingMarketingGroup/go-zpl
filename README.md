# go-zpl

[![Go Reference](https://pkg.go.dev/badge/github.com/StirlingMarketingGroup/go-zpl.svg)](https://pkg.go.dev/github.com/StirlingMarketingGroup/go-zpl)
[![CI](https://github.com/StirlingMarketingGroup/go-zpl/actions/workflows/ci.yml/badge.svg?branch=master)](https://github.com/StirlingMarketingGroup/go-zpl/actions/workflows/ci.yml?query=branch%3Amaster)
[![Coverage](https://codecov.io/gh/StirlingMarketingGroup/go-zpl/branch/master/graph/badge.svg)](https://codecov.io/gh/StirlingMarketingGroup/go-zpl)
[![License: MIT](https://img.shields.io/github/license/StirlingMarketingGroup/go-zpl)](LICENSE)
[![Release](https://img.shields.io/github/v/release/StirlingMarketingGroup/go-zpl)](https://github.com/StirlingMarketingGroup/go-zpl/releases/latest)

A native Go library for generating, parsing, and rendering ZPL (Zebra Programming Language) commands for thermal label printers.

![Example UPS Label](testdata/visual/ups_import_control/baseline.png)

## Privacy

Everything runs locally - there are no servers or external API calls. The library runs in your application, the CLI processes files on your machine, and the [web demo](https://stirlingmarketinggroup.github.io/go-zpl/) uses WebAssembly to render entirely in-browser.

## Features

- Native ZPL generation without external dependencies
- No reliance on web services (Labelary, etc.)
- Builder pattern for constructing labels
- Implements standard Go interfaces (`fmt.Stringer`, `io.WriterTo`, `encoding.TextMarshaler`)
- Support for common ZPL elements:
  - Text fields with fonts and positioning
  - Barcodes (Code 128, Code 39, QR codes, DataMatrix, PDF417, Aztec, MaxiCode, EAN-13, UPC-A, etc.)
  - Graphics (boxes, circles, ellipses, diagonal lines)
  - Field blocks and text formatting
- **ZPL parsing** - Parse existing ZPL strings into Label objects
- **Multi-page labels** - Parse and render ZPL with multiple labels (e.g., USPS APO continuation sheets)
- **Local rendering** - Render labels to PNG or JPEG images without external services. [Supported Commands](#supported-commands) lists what the renderer does not draw yet.

## Installation

### Library

```bash
go get github.com/StirlingMarketingGroup/go-zpl
```

The full API, with runnable examples, is on pkg.go.dev:

- [`zpl`](https://pkg.go.dev/github.com/StirlingMarketingGroup/go-zpl) builds, parses and edits labels.
- [`render`](https://pkg.go.dev/github.com/StirlingMarketingGroup/go-zpl/render) draws a label as an image.

### CLI Tool

```bash
go install github.com/StirlingMarketingGroup/go-zpl/cmd/zplrender@latest
```

Every flag is in the [`zplrender` reference](https://pkg.go.dev/github.com/StirlingMarketingGroup/go-zpl/cmd/zplrender).

### Rust

[![crates.io](https://img.shields.io/crates/v/zpl-rs)](https://crates.io/crates/zpl-rs)

```toml
[dependencies]
zpl-rs = "0.1"
```

```rust
let png_bytes = zpl_rs::render("^XA^FO50,50^A0N,30,30^FDHello!^FS^XZ")?;
```

`render` gives a PNG of the first label. For ZPL with several labels, `zpl_rs::render_all` gives one PNG for each.

### C/C++/Other Languages

Pre-built shared libraries (`libzpl`) are available for FFI integration. See [releases](https://github.com/StirlingMarketingGroup/go-zpl/releases) for downloads and [`cmd/libzpl`](cmd/libzpl/) for documentation.

## CLI Usage

```bash
# Convert ZPL file to PNG
zplrender label.zpl

# Specify output filename
zplrender -o output.png label.zpl

# ZPL with several labels: one image for each label (batch-1.png, batch-2.png, ...)
# The numbers are padded to one width: ten labels give batch-01.png to batch-10.png
zplrender batch.zpl

# Render at 300 DPI
zplrender -dpi 300 label.zpl

# Output as JPEG
zplrender -format jpeg label.zpl

# Read from stdin
cat label.zpl | zplrender -o output.png

# Show all options
zplrender -help
```

## Quick Start

```go
package main

import (
    "fmt"

    "github.com/StirlingMarketingGroup/go-zpl"
)

func main() {
    label := zpl.NewLabel().
        SetDPI(zpl.DPI203).
        SetSize(4, 6, zpl.UnitInches).
        TextField(50, 50, zpl.Font0, 30, 30, "Hello, World!").
        Code128(50, 150, "123456789", 100).
        QRCode(50, 300, "https://example.com", 5)

    fmt.Println(label)
}
```

Output:
```
^XA
^PW812
^LL1218
^FO50,50
^A0N,30,30
^FDHello, World!^FS
^FO50,150
^BCN,100,Y,N,N,N^FD123456789^FS
^FO50,300
^BQN,2,5^FDMA,https://example.com^FS
^XZ
```

## API Overview

### Creating Labels

```go
// Create a new label with builder pattern
label := zpl.NewLabel().
    SetDPI(zpl.DPI203).           // Set printer DPI (203, 300, or 600)
    SetSize(4, 6, zpl.UnitInches) // Set label size
```

### Adding Text

```go
// Simple text field
label.TextField(x, y, zpl.Font0, height, width, "Your text")

// Text block with wrapping
label.TextBlock(x, y, zpl.Font0, height, width, blockWidth, maxLines, zpl.JustifyCenter, "Long text...")

// Using unit conversion
label.TextFieldAt(0.5, 0.5, zpl.UnitInches, zpl.Font0, 30, 30, "Text")
```

### Adding Barcodes

```go
// Code 128
label.Code128(x, y, "data", height)

// Code 39
label.Code39(x, y, "DATA", height)

// QR Code
label.QRCode(x, y, "data", magnification)

// DataMatrix
label.DataMatrix(x, y, "data", moduleSize)

// PDF417
label.PDF417(x, y, "data", height)

// EAN-13
label.EAN13(x, y, "5901234123457", height)

// UPC-A
label.UPCA(x, y, "012345678905", height)
```

### Adding Graphics

```go
// Box/Rectangle
label.Box(x, y, width, height, thickness)

// Filled box
label.FilledBox(x, y, width, height)

// Horizontal line
label.HorizontalLine(x, y, length, thickness)

// Vertical line
label.VerticalLine(x, y, length, thickness)

// Circle
label.Circle(x, y, diameter, thickness)
```

### Low-Level API

For more control, use the command objects directly:

```go
label.Add(zpl.NewFieldOrigin(100, 200)).
    Add(zpl.NewScalableFont(zpl.FontE, 50, 40).WithOrientation(zpl.OrientationRotated90)).
    Add(zpl.NewFieldData("Rotated Text"))
```

### Output

```go
// Get ZPL as string
zplString := label.String()

// Get ZPL as bytes
zplBytes := label.Bytes()

// Write to io.Writer
label.WriteTo(writer)

// Marshal as text
text, err := label.MarshalText()
```

### Parsing ZPL

```go
import "github.com/StirlingMarketingGroup/go-zpl"

zplString := `^XA
^FO50,50^A0N,30,30^FDHello World^FS
^FO50,100^BQN,2,5^FDMA,https://example.com^FS
^XZ`

label, err := zpl.Parse(zplString)
if err != nil {
    log.Fatal(err)
}

// Work with the parsed label. A parsed label writes its source back.
fmt.Printf("Label has %d commands\n", len(label.Commands()))
// Each field says what it is, where it is, and what font its text is in.
for _, field := range label.Fields() {
    if field.Kind == zpl.FieldText && field.HasOrigin {
        fmt.Println(field.X, field.Y, field.Font.Height, field.Data)
    }
}
if err := label.SetFieldData(0, "New name"); err != nil {
    log.Fatal(err)
}

// After Add, SetSize, or a change to a command value alters the
// label, ZPL generates its text from the commands.

// For multi-page ZPL (multiple ^XA...^XZ blocks), use ParseAll:
labels, err := zpl.ParseAll(multiPageZPL)
if err != nil {
    log.Fatal(err)
}
fmt.Printf("Parsed %d labels\n", len(labels))
```

### Rendering to Images

```go
import (
    "os"
    "github.com/StirlingMarketingGroup/go-zpl"
    "github.com/StirlingMarketingGroup/go-zpl/render"
)

// Create or parse a label
label := zpl.NewLabel().
    SetDPI(zpl.DPI203).
    SetSize(4, 6, zpl.UnitInches).
    TextField(50, 50, zpl.Font0, 30, 30, "Hello, World!").
    QRCode(50, 100, "https://example.com", 5)

// Create a renderer
renderer := render.New(zpl.DPI203).WithSize(812, 1218)

// Render to PNG file
f, _ := os.Create("label.png")
defer f.Close()
renderer.RenderPNG(label, f)
```

A render draws a label of up to 100,000,000 dots (its width times its height) and returns an error for a larger one. If you render ZPL that you did not write, read [Label Size](https://pkg.go.dev/github.com/StirlingMarketingGroup/go-zpl/render#hdr-Label_Size) in the `render` docs.

## Supported Commands

The renderer does not draw every command below yet. The known gaps:

- Code 39, EAN-13, UPC-A and Interleaved 2 of 5 barcodes, and graphic symbols (`^GS`), are not drawn. The render shows their data as plain text ([#44](https://github.com/StirlingMarketingGroup/go-zpl/issues/44), [#45](https://github.com/StirlingMarketingGroup/go-zpl/issues/45), [#46](https://github.com/StirlingMarketingGroup/go-zpl/issues/46), [#47](https://github.com/StirlingMarketingGroup/go-zpl/issues/47)).
- Code 128 modes U and D are drawn as mode N ([#68](https://github.com/StirlingMarketingGroup/go-zpl/issues/68)).
- A Code 128's interpretation line is sized by the bar height, not by the module width, and a `^A` before the `^BC` does not change its font ([#121](https://github.com/StirlingMarketingGroup/go-zpl/issues/121)).
- Reversed text (`^FR`) is drawn white. A Zebra inverts what is under it, so it prints black on white paper ([#131](https://github.com/StirlingMarketingGroup/go-zpl/issues/131)).
- A QR code at a `^FT` is drawn with its last row on the point's row. A Zebra printed one 6.2 dots higher ([#122](https://github.com/StirlingMarketingGroup/go-zpl/issues/122)).
- A Zebra picks a QR code's mask by a rule not yet known. The renderer picks the mask that scores lowest by the first two penalty rules of ISO/IEC 18004. Scored on what a Zebra printed, that rule gives the printed mask for 34 of the 55 QR codes we scanned. A code with another mask reads back the same, but its modules differ from the print ([#128](https://github.com/StirlingMarketingGroup/go-zpl/issues/128)).
- A QR code with two switches and no data (`^FDAB`), or with ASCII in a Kanji part, is not drawn. A Zebra prints one for each: for the first it reads past the field data, and no reader decodes the second. These are printer firmware faults, not rules to copy ([#128](https://github.com/StirlingMarketingGroup/go-zpl/issues/128)).
- A compressed binary graphic (`^GFC`) is not drawn: Zebra has not published its compression ([#86](https://github.com/StirlingMarketingGroup/go-zpl/issues/86)). Neither is a graphic recalled with `^XG` or `^IM` ([#48](https://github.com/StirlingMarketingGroup/go-zpl/issues/48)).
- A `:B64:` or `:Z64:` graphic is drawn whatever its CRC, and a `^GF` that leaves a count or its bytes per row out is drawn. Zebra's guide says a printer drops a graphic whose CRC does not match, and ignores a `^GF` that leaves one of the three out ([#103](https://github.com/StirlingMarketingGroup/go-zpl/issues/103)).
- A circle (`^GC`) and an ellipse (`^GE`) are drawn up to 9 dots off a Zebra print near their top and bottom, and a filled ellipse has a white line across its middle ([#124](https://github.com/StirlingMarketingGroup/go-zpl/issues/124)).
- Only font 0 is drawn with shapes traced from Zebra prints. Fonts A to E are drawn with stand-in typefaces, and every other font with font 0's typeface ([#49](https://github.com/StirlingMarketingGroup/go-zpl/issues/49)).
- A `^A@`, which names a font file, is not read: its text is drawn in the font in force ([#90](https://github.com/StirlingMarketingGroup/go-zpl/issues/90)).
- Some parameters change nothing, such as the corner rounding of a box (`^GB`) and the hanging indent of a field block (`^FB`). [#71](https://github.com/StirlingMarketingGroup/go-zpl/issues/71) lists them.
- The label home (`^LH`) does not move a field that has no `^FO` and no `^FT` ([#69](https://github.com/StirlingMarketingGroup/go-zpl/issues/69)).
- A `^FT` that leaves a coordinate out is drawn with that coordinate at 0, not after the field before it ([#88](https://github.com/StirlingMarketingGroup/go-zpl/issues/88)).
- `^MU` is not read: a label written in inches or millimetres is drawn as if its numbers were dots ([#91](https://github.com/StirlingMarketingGroup/go-zpl/issues/91)).
- Text is read as code page 850 under `^CI0` to `^CI13`, as Windows-1252 under `^CI27` and as UTF-8 under every other set. The replaced characters of sets 0 to 12, the other code pages, and a `^CI` set before the label are not read ([#79](https://github.com/StirlingMarketingGroup/go-zpl/issues/79)).
- `^POI` does not turn the image: the label is drawn the right way up.

### Label Control
- `^XA` / `^XZ` - Start/end format (STX and ETX, hex 02 and 03, read as them when parsing)
- `^CC` / `~CC`, `^CT` / `~CT` - Change the caret and the tilde, the characters a command starts with (read when parsing; a built label always writes `^` and `~`)
- `^CD` / `~CD` - Change the delimiter, the character that separates a command's parameters (read when parsing; a built label always writes `,`)
- `^PW` - Print width
- `^LL` - Label length
- `^LH` - Label home
- `^PO` - Print orientation
- `^PQ` - Print quantity

### Text & Fonts
- `^A` - Scalable/bitmapped fonts
- `^CF` - Change default font
- `^CI` - Character set (`Field.CharacterSet` is the set in force where a parsed field ends, and `CharacterSetEncoding` turns its data into text and text into data)
- `^FB` - Field block (text wrapping)
- `^TB` - Text block (wraps to a width and height in dots)
- `^FO` - Field origin
- `^FT` - Field typeset
- `^FD` / `^FS` - Field data / separator (SI, hex 0F, reads as `^FS` when parsing)
- `^FH` - Hex escapes in field data (read when parsing; a built label writes them for a `^`, a `~` and a control character in its data)
- `^FV` - Variable field data (read when parsing)
- `^FR` - Field reverse
- `^FW` - Field direction (the default rotation and justification)
- `^FX` - Comment
- `^RF` - RFID (the data of its field draws nothing, and no barcode in the field takes it)

### Barcodes
- `^BC` - Code 128
- `^B3` - Code 39
- `^BQ` - QR Code
- `^BX` - DataMatrix
- `^B7` - PDF417
- `^BO` - Aztec
- `^BD` - MaxiCode
- `^BE` - EAN-13
- `^BU` - UPC-A
- `^B2` - Interleaved 2 of 5
- `^BK` - ANSI Codabar
- `^BY` - Barcode defaults

### Graphics
- `^GB` - Graphic box
- `^GC` - Graphic circle
- `^GD` - Graphic diagonal line
- `^GE` - Graphic ellipse
- `^GF` - Graphic field (bitmap images)
- `^GS` - Graphic symbol

## License

[MIT](LICENSE)
