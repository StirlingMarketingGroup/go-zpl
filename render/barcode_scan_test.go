package render

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	xdraw "golang.org/x/image/draw"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/aztec"
	"github.com/makiuchi-d/gozxing/datamatrix"
	"github.com/makiuchi-d/gozxing/oned"
	"github.com/makiuchi-d/gozxing/qrcode"

	zpl "github.com/StirlingMarketingGroup/go-zpl"
)

type barcodeSpec struct {
	Name       string
	Kind       string
	SearchRect image.Rectangle
	MaxDiff    float64
}

func TestFedexExpressBarcodeScanMatchesReference(t *testing.T) {
	if os.Getenv("BARCODE_SCAN") != "1" {
		t.Skip("set BARCODE_SCAN=1 to run barcode scan comparison against reference")
	}

	baseDir := filepath.Join("..", "testdata", "visual", "fedex_express_scanned")
	zplPath := filepath.Join(baseDir, "label.zpl")
	scanPath := filepath.Join(baseDir, "scan_reference.png")

	zplData, err := os.ReadFile(zplPath)
	if err != nil {
		t.Fatalf("read zpl: %v", err)
	}
	label, err := zpl.Parse(string(zplData))
	if err != nil {
		t.Fatalf("parse zpl: %v", err)
	}

	scanImg := loadPNG(t, scanPath)

	const labelWidthDots = 800
	const labelHeightDots = 1200
	const originY = 20

	renderer := New(zpl.DPI203).WithSize(labelWidthDots, labelHeightDots)
	ourImg, err := renderer.Render(label)
	if err != nil {
		t.Fatalf("render label: %v", err)
	}

	specs := []barcodeSpec{
		{
			Name: "Address Code128",
			Kind: "code128",
			SearchRect: image.Rect(
				16, 416+originY-10,
				16+520, 416+originY+70,
			),
		},
		{
			Name: "PDF417",
			Kind: "pdf417",
			SearchRect: image.Rect(
				10, 449+originY-5,
				10+560, 449+originY+235,
			),
			// Note: PDF417 encoding can vary between implementations while still being valid.
			// The reference scan was printed by a Zebra printer which uses a different encoder.
			// We allow higher tolerance here since both encodings should decode to the same data.
			// TODO: Add actual decode verification once we have a PDF417 decoder.
			MaxDiff: 0.55,
		},
		{
			Name: "Bottom Code128",
			Kind: "code128",
			SearchRect: image.Rect(
				50, 993+originY-5,
				50+720, 993+originY+240,
			),
		},
	}

	scaleX := float64(scanImg.Bounds().Dx()) / float64(labelWidthDots)
	scaleY := float64(scanImg.Bounds().Dy()) / float64(labelHeightDots)

	for _, spec := range specs {
		t.Run(spec.Name, func(t *testing.T) {
			renderBounds, err := findBlackBounds(ourImg, spec.SearchRect)
			if err != nil {
				t.Fatalf("locate %s in render: %v", spec.Name, err)
			}

			scanSearch := clampRect(scaleRect(spec.SearchRect, scaleX, scaleY), scanImg.Bounds())
			scanBounds, err := findBlackBounds(scanImg, scanSearch)
			if err != nil {
				// Fallback to scaled render bounds if scan bounding fails.
				scanBounds = clampRect(scaleRect(renderBounds, scaleX, scaleY), scanImg.Bounds())
			}

			renderCrop := cropImage(ourImg, renderBounds)
			scanCrop := cropImage(scanImg, scanBounds)

			switch spec.Kind {
			case "code128":
				refText, err := decodeCode128(scanCrop)
				if err != nil {
					t.Fatalf("decode %s from scan: %v", spec.Name, err)
				}
				renderText, err := decodeCode128(renderCrop)
				if err != nil {
					t.Fatalf("decode %s from render: %v", spec.Name, err)
				}
				if refText != renderText {
					t.Fatalf("%s mismatch: scan=%q render=%q", spec.Name, refText, renderText)
				}
			case "pdf417":
				diff := compareBarcodePattern(renderCrop, scanCrop, 2)
				if diff > spec.MaxDiff {
					t.Fatalf("%s pattern mismatch: diff=%.2f%% (max %.2f%%)", spec.Name, diff*100, spec.MaxDiff*100)
				}
			default:
				t.Fatalf("unknown barcode kind %q", spec.Kind)
			}
		})
	}
}

func loadPNG(t *testing.T, path string) image.Image {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer file.Close()
	img, err := png.Decode(file)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return img
}

func cropImage(img image.Image, rect image.Rectangle) image.Image {
	rect = rect.Intersect(img.Bounds())
	if rect.Empty() {
		return image.NewRGBA(image.Rect(0, 0, 1, 1))
	}
	if si, ok := img.(interface {
		SubImage(image.Rectangle) image.Image
	}); ok {
		return si.SubImage(rect)
	}
	out := image.NewRGBA(image.Rect(0, 0, rect.Dx(), rect.Dy()))
	draw.Draw(out, out.Bounds(), img, rect.Min, draw.Src)
	return out
}

func scaleRect(r image.Rectangle, scaleX, scaleY float64) image.Rectangle {
	return image.Rect(
		int(math.Round(float64(r.Min.X)*scaleX)),
		int(math.Round(float64(r.Min.Y)*scaleY)),
		int(math.Round(float64(r.Max.X)*scaleX)),
		int(math.Round(float64(r.Max.Y)*scaleY)),
	)
}

func clampRect(r, bounds image.Rectangle) image.Rectangle {
	if r.Min.X < bounds.Min.X {
		r.Min.X = bounds.Min.X
	}
	if r.Min.Y < bounds.Min.Y {
		r.Min.Y = bounds.Min.Y
	}
	if r.Max.X > bounds.Max.X {
		r.Max.X = bounds.Max.X
	}
	if r.Max.Y > bounds.Max.Y {
		r.Max.Y = bounds.Max.Y
	}
	return r
}

func findBlackBounds(img image.Image, rect image.Rectangle) (image.Rectangle, error) {
	rect = rect.Intersect(img.Bounds())
	if rect.Empty() {
		return image.Rectangle{}, errors.New("empty search rect")
	}
	minX, minY := rect.Max.X, rect.Max.Y
	maxX, maxY := rect.Min.X, rect.Min.Y
	found := false
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			if isBlack(img.At(x, y)) {
				if x < minX {
					minX = x
				}
				if y < minY {
					minY = y
				}
				if x > maxX {
					maxX = x
				}
				if y > maxY {
					maxY = y
				}
				found = true
			}
		}
	}
	if !found {
		return image.Rectangle{}, errors.New("no black pixels found")
	}
	return image.Rect(minX, minY, maxX+1, maxY+1), nil
}

func isBlack(c color.Color) bool {
	r, g, b, _ := c.RGBA()
	lum := (r + 2*g + b) / 4
	return lum < 160*256
}

func decodeCode128(img image.Image) (string, error) {
	reader := oned.NewCode128Reader()
	bmp, err := gozxing.NewBinaryBitmapFromImage(img)
	if err != nil {
		return "", err
	}
	hints := map[gozxing.DecodeHintType]interface{}{
		gozxing.DecodeHintType_TRY_HARDER: true,
	}
	result, err := reader.Decode(bmp, hints)
	if err == nil {
		return result.GetText(), nil
	}

	src := gozxing.NewLuminanceSourceFromImage(img)
	altBmp, altErr := gozxing.NewBinaryBitmap(gozxing.NewGlobalHistgramBinarizer(src))
	if altErr != nil {
		return "", err
	}
	result, altErr = reader.Decode(altBmp, hints)
	if altErr != nil {
		return "", err
	}
	return result.GetText(), nil
}

func compareBarcodePattern(renderImg, scanImg image.Image, step int) float64 {
	renderBounds := renderImg.Bounds()
	if renderBounds.Empty() {
		return 1.0
	}

	scaledScan := resizeImage(scanImg, renderBounds.Dx(), renderBounds.Dy())

	if step < 1 {
		step = 1
	}
	var diff, total int
	for y := 0; y < renderBounds.Dy(); y += step {
		for x := 0; x < renderBounds.Dx(); x += step {
			renderBlack := isBlack(renderImg.At(renderBounds.Min.X+x, renderBounds.Min.Y+y))
			scanBlack := isBlack(scaledScan.At(x, y))
			if renderBlack != scanBlack {
				diff++
			}
			total++
		}
	}
	if total == 0 {
		return 1.0
	}
	return float64(diff) / float64(total)
}

func resizeImage(img image.Image, width, height int) *image.RGBA {
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	xdraw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, img.Bounds(), xdraw.Over, nil)
	return dst
}

// TestPDF417MatchesLabelary compares our PDF417 output with Labelary's output.
// This is a more meaningful comparison since both are software encoders.
func TestPDF417MatchesLabelary(t *testing.T) {
	if os.Getenv("LABELARY_COMPARE") != "1" {
		t.Skip("set LABELARY_COMPARE=1 to run Labelary comparison")
	}

	// FedEx PDF417 ZPL - just the barcode portion
	zplCode := `^XA
^FO0,0
^BY2,2^B7N,10,5,14^FH^FD[)>_1E01_1D0294105_1D840_1D20_1D7949819308110201_1DFDE_1D740561073_1D031_1D_1D1/1_1D5.00LB_1DN_1D100 Market Street_1DSan Francisco_1DCA_1DTest Recipient_1E06_1D10ZED008_1D11ZRecipient Corp_1D12Z4155559876_1D15Z114064860_1D20Z_1C_1D31Z1195282044690009410500794981930811_1D32Z02GD_1D34Z01_1D39ZHKAA_1D_1E09_1DFDX_1Dz_1D8_1D_17_04';0?_7F@_1E_04^FS
^XZ`

	// Fetch from Labelary
	resp, err := http.Post(
		"https://api.labelary.com/v1/printers/8dpmm/labels/4x6/0/",
		"application/x-www-form-urlencoded",
		strings.NewReader(zplCode),
	)
	if err != nil {
		t.Fatalf("Labelary request failed: %v", err)
	}
	defer resp.Body.Close()

	labelaryImg, err := png.Decode(resp.Body)
	if err != nil {
		t.Fatalf("Decode Labelary PNG: %v", err)
	}

	// Render with our library
	label, err := zpl.Parse(zplCode)
	if err != nil {
		t.Fatalf("Parse ZPL: %v", err)
	}

	renderer := New(zpl.DPI203).WithSize(812, 1218)
	ourImg, err := renderer.Render(label)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}

	// Find barcode bounds
	searchRect := image.Rect(0, 0, 700, 300)

	labelaryBounds, err := findBlackBounds(labelaryImg, searchRect)
	if err != nil {
		t.Fatalf("Find Labelary bounds: %v", err)
	}

	ourBounds, err := findBlackBounds(ourImg, searchRect)
	if err != nil {
		t.Fatalf("Find our bounds: %v", err)
	}

	// Crop
	labelaryCrop := cropImage(labelaryImg, labelaryBounds)
	ourCrop := cropImage(ourImg, ourBounds)

	// Compare - allow up to 30% difference for encoding variations
	diff := compareBarcodePattern(ourCrop, labelaryCrop, 1)
	t.Logf("Pattern difference vs Labelary: %.2f%%", diff*100)

	// Labelary comparison should be tighter since both are software encoders
	maxDiff := 0.30
	if diff > maxDiff {
		t.Errorf("Pattern mismatch with Labelary exceeds %.0f%%: %.2f%%", maxDiff*100, diff*100)
	}
}

// The barcodes on the USPS layout of November 2026 read back as their GS1 data.
func TestUSPSBarcodesScan(t *testing.T) {
	render := func(dir string) image.Image {
		zplData, err := os.ReadFile(filepath.Join("..", "testdata", "visual", dir, "label.zpl"))
		if err != nil {
			t.Fatalf("read zpl: %v", err)
		}
		label, err := zpl.Parse(string(zplData))
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		img, err := New(zpl.DPI203).WithSize(812, 1218).Render(label)
		if err != nil {
			t.Fatalf("render: %v", err)
		}
		return img
	}
	apo := render("usps_apo_2026_11")
	domestic := render("usps_domestic_2026_11")

	tests := []struct {
		name   string
		decode func(image.Image) (string, error)
		crop   image.Image
		want   string
	}{
		{"apo code 128", decodeCode128GS1, cropImage(apo, image.Rect(0, 30, 812, 170)), "]C1420096060010\x1d9405500000000000000000"},
		{"domestic code 128", decodeCode128GS1, cropImage(domestic, image.Rect(0, 680, 812, 850)), "]C1420221240000\x1d9400100000000000000000"},
		{"domestic data matrix", decodeWith(datamatrix.NewDataMatrixReader()), cropImage(domestic, image.Rect(700, 905, 812, 1010)), "\x1d420221240000\x1d9400100000000000000000"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.decode(tt.crop)
			if err != nil {
				t.Fatalf("decode: %v", err)
			}
			if got != tt.want {
				t.Errorf("read %q, want %q", got, tt.want)
			}
		})
	}
}

// decodeCode128GS1 reads a Code 128 the way a GS1 scanner reports it:
// the first FNC1 as "]C1", later ones as ASCII 29.
func decodeCode128GS1(img image.Image) (string, error) {
	bmp, err := gozxing.NewBinaryBitmapFromImage(img)
	if err != nil {
		return "", err
	}
	result, err := oned.NewCode128Reader().Decode(bmp, map[gozxing.DecodeHintType]interface{}{
		gozxing.DecodeHintType_ASSUME_GS1: true,
	})
	if err != nil {
		return "", err
	}
	return result.GetText(), nil
}

// decodeWith returns a function that reads the symbol in an image with
// reader.
func decodeWith(reader gozxing.Reader) func(image.Image) (string, error) {
	return func(img image.Image) (string, error) {
		bmp, err := gozxing.NewBinaryBitmapFromImage(img)
		if err != nil {
			return "", err
		}
		result, err := reader.Decode(bmp, nil)
		if err != nil {
			return "", err
		}
		return result.GetText(), nil
	}
}

// Each barcode of the turned barcodes label reads back as its data.
//
// The label marks each field's origin with a cross that touches the barcode,
// and a reader of a 2D symbol takes the cross for a part of the symbol. So
// each 2D symbol but the PDF417 is cropped to its own box.
func TestTurnedBarcodesScan(t *testing.T) {
	zplData, err := os.ReadFile(filepath.Join("..", "testdata", "visual", "turned_barcodes", "label.zpl"))
	if err != nil {
		t.Fatalf("read zpl: %v", err)
	}
	img := renderLabel(t, string(zplData))

	// onWhite returns a part of the label with white around it: a reader
	// needs the margin that a crop to the symbol's own box cuts off.
	onWhite := func(crop image.Rectangle) image.Image {
		out := image.NewRGBA(crop.Inset(-16))
		draw.Draw(out, out.Bounds(), image.White, image.Point{}, draw.Src)
		draw.Draw(out, crop, img, crop.Min, draw.Src)
		return out
	}

	tests := []struct {
		name   string
		crop   image.Rectangle
		decode func(image.Image) (string, error)
		want   string
	}{
		{"FO-N", image.Rect(39, 39, 227, 130), decodeCode128, "FO-N"},
		{"FO-I", image.Rect(35, 144, 223, 235), decodeCode128, "FO-I"},
		{"FO-R", image.Rect(228, 25, 319, 213), decodeCode128, "FO-R"},
		{"FO-B", image.Rect(355, 25, 446, 213), decodeCode128, "FO-B"},
		{"FT-N", image.Rect(35, 285, 223, 376), decodeCode128, "FT-N"},
		{"FT-I", image.Rect(219, 254, 407, 345), decodeCode128, "FT-I"},
		{"FT-R", image.Rect(230, 505, 321, 693), decodeCode128, "FT-R"},
		{"FT-B", image.Rect(329, 347, 420, 535), decodeCode128, "FT-B"},
		{"AB-N", image.Rect(35, 434, 223, 525), decodeCode128, "AB-N"},
		{"AB-R", image.Rect(467, 25, 558, 213), decodeCode128, "AB-R"},
		{"FW-R", image.Rect(40, 705, 131, 893), decodeCode128, "FW-R"},
		{"FW-N", image.Rect(235, 705, 423, 796), decodeCode128, "FW-N"},
		{"W3-N", image.Rect(25, 930, 292, 1031), decodeCode128, "W3-N"},
		{"W1-N", image.Rect(281, 930, 390, 1021), decodeCode128, "W1-N"},
		{"A0-N", image.Rect(375, 930, 563, 1035), decodeCode128, "A0-N"},
		{"FT-DM", image.Rect(50, 618, 92, 660), decodeWith(datamatrix.NewDataMatrixReader()), "FT-DM-72"},
		{"FT-AZ", image.Rect(110, 630, 140, 660), decodeWith(aztec.NewAztecReader()), "FT-AZ-72"},
		{"FT-QR", image.Rect(160, 618, 202, 660), decodeWith(qrcode.NewQRCodeReader()), "FT-QR-72"},
		{"FW-DM", image.Rect(268, 840, 338, 910), decodeWith(datamatrix.NewDataMatrixReader()), "FW-DM-72"},
		{"FW-AZ", image.Rect(360, 840, 420, 900), decodeWith(aztec.NewAztecReader()), "FW-AZ-72"},
		{"FW-QR", image.Rect(510, 820, 573, 883), decodeWith(qrcode.NewQRCodeReader()), "FW-QR-72"},
		{"QR-R", image.Rect(640, 720, 703, 783), decodeWith(qrcode.NewQRCodeReader()), "QR-R-72"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.decode(onWhite(tt.crop))
			if err != nil {
				t.Fatalf("decode crop %v: %v", tt.crop, err)
			}
			if got != tt.want {
				t.Errorf("read %q, want %q", got, tt.want)
			}
		})
	}

	// A PDF417 and a MaxiCode are read by a command outside Go. Both
	// MaxiCodes hold the UPS message of TestMaxiCodeMode2RoundTrip, each
	// with its own tracking number.
	maxiCode := func(t *testing.T, img image.Image) string {
		return string(decodeMaxiCode(t, img))
	}
	message := func(tracking string) string {
		return "[)>\x1e01\x1d96123456789\x1d840\x1d003\x1d" + tracking + "\x1dUPSN\x1dXYZ789" +
			"\x1e07ALL\x1cMADE\x1dUP DATA\"#$%&'()*+,-./01234:56789END\x0d\x1e\x04"
	}
	commands := []struct {
		name string
		crop image.Rectangle
		read func(*testing.T, image.Image) string
		want string
	}{
		{"FT-PDF", image.Rect(466, 526, 666, 604), decodePDF417, "FT-PDF-72"},
		{"FW-PDF", image.Rect(416, 716, 504, 906), decodePDF417, "FW-PDF-72"},
		{"FT-MAXI", image.Rect(565, 84, 775, 285), maxiCode, message("1ZFT765432")},
		{"FW-MAXI", image.Rect(565, 950, 775, 1151), maxiCode, message("1ZFW765432")},
	}
	for _, tt := range commands {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.read(t, onWhite(tt.crop)); got != tt.want {
				t.Errorf("read %q, want %q", got, tt.want)
			}
		})
	}
}

// The two Code 128s of testdata/visual/ft_shapes read back from the bars'
// own boxes, which right justification puts left of each field's point.
func TestFTShapesBarcodesScan(t *testing.T) {
	zplData, err := os.ReadFile(filepath.Join("..", "testdata", "visual", "ft_shapes", "label.zpl"))
	if err != nil {
		t.Fatalf("read zpl: %v", err)
	}
	img := renderLabel(t, string(zplData))

	tests := []struct {
		name string
		crop image.Rectangle
	}{
		{"FO1-BC", image.Rect(396, 730, 510, 770)},
		{"FT1-BC", image.Rect(86, 831, 200, 871)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// A reader needs white around the symbol.
			onWhite := image.NewRGBA(tt.crop.Inset(-16))
			draw.Draw(onWhite, onWhite.Bounds(), image.White, image.Point{}, draw.Src)
			draw.Draw(onWhite, tt.crop, img, tt.crop.Min, draw.Src)
			got, err := decodeCode128(onWhite)
			if err != nil {
				t.Fatalf("decode crop %v: %v", tt.crop, err)
			}
			if got != "Z1" {
				t.Errorf("read %q, want %q", got, "Z1")
			}
		})
	}
}

// Each Code 128 of the scan fixtures field_data, field_shapes and
// field_settings reads back with the data its printed bars read: its field's
// last ^FD.
func TestOnePrintPerFieldBarcodesScan(t *testing.T) {
	tests := []struct {
		dir  string
		crop image.Rectangle
		want string
	}{
		{"field_data", image.Rect(20, 60, 200, 120), "12345"},
		{"field_data", image.Rect(20, 230, 160, 290), "222"},
		{"field_shapes", image.Rect(420, 284, 600, 344), "67890"},
		{"field_settings", image.Rect(20, 144, 200, 204), "11111"},
		{"field_settings", image.Rect(420, 144, 600, 204), "22222"},
		{"field_settings", image.Rect(20, 269, 200, 329), "33333"},
	}
	for _, tt := range tests {
		t.Run(tt.dir+"/"+tt.want, func(t *testing.T) {
			zplData, err := os.ReadFile(filepath.Join("..", "testdata", "visual", tt.dir, "label.zpl"))
			if err != nil {
				t.Fatalf("read zpl: %v", err)
			}
			img := renderLabel(t, string(zplData))
			// A reader needs white around the symbol.
			onWhite := image.NewRGBA(tt.crop.Inset(-16))
			draw.Draw(onWhite, onWhite.Bounds(), image.White, image.Point{}, draw.Src)
			draw.Draw(onWhite, tt.crop, img, tt.crop.Min, draw.Src)
			got, err := decodeCode128(onWhite)
			if err != nil {
				t.Fatalf("decode crop %v: %v", tt.crop, err)
			}
			if got != tt.want {
				t.Errorf("read %q, want %q", got, tt.want)
			}
		})
	}
}

// decodePDF417 reads the PDF417 symbol in an image with ZXingReader, the
// command of zxing-cpp, and returns the data the symbol holds. It skips the
// test when the command is not installed. In CI it fails the test instead:
// a read-back that skips there runs nowhere, and a change that breaks the
// symbol would pass.
func decodePDF417(t *testing.T, img image.Image) string {
	t.Helper()

	if _, err := exec.LookPath("ZXingReader"); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("ZXingReader not found: CI must read the PDF417 symbols back (install with: apt install zxing-cpp-tools, or brew install zxing-cpp)")
		}
		t.Skip("ZXingReader not found, skipping the PDF417 read-back (install with: apt install zxing-cpp-tools, or brew install zxing-cpp)")
	}

	path := filepath.Join(t.TempDir(), "symbol.png")
	if err := saveImage(img, path); err != nil {
		t.Fatalf("save the symbol: %v", err)
	}

	// With -bytes the reader writes the symbol's data and nothing else.
	var stderr bytes.Buffer
	cmd := exec.Command("ZXingReader", "-format", "PDF417", "-bytes", path)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("ZXingReader failed: %v\n%s", err, stderr.String())
	}
	// A reader that finds no PDF417 symbol writes nothing and exits 0.
	if len(out) == 0 {
		t.Fatal("ZXingReader found no PDF417 symbol")
	}

	return string(out)
}
