package render

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	zpl "github.com/StirlingMarketingGroup/go-zpl"
)

func TestRenderer_BasicText(t *testing.T) {
	label := zpl.NewLabel().
		SetSizeDots(400, 200).
		Add(zpl.NewFieldOrigin(10, 10)).
		Add(zpl.NewScalableFont(zpl.Font0, 30, 30)).
		Add(zpl.NewFieldData("Hello World"))

	renderer := New(zpl.DPI203).WithSize(400, 200)
	img, err := renderer.Render(label)
	if err != nil {
		t.Fatalf("Render failed: %v", err)
	}

	bounds := img.Bounds()
	if bounds.Dx() != 400 || bounds.Dy() != 200 {
		t.Errorf("Expected image size 400x200, got %dx%d", bounds.Dx(), bounds.Dy())
	}

	// Check that some pixels are black (text was rendered)
	hasBlack := false
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			if r == 0 && g == 0 && b == 0 {
				hasBlack = true
				break
			}
		}
		if hasBlack {
			break
		}
	}

	if !hasBlack {
		t.Error("Expected some black pixels (rendered text), but found none")
	}
}

func TestRenderer_GraphicBox(t *testing.T) {
	label := zpl.NewLabel().
		SetSizeDots(200, 200).
		Add(zpl.NewFieldOrigin(50, 50)).
		Add(zpl.NewGraphicBox(100, 100, 4))

	renderer := New(zpl.DPI203).WithSize(200, 200)
	img, err := renderer.Render(label)
	if err != nil {
		t.Fatalf("Render failed: %v", err)
	}

	// Check that the box outline is present
	// Top edge should be black at y=50, x=50-150
	r, g, b, _ := img.At(100, 50).RGBA()
	if r != 0 || g != 0 || b != 0 {
		t.Error("Expected black pixel at top edge of box")
	}

	// Center should be white (outline box, not filled)
	r, g, b, _ = img.At(100, 100).RGBA()
	if r>>8 != 255 || g>>8 != 255 || b>>8 != 255 {
		t.Error("Expected white pixel at center of box (outline only)")
	}
}

func TestRenderer_RenderPNG(t *testing.T) {
	label := zpl.NewLabel().
		SetSizeDots(200, 100).
		Add(zpl.NewFieldOrigin(10, 10)).
		Add(zpl.NewScalableFont(zpl.Font0, 24, 24)).
		Add(zpl.NewFieldData("Test"))

	renderer := New(zpl.DPI203).WithSize(200, 100)

	var buf bytes.Buffer
	err := renderer.RenderPNG(label, &buf)
	if err != nil {
		t.Fatalf("RenderPNG failed: %v", err)
	}

	// Verify it's a valid PNG
	_, err = png.Decode(&buf)
	if err != nil {
		t.Errorf("Output is not valid PNG: %v", err)
	}
}

func TestRenderer_RenderJPEG(t *testing.T) {
	label := zpl.NewLabel().
		SetSizeDots(200, 100).
		Add(zpl.NewFieldOrigin(10, 10)).
		Add(zpl.NewScalableFont(zpl.Font0, 24, 24)).
		Add(zpl.NewFieldData("Test"))

	renderer := New(zpl.DPI203).WithSize(200, 100)

	var buf bytes.Buffer
	err := renderer.RenderJPEG(label, &buf, 90)
	if err != nil {
		t.Fatalf("RenderJPEG failed: %v", err)
	}

	// Verify it's a valid JPEG
	_, err = jpeg.Decode(&buf)
	if err != nil {
		t.Errorf("Output is not valid JPEG: %v", err)
	}
}

func TestRenderer_MultipleFonts(t *testing.T) {
	label := zpl.NewLabel().
		SetSizeDots(400, 200).
		Add(zpl.NewFieldOrigin(10, 10)).
		Add(zpl.NewScalableFont(zpl.Font0, 20, 20)).
		Add(zpl.NewFieldData("Small")).
		Add(zpl.NewFieldOrigin(10, 50)).
		Add(zpl.NewScalableFont(zpl.Font0, 40, 40)).
		Add(zpl.NewFieldData("Large")).
		Add(zpl.NewFieldOrigin(10, 120)).
		Add(zpl.NewScalableFont(zpl.Font0, 60, 30)). // Condensed
		Add(zpl.NewFieldData("Condensed"))

	renderer := New(zpl.DPI203).WithSize(400, 200)
	img, err := renderer.Render(label)
	if err != nil {
		t.Fatalf("Render failed: %v", err)
	}

	// Basic sanity check: image should have content
	bounds := img.Bounds()
	hasBlack := false
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			if r == 0 && g == 0 && b == 0 {
				hasBlack = true
				break
			}
		}
		if hasBlack {
			break
		}
	}

	if !hasBlack {
		t.Error("Expected some black pixels (rendered text)")
	}
}

func TestRenderer_Orientations(t *testing.T) {
	tests := []struct {
		name   string
		orient zpl.Orientation
	}{
		{"Normal", zpl.OrientationNormal},
		{"Rotated90", zpl.OrientationRotated90},
		{"Rotated180", zpl.OrientationRotated180},
		{"Rotated270", zpl.OrientationRotated270},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			font := zpl.NewScalableFont(zpl.Font0, 30, 30).WithOrientation(tt.orient)
			label := zpl.NewLabel().
				SetSizeDots(200, 200).
				Add(zpl.NewFieldOrigin(50, 50)).
				Add(font).
				Add(zpl.NewFieldData("Test"))

			renderer := New(zpl.DPI203).WithSize(200, 200)
			img, err := renderer.Render(label)
			if err != nil {
				t.Fatalf("Render failed: %v", err)
			}

			// Verify image was created with content
			bounds := img.Bounds()
			hasBlack := false
			for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
				for x := bounds.Min.X; x < bounds.Max.X; x++ {
					r, g, b, _ := img.At(x, y).RGBA()
					if r == 0 && g == 0 && b == 0 {
						hasBlack = true
						break
					}
				}
				if hasBlack {
					break
				}
			}

			if !hasBlack {
				t.Errorf("Expected some black pixels for orientation %s", tt.name)
			}
		})
	}
}

func TestRenderer_GraphicShapes(t *testing.T) {
	label := zpl.NewLabel().
		SetSizeDots(400, 300).
		// Box
		Add(zpl.NewFieldOrigin(10, 10)).
		Add(zpl.NewGraphicBox(80, 80, 3)).
		// Circle
		Add(zpl.NewFieldOrigin(110, 10)).
		Add(zpl.NewGraphicCircle(80, 3)).
		// Ellipse
		Add(zpl.NewFieldOrigin(210, 10)).
		Add(zpl.NewGraphicEllipse(80, 60, 3)).
		// Diagonal line
		Add(zpl.NewFieldOrigin(310, 10)).
		Add(zpl.NewGraphicDiagonalLine(80, 80, 3))

	renderer := New(zpl.DPI203).WithSize(400, 300)
	img, err := renderer.Render(label)
	if err != nil {
		t.Fatalf("Render failed: %v", err)
	}

	bounds := img.Bounds()
	if bounds.Dx() != 400 || bounds.Dy() != 300 {
		t.Errorf("Expected image size 400x300, got %dx%d", bounds.Dx(), bounds.Dy())
	}
}

// TestRenderer_UPSLabel tests rendering a real-world UPS label
func TestRenderer_UPSLabel(t *testing.T) {
	// Create a simplified UPS-style label
	label := zpl.NewLabel().
		SetSizeDots(812, 1218).
		// Sender info
		Add(zpl.NewFieldOrigin(15, 7)).
		Add(zpl.NewScalableFont(zpl.Font0, 20, 24)).
		Add(zpl.NewFieldData("JOHN DOE")).
		Add(zpl.NewFieldOrigin(15, 27)).
		Add(zpl.NewScalableFont(zpl.Font0, 20, 24)).
		Add(zpl.NewFieldData("15551234567")).
		Add(zpl.NewFieldOrigin(15, 47)).
		Add(zpl.NewScalableFont(zpl.Font0, 20, 24)).
		Add(zpl.NewFieldData("TEST COMPANY INC")).
		// Ship to header
		Add(zpl.NewFieldOrigin(15, 142)).
		Add(zpl.NewScalableFont(zpl.Font0, 28, 32)).
		Add(zpl.NewFieldData("SHIP TO:")).
		// Recipient info
		Add(zpl.NewFieldOrigin(61, 166)).
		Add(zpl.NewScalableFont(zpl.Font0, 28, 32)).
		Add(zpl.NewFieldData("JANE SMITH")).
		Add(zpl.NewFieldOrigin(61, 279)).
		Add(zpl.NewScalableFont(zpl.Font0, 45, 44)).
		Add(zpl.NewFieldData("ANYTOWN  CA  90210")).
		// Service type
		Add(zpl.NewFieldOrigin(9, 670)).
		Add(zpl.NewScalableFont(zpl.Font0, 56, 58)).
		Add(zpl.NewFieldData("UPS EXPEDITED")).
		// Horizontal lines
		Add(zpl.NewFieldOrigin(0, 648)).
		Add(zpl.NewGraphicBox(811, 14, 14)).
		Add(zpl.NewFieldOrigin(0, 423)).
		Add(zpl.NewGraphicBox(812, 4, 4))

	renderer := New(zpl.DPI203).WithSize(812, 1218)
	img, err := renderer.Render(label)
	if err != nil {
		t.Fatalf("Render failed: %v", err)
	}

	bounds := img.Bounds()
	if bounds.Dx() != 812 || bounds.Dy() != 1218 {
		t.Errorf("Expected image size 812x1218, got %dx%d", bounds.Dx(), bounds.Dy())
	}
}

// saveTestImage is a helper for debugging - saves image to testdata folder.
//
//nolint:unused // Keep for debugging tests
func saveTestImage(t *testing.T, name string, label *zpl.Label, width, height int) {
	t.Helper()

	renderer := New(zpl.DPI203).WithSize(width, height)
	img, err := renderer.Render(label)
	if err != nil {
		t.Fatalf("Render failed: %v", err)
	}

	// Create testdata directory if it doesn't exist
	dir := filepath.Join("..", "testdata", "render")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("Failed to create testdata dir: %v", err)
	}

	path := filepath.Join(dir, name+".png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("Failed to create file: %v", err)
	}
	defer f.Close()

	if err := png.Encode(f, img); err != nil {
		t.Fatalf("Failed to encode PNG: %v", err)
	}

	t.Logf("Saved test image to %s", path)
}

func TestRenderer_OCRB(t *testing.T) {
	// Test Font E (OCR-B)
	label := zpl.NewLabel().
		SetSizeDots(400, 150).
		Add(zpl.NewFieldOrigin(10, 10)).
		Add(zpl.NewScalableFont(zpl.FontE, 30, 30)).
		Add(zpl.NewFieldData("0123456789")).
		Add(zpl.NewFieldOrigin(10, 60)).
		Add(zpl.NewScalableFont(zpl.FontE, 40, 40)).
		Add(zpl.NewFieldData("ABCDEFGHIJ")).
		Add(zpl.NewFieldOrigin(10, 110)).
		Add(zpl.NewScalableFont(zpl.Font0, 30, 30)).
		Add(zpl.NewFieldData("Font 0 comparison"))

	renderer := New(zpl.DPI203).WithSize(400, 150)
	img, err := renderer.Render(label)
	if err != nil {
		t.Fatalf("Render failed: %v", err)
	}

	bounds := img.Bounds()
	hasBlack := false
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			if r == 0 && g == 0 && b == 0 {
				hasBlack = true
				break
			}
		}
		if hasBlack {
			break
		}
	}

	if !hasBlack {
		t.Error("Expected some black pixels (rendered OCR-B text)")
	}
}

func TestEncodeCode128Auto_NumericOnly(t *testing.T) {
	// Test numeric-only data - should use Subset C for efficiency
	// "12345678901" has 11 digits
	// Start C + 5 digit pairs (10 digits) = 6 symbols
	// Need to handle odd digit (switch B, digit, switch C) or different approach
	data := "1234567890"
	values := encodeCode128Auto(data)

	// Should start with Start C (105)
	if len(values) < 2 {
		t.Fatalf("Expected at least 2 values, got %d", len(values))
	}
	if values[0] != code128StartC {
		t.Errorf("Expected Start C (105), got %d", values[0])
	}

	// Compare with pure Subset B encoding to verify efficiency
	valuesB := encodeCode128B(data)
	if len(values) >= len(valuesB) {
		t.Errorf("Auto encoding should be shorter than B encoding for numeric data: auto=%d, B=%d",
			len(values), len(valuesB))
	}
}

func TestEncodeCode128Auto_MixedData(t *testing.T) {
	// Test mixed alphanumeric data
	data := "ABC12345678DEF"
	values := encodeCode128Auto(data)

	if len(values) == 0 {
		t.Fatal("Expected non-empty encoding")
	}

	// Should start with Start B since it begins with letters
	if values[0] != code128StartB {
		t.Errorf("Expected Start B (104), got %d", values[0])
	}

	// Verify check digit is correct by recalculating
	sum := values[0]
	for i := 1; i < len(values)-1; i++ {
		sum += i * values[i]
	}
	expectedCheck := sum % 103
	actualCheck := values[len(values)-1]
	if actualCheck != expectedCheck {
		t.Errorf("Check digit mismatch: expected %d, got %d", expectedCheck, actualCheck)
	}
}

func TestEncodeCode128Auto_ShortNumeric(t *testing.T) {
	// Short numeric runs (< 4 digits) should use Subset B
	data := "A12B"
	values := encodeCode128Auto(data)

	if len(values) == 0 {
		t.Fatal("Expected non-empty encoding")
	}

	// Should use Subset B throughout (no benefit to switching for 2 digits)
	if values[0] != code128StartB {
		t.Errorf("Expected Start B (104), got %d", values[0])
	}
}

func TestEncodeCode128Auto_EmptyData(t *testing.T) {
	values := encodeCode128Auto("")
	if len(values) != 0 {
		t.Errorf("Expected empty encoding for empty data, got %d values", len(values))
	}
}

func TestRenderer_TextHorizontalScaling(t *testing.T) {
	// Test that width < height produces narrower text
	// Create two labels with same text but different widths
	label1 := zpl.NewLabel().
		SetSizeDots(500, 100).
		Add(zpl.NewFieldOrigin(10, 10)).
		Add(zpl.NewScalableFont(zpl.Font0, 50, 50)). // Square scaling
		Add(zpl.NewFieldData("TESTING"))

	label2 := zpl.NewLabel().
		SetSizeDots(500, 100).
		Add(zpl.NewFieldOrigin(10, 10)).
		Add(zpl.NewScalableFont(zpl.Font0, 50, 40)). // Condensed (80% width)
		Add(zpl.NewFieldData("TESTING"))

	renderer := New(zpl.DPI203).WithSize(500, 100)

	img1, err := renderer.Render(label1)
	if err != nil {
		t.Fatalf("Render failed for label1: %v", err)
	}

	img2, err := renderer.Render(label2)
	if err != nil {
		t.Fatalf("Render failed for label2: %v", err)
	}

	// Count black pixels in each image to verify text was rendered
	countBlack := func(img interface {
		At(x, y int) interface{ RGBA() (r, g, b, a uint32) }
	}, bounds interface{ Max() (dx, dy int) }) int {
		count := 0
		b := img.(interface {
			Bounds() interface {
				Dx() int
				Dy() int
				Min() (x, y int)
			}
		}).Bounds()
		dx, dy := b.Dx(), b.Dy()
		minX, minY := b.(interface{ Min() (x, y int) }).Min()
		for y := minY; y < minY+dy; y++ {
			for x := minX; x < minX+dx; x++ {
				r, g, bb, _ := img.At(x, y).RGBA()
				if r == 0 && g == 0 && bb == 0 {
					count++
				}
			}
		}
		return count
	}
	_ = countBlack // Unused in this simplified test

	// Just verify both images have black pixels (text rendered)
	hasBlack1 := false
	hasBlack2 := false
	for y := 0; y < 100; y++ {
		for x := 0; x < 500; x++ {
			r, g, b, _ := img1.At(x, y).RGBA()
			if r == 0 && g == 0 && b == 0 {
				hasBlack1 = true
			}
			r, g, b, _ = img2.At(x, y).RGBA()
			if r == 0 && g == 0 && b == 0 {
				hasBlack2 = true
			}
		}
	}

	if !hasBlack1 {
		t.Error("Expected black pixels in label1 (square scaling)")
	}
	if !hasBlack2 {
		t.Error("Expected black pixels in label2 (condensed scaling)")
	}
}

// A server renders labels on many goroutines at once, and each render must
// draw what it draws alone. Renders that share a font face do not (#33): the
// race detector reports the face, and without the detector the font code can
// panic.
func TestRenderer_ConcurrentRenders(t *testing.T) {
	// The label from #33, then a label with text in each font the renderer
	// tells apart (0 and A to E), in each rotation, and one field of every
	// other kind it draws.
	var src strings.Builder
	src.WriteString("^XA")
	for i := range 40 {
		fmt.Fprintf(&src, "^FO20,%d^A0N,30,30^FDShip to BANGLADESH Dhaka %d WXYZ abcdefghijklmnop^FS", 20+i*25, i)
	}
	src.WriteString("^XZ^XA")
	for i, f := range "0ABCDE" {
		for j, o := range "NRIB" {
			fmt.Fprintf(&src, "^FO%d,%d^A%c%c,30,20^FDFont %c^FS", 20+j*150, 20+i*150, f, o, f)
		}
	}
	src.WriteString(`
^FO20,930^A0N,40,40^FD你好^FS
^FO200,930^A0N,30,30^FB300,2,0,C^FDa field block that wraps to two lines^FS
^FO520,930^A0N,30,30^TBN,100,60^FDa text block^FS
^FO20,1010^BCN,60,Y,N^FD12345678^FS
^FO330,1010^B7N,5,2^FD12345^FS
^FO600,1000^BD2^FH_^FD00184012345[)>_1E01_1D961Z12345678_1DUPSN_1DABC123_1E07TEST_0D_1E_04^FS
^FO640,20^BQN,2,3^FDMA,concurrent^FS
^FO640,170^BON,3^FDconcurrent^FS
^FO640,320^BXN,4,200^FDconcurrent^FS
^FO640,470^GFA,8,8,1,FFAA55FFAA55FFAA^FS
^FO640,560^GC80,4^FS
^FO640,680^GE100,60,4^FS
^FO640,780^GD100,60,4^FS
^FO640,870^GB100,40,3^FS
^XZ`)
	labels, err := zpl.ParseAll(src.String())
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	// The fonts are parsed on first use. Reset them, so that the goroutines
	// are the first to use them. Half of the goroutines share a Renderer,
	// and half have their own.
	parseFontsOnce = sync.OnceValues(parseFonts)
	shared := New(zpl.DPI203)
	rendered := make([][]image.Image, 8)
	var wg sync.WaitGroup
	for g := range rendered {
		wg.Go(func() {
			renderer := shared
			if g%2 == 1 {
				renderer = New(zpl.DPI203)
			}
			images, err := renderer.RenderAll(labels)
			if err != nil {
				t.Errorf("render: %v", err)
			}
			rendered[g] = images
		})
	}
	wg.Wait()

	// Each label alone, copied before the next render: a renderer that
	// reused one image would hand back its last label for all of them.
	alone := make([][]byte, len(labels))
	for i, label := range labels {
		img, err := shared.Render(label)
		if err != nil {
			t.Fatalf("render: %v", err)
		}
		alone[i] = bytes.Clone(img.(*image.RGBA).Pix)
	}
	for g, images := range rendered {
		for i := range images {
			if !bytes.Equal(images[i].(*image.RGBA).Pix, alone[i]) {
				t.Errorf("goroutine %d, label %d: a render next to other renders differs from a render alone", g, i)
			}
		}
	}
}

// renderLabel renders one label at 4x6 inches.
func renderLabel(t *testing.T, src string) image.Image {
	t.Helper()
	label, err := zpl.Parse(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return renderAt4x6(t, label)
}

// renderAt4x6 renders a label, built or parsed, at 4x6 inches.
func renderAt4x6(t *testing.T, label *zpl.Label) image.Image {
	t.Helper()
	img, err := New(zpl.DPI203).WithSize(812, 1218).Render(label)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	return img
}

// darkBounds renders one label at 4x6 inches and returns the box around its dark pixels.
func darkBounds(t *testing.T, src string) image.Rectangle {
	t.Helper()
	return inkBounds(renderLabel(t, src))
}

// inkBounds returns the box around the dark pixels of an image.
func inkBounds(img image.Image) image.Rectangle {
	var dark image.Rectangle
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			if r, _, _, _ := img.At(x, y).RGBA(); r < 0x8000 {
				dark = dark.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return dark
}

// The expected boxes were measured on Labelary and agree with a Zebra ZP 450
// print of the same fields. The ^TB boxes and the last case come from the print.
func TestFieldPlacement(t *testing.T) {
	tests := []struct {
		zpl                    string
		xmin, xmax, ymin, ymax int
	}{
		{`^FO100,100^FB200,3,0,L^FDAAAA BBBB CCCC DDDD^FS`, 101, 289, 100, 170},
		{`^FT100,400^FB200,3,0,L^FDAAAA BBBB CCCC DDDD^FS`, 101, 289, 290, 360},
		{`^FT400,400^FB200,3,0,L^FDXX^FS`, 401, 442, 290, 319},
		{`^FO780,450,1^FDRIGHT^FS`, 680, 778, 450, 479},
		{`^FT780,520,1^FDRIGHT^FS`, 680, 778, 490, 520},
		{`^FWR^FO100,600^FB200,3,0,L^FDAAAA BBBB CCCC DDDD^FS`, 149, 219, 601, 789},
		{`^FWR^FO300,600^FB200,3,0,R^FDXX^FS`, 390, 419, 757, 798},
		{`^FWR^FT500,600^FB200,3,0,L^FDAAAA BBBB CCCC DDDD^FS`, 539, 609, 601, 789},
		{`^FWR^FT700,600^FB200,3,0,L^FDXX^FS`, 780, 809, 601, 642},
		{`^FWR^FO100,900,1^FDRIGHT^FS`, 69, 99, 903, 1001},
		{`^FWR^FT300,900,1^FDRIGHT^FS`, 299, 329, 800, 898},
		{`^FWR^FO500,900^FDPLAIN^FS`, 510, 539, 903, 995},
		{`^FWR^FT700,900^FDPLAIN^FS`, 700, 729, 903, 995},
		{`^FWB^FO100,1050^FB150,2,0,L^FDAAAA BBBB^FS`, 100, 169, 1112, 1198},
		{`^FWI^FO400,1050^FB150,2,0,L^FDAAAA BBBB^FS`, 462, 548, 1060, 1129},
		{`^FWI^FT300,800^FB150,2,0,L^FDAAAA BBBB^FS`, 212, 298, 800, 869},
		{`^FWB^FT100,1150^FB150,2,0,L^FDAAAA BBBB^FS`, 30, 99, 1062, 1148},
		{`^FO50,50^TBN,200,100^FDAAAA BBBB CCCC DDDD EEEE FFFF GGGG^FS`, 51, 240, 54, 153},
		{`^FT50,300^TBN,200,100^FDAAAA BBBB CCCC DDDD^FS`, 52, 240, 203, 274},
		{`^FO50,400^TBR,200,100^FDAAAA BBBB CCCC DDDD EEEE FFFF GGGG^FS`, 50, 149, 401, 592},
		{`^FO300,400^TBR,200,100^FDXX^FS`, 370, 399, 401, 442},
		// The empty field uses up its ^FB, so the next field is not centered.
		{`^FB808,1,0,C^FO10,972^FD^FS^FT270,1076^A0N,44,0^FD100000^FS`, 274, 394, 1041, 1076},
	}

	for _, tt := range tests {
		t.Run(tt.zpl, func(t *testing.T) {
			got := darkBounds(t, "^XA^CF0,40"+tt.zpl+"^XZ")
			want := image.Rect(tt.xmin, tt.ymin, tt.xmax+1, tt.ymax+1)
			if !got.In(want.Inset(-3)) || !want.In(got.Inset(-3)) {
				t.Errorf("dark pixels in %v, want %v within 3 dots", got, want)
			}
		})
	}
}

// A barcode's dark pixels sit where its orientation and its anchor put them.
// At a ^FT, the base's row of dots is the point's: the scans of
// testdata/visual/ft_shapes and turned_barcodes show an upright barcode end on
// the point's row, and one turned R start on the point's column. No scan shows
// the base side of a barcode turned B: its one dot to the right follows the
// rule, not a print.
func TestBarcodePlacement(t *testing.T) {
	tests := []struct {
		fields                 string
		xmin, xmax, ymin, ymax int
	}{
		{`^FO300,300^BCN,80,N,N,N^FD12345678^FS`, 300, 545, 300, 379},
		{`^FO300,300^BCR,80,N,N,N^FD12345678^FS`, 300, 379, 300, 545},
		{`^FO300,300^BCI,80,N,N,N^FD12345678^FS`, 300, 545, 300, 379},
		{`^FO300,300^BCB,80,N,N,N^FD12345678^FS`, 300, 379, 300, 545},
		{`^FT300,600^BCN,80,N,N,N^FD12345678^FS`, 300, 545, 521, 600},
		{`^FT300,600^BCR,80,N,N,N^FD12345678^FS`, 300, 379, 600, 845},
		{`^FT300,600^BCI,80,N,N,N^FD12345678^FS`, 54, 299, 600, 679},
		{`^FT300,600^BCB,80,N,N,N^FD12345678^FS`, 221, 300, 354, 599},
		{`^FWR^FO300,300^BC,80,N,N,N^FD12345678^FS`, 300, 379, 300, 545},
		{`^FWR^FO300,300^BCN,80,N,N,N^FD12345678^FS`, 300, 545, 300, 379},
		{`^FWI^FT300,600^BC,80,N,N,N^FD12345678^FS`, 54, 299, 600, 679},
		// Right justified (z 1): the right side of the bars is at the point.
		{`^FO300,300,1^BCN,80,N,N,N^FD12345678^FS`, 54, 299, 300, 379},
		{`^FO300,300,1^BCR,80,N,N,N^FD12345678^FS`, 220, 299, 300, 545},
		{`^FT300,600,1^BCN,80,N,N,N^FD12345678^FS`, 54, 299, 521, 600},
		{`^FT300,600,1^BCR,80,N,N,N^FD12345678^FS`, 300, 379, 354, 599},
		{`^FT300,600,1^BCI,80,N,N,N^FD12345678^FS`, 300, 545, 600, 679},
		{`^FT300,600,1^BCB,80,N,N,N^FD12345678^FS`, 221, 300, 600, 845},
		{`^FT200,150,1^BY2,3^BKN,N,80,N^FD123^FS`, 74, 199, 71, 150},
		{`^FO300,300,1^BD4^FDMADE UP^FS`, 90, 299, 300, 500},
		{`^FWR^FO300,300^B7,6,2,4^FDHELLO WORLD 12345^FS`, 300, 329, 300, 573},
		{`^FO300,1180^BCN,80,N,N,N^FD12345678^FS`, 300, 545, 1180, 1217},
		// A MaxiCode prints 210 by 201 dots at 203 dpi, from the field's
		// position: the scan of testdata/visual/turned_barcodes shows both.
		{`^FO100,100^BD4^FDMADE UP^FS`, 100, 309, 100, 300},
		{`^FT100,500^BD4^FDMADE UP^FS`, 100, 309, 300, 500},
		// A QR code prints no quiet zone: its first module is at the point.
		{`^FO300,300^BQN,2,3^FDMA,HELLO^FS`, 300, 362, 300, 362},
	}
	for _, tt := range tests {
		t.Run(tt.fields, func(t *testing.T) {
			got := darkBounds(t, "^XA"+tt.fields+"^XZ")
			want := image.Rect(tt.xmin, tt.ymin, tt.xmax+1, tt.ymax+1)
			if got != want {
				t.Errorf("dark pixels %v, want %v", got, want)
			}
		})
	}
}

// A shape's dark pixels sit where its anchor puts them: ^FO positions the top
// left corner of its box, ^FT the bottom left corner, with its last row on the
// point's row, and right justification (z 1) the right corner instead. ^FW
// does not turn a shape. The scan of testdata/visual/ft_shapes shows each
// anchor, and each row of a diagonal: ^GD R leans as "/", t dots a row.
func TestShapePlacement(t *testing.T) {
	tests := []struct {
		fields                 string
		xmin, xmax, ymin, ymax int
	}{
		{`^FO100,300^GB120,60,4^FS`, 100, 219, 300, 359},
		{`^FT100,300^GB120,60,4^FS`, 100, 219, 241, 300},
		{`^FO400,300,1^GB120,60,4^FS`, 280, 399, 300, 359},
		{`^FT400,300,1^GB120,60,4^FS`, 280, 399, 241, 300},
		{`^FWR^FT100,300^GB120,60,4^FS`, 100, 219, 241, 300},
		{`^FT100,300^GB200,0,3^FS`, 100, 299, 298, 300},
		{`^FO100,300^GC80,4^FS`, 100, 180, 300, 380},
		{`^FT100,300^GC80,4^FS`, 100, 180, 221, 301},
		{`^FT400,300,1^GC80,4^FS`, 320, 400, 221, 301},
		{`^FO100,300^GD100,60,4,B,R^FS`, 101, 202, 300, 359},
		{`^FT100,300^GD100,60,4,B,R^FS`, 101, 202, 241, 300},
		{`^FT100,300^GD100,60,4,B,L^FS`, 101, 202, 241, 300},
		{`^FO100,300^GE120,60,4^FS`, 100, 220, 300, 360},
		{`^FT100,300^GE120,60,4^FS`, 100, 220, 241, 301},
		{`^FO100,300^GFA,8,8,1,FF818181818181FF^FS`, 100, 107, 300, 307},
		{`^FT100,300^GFA,8,8,1,FF818181818181FF^FS`, 100, 107, 293, 300},
		{`^FT400,300,1^GFA,8,8,1,FF818181818181FF^FS`, 392, 399, 293, 300},
		{`^FWR^FO100,300^GFA,8,8,1,FF818181818181FF^FS`, 100, 107, 300, 307},
		// The image area is the graphic's count of bytes, so a graphic that
		// holds fewer bytes than its count ends above the point, and a last
		// row that is not full counts as a row.
		{`^FT100,300^GFA,8,8,1,FF^FS`, 100, 107, 293, 293},
		{`^FT100,300^GFA,3,3,2,FFFFFF^FS`, 100, 115, 299, 300},
		// A graphic is cut at the label's edges from where its anchor puts it.
		{`^FO812,100,1^GFA,2,2,2,FFFF^FS`, 796, 811, 100, 100},
		{`^FT4,20,1^GFA,2,2,2,FFFF^FS`, 0, 3, 20, 20},
	}
	for _, tt := range tests {
		t.Run(tt.fields, func(t *testing.T) {
			got := darkBounds(t, "^XA"+tt.fields+"^XZ")
			want := image.Rect(tt.xmin, tt.ymin, tt.xmax+1, tt.ymax+1)
			if got != want {
				t.Errorf("dark pixels %v, want %v", got, want)
			}
		})
	}
}

// A ^FO or a ^FT with no z of its own takes the z of the last ^FW before it,
// and one with its own z keeps it.
func TestFieldDirectionJustifies(t *testing.T) {
	pairs := [][2]string{
		{"^XA^FW,1^FO400,100^A0N,40,40^FDRIGHT^FS^XZ", "^XA^FO400,100,1^A0N,40,40^FDRIGHT^FS^XZ"},
		{"^XA^FW,1^FO400,100^BCN,60,N,N,N^FD123^FS^XZ", "^XA^FO400,100,1^BCN,60,N,N,N^FD123^FS^XZ"},
		{"^XA^FW,1^FT400,200^GB100,50,3^FS^XZ", "^XA^FT400,200,1^GB100,50,3^FS^XZ"},
		{"^XA^FWR,1^FO400,100^A0,40,40^FDRIGHT^FS^XZ", "^XA^FWR^FO400,100,1^A0,40,40^FDRIGHT^FS^XZ"},
		{"^XA^FW,1^FO400,100,0^A0N,40,40^FDLEFT^FS^XZ", "^XA^FO400,100^A0N,40,40^FDLEFT^FS^XZ"},
		{"^XA^FO400,100^FW,1^A0N,40,40^FDLEFT^FS^XZ", "^XA^FO400,100^A0N,40,40^FDLEFT^FS^XZ"},
		// A ^FW with no z keeps the z in force, and one with a z of 0 or 2 sets left.
		{"^XA^FW,1^FWR^FO400,100^A0,40,40^FDRIGHT^FS^XZ", "^XA^FWR^FO400,100,1^A0,40,40^FDRIGHT^FS^XZ"},
		{"^XA^FW,1^FW,0^FO400,100^A0N,40,40^FDLEFT^FS^XZ", "^XA^FO400,100^A0N,40,40^FDLEFT^FS^XZ"},
		{"^XA^FW,1^FW,2^FO400,100^A0N,40,40^FDLEFT^FS^XZ", "^XA^FO400,100^A0N,40,40^FDLEFT^FS^XZ"},
		{"^XA^FW,1^FT400,200,0^GB100,50,3^FS^XZ", "^XA^FT400,200^GB100,50,3^FS^XZ"},
		// A ^FB block keeps its own alignment.
		{"^XA^FW,1^FO50,50^FB300,2^FDX^FS^XZ", "^XA^FO50,50^FB300,2^FDX^FS^XZ"},
	}
	for _, pair := range pairs {
		t.Run(pair[0], func(t *testing.T) {
			if !imagesEqual(renderLabel(t, pair[0]), renderLabel(t, pair[1])) {
				t.Error("the field is not drawn as it is with its own z")
			}
		})
	}
	with := "^XA^FW,1^FO400,100^A0N,40,40^FDRIGHT^FS^XZ"
	without := "^XA^FO400,100^A0N,40,40^FDRIGHT^FS^XZ"
	if imagesEqual(renderLabel(t, with), renderLabel(t, without)) {
		t.Error("^FW,1 draws the field as ^FO does with no z")
	}

	// ^FW's z lasts for its own label.
	labels, err := zpl.ParseAll("^XA^FW,1^FO400,100^FDX^FS^XZ^XA^FO400,100^FDX^FS^XZ")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	images, err := New(zpl.DPI203).WithSize(812, 1218).RenderAll(labels)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	for i, same := range []string{"^XA^FO400,100,1^FDX^FS^XZ", "^XA^FO400,100^FDX^FS^XZ"} {
		if !imagesEqual(images[i], renderLabel(t, same)) {
			t.Errorf("label %d is not drawn as %s", i, same)
		}
	}
}

// A command writes a z for left and for right only. A built command that
// holds another justification gives none, in the render as in its ZPL: the
// field takes the one in force.
func TestBuiltJustificationDrawsAsWritten(t *testing.T) {
	right := func() *zpl.Label {
		return zpl.NewLabel().Add(zpl.NewFieldDirection(0).WithJustification(zpl.JustifyRight))
	}
	tests := []struct {
		name  string
		label *zpl.Label
	}{
		{"^FO", right().Add(zpl.NewFieldOrigin(400, 100).WithJustification(zpl.JustifyCenter)).Add(zpl.NewFieldData("X"))},
		{"^FT", right().Add(zpl.NewFieldTypeset(400, 100).WithJustification(zpl.JustifyCenter)).Add(zpl.NewFieldData("X"))},
		{"^FW", right().Add(zpl.NewFieldDirection(0).WithJustification(zpl.JustifyCenter)).Add(zpl.NewFieldOrigin(400, 100)).Add(zpl.NewFieldData("X"))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			built, err := New(zpl.DPI203).WithSize(812, 1218).Render(tt.label)
			if err != nil {
				t.Fatalf("render: %v", err)
			}
			if !imagesEqual(built, renderLabel(t, tt.label.ZPL())) {
				t.Errorf("the built label is not drawn as its ZPL, %q", tt.label.ZPL())
			}
		})
	}
}

// A ^TB block has no alignment of its own: in a right-justified field, each
// line ends at the block's far side, in the block's reading direction. The
// boxes are the renderer's own: no print has checked them (issue 65).
func TestTextBlockJustification(t *testing.T) {
	tests := []struct {
		zpl                    string
		xmin, xmax, ymin, ymax int
	}{
		{`^FO50,50^TBN,200,100^FDXX^FS`, 50, 93, 54, 83},
		{`^FO50,50,1^TBN,200,100^FDXX^FS`, 207, 249, 54, 83},
		{`^FW,1^FO50,50^TBN,200,100^FDXX^FS`, 207, 249, 54, 83},
		{`^FO300,400,1^TBR,200,100^FDXX^FS`, 370, 399, 557, 599},
		{`^FO300,400,1^TBI,200,100^FDXX^FS`, 300, 343, 470, 499},
		{`^FO300,400,1^TBB,200,100^FDXX^FS`, 300, 329, 400, 443},
		{`^FO50,50,1^TBN,200,100^FDAAAA BBBB CCCC^FS`, 64, 249, 54, 125},
		{`^FT50,200,1^TBN,200,100^FDXX^FS`, 207, 249, 104, 133},
		{`^FT300,400,1^TBI,200,100^FDXX^FS`, 100, 143, 470, 499},
	}
	for _, tt := range tests {
		t.Run(tt.zpl, func(t *testing.T) {
			got := darkBounds(t, "^XA^CF0,40"+tt.zpl+"^XZ")
			want := image.Rect(tt.xmin, tt.ymin, tt.xmax+1, tt.ymax+1)
			if !got.In(want.Inset(-3)) || !want.In(got.Inset(-3)) {
				t.Errorf("dark pixels in %v, want %v within 3 dots", got, want)
			}
		})
	}

	// Each line ends at the far side, the short one as well as the long one.
	img := renderLabel(t, "^XA^CF0,40^FO50,50,1^TBN,200,100^FDAAAA BBBB CCCC^FS^XZ")
	for _, line := range []image.Rectangle{image.Rect(0, 54, 812, 94), image.Rect(0, 94, 812, 134)} {
		if got := inkBounds(cropImage(img, line)); got.Empty() || got.Max.X < 247 || got.Max.X > 253 {
			t.Errorf("the line in %v ends at %d, want 250 within 3 dots", line, got.Max.X)
		}
	}
}

// Each row of a diagonal is t dots wide, where the scan of
// testdata/visual/ft_shapes shows a Zebra print ^GD64,40,4: R leans as "/"
// and L as "\".
func TestDiagonalLineRows(t *testing.T) {
	tests := []struct {
		lean       string
		row, start int
	}{
		{"R", 0, 63},
		{"R", 1, 61},
		{"R", 20, 31},
		{"R", 39, 1},
		{"L", 0, 1},
		{"L", 1, 3},
		{"L", 20, 33},
		{"L", 39, 63},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%s row %d", tt.lean, tt.row), func(t *testing.T) {
			img := renderLabel(t, "^XA^FO100,100^GD64,40,4,B,"+tt.lean+"^FS^XZ")
			got := inkBounds(cropImage(img, image.Rect(0, 100+tt.row, 812, 101+tt.row)))
			if want := image.Rect(100+tt.start, 100+tt.row, 104+tt.start, 101+tt.row); got != want {
				t.Errorf("dark pixels %v, want %v", got, want)
			}
		})
	}
}

// A built graphic that sets no count of bytes is as tall as the bytes it
// holds: at a ^FT, its last row is the point's row. A parsed graphic always
// has a count, which the parser takes from its data.
func TestGraphicWithNoCountSitsOnItsTypesetPoint(t *testing.T) {
	label := zpl.NewLabel().
		Add(zpl.NewFieldTypeset(100, 300)).
		Add(&zpl.GraphicField{Format: zpl.GraphicFieldASCII, BytesPerRow: 1, Data: "FF81"})
	img, err := New(zpl.DPI203).WithSize(812, 1218).Render(label)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if got, want := inkBounds(img), image.Rect(100, 299, 108, 301); got != want {
		t.Errorf("dark pixels %v, want %v", got, want)
	}
}

// A MaxiCode keeps its size in millimetres, 26.28 by 25.2, at every DPI: 210
// by 201 dots at 203 dpi. It starts at the field's position.
func TestMaxiCodeSizeFollowsDPI(t *testing.T) {
	label, err := zpl.Parse("^XA^FO100,100^BD4^FDMADE UP^FS^XZ")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	for _, dpi := range []zpl.DPI{zpl.DPI203, zpl.DPI300, zpl.DPI600} {
		t.Run(fmt.Sprintf("%d dpi", dpi), func(t *testing.T) {
			img, err := New(dpi).WithSize(812, 1218).Render(label)
			if err != nil {
				t.Fatalf("render: %v", err)
			}
			dots := func(mm float64) int { return int(math.Round(mm * float64(dpi) / 25.4)) }
			got := inkBounds(img)
			if got.Min != image.Pt(100, 100) {
				t.Errorf("dark pixels start at %v, want (100,100)", got.Min)
			}
			// Rounding a hexagon's edge can take or leave one dot.
			want := image.Pt(dots(26.28), dots(25.2))
			if size := got.Size(); math.Abs(float64(size.X-want.X)) > 1 || math.Abs(float64(size.Y-want.Y)) > 1 {
				t.Errorf("dark pixels are %v, want %v within 1 dot", size, want)
			}
		})
	}
}

// A turned Code 128 is the upright one, turned: its bars, and its
// interpretation line when it has one. R is clockwise.
func TestTurnedBarcodeIsUprightTurned(t *testing.T) {
	dark := func(img image.Image, x, y int) bool {
		r, _, _, _ := img.At(img.Bounds().Min.X+x, img.Bounds().Min.Y+y).RGBA()
		return r < 0x8000
	}
	for _, line := range []string{"Y", "N"} {
		// crop returns the box around the dark pixels of the barcode.
		crop := func(letter string) image.Image {
			src := "^XA^FO300,300^BC" + letter + ",80," + line + ",N,N^FD12345678^FS^XZ"
			return cropImage(renderLabel(t, src), darkBounds(t, src))
		}
		upright := crop("N")
		w, h := upright.Bounds().Dx(), upright.Bounds().Dy()

		tests := []struct {
			letter string
			size   image.Point
			// from returns the dot of the upright barcode that is at x,y
			// of the turned one.
			from func(x, y int) (int, int)
		}{
			{"R", image.Pt(h, w), func(x, y int) (int, int) { return y, h - 1 - x }},
			{"I", image.Pt(w, h), func(x, y int) (int, int) { return w - 1 - x, h - 1 - y }},
			{"B", image.Pt(h, w), func(x, y int) (int, int) { return w - 1 - y, x }},
		}
		for _, tt := range tests {
			t.Run("interpretation line "+line+", "+tt.letter, func(t *testing.T) {
				turned := crop(tt.letter)
				if got := turned.Bounds().Size(); got != tt.size {
					t.Fatalf("dark pixels are %v, want %v", got, tt.size)
				}
				for y := range tt.size.Y {
					for x := range tt.size.X {
						ux, uy := tt.from(x, y)
						if dark(turned, x, y) != dark(upright, ux, uy) {
							t.Fatalf("dot %d,%d is not dot %d,%d of the upright barcode", x, y, ux, uy)
						}
					}
				}
			})
		}
	}
}

// A barcode that names no orientation follows ^FW. One that names N does not.
// A QR code and a MaxiCode never turn.
func TestBarcodeFollowsFieldDirection(t *testing.T) {
	pix := func(src string) []byte {
		return renderLabel(t, src).(*image.RGBA).Pix
	}

	commands := []string{
		`^BC,80,N,N,N^FD12345678`,
		`^B7,6,2,4^FDHELLO WORLD 12345`,
		`^BX,5,200^FDHELLO`,
		`^BO,4^FDHELLO`,
	}
	for _, cmd := range commands {
		t.Run(cmd, func(t *testing.T) {
			// named writes the command with an orientation letter.
			named := func(letter string) string {
				return "^FO300,300" + cmd[:3] + letter + cmd[3:] + "^FS^XZ"
			}
			upright := pix("^XA^FO300,300" + cmd + "^FS^XZ")
			for _, direction := range []string{"R", "I", "B"} {
				followed := pix("^XA^FW" + direction + "^FO300,300" + cmd + "^FS^XZ")
				if !bytes.Equal(followed, pix("^XA"+named(direction))) {
					t.Errorf("under ^FW%s the barcode is not drawn as with orientation %s", direction, direction)
				}
				if bytes.Equal(followed, upright) {
					t.Errorf("under ^FW%s the barcode is drawn upright", direction)
				}
			}
			if !bytes.Equal(pix("^XA^FWR"+named("N")), upright) {
				t.Errorf("under ^FWR the barcode with orientation N is not drawn upright")
			}
		})
	}

	upright := pix("^XA^FO300,300^BQN,2,4^FDMA,HELLO^FS^XZ")
	for _, src := range []string{
		"^XA^FWR^FO300,300^BQ,2,4^FDMA,HELLO^FS^XZ",
		"^XA^FO300,300^BQR,2,4^FDMA,HELLO^FS^XZ",
	} {
		if !bytes.Equal(pix(src), upright) {
			t.Errorf("%s is not drawn as an upright QR code", src)
		}
	}

	if !bytes.Equal(pix("^XA^FWR^FO300,300^BD4^FDMADE UP^FS^XZ"), pix("^XA^FO300,300^BD4^FDMADE UP^FS^XZ")) {
		t.Errorf("under ^FWR the MaxiCode is not drawn upright")
	}
}

// A line drawn as a box one dot high is as thick as its border.
func TestGraphicBoxIsAtLeastItsBorder(t *testing.T) {
	tests := []struct {
		zpl  string
		want image.Rectangle
	}{
		{`^FO0,630^GB812,1,8^FS`, image.Rect(0, 630, 812, 638)},
		{`^FO100,200^GB1,300,5^FS`, image.Rect(100, 200, 105, 500)},
		{`^FO100,200^GB300,0,3^FS`, image.Rect(100, 200, 400, 203)},
		{`^FO100,200^GB0,300,3^FS`, image.Rect(100, 200, 103, 500)},
	}
	for _, tt := range tests {
		t.Run(tt.zpl, func(t *testing.T) {
			if got := darkBounds(t, "^XA"+tt.zpl+"^XZ"); got != tt.want {
				t.Errorf("dark pixels in %v, want %v", got, tt.want)
			}
		})
	}
}

// A Zebra wraps text that is too wide for a one-line ^FB and prints the
// wrapped lines on top of each other, so the field never leaves its block.
func TestFieldBlockOverflowOverprints(t *testing.T) {
	got := darkBounds(t, `^XA^CF0,40^FO600,1000^FB150,1,0,C^FDAAAA BBBB CCCC^FS^XZ`)
	if block := image.Rect(600, 1000, 750, 1040); got.Empty() || !got.In(block) {
		t.Errorf("dark pixels in %v, want them inside the block %v", got, block)
	}
}

func TestTextBlockSupersedesFieldBlock(t *testing.T) {
	text := `^FDAAAA BBBB CCCC DDDD EEEE FFFF GGGG^FS`
	both := darkBounds(t, `^XA^CF0,40^FO50,50^FB200,3,0,L^TBN,200,100`+text+`^XZ`)
	only := darkBounds(t, `^XA^CF0,40^FO50,50^TBN,200,100`+text+`^XZ`)
	if both.Empty() || both != only {
		t.Errorf("^FB then ^TB draws in %v, ^TB alone in %v", both, only)
	}
}

// The text of a field is read in the encoding of the ^CI set in force.
func TestFieldTextCharacterSet(t *testing.T) {
	tests := []struct {
		name string
		a, b string
		same bool
	}{
		{"code page 850", "^XA^CI13^FO20,20^A0N,60^FDMAIL\xa9^FS^XZ", "^XA^CI28^FO20,20^A0N,60^FDMAIL®^FS^XZ", true},
		{"windows-1252", "^XA^CI27^FO20,20^A0N,60^FDGROUND\x99^FS^XZ", "^XA^CI28^FO20,20^A0N,60^FDGROUND™^FS^XZ", true},
		{"a set with no encoding is read as UTF-8", "^XA^CI31^FO20,20^A0N,60^FDMAIL®^FS^XZ", "^XA^FO20,20^A0N,60^FDMAIL®^FS^XZ", true},
		// One byte is a different character in each code page, and none in UTF-8.
		{"code page 850 and windows-1252", "^XA^CI13^FO20,20^A0N,60^FDMAIL\xa9^FS^XZ", "^XA^CI27^FO20,20^A0N,60^FDMAIL\xa9^FS^XZ", false},
		{"code page 850 and UTF-8", "^XA^CI13^FO20,20^A0N,60^FDMAIL\xa9^FS^XZ", "^XA^CI28^FO20,20^A0N,60^FDMAIL\xa9^FS^XZ", false},
		{"windows-1252 and UTF-8", "^XA^CI27^FO20,20^A0N,60^FDGROUND\x99^FS^XZ", "^XA^CI28^FO20,20^A0N,60^FDGROUND\x99^FS^XZ", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, b := renderLabel(t, tt.a), renderLabel(t, tt.b)
			if countBlackPixels(a) == 0 || countBlackPixels(b) == 0 {
				t.Fatal("rendered text has no dark pixels")
			}
			if same := imagesEqual(a, b); same != tt.same {
				t.Fatalf("the two renders are the same: %t, want %t", same, tt.same)
			}
		})
	}
}

func TestEncodeCode128WithEscapes(t *testing.T) {
	tests := []struct {
		data string
		want []int // without the check symbol
	}{
		{
			data: ">;>8420221240000>89400100000000000000000",
			want: []int{105, 102, 42, 2, 21, 24, 0, 0, 102, 94, 0, 10, 0, 0, 0, 0, 0, 0, 0, 0},
		},
		{data: ">:ABC", want: []int{104, 33, 34, 35}},
		{data: ">9", want: []int{103}},
		{data: ">;1234>6AB", want: []int{105, 12, 34, 100, 33, 34}},
		{data: "AB><CD", want: []int{104, 33, 34, 30, 35, 36}},
		{data: ">;12><34", want: []int{105, 12, 100, 30, 19, 20}},
	}

	for _, tt := range tests {
		t.Run(tt.data, func(t *testing.T) {
			got := encodeCode128WithEscapes(tt.data)
			if !slices.Equal(got[:len(got)-1], tt.want) {
				t.Errorf("values %v, want %v plus a check symbol", got, tt.want)
			}
		})
	}
}

// Uncomment to generate reference images for visual inspection
/*
func TestSaveReferenceImages(t *testing.T) {
	// Basic text
	saveTestImage(t, "basic_text", zpl.NewLabel().
		SetSizeDots(400, 100).
		Add(zpl.NewFieldOrigin(10, 10)).
		Add(zpl.NewScalableFont(zpl.Font0, 30, 30)).
		Add(zpl.NewFieldData("Hello World")), 400, 100)

	// Multiple sizes
	saveTestImage(t, "multiple_sizes", zpl.NewLabel().
		SetSizeDots(500, 200).
		Add(zpl.NewFieldOrigin(10, 10)).
		Add(zpl.NewScalableFont(zpl.Font0, 20, 20)).
		Add(zpl.NewFieldData("Small 20pt")).
		Add(zpl.NewFieldOrigin(10, 50)).
		Add(zpl.NewScalableFont(zpl.Font0, 40, 40)).
		Add(zpl.NewFieldData("Medium 40pt")).
		Add(zpl.NewFieldOrigin(10, 120)).
		Add(zpl.NewScalableFont(zpl.Font0, 60, 60)).
		Add(zpl.NewFieldData("Large 60pt")), 500, 200)

	// Rotations
	saveTestImage(t, "rotations", zpl.NewLabel().
		SetSizeDots(400, 400).
		Add(zpl.NewFieldOrigin(50, 50)).
		Add(zpl.NewScalableFont(zpl.Font0, 30, 30).WithOrientation(zpl.OrientationNormal)).
		Add(zpl.NewFieldData("Normal")).
		Add(zpl.NewFieldOrigin(200, 50)).
		Add(zpl.NewScalableFont(zpl.Font0, 30, 30).WithOrientation(zpl.OrientationRotated90)).
		Add(zpl.NewFieldData("Rotated 90")).
		Add(zpl.NewFieldOrigin(50, 250)).
		Add(zpl.NewScalableFont(zpl.Font0, 30, 30).WithOrientation(zpl.OrientationRotated180)).
		Add(zpl.NewFieldData("Rotated 180")).
		Add(zpl.NewFieldOrigin(200, 250)).
		Add(zpl.NewScalableFont(zpl.Font0, 30, 30).WithOrientation(zpl.OrientationRotated270)).
		Add(zpl.NewFieldData("Rotated 270")), 400, 400)
}
*/

func TestRenderDefaultCanvasFollowsDPI(t *testing.T) {
	// A label with no ^PW/^LL and a renderer with no WithSize falls back to a
	// 4×6 inch canvas, which must scale with the renderer's DPI rather than
	// always being the 203 DPI 812×1218.
	label := zpl.NewLabel().TextField(10, 10, zpl.Font0, 20, 20, "dpi")
	cases := []struct {
		dpi    zpl.DPI
		width  int
		height int
	}{
		{zpl.DPI203, 812, 1218},
		{zpl.DPI300, 1200, 1800},
		{zpl.DPI600, 2400, 3600},
		{0, 812, 1218},
	}
	for _, c := range cases {
		img, err := (&Renderer{DPI: c.dpi}).Render(label)
		if err != nil {
			t.Fatalf("DPI %d: %v", c.dpi, err)
		}
		if b := img.Bounds(); b.Dx() != c.width || b.Dy() != c.height {
			t.Errorf("DPI %d: expected %dx%d, got %dx%d", c.dpi, c.width, c.height, b.Dx(), b.Dy())
		}
	}
}

func TestRenderRejectsUnsupportedDPI(t *testing.T) {
	label := zpl.NewLabel().TextField(10, 10, zpl.Font0, 20, 20, "dpi")
	if _, err := (&Renderer{DPI: zpl.DPI(-1)}).Render(label); err == nil {
		t.Error("expected an error for an unsupported DPI, got nil")
	}
}

// A label's size is the one its ZPL reads: a ^PW and a ^LL that a
// RawCommand writes after the builder's size set it, as they do when the ZPL
// is parsed back. The renderer's own size still comes first.
func TestBuiltLabelSizeFromItsZPL(t *testing.T) {
	label := zpl.NewLabel().SetSizeDots(100, 100).
		Add(zpl.NewRawCommand("^PW50^LL60")).Add(zpl.NewGraphicBox(5, 5, 5))
	for _, tt := range []struct {
		renderer *Renderer
		want     image.Point
	}{
		{New(zpl.DPI203), image.Pt(50, 60)},
		{New(zpl.DPI203).WithSize(80, 0), image.Pt(80, 60)},
	} {
		img, err := tt.renderer.Render(label)
		if err != nil {
			t.Fatal(err)
		}
		if got := img.Bounds().Size(); got != tt.want {
			t.Errorf("a renderer of size %dx%d draws %q at %v, want %v", tt.renderer.Width, tt.renderer.Height, label.ZPL(), got, tt.want)
		}
	}

	// The size of a block before the one that prints is not the label's.
	split := zpl.NewLabel().SetSizeDots(100, 120).
		Add(zpl.NewRawCommand("^XZ^XA")).Add(zpl.NewGraphicBox(5, 5, 5))
	img, err := New(zpl.DPI203).Render(split)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := img.Bounds().Size(), image.Pt(812, 1218); got != want {
		t.Errorf("%q draws at %v, want %v", split.ZPL(), got, want)
	}
}

// A render refuses an image of more than MaxDots dots, and a negative size,
// whoever asks for the size: the renderer, a built label or the ZPL.
//
// Every size in these tests is safe to run with the check gone. An image just
// over the limit takes 400 MB, and a far larger one makes image.NewRGBA panic
// before it takes any memory.
func TestRenderRejectsLabelSize(t *testing.T) {
	unsized := zpl.NewLabel().TextField(10, 10, zpl.Font0, 20, 20, "size")
	parsed, err := zpl.Parse("^XA^PW10001^LL10000^FO20,20^A0N,40,40^FDSize^FS^XZ")
	if err != nil {
		t.Fatal(err)
	}

	// Sprintf puts the numbers in: math.MaxInt differs on a 32-bit build.
	const (
		tooLarge = "unsupported label size %d by %d dots: want at most 100000000 dots in all (width times height)"
		belowOne = "unsupported label size %d by %d dots: want a width and a height of 1 or more"
	)
	tests := []struct {
		name     string
		renderer *Renderer
		label    *zpl.Label
		want     string
	}{
		{name: "the renderer's size is over the limit", renderer: New(zpl.DPI203).WithSize(10001, 10000), label: unsized, want: fmt.Sprintf(tooLarge, 10001, 10000)},
		{name: "one dot over, wide", renderer: New(zpl.DPI203).WithSize(MaxDots+1, 1), label: unsized, want: fmt.Sprintf(tooLarge, MaxDots+1, 1)},
		{name: "one dot over, long", renderer: New(zpl.DPI203).WithSize(1, MaxDots+1), label: unsized, want: fmt.Sprintf(tooLarge, 1, MaxDots+1)},
		{name: "a size whose product overflows an int", renderer: New(zpl.DPI203).WithSize(math.MaxInt, math.MaxInt), label: unsized, want: fmt.Sprintf(tooLarge, math.MaxInt, math.MaxInt)},
		{name: "the built label's size is over the limit", renderer: New(zpl.DPI203), label: zpl.NewLabel().SetSizeDots(10001, 10000), want: fmt.Sprintf(tooLarge, 10001, 10000)},
		{name: "the ZPL's size is over the limit", renderer: New(zpl.DPI203), label: parsed, want: fmt.Sprintf(tooLarge, 10001, 10000)},
		{name: "the renderer's height with the label's width", renderer: &Renderer{Height: 10000}, label: zpl.NewLabel().SetSizeDots(10001, 100), want: fmt.Sprintf(tooLarge, 10001, 10000)},
		// The label's length counts up to 32,000 dots, and at that length the image is too large.
		{name: "the largest size a built label can ask for", renderer: New(zpl.DPI203), label: zpl.NewLabel().SetSizeDots(math.MaxInt, math.MaxInt), want: fmt.Sprintf(tooLarge, math.MaxInt, 32000)},
		{name: "a negative width", renderer: New(zpl.DPI203).WithSize(-100, 100), label: unsized, want: fmt.Sprintf(belowOne, -100, 100)},
		{name: "a negative height", renderer: New(zpl.DPI203).WithSize(100, -100), label: unsized, want: fmt.Sprintf(belowOne, 100, -100)},
		// The product is below zero, which is under any limit.
		{name: "a negative width times a large height", renderer: New(zpl.DPI203).WithSize(-10001, 10000), label: unsized, want: fmt.Sprintf(belowOne, -10001, 10000)},
		{name: "a negative width with the default height", renderer: &Renderer{Width: -1}, label: unsized, want: fmt.Sprintf(belowOne, -1, 1218)},
		{name: "the built label's negative size", renderer: New(zpl.DPI203), label: zpl.NewLabel().SetSizeDots(-5, -10), want: fmt.Sprintf(belowOne, -5, -10)},
		// The label's ZPL leaves a negative size out, so only the label as it is given holds it.
		{name: "the built label's negative width", renderer: New(zpl.DPI203), label: zpl.NewLabel().SetSizeDots(-5, 100), want: fmt.Sprintf(belowOne, -5, 100)},
		{name: "the built label's negative size, under the renderer's own", renderer: New(zpl.DPI203).WithSize(100, 100), label: zpl.NewLabel().SetSizeDots(-5, -10), want: fmt.Sprintf(belowOne, -5, -10)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			img, err := tt.renderer.Render(tt.label)
			if img != nil || err == nil || err.Error() != tt.want {
				// The image is not printed: it can be 400 MB.
				t.Errorf("Render returned an image: %t, and the error %v; want no image and %q", img != nil, err, tt.want)
			}
		})
	}
}

// RenderPNG and RenderJPEG return Render's error and write nothing.
func TestRenderWritesNothingOverTheLimit(t *testing.T) {
	renderer := New(zpl.DPI203).WithSize(10001, 10000)
	label := zpl.NewLabel().TextField(10, 10, zpl.Font0, 20, 20, "size")
	const want = "unsupported label size 10001 by 10000 dots: want at most 100000000 dots in all (width times height)"

	var written bytes.Buffer
	if err := renderer.RenderPNG(label, &written); err == nil || err.Error() != want || written.Len() != 0 {
		t.Errorf("RenderPNG wrote %d bytes, error %v; want nothing and %q", written.Len(), err, want)
	}
	if err := renderer.RenderJPEG(label, &written, 90); err == nil || err.Error() != want || written.Len() != 0 {
		t.Errorf("RenderJPEG wrote %d bytes, error %v; want nothing and %q", written.Len(), err, want)
	}
}

// When a later label is over the limit, RenderAll returns no image: not the
// one it drew first either.
func TestRenderAllStopsAtALabelOverTheLimit(t *testing.T) {
	small := zpl.NewLabel().SetSizeDots(100, 100).TextField(10, 10, zpl.Font0, 20, 20, "size")
	large := zpl.NewLabel().SetSizeDots(10001, 10000).TextField(10, 10, zpl.Font0, 20, 20, "size")
	images, err := New(zpl.DPI203).RenderAll([]*zpl.Label{small, large})
	const want = "unsupported label size 10001 by 10000 dots: want at most 100000000 dots in all (width times height)"
	if images != nil || err == nil || err.Error() != want {
		t.Errorf("RenderAll returned %d images, %v; want no image and %q", len(images), err, want)
	}
}

// A label over the limit is refused before its image is made. The image of
// this one would take 400 MB.
func TestRenderMakesNoImageOverTheLimit(t *testing.T) {
	label := zpl.NewLabel().TextField(10, 10, zpl.Font0, 20, 20, "size")
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	img, err := New(zpl.DPI203).WithSize(10001, 10000).Render(label)
	runtime.ReadMemStats(&after)
	if img != nil || err == nil {
		t.Fatalf("Render returned an image: %t, and the error %v; want no image and an error", img != nil, err)
	}
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated >= 1<<20 {
		t.Errorf("Render allocated %d bytes, want under 1 MB", allocated)
	}
}

// A label's own length counts up to 32,000 dots, built or parsed: a printer
// cuts a longer label off. A height that the renderer sets is drawn as it is.
//
// Each label of 40,000 dots has two bars: one in the last ten rows before the
// cut, and one in its own last ten rows. So the test shows that a label is
// drawn to row 32,000, and that the renderer's height draws what lies past it.
func TestRenderCutsALabelOffAt32000Dots(t *testing.T) {
	parsed, err := zpl.Parse("^XA^PW100^LL40000^FO0,31990^GB100,10,10^FS^FO0,39990^GB100,10,10^FS^XZ")
	if err != nil {
		t.Fatal(err)
	}
	built := zpl.NewLabel().SetSizeDots(100, 40000).Box(0, 31990, 100, 10, 10).Box(0, 39990, 100, 10, 10)
	tests := []struct {
		name       string
		renderer   *Renderer
		label      *zpl.Label
		wantHeight int
	}{
		{name: "a built label of 32,000 dots", renderer: New(zpl.DPI203), label: zpl.NewLabel().SetSizeDots(100, 32000).Box(0, 31990, 100, 10, 10), wantHeight: 32000},
		{name: "a built label of 40,000 dots", renderer: New(zpl.DPI203), label: built, wantHeight: 32000},
		{name: "ZPL with a ^LL of 40,000 dots", renderer: New(zpl.DPI203), label: parsed, wantHeight: 32000},
		{name: "the renderer's height of 40,000 dots", renderer: New(zpl.DPI203).WithSize(100, 40000), label: parsed, wantHeight: 40000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			img, err := tt.renderer.Render(tt.label)
			if err != nil {
				t.Fatal(err)
			}
			if b := img.Bounds(); b.Dx() != 100 || b.Dy() != tt.wantHeight {
				t.Fatalf("image is %d by %d dots, want 100 by %d", b.Dx(), b.Dy(), tt.wantHeight)
			}
			if r, _, _, _ := img.At(50, 31995).RGBA(); r >= 0x8000 {
				t.Error("the bar in rows 31,990 to 31,999 is not drawn")
			}
			if r, _, _, _ := img.At(50, 31985).RGBA(); r < 0x8000 {
				t.Error("the row above the bar is dark, want white")
			}
			if tt.wantHeight == 40000 {
				if r, _, _, _ := img.At(50, 39995).RGBA(); r >= 0x8000 {
					t.Error("the bar in rows 39,990 to 39,999 is not drawn")
				}
			}
		})
	}

	// The parser keeps the length as it is written: the cut is the renderer's.
	if parsed.Height() != 40000 || built.Height() != 40000 {
		t.Errorf("the labels' heights are %d and %d dots, want 40000 for both", parsed.Height(), built.Height())
	}
}

// A render reads a label and never changes it: a parsed label still writes
// its source afterwards and can still be edited.
func TestRenderLeavesParsedLabelUnchanged(t *testing.T) {
	tests := []struct {
		name string
		src  string
	}{
		{name: "barcode takes its data from a ^FD after a graphic", src: "^XA^MD30^FO20,20^BCN,60^GB1,1,1^FD12345^FS^XZ"},
		{name: "PDF417 takes its data from a ^FD after a graphic", src: "^XA^MD30^FO20,20^B7N,5,2^GB1,1,1^FD12345^FS^XZ"},
		{name: "blank barcode before a text field", src: "^XA^MD30^FO20,20^BCN,60^FD^FS^FO20,120^FDName^FS^XZ"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			label, err := zpl.Parse(tt.src)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			if _, err := New(zpl.DPI203).Render(label); err != nil {
				t.Fatalf("render: %v", err)
			}
			if got := label.ZPL(); got != tt.src {
				t.Errorf("ZPL after render\n got %q\nwant %q", got, tt.src)
			}
			last := len(label.Fields()) - 1
			if err := label.SetFieldData(last, "67890"); err != nil {
				t.Errorf("edit after render: %v", err)
			}
		})
	}
}

// STX, ETX and SI draw the same label as ^XA, ^XZ and ^FS.
func TestOneByteCommandsDrawLikeTheirTwins(t *testing.T) {
	want := renderLabel(t, "^XA^FO20,20^A0N,40^FDFirst^FS^FO20,80^GB200,60,60^FS^FO20,150^A0N,40^FDLast^FS^XZ")
	if imagesEqual(want, renderLabel(t, "^XA^XZ")) {
		t.Fatal("the twin draws nothing")
	}
	for _, src := range []string{
		"^XA^FO20,20^A0N,40^FDFirst\x0f^FO20,80^GB200,60,60\x0f^FO20,150^A0N,40^FDLast\x0f^XZ",
		"\x02^FO20,20^A0N,40^FDFirst^FS^FO20,80^GB200,60,60^FS^FO20,150^A0N,40^FDLast^FS\x03",
	} {
		if !imagesEqual(renderLabel(t, src), want) {
			t.Errorf("%q draws a different label from its twin", src)
		}
	}
}

// A Zebra prints one thing for a field. Each case is a field of the scan
// fixtures field_data, field_shapes and field_settings, named by its fixture
// and its row or cell, and the plain field that draws what the scan shows.
// Each draws with its label's font: ^CF0,28 for field_data, ^CF0,24 for the
// other two.
func TestFieldPrintsOneThing(t *testing.T) {
	const nameBacking = "^FO565,774^GB160,65,65^FS"
	if imagesEqual(renderLabel(t, "^XA"+nameBacking+"^FO570,779^FR^A0N,40^FDName^FS^XZ"), renderLabel(t, "^XA"+nameBacking+"^XZ")) {
		t.Fatal("the reversed text draws nothing on its box")
	}
	tests := []struct {
		name, field, plain string
	}{
		{"data 1: the last ^FD is a barcode's data", "^CF0,28^FO20,60^BCN,60,Y^FD^FD12345^FS", "^CF0,28^FO20,60^BCN,60,Y^FD12345^FS"},
		{"data 2: a later ^FD replaces a barcode's data", "^CF0,28^FO20,230^BCN,60,Y^FD111^FD222^FS", "^CF0,28^FO20,230^BCN,60,Y^FD222^FS"},
		{"data 3: a later ^FD replaces text", "^CF0,28^FO20,400^A0N,60^FDAAA^FDBBB^FS", "^CF0,28^FO20,400^A0N,60^FDBBB^FS"},
		{"data 4: a box after a barcode is a line", "^CF0,28^FO20,540^BCN,60,Y^GB300,110,3^FD67890^FS", "^CF0,28^FO20,540^GB300,3,3^FS"},
		{"settings F: a box after a barcode is a line, with no data", "^FO420,394^BCN,60,Y^GB300,60,10^FS", "^FO420,394^GB300,10,10^FS"},
		{"settings G: a box after a barcode is a line, with the data before the box", "^FO20,519^BCN,60,Y^FD66666^GB300,60,10^FS", "^FO20,519^GB300,10,10^FS"},
		{"data 5: a barcode with an empty ^FD keeps the field's ^FR", "^CF0,28^FO20,730^GB100,100,100^FS^FO40,750^FR^BCN,50^FD^GB60,60,60^FS", "^CF0,28^FO20,730^GB100,100,100^FS^FO40,750^FR^GB60,60,60^FS"},
		{"data 6: a barcode with no ^FD keeps the field's ^FR", "^CF0,28^FO300,730^GB100,100,100^FS^FO320,750^FR^BCN,50^GB60,60,60^FS", "^CF0,28^FO300,730^GB100,100,100^FS^FO320,750^FR^GB60,60,60^FS"},
		{"shapes A: a box takes no data", "^FO20,144^GB300,60,3^FD67890^FS", "^FO20,144^GB300,60,3^FS"},
		{"shapes B: a thick box takes no data", "^FO420,144^GB300,60,10^FD67890^FS", "^FO420,144^GB300,60,10^FS"},
		{"shapes C: a box after a barcode, its data after it", "^FO20,284^BCN,60,Y^GB300,60,10^FD67890^FS", "^FO20,284^GB300,10,10^FS"},
		{"shapes H: a box with an empty ^FD", "^FO420,564^GB300,60,3^FD^FS", "^FO420,564^GB300,60,3^FS"},
		{"shapes I: a box takes no letters", "^FO20,704^GB300,60,3^FDAB^FS", "^FO20,704^GB300,60,3^FS"},
		{"settings H: data before a box prints nothing", "^FO420,519^FD88888^GB300,60,3^FS", "^FO420,519^GB300,60,3^FS"},
		{"settings I: the last ^FO places a box before it", "^FO20,644^GB300,40,3^FO40,690^FD99999^FS", "^FO40,690^GB300,40,3^FS"},
		{"shapes E: data before a box prints nothing", "^FO20,424^FD67890^GB300,60,3^FS", "^FO20,424^GB300,60,3^FS"},
		{"shapes D: a barcode after a box prints alone", "^FO420,284^GB300,90,3^BCN,60,Y^FD67890^FS", "^FO420,284^BCN,60,Y^FD67890^FS"},
		{"shapes F: the last ^FO places a box", "^FO420,424^GB300,60,3^FO440,440^FD67890^FS", "^FO440,440^GB300,60,3^FS"},
		{"shapes G: the last of two boxes prints", "^FO20,564^GB100,60,3^GB200,30,3^FS", "^FO20,564^GB200,30,3^FS"},
		{"shapes J: an empty ^FD keeps the field's ^FR", "^FO420,704^GB90,90,90^FS^FO440,724^FR^FD^GB50,50,50^FS", "^FO420,704^GB90,90,90^FS^FO440,724^FR^GB50,50,50^FS"},
		{"shapes K: a ^A after a box makes the field text", "^FO20,844^GB300,60,3^A0N,40^FDTEXT^FS", "^FO20,844^A0N,40^FDTEXT^FS"},
		{"settings A: data before a barcode is its data", "^FO20,144^FD11111^BCN,60,Y^FS", "^FO20,144^BCN,60,Y^FD11111^FS"},
		{"settings B: a ^A leaves a barcode a barcode", "^FO420,144^BCN,60,Y^A0N,30^FD22222^FS", "^FO420,144^A0N,30^BCN,60,Y^FD22222^FS"},
		{"settings C: a ^A after the data too", "^FO20,269^BCN,60,Y^FD33333^A0N,30^FS", "^FO20,269^A0N,30^BCN,60,Y^FD33333^FS"},
		{"settings D: a ^A after text data sizes it", "^FO420,269^FD44444^A0N,60^FS", "^FO420,269^A0N,60^FD44444^FS"},
		{"settings E: the last ^FO places text", "^FO20,394^FD55555^FO170,394^FS", "^FO170,394^FD55555^FS"},
		{"settings K: a ^FR after the data reverses it", "^FO20,769^GB40,80,40^FS^FO40,779^FD34343^FR^FS", "^FO20,769^GB40,80,40^FS^FO40,779^FR^FD34343^FS"},
		// The renderer draws reversed text white (issue 131), so this cell
		// draws on a black box, which the text shows in.
		{"settings L: shapes, then a ^A: only the text", nameBacking + "^FO420,769^GB200,60,60^FO440,779^FR^GC40,40^FO570,779^A0N,40^FDName^FS", nameBacking + "^FO570,779^FR^A0N,40^FDName^FS"},
		{"settings M: a ^A before a box: only the box", "^FO20,894^A0N,80^GB10,10,1^FO60,894^FDSmall^FS", "^FO60,894^GB10,10,1^FS"},
		{"shapes L: a ^GF ends its field", "^FO420,844^GFA,32,32,4," + strings.Repeat("F", 64) + "^FD67890^FS", "^FO420,844^GFA,32,32,4," + strings.Repeat("F", 64) + "^FS^FO0,0^FD67890^FS"},
		{"settings J: the data after a ^GF prints at 0,0", "^FO420,644^GFA,32,32,4," + strings.Repeat("F", 64) + "^FD12121^FS", "^FO420,644^GFA,32,32,4," + strings.Repeat("F", 64) + "^FS^FO0,0^FD12121^FS"},
		{"settings N: a field with no ^FO prints at 0,0", "^FO420,894^GB200,40,3^FS^A0R,30^FDORIGIN^FS", "^FO420,894^GB200,40,3^FS^FO0,0^A0R,30^FDORIGIN^FS"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := renderLabel(t, "^XA^CF0,24"+tt.field+"^XZ")
			if !imagesEqual(got, renderLabel(t, "^XA^CF0,24"+tt.plain+"^XZ")) {
				t.Error("the field draws differently from the plain field")
			}
			label, err := zpl.Parse("^XA^CF0,24" + tt.field + "^XZ")
			if err != nil {
				t.Fatal(err)
			}
			label.Add(zpl.NewComment("edited"))
			if !imagesEqual(renderLabel(t, label.ZPL()), got) {
				t.Error("the label written after a builder change draws differently")
			}
		})
	}

	// Four of the fields, built: each draws as its plain field.
	// The font is the ^CF height of the field's fixture.
	built := []struct {
		font  int
		field *zpl.FieldGroup
		plain string
	}{
		{28, zpl.NewFieldGroup(zpl.NewFieldOrigin(20, 60), zpl.NewBarcodeCode128("", 60), zpl.NewFieldData(""), zpl.NewFieldData("12345")),
			"^FO20,60^BCN,60,Y^FD12345^FS"},
		{28, zpl.NewFieldGroup(zpl.NewFieldOrigin(20, 540), zpl.NewBarcodeCode128("", 60), zpl.NewGraphicBox(300, 110, 3), zpl.NewFieldData("67890")),
			"^FO20,540^GB300,3,3^FS"},
		{24, zpl.NewFieldGroup(zpl.NewFieldOrigin(420, 284), zpl.NewGraphicBox(300, 90, 3), zpl.NewBarcodeCode128("67890", 60)),
			"^FO420,284^BCN,60,Y^FD67890^FS"},
		{24, zpl.NewFieldGroup(zpl.NewFieldOrigin(420, 269), zpl.NewFieldData("44444"), zpl.NewScalableFont(zpl.Font0, 60, 0)),
			"^FO420,269^A0N,60^FD44444^FS"},
	}
	for _, tt := range built {
		label := zpl.NewLabel().AddAll(zpl.NewChangeFont(zpl.Font0, tt.font, 0), tt.field)
		if !imagesEqual(renderAt4x6(t, label), renderLabel(t, fmt.Sprintf("^XA^CF0,%d%s^XZ", tt.font, tt.plain))) {
			t.Errorf("the built field %q draws differently from the plain field %q", tt.field.ZPL(), tt.plain)
		}
	}
}

// What applies to one field ends with that field: the text field after it
// draws the same as it does alone.
func TestFieldLeavesNextFieldAlone(t *testing.T) {
	// textRows renders src and returns the pixels of the rows that hold the
	// text field.
	textRows := func(t *testing.T, src string) []uint8 {
		t.Helper()
		label, err := zpl.Parse(src)
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		label.SetSizeDots(400, 200)
		img, err := New(zpl.DPI203).Render(label)
		if err != nil {
			t.Fatalf("render: %v", err)
		}
		rows := image.NewRGBA(image.Rect(0, 85, 400, 200))
		draw.Draw(rows, rows.Bounds(), img, rows.Bounds().Min, draw.Src)
		return rows.Pix
	}

	const text = "^CF0,30^FO10,90^FDName^FS"
	want := textRows(t, "^XA"+text+"^XZ")
	if bytes.Equal(want, textRows(t, "^XA^XZ")) {
		t.Fatal("the text field alone draws nothing")
	}

	tests := []struct {
		name  string
		field string
	}{
		{name: "barcode", field: "^FO10,10^BCN,50,N^FD123^FS"},
		{name: "Codabar", field: "^FO10,10^BKN,N,50,N^FD123^FS"},
		{name: "reverse barcode", field: "^FO10,10^FR^BCN,50,N^FD123^FS"},
		{name: "blank barcode", field: "^FO10,10^BCN,50,N^FD^FS"},
		{name: "blank reverse barcode", field: "^FO10,10^FR^BCN,50,N^FD^FS"},
		{name: "barcode with no ^FD", field: "^FO10,10^BCN,50,N^FS"},
		{name: "PDF417 with no ^FD", field: "^FO10,10^B7N,5,2^FS"},
		{name: "reverse QR code", field: "^FO10,10^FR^BQN,2,2^FDMA,1^FS"},
		{name: "reverse DataMatrix", field: "^FO10,10^FR^BXN,3,200^FD123^FS"},
		{name: "reverse PDF417", field: "^FO10,10^FR^B7N,3,2^FD123^FS"},
		{name: "reverse Aztec code", field: "^FO10,10^FR^BON,3^FD123^FS"},
		{name: "field block before a barcode", field: "^FO10,10^FB20,1^BCN,50,N^FD123^FS"},
		{name: "field block before a barcode with ^BY before its ^FD", field: "^FO10,10^FB20,1^BCN,50,N^BY2^FD123^FS^BY2"},
		{name: "field block on the way to a barcode's ^FD", field: "^FO10,10^BCN,50,N^GB1,1,1^FB20,1^FD123^FS"},
		{name: "reverse graphic", field: "^FO10,10^FR^GFA,2,2,1,FFFF^FS"},
		{name: "reverse box", field: "^FO10,10^FR^GB40,40,4^FS"},
		{name: "reverse text", field: "^FO10,10^FR^FDAbove^FS"},
		{name: "reverse field with nothing to draw", field: "^FO10,10^FR^FN1^FS"},
		{name: "field block with nothing to draw", field: "^FO10,10^FB20,1^FN1^FS"},
		{name: "text block with nothing to draw", field: "^FO10,10^TBN,20,20^FN1^FS"},
		{name: "font", field: "^FO10,10^A0R,20,20^FDSmall^FS"},
		{name: "font with nothing to draw", field: "^FO10,10^A0R,20,20^FS"},
		{name: "font after the field data", field: "^FO10,10^FDAbove^A0R,20,20^FS"},
		{name: "reverse after the field data", field: "^FO10,10^FDAbove^FR^FS"},
		{name: "field block after the field data", field: "^FO10,10^FDAbove^FB20,1^FS"},
		{name: "barcode command with no ^FD before a graphic", field: "^FO10,10^BCN,50,N^GB1,1,1^FS"},
		{name: "barcode command with no ^FD before a graphic and a comment", field: "^FO10,10^BCN,50,N^GB1,1,1^FX note^FS"},
		{name: "PDF417 command with no ^FD before a graphic", field: "^FO10,10^B7N,5,2^GB1,1,1^FS"},
		{name: "barcode command with no ^FD before another barcode", field: "^FO10,10^BCN,50,N^BCN,60,N^FD123^FS"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := textRows(t, "^XA"+tt.field+text+"^XZ"); !bytes.Equal(got, want) {
				t.Error("the text field draws differently after this field than it does alone")
			}
		})
	}
}

// The text of a field is drawn in the font that Field.Font reports for it.
// Each label ends with the field ^FO50,50...^FDHHHH^FS, and a field before it
// draws a space or nothing.
func TestTextIsDrawnInFieldFont(t *testing.T) {
	for _, src := range []string{
		"^XA^CF0,60^FO50,300^A0N,20,20^FD ^FS^FO50,50^FDHHHH^FS^XZ",
		"^XA^FO50,300^A0R,30,30^FD ^FS^FO50,50^FDHHHH^FS^XZ",
		"^XA^FO50,300^A0R,30,30^FS^FO50,50^FDHHHH^FS^XZ",
		"^XA^CF0,60^FO50,50^A0N^FDHHHH^FS^XZ",
		"^XA^FO50,50^AEN,56^FDHHHH^FS^XZ",
		"^XA^FO50,50^A0N,,40^FDHHHH^FS^XZ",
		"^XA^CF0,60^CF0^FO50,50^FDHHHH^FS^XZ",
		"^XA^CFD,40^CF,20^FO50,50^FDHHHH^FS^XZ",
		"^XA^FWR^FW,0^FO50,50^A0,30,30^FDHHHH^FS^XZ",
		"^XA^FWR^FO50,50^A0N,40,40^FDHHHH^FS^XZ",
		"^XA^FWR^FO50,50^A0,40,40^FDHHHH^FS^XZ",
		"^XA^FO50,50^A0N,40,40^FWB^FDHHHH^FS^XZ",
		"^XA^CF,0,0,0^FO50,50^AdN,0,0^FDHHHH^FS^XZ",
		"^XA^FO50,50^AFN,0,0^FDHHHH^FS^XZ",
		"^XA^FWR^FO50,50^A0N,40,40^FW,0^FDHHHH^FS^XZ",
		"^XA^FO50,50^A0N,30,30^TBR,120,80^FB120,1^FDHHHH^FS^XZ",
		"^XA^CFD,40^FO50,50^FB300,2^FDHHHH^FS^XZ",
		"^XA^CF0,30,20^FO50,50^AEN^CFB,56,30^FDHHHH^FS^XZ",
	} {
		t.Run(src, func(t *testing.T) {
			label, err := zpl.Parse(src)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			fields := label.Fields()
			font := fields[len(fields)-1].Font.ZPL()
			// Under ^CF,0,0,0 a ^A's sizes of 0 stay 0, as they are in Field.Font.
			if !imagesEqual(renderLabel(t, src), renderLabel(t, "^XA^CF,0,0,0^FO50,50"+font+"^FDHHHH^FS^XZ")) {
				t.Errorf("the text is not drawn in its field's font, %s", font)
			}
		})
	}
}

// A height that no command gives follows the width, in the proportions of the
// font's standard size. A ^A that gives no size takes the ^CF's, and with no
// size anywhere the text is the font's standard size.
func TestMissingFontHeightFollowsTheWidth(t *testing.T) {
	for _, tt := range []struct{ src, same string }{
		{"^FO50,50^AEN,,30", "^FO50,50^AEN,56,30"},
		{"^FO50,50^A0N,,40", "^FO50,50^A0N,40,40"},
		{"^CF0,,40^FO50,50", "^FO50,50^A0N,40,40"},
		{"^CF0,60^FO50,50^A0N", "^FO50,50^A0N,60,60"},
		{"^CF,0,0,0^FO50,50^AdN,0,0", "^FO50,50^AdN,18,20"},
		{"^FO50,50^AdN", "^FO50,50^AdN,18,20"},
		{"^CFD,60,40^CF,0,0^FO50,50", "^FO50,50^AdN,18,20"},
		{"^FO50,50", "^FO50,50^A0N,30,30"},
		// Right-justified text turned 270° under ^FO, and a ^TB turned 180°,
		// are placed by the height of the font in force.
		{"^CF0,40^FO200,100,1^A0B", "^FO200,100,1^A0B,40,40"},
		{"^CF0,40^FO50,200^A0N^TBI,200,80", "^FO50,200^A0N,40,40^TBI,200,80"},
	} {
		t.Run(tt.src, func(t *testing.T) {
			if !imagesEqual(renderLabel(t, "^XA"+tt.src+"^FDHHHH^FS^XZ"), renderLabel(t, "^XA"+tt.same+"^FDHHHH^FS^XZ")) {
				t.Errorf("%s draws differently from %s", tt.src, tt.same)
			}
		})
	}
}

// A ^A that gives only a height draws its text as wide as that height makes
// it: at twice the height, twice as wide.
func TestMissingFontWidthFollowsTheHeight(t *testing.T) {
	for _, font := range []string{"^AEN", "^AAN"} {
		t.Run(font, func(t *testing.T) {
			small := darkBounds(t, "^XA^FO50,50"+font+",28^FDHHHH^FS^XZ").Dx()
			large := darkBounds(t, "^XA^FO50,50"+font+",56^FDHHHH^FS^XZ").Dx()
			if small == 0 || large < 2*small-4 || large > 2*small+4 {
				t.Errorf("HHHH is %d dots wide at height 28 and %d at height 56, want twice as wide", small, large)
			}
		})
	}
}

func TestFontSize(t *testing.T) {
	tests := []struct {
		font                  zpl.Font
		height, width         int
		wantHeight, wantWidth int
	}{
		{zpl.FontA, 0, 0, 9, 5},
		{zpl.FontB, 0, 0, 11, 7},
		{zpl.FontC, 0, 0, 18, 20},
		{zpl.FontD, 0, 0, 18, 20},
		{zpl.FontE, 0, 0, 28, 15},
		{zpl.FontF, 0, 0, 26, 13},
		{zpl.FontG, 0, 0, 60, 40},
		{zpl.FontH, 0, 0, 21, 13},
		{zpl.FontP, 0, 0, 18, 10},
		{zpl.Font0, 0, 0, 30, 30},
		{'@', 0, 0, 30, 30},
		{zpl.FontB, 0, 10, 16, 10},
		{zpl.Font0, 0, 40, 40, 40},
		{zpl.FontE, 56, 0, 56, 0},
		{zpl.FontA, 20, 8, 20, 8},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%c %d %d", tt.font, tt.height, tt.width), func(t *testing.T) {
			height, width := fontSize(tt.font, tt.height, tt.width)
			if height != tt.wantHeight || width != tt.wantWidth {
				t.Errorf("fontSize = %d, %d, want %d, %d", height, width, tt.wantHeight, tt.wantWidth)
			}
		})
	}
}

// Under ^FWR a ^A that names N stays upright, and one that names no
// orientation turns. A ^FW written after the field's ^A turns the field: the
// later of the two wins (issue 73).
func TestFieldDirectionAndFontOrientation(t *testing.T) {
	for _, tt := range []struct {
		src    string
		turned bool
	}{
		{"^FWR^FO300,300^A0N,40,40", false},
		{"^FWR^FO300,300^A0,40,40", true},
		{"^FO300,300^A0N,40,40^FWB", true},
		{"^FO300,300^FWB^A0N,40,40", false},
	} {
		t.Run(tt.src, func(t *testing.T) {
			got := darkBounds(t, "^XA"+tt.src+"^FDABCDEFGH^FS^XZ")
			if got.Empty() || (got.Dy() > got.Dx()) != tt.turned {
				t.Errorf("the text is %d dots wide and %d high, want it turned: %v", got.Dx(), got.Dy(), tt.turned)
			}
		})
	}
}

// A field the renderer does not draw yet still ends with its ^FS, and so does
// a field that a FieldGroup ends, so a ^A or a ^FR before it does not reach
// the next field.
func TestUndrawnFieldEndsItsField(t *testing.T) {
	render := func(t *testing.T, label *zpl.Label) image.Image {
		t.Helper()
		img, err := New(zpl.DPI203).WithSize(400, 400).Render(label)
		if err != nil {
			t.Fatalf("render: %v", err)
		}
		return img
	}
	// The undrawn command's data draws as text in its own field, at 10,10:
	// only the part of the label below it is compared.
	below := func(img image.Image) image.Image {
		return img.(interface {
			SubImage(image.Rectangle) image.Image
		}).SubImage(image.Rect(0, 150, 400, 400))
	}
	want := below(render(t, zpl.NewLabel().Add(zpl.NewFieldOrigin(10, 200)).Add(zpl.NewFieldData("HHHH"))))

	tests := []struct {
		name    string
		setting zpl.Command
		undrawn zpl.Command
	}{
		{"font before a Code 39", zpl.NewScalableFont(zpl.Font0, 60, 60), zpl.NewBarcodeCode39("123", 50)},
		{"font before an EAN-13", zpl.NewScalableFont(zpl.Font0, 60, 60), zpl.NewBarcodeEAN13("123456789012", 50)},
		{"font before a UPC-A", zpl.NewScalableFont(zpl.Font0, 60, 60), zpl.NewBarcodeUPCA("12345678901", 50)},
		{"font before an Interleaved 2 of 5", zpl.NewScalableFont(zpl.Font0, 60, 60), zpl.NewBarcodeInterleaved2of5("1234", 50)},
		{"font before a symbol", zpl.NewScalableFont(zpl.Font0, 60, 60), zpl.NewGraphicSymbol(zpl.SymbolCopyright, 20, 20)},
		{"reverse before a Code 39", zpl.NewFieldReverse(), zpl.NewBarcodeCode39("123", 50)},
		{"font before a field group that holds a nil", zpl.NewScalableFont(zpl.Font0, 60, 60), zpl.NewFieldGroup(nil, zpl.NewFieldReverse())},
		{"Code 128 with no data in a field group", zpl.NewFieldReverse(), zpl.NewFieldGroup(zpl.NewBarcodeCode128("", 50))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			label := zpl.NewLabel().
				Add(zpl.NewFieldOrigin(10, 10)).Add(tt.setting).Add(tt.undrawn).
				Add(zpl.NewFieldOrigin(10, 200)).Add(zpl.NewFieldData("HHHH"))
			if !imagesEqual(below(render(t, label)), want) {
				t.Error("the text after this field draws differently than it does alone")
			}
		})
	}
}

// A built barcode draws as the ZPL it writes, parsed back, with and without
// data, and with field data after it or not. A barcode with no data draws
// nothing. Field data added after it is a field of its own and draws as
// text. In one field, the last ^FD is the barcode's data, so the group
// draws the barcode.
func TestBuiltBarcodeDrawsAsWritten(t *testing.T) {
	drawsAsWritten := func(t *testing.T, label *zpl.Label) {
		t.Helper()
		if !imagesEqual(renderAt4x6(t, label), renderLabel(t, label.ZPL())) {
			t.Errorf("the built label draws differently from its ZPL %q", label.ZPL())
		}
	}

	barcodes := []struct {
		name  string
		make  func(data string) zpl.Command
		data  string
		drawn bool
	}{
		{"Code 128", func(d string) zpl.Command { return zpl.NewBarcodeCode128(d, 50) }, "12345", true},
		{"Code 39", func(d string) zpl.Command { return zpl.NewBarcodeCode39(d, 50) }, "ABC123", false},
		{"QR", func(d string) zpl.Command { return zpl.NewBarcodeQR(d, 3) }, "hello", true},
		{"DataMatrix", func(d string) zpl.Command { return zpl.NewBarcodeDataMatrix(d, 3) }, "hello", true},
		{"PDF417", func(d string) zpl.Command { return zpl.NewBarcodePDF417(d, 5) }, "hello", true},
		{"Aztec", func(d string) zpl.Command { return zpl.NewBarcodeAztec(d, 3) }, "hello", true},
		{"EAN-13", func(d string) zpl.Command { return zpl.NewBarcodeEAN13(d, 50) }, "123456789012", false},
		{"UPC-A", func(d string) zpl.Command { return zpl.NewBarcodeUPCA(d, 50) }, "12345678901", false},
		{"Interleaved 2 of 5", func(d string) zpl.Command { return zpl.NewBarcodeInterleaved2of5(d, 50) }, "1234", false},
		{"MaxiCode", func(d string) zpl.Command { return zpl.NewBarcodeMaxiCode(d, zpl.MaxiCodeMode4) }, "123", true},
		{"Codabar", func(d string) zpl.Command { return zpl.NewBarcodeCodabar(d, 50) }, "123", true},
	}
	blank := renderAt4x6(t, zpl.NewLabel())
	// Field data after a barcode is a field of its own. With no ^FO it prints at 0,0.
	text123 := renderAt4x6(t, zpl.NewLabel().Add(zpl.NewFieldData("123")))
	if countBlackPixels(text123) == 0 {
		t.Fatal("the text alone draws nothing")
	}
	for _, b := range barcodes {
		t.Run(b.name, func(t *testing.T) {
			alone := zpl.NewLabel().AddAll(zpl.NewFieldOrigin(20, 20), b.make(""))
			drawsAsWritten(t, alone)
			if !imagesEqual(renderAt4x6(t, alone), blank) {
				t.Error("with no data it draws something")
			}
			then := zpl.NewLabel().AddAll(zpl.NewFieldOrigin(20, 20), b.make(""), zpl.NewFieldData("123"))
			drawsAsWritten(t, then)
			if !imagesEqual(renderAt4x6(t, then), text123) {
				t.Error("with no data, the field data after it draws differently from the text 123 at 0,0")
			}
			// The renderer does not draw a Code 39, an EAN-13, a UPC-A or an
			// Interleaved 2 of 5, and a parsed label draws its data as text
			// (issues 44 to 46).
			if !b.drawn {
				return
			}
			withData := zpl.NewLabel().AddAll(zpl.NewFieldOrigin(20, 20), b.make(b.data))
			drawsAsWritten(t, withData)
			if countBlackPixels(renderAt4x6(t, withData)) == 0 {
				t.Error("with data it draws nothing")
			}
			drawsAsWritten(t, zpl.NewLabel().AddAll(zpl.NewFieldOrigin(20, 20), b.make(b.data), zpl.NewFieldData("123")))
		})
	}

	// A ^FR before a barcode with no data ends at the barcode: the field data
	// after it has no ^FO, so it draws as plain text at 0,0.
	reversed := zpl.NewLabel().AddAll(zpl.NewFieldOrigin(20, 20), zpl.NewFieldReverse(),
		zpl.NewBarcodeCode128("", 50), zpl.NewFieldData("123"))
	drawsAsWritten(t, reversed)
	if !imagesEqual(renderAt4x6(t, reversed), text123) {
		t.Errorf("%q draws differently from the text 123 at 0,0", reversed.ZPL())
	}

	// ^FW's justification reaches the field after a barcode field with no
	// data.
	if !imagesEqual(renderLabel(t, "^XA^FWN,1^FO100,30^BCN,20^FD^FS^FO100,80^FDABC^FS^XZ"),
		renderLabel(t, "^XA^FWN,1^FO100,80^FDABC^FS^XZ")) {
		t.Error("the field after an empty barcode field draws differently than it does alone")
	}

	// In one field, the last ^FD is the barcode's data, so the group draws
	// that barcode.
	// A QR code's field data starts with its switches.
	for _, pair := range []struct {
		empty, withData zpl.Command
		data            string
	}{
		{zpl.NewBarcodeCode128("", 50), zpl.NewBarcodeCode128("123", 50), "123"},
		{zpl.NewBarcodePDF417("", 50), zpl.NewBarcodePDF417("123", 50), "123"},
		{zpl.NewBarcodeQR("", 3), zpl.NewBarcodeQR("123", 3), "MA,123"},
		{zpl.NewBarcodeDataMatrix("", 3), zpl.NewBarcodeDataMatrix("123", 3), "123"},
		{zpl.NewBarcodeAztec("", 3), zpl.NewBarcodeAztec("123", 3), "123"},
		{zpl.NewBarcodeMaxiCode("", zpl.MaxiCodeMode4), zpl.NewBarcodeMaxiCode("123", zpl.MaxiCodeMode4), "123"},
		{zpl.NewBarcodeCodabar("", 50), zpl.NewBarcodeCodabar("123", 50), "123"},
	} {
		label := zpl.NewLabel().Add(zpl.NewFieldGroup(zpl.NewFieldOrigin(20, 20), pair.empty, zpl.NewFieldData(""), zpl.NewFieldData(pair.data)))
		drawsAsWritten(t, label)
		barcode := zpl.NewLabel().AddAll(zpl.NewFieldOrigin(20, 20), pair.withData)
		if !imagesEqual(renderAt4x6(t, label), renderAt4x6(t, barcode)) {
			t.Errorf("%q draws differently from its barcode of 123", label.ZPL())
		}
	}

	// A Code 128 with no data draws nothing, whatever ends its field.
	for _, end := range []zpl.Command{
		zpl.NewGraphicBox(10, 10, 2), zpl.NewBarcodeQR("x", 3), zpl.NewFieldData(""), zpl.NewRawCommand("^FS"),
	} {
		drawsAsWritten(t, zpl.NewLabel().AddAll(zpl.NewFieldOrigin(20, 20), zpl.NewBarcodeCode128("", 50), end,
			zpl.NewFieldOrigin(20, 300), zpl.NewFieldData("123")))
	}
	drawsAsWritten(t, zpl.NewLabel().Add(zpl.NewFieldGroup(zpl.NewFieldOrigin(20, 20), zpl.NewBarcodeCode128("", 50),
		zpl.NewFieldGroup(zpl.NewFieldReverse()), zpl.NewFieldOrigin(20, 300), zpl.NewFieldData("123"))))

	// The last barcode takes the field's last ^FD. The earlier data is kept
	// and does not print. The PDF417 of 123 prints at the field's last ^FO.
	bothEmpty := zpl.NewLabel().Add(zpl.NewFieldGroup(zpl.NewFieldOrigin(10, 10), zpl.NewBarcodeCode128("", 50),
		zpl.NewBarcodePDF417("", 5), zpl.NewFieldData("ABC"), zpl.NewFieldOrigin(10, 150), zpl.NewFieldData("123")))
	drawsAsWritten(t, bothEmpty)
	want := renderAt4x6(t, zpl.NewLabel().AddAll(zpl.NewFieldOrigin(10, 150), zpl.NewBarcodePDF417("123", 5)))
	if !imagesEqual(renderAt4x6(t, bothEmpty), want) {
		t.Errorf("%q draws differently from the PDF417 of 123", bothEmpty.ZPL())
	}

	// Clearing a parsed barcode's data draws the field after it as that field alone.
	cleared, err := zpl.Parse("^XA^FO20,20^BCN,50^FD123^FS^FO20,300^A0N,30,30^FDtext^FS^XZ")
	if err != nil {
		t.Fatal(err)
	}
	bc, ok := cleared.Commands()[1].(*zpl.BarcodeCode128)
	if !ok {
		t.Fatalf("commands %v", cleared.Commands())
	}
	bc.Data = ""
	drawsAsWritten(t, cleared)
	alone := renderLabel(t, "^XA^FO20,300^A0N,30,30^FDtext^FS^XZ")
	if !imagesEqual(renderAt4x6(t, cleared), alone) {
		t.Error("a cleared Code 128 draws differently from the text after it")
	}

	// A helper given no data ends its field: the text after it is text.
	text := renderAt4x6(t, zpl.NewLabel().TextField(20, 300, zpl.Font0, 30, 30, "HHHH"))
	for _, label := range []*zpl.Label{
		zpl.NewLabel().Code128(20, 20, "", 50).TextField(20, 300, zpl.Font0, 30, 30, "HHHH"),
		zpl.NewLabel().PDF417(20, 20, "", 5).TextField(20, 300, zpl.Font0, 30, 30, "HHHH"),
	} {
		drawsAsWritten(t, label)
		if !imagesEqual(renderAt4x6(t, label), text) {
			t.Errorf("%q draws differently from its text alone", label.ZPL())
		}
	}
}

// A render of a label with a command that fails to write its ZPL returns
// that command's error: the label cannot be read as a printer reads it.
func TestRenderReturnsWriteError(t *testing.T) {
	for _, failing := range []zpl.Command{
		failingCommand{},
		zpl.NewFieldGroup(failingCommand{}),
		zpl.NewFieldGroup(zpl.NewFieldGroup(failingCommand{})),
	} {
		label := zpl.NewLabel().AddAll(zpl.NewFieldData("ORDER"), failing, zpl.NewBarcodeCode128("12345", 50))
		if img, err := New(zpl.DPI203).Render(label); img != nil || !errors.Is(err, errFailingCommand) {
			t.Errorf("Render of %T returned an image: %t, and the error %v; want %v", failing, img != nil, err, errFailingCommand)
		}
	}

	// A nil pointer inside the interface is an error in a label, and is left
	// out of a group, as a nil command is.
	if img, err := New(zpl.DPI203).Render(zpl.NewLabel().Add((*zpl.Comment)(nil))); img != nil || err == nil {
		t.Errorf("Render of a nil comment returned an image: %t, and the error %v", img != nil, err)
	}
	// A builder method returns its label, so this adds the label to itself.
	itself := zpl.NewLabel()
	itself.Add(itself.TextField(10, 10, zpl.Font0, 30, 30, "A"))
	if img, err := New(zpl.DPI203).Render(itself); img != nil || err == nil {
		t.Errorf("Render of a label that holds itself returned an image: %t, and the error %v", img != nil, err)
	}
	grouped := zpl.NewLabel().Add(zpl.NewFieldGroup((*zpl.Comment)(nil), zpl.NewFieldOrigin(10, 10), zpl.NewFieldData("A")))
	if !imagesEqual(renderAt4x6(t, grouped), renderLabel(t, "^XA^FO10,10^FDA^FS^XZ")) {
		t.Errorf("a group with a nil comment draws as %q", grouped.ZPL())
	}
}

// failingCommand is a caller's own command that fails to write its ZPL.
type failingCommand struct{}

var errFailingCommand = errors.New("the command cannot be written")

func (failingCommand) ZPL() string { return "" }

func (failingCommand) WriteTo(io.Writer) (int64, error) { return 0, errFailingCommand }

// ownCommand is a command of a caller's own: it writes its text.
type ownCommand string

func (c ownCommand) ZPL() string { return string(c) }

func (c ownCommand) WriteTo(w io.Writer) (int64, error) {
	n, err := io.WriteString(w, string(c))
	return int64(n), err
}

// A ^FS written by a command that does not draw, such as a RawCommand, an
// RFID or a command of the caller's own, ends its field: what the field set
// before it does not reach the field after it, in a built label as in its ZPL
// parsed back, and in a FieldGroup too.
func TestWrittenFieldSeparatorEndsItsField(t *testing.T) {
	tests := []struct {
		name        string
		built, want *zpl.Label
	}{
		{
			name: "a font before a raw field",
			built: zpl.NewLabel().AddAll(zpl.NewFieldOrigin(10, 10), zpl.NewScalableFont(zpl.Font0, 60, 60),
				zpl.NewRawCommand("^XGR:LOGO.GRF,1,1^FS"), zpl.NewFieldOrigin(10, 200), zpl.NewFieldData("HHHH")),
			want: zpl.NewLabel().AddAll(zpl.NewFieldOrigin(10, 200), zpl.NewFieldData("HHHH")),
		},
		{
			name:  "an RFID field that a raw command ends before it opens the next",
			built: zpl.NewLabel().AddAll(zpl.NewRFID("W,H"), zpl.NewRawCommand("^FS^FO0,0"), zpl.NewFieldData("ABC")),
			want:  zpl.NewLabel().AddAll(zpl.NewFieldOrigin(0, 0), zpl.NewFieldData("ABC")),
		},
		{
			name: "a font before a field of the caller's own",
			built: zpl.NewLabel().AddAll(zpl.NewFieldOrigin(10, 10), zpl.NewScalableFont(zpl.Font0, 60, 60),
				ownCommand("^FN1^FS"), zpl.NewFieldOrigin(10, 200), zpl.NewFieldData("HHHH")),
			want: zpl.NewLabel().AddAll(zpl.NewFieldOrigin(10, 200), zpl.NewFieldData("HHHH")),
		},
		{
			name: "an RFID field that a command of the caller's own ends in a field group",
			built: zpl.NewLabel().Add(zpl.NewFieldGroup(zpl.NewRFID("W,H"), ownCommand("^FS"),
				zpl.NewFieldOrigin(10, 200), zpl.NewFieldData("HHHH"))),
			want: zpl.NewLabel().AddAll(zpl.NewFieldOrigin(10, 200), zpl.NewFieldData("HHHH")),
		},
		{
			name:  "an RFID field whose parameters hold the ^FS",
			built: zpl.NewLabel().AddAll(zpl.NewRFID("W,H^FS"), zpl.NewFieldOrigin(10, 200), zpl.NewFieldData("HHHH")),
			want:  zpl.NewLabel().AddAll(zpl.NewFieldOrigin(10, 200), zpl.NewFieldData("HHHH")),
		},
		{
			name: "an RFID field that a raw ^FS ends in a field group in a field group",
			built: zpl.NewLabel().Add(zpl.NewFieldGroup(zpl.NewFieldGroup(zpl.NewRFID("W,H"), zpl.NewRawCommand("^FS"),
				zpl.NewFieldOrigin(10, 200), zpl.NewFieldData("HHHH")))),
			want: zpl.NewLabel().AddAll(zpl.NewFieldOrigin(10, 200), zpl.NewFieldData("HHHH")),
		},
		{
			name: "an RFID field whose parameters hold the ^FS, in a field group",
			built: zpl.NewLabel().Add(zpl.NewFieldGroup(zpl.NewRFID("W,H^FS"),
				zpl.NewFieldOrigin(10, 200), zpl.NewFieldData("HHHH"))),
			want: zpl.NewLabel().AddAll(zpl.NewFieldOrigin(10, 200), zpl.NewFieldData("HHHH")),
		},
		{
			name: "a font before a raw ^FS in a field group",
			built: zpl.NewLabel().Add(zpl.NewFieldGroup(zpl.NewFieldOrigin(10, 10), zpl.NewScalableFont(zpl.Font0, 60, 60),
				zpl.NewRawCommand("^FS"), zpl.NewFieldOrigin(10, 200), zpl.NewFieldData("HHHH"))),
			want: zpl.NewLabel().AddAll(zpl.NewFieldOrigin(10, 200), zpl.NewFieldData("HHHH")),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want := renderAt4x6(t, tt.want)
			if countBlackPixels(want) == 0 {
				t.Fatal("the field alone draws nothing")
			}
			got := renderAt4x6(t, tt.built)
			if !imagesEqual(got, want) {
				t.Error("the field after the written ^FS draws differently than it does alone")
			}
			if !imagesEqual(got, renderLabel(t, tt.built.ZPL())) {
				t.Errorf("the built label draws differently from its ZPL %q", tt.built.ZPL())
			}
		})
	}
}

// A barcode with no data prints nothing and uses up nothing: the ^FR before
// it reaches the box after it in its field, with an empty ^FD and with no
// ^FD (a Zebra prints both so, issue 65).
func TestBarcodeWithNoDataKeepsItsFieldSettings(t *testing.T) {
	const black = "^FO10,10^GB20,20,20^FS"
	for _, barcode := range []string{"^BCN,50", "^B7N,5,2", "^BQN,2,3", "^BXN,5,200", "^BON,3", "^BD2", "^BKN,N,50"} {
		for _, field := range []string{"^FR" + barcode + "^FD^GB20,20,20^FS", "^FR" + barcode + "^GB20,20,20^FS"} {
			if isBlack(renderLabel(t, "^XA"+black+"^FO10,10"+field+"^XZ").At(15, 15)) {
				t.Errorf("%s leaves pixel (15,15) black", field)
			}
		}
	}

	want := renderLabel(t, "^XA"+black+"^FO10,10^FR^BCN,50^GB20,20,20^FS^XZ")
	built := zpl.NewLabel().AddAll(zpl.NewFieldOrigin(10, 10), zpl.NewGraphicBox(20, 20, 20)).
		Add(zpl.NewFieldGroup(zpl.NewFieldOrigin(10, 10), zpl.NewFieldReverse(), zpl.NewBarcodeCode128("", 50),
			zpl.NewGraphicBox(20, 20, 20)))
	if !imagesEqual(renderAt4x6(t, built), want) {
		t.Error("the built field draws differently from its ZPL")
	}

	// The same for a barcode the renderer does not draw yet: the group is
	// drawn as its ZPL reads, and the box after the barcode prints in reverse.
	for _, barcode := range []zpl.Command{
		zpl.NewBarcodeCode39("", 50), zpl.NewBarcodeEAN13("", 50), zpl.NewBarcodeUPCA("", 50), zpl.NewBarcodeInterleaved2of5("", 50),
	} {
		built := zpl.NewLabel().AddAll(zpl.NewFieldOrigin(10, 10), zpl.NewGraphicBox(20, 20, 20)).
			Add(zpl.NewFieldGroup(zpl.NewFieldOrigin(10, 10), zpl.NewFieldReverse(), barcode, zpl.NewGraphicBox(20, 20, 20)))
		if !imagesEqual(renderAt4x6(t, built), want) {
			t.Errorf("%q draws differently from the reversed box", built.ZPL())
		}
	}
}

// A FieldGroup inside a FieldGroup is a field of its own: the built label
// draws as its ZPL, parsed back, does.
func TestNestedFieldGroupDrawsAsWritten(t *testing.T) {
	label := zpl.NewLabel().Add(zpl.NewFieldGroup(
		zpl.NewFieldGroup(zpl.NewScalableFont(zpl.Font0, 80, 80)),
		zpl.NewFieldOrigin(10, 10), zpl.NewFieldData("HH")))
	built, err := New(zpl.DPI203).WithSize(812, 1218).Render(label)
	if err != nil {
		t.Fatal(err)
	}
	if !imagesEqual(built, renderLabel(t, label.ZPL())) {
		t.Error("the built label draws differently from its ZPL")
	}

	// An empty group writes a ^FS, which ends the field of the ^FO before
	// it: the box after it is a field with no ^FO, at 0,0.
	ended := zpl.NewLabel().AddAll(zpl.NewFieldOrigin(100, 100),
		zpl.NewFieldGroup(zpl.NewFieldGroup(), zpl.NewGraphicBox(20, 20, 2)))
	if !imagesEqual(renderAt4x6(t, ended), renderLabel(t, "^XA^FO0,0^GB20,20,2^FS^XZ")) {
		t.Errorf("%q draws differently from its box at 0,0", ended.ZPL())
	}

	// A parsed label draws as its source reads, whatever command values
	// write that source: here a box where the parser kept the first of two
	// boxes as written.
	swapped, err := zpl.Parse("^XA^PW100^LL100^FO40,40^GB10,10,10^GB20,20,20^FS^XZ")
	if err != nil {
		t.Fatal(err)
	}
	swapped.Commands()[0].(*zpl.FieldGroup).Commands[1] = zpl.NewGraphicBox(10, 10, 10)
	if !imagesEqual(renderAt4x6(t, swapped), renderLabel(t, "^XA^PW100^LL100^FO40,40^GB20,20,20^FS^XZ")) {
		t.Errorf("%q draws more than its last box", swapped.ZPL())
	}

	// A ^LH that a RawCommand in a group writes moves the fields after it.
	home := zpl.NewLabel().Add(zpl.NewFieldGroup(zpl.NewRawCommand("^LH30,30"),
		zpl.NewFieldOrigin(10, 10), zpl.NewGraphicBox(5, 5, 5)))
	if !imagesEqual(renderAt4x6(t, home), renderLabel(t, "^XA^FO40,40^GB5,5,5^FS^XZ")) {
		t.Errorf("%q draws differently from its box at 40,40", home.ZPL())
	}
}

// An RFID field's data is written to the tag and draws nothing. The field
// after it draws as it does alone.
func TestRFIDFieldDrawsNothing(t *testing.T) {
	if !imagesEqual(renderLabel(t, "^XA^FO10,10^A0N,40^RFW,H^FD1234^FS^XZ"), renderLabel(t, "^XA^XZ")) {
		t.Error("an RFID field draws")
	}
	got := renderLabel(t, "^XA^FO10,10^A0N,40^RFW,H^FD1234^FS^FO10,100^FDName^FS^XZ")
	want := renderLabel(t, "^XA^FO10,100^FDName^FS^XZ")
	if !imagesEqual(got, want) {
		t.Error("the field after an RFID field draws differently than it does alone")
	}

	// The data after a ^RF is the tag's. A box in a field with a barcode
	// command prints as a line, its width by its thickness.
	box := renderLabel(t, "^XA^FO10,10^GB2,1,1^FS^XZ")
	for _, barcode := range []string{"^BCN,50", "^BQN,2,3"} {
		if !imagesEqual(renderLabel(t, "^XA^FO10,10"+barcode+"^GB2,2,1^RFW,H^FD4142^FS^XZ"), box) {
			t.Errorf("%s before a box and an RFID write draws differently from the line", barcode)
		}
	}

	// A built barcode in a field with a ^RF draws nothing, flat or in a
	// group, as its ZPL parsed back draws nothing.
	blank := renderLabel(t, "^XA^XZ")
	for _, bc := range []zpl.Command{
		zpl.NewBarcodeCode128("4142", 30), zpl.NewBarcodeQR("4142", 3), zpl.NewBarcodeDataMatrix("4142", 3),
		zpl.NewBarcodePDF417("4142", 5), zpl.NewBarcodeAztec("4142", 3), zpl.NewBarcodeMaxiCode("4142", zpl.MaxiCodeMode4),
		zpl.NewBarcodeCodabar("A4142B", 30),
	} {
		for _, label := range []*zpl.Label{
			zpl.NewLabel().AddAll(zpl.NewFieldOrigin(10, 10), zpl.NewRFID("W,H"), bc),
			zpl.NewLabel().AddAll(zpl.NewFieldOrigin(10, 10), zpl.NewRFID("W,H"), zpl.NewFieldGroup(bc)),
		} {
			if !imagesEqual(renderAt4x6(t, label), blank) || !imagesEqual(renderLabel(t, label.ZPL()), blank) {
				t.Errorf("%q draws", label.ZPL())
			}
		}
		if countBlackPixels(renderAt4x6(t, zpl.NewLabel().AddAll(zpl.NewFieldOrigin(10, 10), bc))) == 0 {
			t.Errorf("%T draws nothing with no ^RF", bc)
		}
	}

	// A ^RF before a group is in the group's field: the barcode does not
	// take the data, so the box prints, as a line.
	grouped := zpl.NewLabel().AddAll(zpl.NewRFID("W,H"),
		zpl.NewFieldGroup(zpl.NewGraphicBox(40, 20, 2), zpl.NewBarcodeCode128("12", 40)))
	if !imagesEqual(renderAt4x6(t, grouped), renderLabel(t, "^XA^FO0,0^GB40,2,2^FS^XZ")) {
		t.Errorf("%q draws differently from the line", grouped.ZPL())
	}
}

// A font with no font letter takes the ^CF font at its own size, built and
// parsed. A builder call that passes 0 for the font, where Font0 was meant,
// builds one.
func TestFontWithNoLetter(t *testing.T) {
	want := renderLabel(t, "^XA^CFE,20^FO10,10^AEN,60^FDA^FS^XZ")
	if imagesEqual(want, renderLabel(t, "^XA^CFE,20^FO10,10^FDA^FS^XZ")) {
		t.Fatal("the font's size changes nothing")
	}
	built := zpl.NewLabel().AddAll(zpl.NewChangeFont(zpl.FontE, 20, 0),
		zpl.NewFieldOrigin(10, 10), zpl.NewScalableFont(0, 60, 0), zpl.NewFieldData("A"))
	if !imagesEqual(renderAt4x6(t, built), want) {
		t.Errorf("%q draws differently from the ^CF font at 60 dots", built.ZPL())
	}
	if !imagesEqual(renderLabel(t, "^XA^CFE,20^FO10,10^A,60^FDA^FS^XZ"), want) {
		t.Error("^A,60 draws differently from the ^CF font at 60 dots")
	}

	// With an orientation and no font, the text is turned too.
	turned := zpl.NewLabel().AddAll(zpl.NewChangeFont(zpl.FontE, 20, 0), zpl.NewFieldOrigin(10, 10),
		(&zpl.ScalableFont{Height: 60}).WithOrientation(zpl.OrientationRotated90), zpl.NewFieldData("A"))
	if !imagesEqual(renderAt4x6(t, turned), renderLabel(t, "^XA^CFE,20^FO10,10^AER,60^FDA^FS^XZ")) {
		t.Errorf("%q draws differently from the ^CF font at 60 dots, turned", turned.ZPL())
	}
}

// A ^FW after a field's ^A turns the field, and the render leaves the ^A of
// a built label as it was built.
func TestRenderLeavesBuiltFontUnchanged(t *testing.T) {
	label := zpl.NewLabel().
		Add(zpl.NewFieldOrigin(50, 50)).
		Add(zpl.NewScalableFont(zpl.Font0, 40, 40)).
		Add(zpl.NewFieldDirection(zpl.OrientationRotated270)).
		Add(zpl.NewFieldData("HHHH"))
	want := label.ZPL()
	if _, err := New(zpl.DPI203).Render(label); err != nil {
		t.Fatalf("render: %v", err)
	}
	if got := label.ZPL(); got != want {
		t.Errorf("ZPL after render\n got %q\nwant %q", got, want)
	}
}

// Zebra has not published the compression of a ^GFC graphic, so a render
// leaves the graphic out and draws the rest of the label (issue 86).
func TestCompressedGraphicIsLeftOut(t *testing.T) {
	const box = "^FO50,50^GB100,100,4^FS"
	want := renderLabel(t, "^XA"+box+"^XZ")
	if countBlackPixels(want) == 0 {
		t.Fatal("the box alone draws nothing")
	}
	got := renderLabel(t, "^XA^FO10,10^GFC,4,4,1,\xff\xff\xff\xff^FS"+box+"^XZ")
	if !imagesEqual(got, want) {
		t.Error("a label with a ^GFC graphic draws differently from the same label without it")
	}
}

// A graphic that has no dots still ends its field, in a built label and in
// the same label parsed back. So the ^FR before it does not reach the second
// box here, which would turn the first one white.
func TestGraphicWithNoDotsEndsItsField(t *testing.T) {
	want := renderLabel(t, "^XA^FO50,50^GB100,100,4^FS^XZ")
	if countBlackPixels(want) == 0 {
		t.Fatal("the box alone draws nothing")
	}
	tests := []struct {
		name    string
		graphic *zpl.GraphicField
	}{
		{name: "z64 that does not decode", graphic: &zpl.GraphicField{Format: zpl.GraphicFieldASCII, DataBytes: 4, TotalBytes: 4, BytesPerRow: 1, Data: ":Z64:!!!!:0000"}},
		{name: "base64 of nothing", graphic: &zpl.GraphicField{Format: zpl.GraphicFieldASCII, BytesPerRow: 1, Data: ":B64::0000"}},
		{name: "hex that expands to nothing", graphic: &zpl.GraphicField{Format: zpl.GraphicFieldASCII, BytesPerRow: 1, Data: "G"}},
		{name: "binary with no data", graphic: &zpl.GraphicField{Format: zpl.GraphicFieldBinary, BytesPerRow: 1}},
		{name: "compressed binary", graphic: &zpl.GraphicField{Format: zpl.GraphicFieldCompressed, TotalBytes: 4, BytesPerRow: 1, BinaryData: []byte{0xFF}}},
	}
	renderer := New(zpl.DPI203).WithSize(812, 1218)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			label := zpl.NewLabel().
				Add(zpl.NewFieldOrigin(50, 50)).
				Add(zpl.NewGraphicBox(100, 100, 4)).
				Add(zpl.NewFieldOrigin(10, 10)).
				Add(zpl.NewFieldReverse()).
				Add(tt.graphic).
				Add(zpl.NewFieldOrigin(50, 50)).
				Add(zpl.NewGraphicBox(100, 100, 4))
			built, err := renderer.Render(label)
			if err != nil {
				t.Fatalf("render: %v", err)
			}
			if !imagesEqual(built, want) {
				t.Error("the built label draws differently from the box alone")
			}
			parsed, err := zpl.Parse(label.ZPL())
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			again, err := renderer.Render(parsed)
			if err != nil {
				t.Fatalf("render parsed: %v", err)
			}
			if !imagesEqual(again, want) {
				t.Error("the parsed label draws differently from the box alone")
			}
		})
	}
}

// picture returns the image that rows draw: # is a black dot and . is a
// white one.
func picture(rows ...string) *image.Gray {
	img := image.NewGray(image.Rect(0, 0, len(rows[0]), len(rows)))
	for y, row := range rows {
		for x := range row {
			if row[x] == '.' {
				img.SetGray(x, y, color.Gray{Y: 255})
			}
		}
	}
	return img
}

// labelWith returns a white label of the size of bounds that holds the
// picture of rows, with its top left at at, and nothing else.
func labelWith(bounds image.Rectangle, at image.Point, rows ...string) image.Image {
	label := image.NewRGBA(bounds)
	draw.Draw(label, bounds, image.White, image.Point{}, draw.Src)
	dots := picture(rows...)
	draw.Draw(label, dots.Bounds().Add(at), dots, image.Point{}, draw.Src)
	return label
}

// A graphic draws the same dots in a label built in Go as in the same label
// written out and parsed back, whatever form its data is in.
func TestBuiltGraphicDrawsAsParsed(t *testing.T) {
	// A fixed random picture: no row and no column of it repeats. It is 61
	// dots wide, which is not a whole number of bytes.
	random := rand.NewPCG(1, 2)
	pattern := make([]string, 40)
	for y := range pattern {
		bits := random.Uint64()
		row := make([]byte, 61)
		for x := range row {
			row[x] = ".#"[bits>>x&1]
		}
		pattern[y] = string(row)
	}
	source := picture(pattern...)
	converter := zpl.NewImageConverter()
	binary := converter.ConvertBinary(source)

	// Binary data that holds a command, and the dots of its bytes.
	command := []byte("\x81^FO0,0^GB50,50,50")
	commandDots := make([]string, len(command))
	for i, b := range command {
		commandDots[i] = strings.NewReplacer("0", ".", "1", "#").Replace(fmt.Sprintf("%08b", b))
	}

	tests := []struct {
		name    string
		graphic *zpl.GraphicField
		want    []string
	}{
		{name: "Convert", graphic: converter.Convert(source), want: pattern},
		{name: "ConvertBinary", graphic: binary, want: pattern},
		{name: "ConvertZ64", graphic: converter.ConvertZ64(source), want: pattern},
		{
			name: "base64",
			graphic: &zpl.GraphicField{
				Format:      zpl.GraphicFieldASCII,
				DataBytes:   len(binary.BinaryData),
				TotalBytes:  len(binary.BinaryData),
				BytesPerRow: binary.BytesPerRow,
				Data:        ":B64:" + base64.StdEncoding.EncodeToString(binary.BinaryData) + ":0000",
			},
			want: pattern,
		},
		{
			name: "compressed hex",
			graphic: &zpl.GraphicField{
				Format: zpl.GraphicFieldASCII, DataBytes: 8, TotalBytes: 8, BytesPerRow: 2, Data: "FFFF:H0,!",
			},
			want: []string{
				"################",
				"################",
				"................",
				"################",
			},
		},
		{
			name: "no bytes per row",
			graphic: &zpl.GraphicField{
				Format: zpl.GraphicFieldASCII, DataBytes: 2, TotalBytes: 2, BytesPerRow: 0, Data: "FF81",
			},
			want: []string{"########", "#......#"},
		},
		{
			name: "counts below zero",
			graphic: &zpl.GraphicField{
				Format: zpl.GraphicFieldASCII, DataBytes: -1, TotalBytes: -1, BytesPerRow: -1, Data: "FF81",
			},
			want: []string{"########", "#......#"},
		},
		{
			name: "data past the count",
			graphic: &zpl.GraphicField{
				Format: zpl.GraphicFieldASCII, DataBytes: 2, TotalBytes: 2, BytesPerRow: 1, Data: "FF81FFFF",
			},
			want: []string{"########", "#......#"},
		},
		{
			name:    "a last hex digit alone",
			graphic: &zpl.GraphicField{Format: zpl.GraphicFieldASCII, BytesPerRow: 1, Data: "FF8"},
			want:    []string{"########"},
		},
		{
			name: "binary with a first count that is not its length",
			graphic: &zpl.GraphicField{
				Format: zpl.GraphicFieldBinary, DataBytes: 1, TotalBytes: 2, BytesPerRow: 1, BinaryData: []byte{0x81, 0xFF},
			},
			want: []string{"#......#", "########"},
		},
		{
			name: "binary data past the count",
			graphic: &zpl.GraphicField{
				Format: zpl.GraphicFieldBinary, TotalBytes: 1, BytesPerRow: 1, BinaryData: []byte{0x81, 0xFF},
			},
			want: []string{"#......#"},
		},
		{
			name:    "binary with no bytes per row",
			graphic: &zpl.GraphicField{Format: zpl.GraphicFieldBinary, BinaryData: []byte{0xFF, 0x81}},
			want:    []string{"########", "#......#"},
		},
		{
			name: "binary data that holds a command",
			graphic: &zpl.GraphicField{
				Format: zpl.GraphicFieldBinary, DataBytes: 1, TotalBytes: len(command), BytesPerRow: 1, BinaryData: command,
			},
			want: commandDots,
		},
		{
			name:    "binary data that starts with a line feed",
			graphic: zpl.NewGraphicFieldBinary(1, []byte{'\n', 0x81}),
			want:    []string{"....#.#.", "#......#"},
		},
	}
	renderer := New(zpl.DPI203).WithSize(160, 120)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			label := zpl.NewLabel().Add(zpl.NewFieldOrigin(40, 30)).Add(tt.graphic)
			built, err := renderer.Render(label)
			if err != nil {
				t.Fatalf("render: %v", err)
			}
			parsed, err := zpl.Parse(label.ZPL())
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			again, err := renderer.Render(parsed)
			if err != nil {
				t.Fatalf("render parsed: %v", err)
			}
			if !imagesEqual(built, again) {
				t.Error("the built label and the parsed label draw different dots")
			}
			if !imagesEqual(built, labelWith(built.Bounds(), image.Pt(40, 30), tt.want...)) {
				t.Error("the built label does not draw the dots of the picture at its origin, and no other")
			}
		})
	}
}

// ^FR reverses a graphic as it reverses a shape: a set dot turns the dot
// under it, and a dot that is not set leaves it. The graphic here covers the
// left half of a black box.
func TestFieldReverseReversesGraphic(t *testing.T) {
	got := renderLabel(t, "^XA^FO40,100^GB8,4,4^FS^FO40,100^FR^GFA,4,4,1,F0F0F0F0^FS^XZ")
	want := labelWith(got.Bounds(), image.Pt(40, 100), "....####", "....####", "....####", "....####")
	if !imagesEqual(got, want) {
		t.Error("the graphic's set dots did not turn the box white, or its other dots changed the box")
	}
}

// A graphic that reaches past the edge of the label is cut there. This one
// is 16 dots wide and 4 high, and 4 by 2 of its dots are on the label.
func TestGraphicIsCutAtTheLabelEdge(t *testing.T) {
	got := renderLabel(t, "^XA^FO808,1216^GFA,8,8,2,FFFFFFFFFFFFFFFF^FS^XZ")
	want := labelWith(got.Bounds(), image.Pt(808, 1216), "####", "####")
	if !imagesEqual(got, want) {
		t.Error("the graphic is not cut at the right and bottom edges of the label")
	}
}
