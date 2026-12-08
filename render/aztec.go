package render

import (
	"github.com/boombuler/barcode"
	"github.com/boombuler/barcode/aztec"

	zpl "github.com/StirlingMarketingGroup/go-zpl"
)

// drawAztec renders an Aztec barcode at the current position.
func (c *canvas) drawAztec(bc *zpl.BarcodeAztec) {
	if bc.Data == "" {
		return
	}

	// Determine minimum error correction level
	// ZPL error correction: 0=default (~23%), 1-99=percentage
	// aztec.Encode takes minECCPercent (0-100)
	minECC := 23 // Default ~23% error correction
	if bc.ErrorCorrection > 0 && bc.ErrorCorrection <= 99 {
		minECC = bc.ErrorCorrection
	}

	// Encode the Aztec barcode
	az, err := aztec.Encode([]byte(bc.Data), minECC, aztec.DEFAULT_LAYERS)
	if err != nil {
		// Silently skip if encoding fails
		return
	}

	// Calculate target size based on magnification
	// Magnification is the size of each module in dots
	moduleSize := bc.Magnification
	if moduleSize < 1 {
		moduleSize = 2 // Default magnification
	}
	if moduleSize > 10 {
		moduleSize = 10
	}

	// Get the Aztec dimensions
	bounds := az.Bounds()
	modules := bounds.Dx() // Aztec is square
	targetSize := modules * moduleSize

	// Scale the barcode to target size
	az, err = barcode.Scale(az, targetSize, targetSize)
	if err != nil {
		return
	}

	c.drawSymbol(az, bc.Orientation)
}
