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

## Adding New Test Data

When adding new ZPL samples:
1. **Always anonymize personal information** - Replace names, addresses, phone numbers, tracking numbers, etc. with obviously fake test data
2. Document the source and features in this README
3. Keep the ZPL structure intact to preserve test validity
