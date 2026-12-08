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

## Adding New Test Data

When adding new ZPL samples:
1. **Always anonymize personal information** - Replace names, addresses, phone numbers, tracking numbers, etc. with obviously fake test data
2. Document the source and features in this README
3. Keep the ZPL structure intact to preserve test validity
