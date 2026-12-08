# Test Data

This directory contains real-world ZPL label samples for testing parsing and rendering accuracy.

## Directory Structure

- `visual/` - one folder per label of the visual regression tests: `label.zpl`, `baseline.png`, our own render, and `scan.png`, a Zebra print of the label, where one is kept
- `scans/` - scans of printed font charts, and the glyphs cut from them

## Files

### visual/ups_import_control/label.zpl

A UPS Expedited import control shipping label. Original sourced from a real shipment, with all personal information (names, addresses, phone numbers, tracking numbers) replaced with test data. `README.md` shows its `baseline.png`.

**Features demonstrated:**
- `^LRN` - Label reverse print (disabled)
- `^MNY` - Media tracking (non-continuous)
- `^MFN,N` - Media feed (none)
- `^LH` - Label home position
- `^MCY` - Map clear (yes)
- `^POI` - Print orientation (inverted)
- `^PW` - Print width
- `^CI27` - Change international font (UTF-8)
- `^BC` - Code 128 barcode
- `^BD2` - 2D MaxiCode barcode
- `^A0N` - Scalable font
- `^GB` - Graphic box
- `^GFA` - Graphic field (ASCII hex)

### visual/turned_barcodes/label.zpl

A test label of turned barcodes, and of barcodes at a typeset point. Every name and number on it is made up. It holds 26 barcodes. A cross marks the field origin (`^FO`) or the typeset point (`^FT`) of each, so a scan shows where the printer puts the barcode and its interpretation line.

`scan.png` is the label printed on a UPS ZP230d at 203 dpi, scanned at 600 dpi and scaled to 203 dpi. The paper is UPS stock: a preprinted notice and logo run along its top edge, over the barcodes `FO-N`, `FO-R`, `FO-B` and `AB-R`. A comparison with the scan leaves that strip out.

The crosses touch the barcodes, and a reader takes a cross beside a symbol for part of it. So a test that reads a QR code, a DataMatrix, an Aztec code or a MaxiCode back crops it to its own box, which keeps only the ends of the arms that lie on the box's edge. Its PDF417 crops keep their cross.

**Features demonstrated:**
- `^BC` - Code 128 in orientations N, R, I and B, at `^FO` and at `^FT`, with the interpretation line below and above
- `^FW` - Field direction: a Code 128, PDF417, DataMatrix, Aztec code, QR code and MaxiCode that name no orientation
- `^BX`, `^BO`, `^BQ`, `^B7`, `^BD2` - 2D barcodes at `^FT`
- `^BY` - Module widths 1, 2 and 3

### visual/ft_shapes/label.zpl

A test label of shapes at a field origin and at a typeset point. Every number on it is made up. A 1-dot cross marks the field origin (`^FO`) or the typeset point (`^FT`) of each field, so a scan shows which corner of each shape the printer puts there. Every field sits between dots 100 and 1010 down the label, clear of the UPS stock's preprinted notice and of the label's last inch.

`scan.png` is the label printed on a UPS ZP230d at 203 dpi, scanned at 600 dpi and scaled to 203 dpi. The stock's notice runs upside down along its top edge, above the fields. The scan shows that `^FT` puts a field's last row on the point's row, that z 1 puts its right edge on the point's left edge, and that `^GD` R leans as "/". Its circles and ellipses are the evidence of #124.

**Features demonstrated:**
- `^GB`, `^GC`, `^GD` (both leans), `^GE`, `^GF` - Each shape at `^FO` and at `^FT`, and a line drawn as a box with no height (`^GB120,0,3`) at each
- `^FO` and `^FT` with z 1 - A box, a circle, a diagonal, an ellipse, a graphic and a Code 128, right justified
- `^FW` - A box and a graphic at `^FT` under `^FWR`, which does not turn a shape

### visual/qr_switches/label.zpl

A test label of ten QR codes, one for each way to write a QR code's field data: automatic and manual input, each character mode, mixed mode with manual and with automatic input, two parts with no mixed mode, a byte part that holds commas, and field data with no switches. Every value on it is made up. A caption above each code gives its row number and field data.

`scan.png` is the label printed on a UPS ZP230d at 203 dpi, scanned at 600 dpi and scaled to 203 dpi. The stock's notice runs upside down along its top edge, over the captions of rows 1 and 2. A test reads each code in the scan and checks that the renderer draws the same data at the same error correction level. The scan shows that a Zebra splits automatic input into the segments that take the fewest bits, and that it takes the first three characters of the field data as switches whatever they are: row 7, `^FDAC-42`, prints `42`.

**Features demonstrated:**
- `^BQ` - QR code switches: mixed mode (`D`), error correction (`H`, `Q`, `M`, `L`), data input (`A`, `M`), and the character modes `N`, `A`, `Bxxxx` and `K`

### visual/qr_switches_2/label.zpl

A test label of five QR codes: one with no magnification, one at magnification 12, and three whose manual input holds data that its character mode cannot hold. Every value on it is made up.

`scan.png` is the label printed and scanned as `qr_switches` is. It shows that a Zebra prints a QR code with no magnification at 2 dots a module at 203 dpi, and one at magnification 12 at 10 dots. It reads a small letter in an alphanumeric part as its capital (`MM,Aabc` prints `ABC`), and each byte of a numeric part as its value less `0` (`MM,N12AB` prints `1372`).

**Features demonstrated:**
- `^BQ` - Magnification left out and above 10, and manual input outside its character mode

### visual/qr_mask_survey/label.zpl

A test label of 40 QR codes, S1 to S40, to find how a Zebra picks a QR code's mask. Every value on it is made up. A caption above each code gives its number.

`scan.png` is the label printed on a UPS ZP230d at 203 dpi, scanned at 600 dpi and scaled to 203 dpi. The stock's notice runs over the top row. A test reads 35 of the codes and checks that the renderer draws the same data codewords and, where it picks the same mask, the same modules. A second print gave the same mask and codewords for every code both scans read, so the printer's choice is fixed, but its rule is not yet known ([#128](https://github.com/StirlingMarketingGroup/go-zpl/issues/128)).

Codes S31 to S40 hold field data that Zebra's guide does not allow. `MM,Aa@b` prints `A0B`, `MM,X12` prints `12`, and `MM,B0010abc` prints `abc`. S37 printed nothing. S38 and S39 are printer firmware faults, not rules to copy.

**Features demonstrated:**
- `^BQ` - the mask a Zebra picks, and manual input outside its character mode

### visual/field_data/label.zpl

A test label of six fields that each hold more than one thing to print: two `^FD`s with a barcode, two with text, a barcode and a box, and a barcode with no data before a reversed box. Every number on it is made up. A caption above each field gives its row number.

`scan.png` is the label printed on a UPS ZP230d at 203 dpi, scanned at 600 dpi and scaled to 203 dpi. It shows that a field's last `^FD` is its data, that a box after a barcode command prints as a line, its width by its thickness, and that a barcode with no data leaves the field's `^FR` to the box after it. The label sets no `^BY`, and the printer kept the module width of a label printed before it, 4 dots, so the printed bars are wider than our render's. The module counts match, and each barcode reads back with the same data. The line under each Code 128 differs too ([#121](https://github.com/StirlingMarketingGroup/go-zpl/issues/121)).

**Features demonstrated:**
- `^FD` - two in one field, with a barcode and with text
- `^BC` and `^GB` - a box after a barcode command, with data and without
- `^FR` - in a field whose barcode has no data

### visual/field_shapes/label.zpl

A test label of twelve fields, A to L, that mix a box with data, a barcode, a second box, a `^A` and a `^FO`, and a `^GF` with data after it. Every number on it is made up. A caption above each field gives its letter.

`scan.png` is the label printed and scanned as `field_data` is, with the printer's module width at 3 dots. It shows that a shape takes no data, that the last of a field's barcodes and shapes prints, that a `^A` after a shape makes the field text, that the last `^FO` places the field, and that a `^GF` ends its field: the `^FD` after it prints at 0,0.

**Features demonstrated:**
- `^GB` - with data before it, after it and empty, after a barcode, and two in one field
- `^A` - after a box
- `^GF` - with a `^FD` and no `^FS` after it

### visual/field_settings/label.zpl

A test label of fourteen fields, A to N, that put a field's settings after its data: a `^A`, a `^FO` and a `^FR` after the `^FD`, data before a barcode command, and a field with no `^FO`. Every number on it is made up. A caption above each field gives its letter.

`scan.png` is the label printed and scanned as `field_shapes` is. It shows that a field's `^A`, `^FO` and `^FR` apply wherever they stand in it, that data before a barcode is its data, that a `^A` before a box leaves only the box, and that a field with no `^FO` prints at 0,0, not where the field before it was. In fields K and L, the printer inverts what is under reversed text, so it prints black on white paper. The renderer draws it white ([#131](https://github.com/StirlingMarketingGroup/go-zpl/issues/131)).

**Features demonstrated:**
- `^A`, `^FO`, `^FR` - after the field's data
- `^BC` - after its data, and with a `^A` before or after its data
- `^GB` and `^GC` - with a `^A` before them, and with a `^A` after them
- A field with no `^FO`, turned by its `^A`

## Adding New Test Data

When adding new ZPL samples:
1. **Always anonymize personal information** - Replace names, addresses, phone numbers, tracking numbers, etc. with obviously fake test data
2. Document the source and features in this README
3. Keep the ZPL structure intact to preserve test validity
