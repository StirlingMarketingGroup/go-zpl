package render

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"

	"rsc.io/qr/coding"

	zpl "github.com/StirlingMarketingGroup/go-zpl"
)

// drawQRCode renders a QR code at the current position. The rules in this
// file follow a Zebra's print of testdata/visual/qr_switches, qr_switches_2
// and qr_mask_survey.
func (c *canvas) drawQRCode(bc *zpl.BarcodeQR) {
	// A field with no data after its switches draws nothing. A Zebra prints
	// ^FDAB by reading past the field data, a firmware fault (issue 128).
	if bc.Data == "" {
		return
	}

	// A level that is none of the four is M.
	ecLevel := coding.M // ~15% recovery
	switch bc.ErrorCorrection {
	case zpl.QRCodeECLow:
		ecLevel = coding.L // ~7% recovery
	case zpl.QRCodeECQuartile:
		ecLevel = coding.Q // ~25% recovery
	case zpl.QRCodeECHigh:
		ecLevel = coding.H // ~30% recovery
	}

	// A field whose data cannot be read, or that no version holds, draws
	// nothing.
	segments, err := qrSegments(bc)
	if err != nil {
		return
	}
	code, err := encodeQR(ecLevel, segments)
	if err != nil {
		return
	}

	// The magnification is the size of one module in dots, from 1 to 10:
	// the UPS ZP230d prints ^BQN,2,12 at 10, though Zebra's guide allows up
	// to 100. With none, a printer takes 2 dots at 203 dpi, 3 at 300 and 6
	// at 600.
	moduleSize := min(bc.MagnificationFactor, 10)
	if moduleSize < 1 {
		moduleSize = int(c.dpi) / 100
	}

	// A Zebra prints no quiet zone: the symbol's first module is at the
	// field's position.
	size := code.Size * moduleSize
	qrImg := image.NewPaletted(image.Rect(0, 0, size, size), color.Palette{color.White, color.Black})
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			if code.Black(x/moduleSize, y/moduleSize) {
				qrImg.SetColorIndex(x, y, 1)
			}
		}
	}

	// Zebra's guide gives ^BQ one orientation, normal, and says that ^FW does not turn it.
	c.drawSymbol(qrImg, zpl.OrientationNormal)
}

// qrSegments returns what the symbol holds: the mixed mode header, when the
// field has one, and then the data. With automatic input the data is split as
// automaticText splits it. With manual input it is the label's parts,
// separated by commas, each in the character mode consumeQRPart reads from
// its first byte.
func qrSegments(bc *zpl.BarcodeQR) ([]coding.Encoding, error) {
	var segments []coding.Encoding
	if bc.MixedMode != nil {
		segments = append(segments, structuredAppend(*bc.MixedMode))
	}
	if !bc.ManualInput {
		return append(segments, automaticText(bc.Data)), nil
	}

	data := bc.Data
	for {
		segment, rest, err := consumeQRPart(data)
		if err != nil {
			return nil, err
		}
		segments = append(segments, segment)
		if rest == "" {
			return segments, nil
		}
		// Only a byte part can end anywhere but at a comma or the end.
		var found bool
		if data, found = strings.CutPrefix(rest, ","); !found {
			return nil, errors.New("qr code byte part is not followed by a comma")
		}
	}
}

// consumeQRPart reads the part at the start of manual input data: a character
// mode and its data. It returns the part and what follows it.
//
// A byte part is B, four digits and that many bytes, commas included, or the
// bytes left when fewer are. Any other part runs to the next comma or to the
// end, so rest starts with that comma or is empty. A Zebra reads the first
// byte as the mode whatever it is: N, B and K are theirs, and any other byte,
// a comma too, is alphanumeric. A part with no byte at all is an empty
// alphanumeric segment, and an N or a K with no data an empty segment of its
// mode.
func consumeQRPart(data string) (segment coding.Encoding, rest string, err error) {
	if data == "" {
		return coding.Alpha(""), "", nil
	}
	mode, part := data[0], data[1:]
	if mode == 'B' {
		if len(part) < 4 {
			return nil, "", errors.New("qr code byte count is shorter than four digits")
		}
		count, err := strconv.ParseUint(part[:4], 10, 16)
		if err != nil {
			return nil, "", errors.New("qr code byte count is not four digits")
		}
		end := min(4+int(count), len(part))
		return coding.String(part[4:end]), part[end:], nil
	}
	if end := strings.IndexByte(part, ','); end >= 0 {
		part, rest = part[:end], part[end:]
	}
	switch mode {
	case 'N':
		return numeric(part), rest, nil
	case 'K':
		return kanji(part), rest, nil
	}
	// A Zebra reads a small letter as its capital, and any other byte
	// outside the 45 as 0: MM,Aabc prints ABC, and MM,Aa@b prints A0B.
	alpha := []byte(part)
	for i, c := range alpha {
		if 'a' <= c && c <= 'z' {
			alpha[i] = c - 'a' + 'A'
		} else if strings.IndexByte(alphanumericSet, c) < 0 {
			alpha[i] = '0'
		}
	}
	return coding.Alpha(alpha), rest, nil
}

// alphanumericSet is the 45 characters of QR's alphanumeric mode.
const alphanumericSet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ $%*+-./:"

// numeric is QR's numeric mode, a string type that implements
// coding.Encoding as coding.Num does. A Zebra reads each byte of a numeric
// part as its value less '0', whatever the byte is, and keeps the low bits of
// each group of three: MM,N12AB prints 1372. For digits that is the
// standard's encoding.
type numeric string

func (s numeric) Check() error { return nil }

func (s numeric) Bits(v coding.Version) int { return coding.Num(s).Bits(v) }

func (s numeric) Encode(b *coding.Bits, v coding.Version) {
	b.Write(0b0001, 4)
	// An empty segment is the mode and the character count.
	b.Write(uint(len(s)), coding.Num("").Bits(v)-4)
	for i := 0; i < len(s); i += 3 {
		group := s[i:min(i+3, len(s))]
		var value uint
		for j := 0; j < len(group); j++ {
			value = value*10 + uint(group[j]) - '0'
		}
		size := [4]int{0, 4, 7, 10}[len(group)]
		b.Write(value&(1<<size-1), size)
	}
}

// automaticText is the data of automatic input, a string type that
// implements coding.Encoding as coding.Num does. A Zebra splits it into the
// numeric, alphanumeric and byte segments that take the fewest bits:
// MA,012345678912AABBqrcode prints twelve digits and then ten bytes.
type automaticText string

func (s automaticText) Check() error { return nil }

func (s automaticText) Bits(v coding.Version) int {
	bits := 0
	for _, segment := range s.segments(v) {
		bits += segment.Bits(v)
	}
	return bits
}

func (s automaticText) Encode(b *coding.Bits, v coding.Version) {
	for _, segment := range s.segments(v) {
		segment.Encode(b, v)
	}
}

// segments splits s into the segments that take the fewest bits in version
// v. A segment's cost is its header, the mode and the character count, which
// is the size of an empty segment, and its characters. It counts in sixths
// of a bit, so a digit (10/3 bits) and an alphanumeric character (11/2 bits)
// are whole units, and rounds each segment up to a whole bit when the next
// one starts.
func (s automaticText) segments(v coding.Version) []coding.Encoding {
	const (
		byteMode uint8 = iota
		alphanumericMode
		numericMode
		modes
	)
	const unreachable = math.MaxInt / 2
	header := [modes]int{
		byteMode:         6 * coding.String("").Bits(v),
		alphanumericMode: 6 * coding.Alpha("").Bits(v),
		numericMode:      6 * coding.Num("").Bits(v),
	}
	perCharacter := [modes]int{byteMode: 48, alphanumericMode: 33, numericMode: 20}

	// cost[m] is the least cost of the characters so far when the last of
	// them is in mode m, and from[i][m] is the mode of character i-1 then.
	cost := [modes]int{unreachable, unreachable, unreachable}
	from := make([][modes]uint8, len(s))
	for i := 0; i < len(s); i++ {
		holds := [modes]bool{
			byteMode:         true,
			alphanumericMode: strings.IndexByte(alphanumericSet, s[i]) >= 0,
			numericMode:      '0' <= s[i] && s[i] <= '9',
		}
		next := [modes]int{unreachable, unreachable, unreachable}
		for m := uint8(0); m < modes; m++ {
			if !holds[m] {
				continue
			}
			if i == 0 {
				next[m] = header[m] + perCharacter[m]
				continue
			}
			next[m], from[i][m] = cost[m]+perCharacter[m], m
			for f := uint8(0); f < modes; f++ {
				if switched := (cost[f]+5)/6*6 + header[m] + perCharacter[m]; f != m && switched < next[m] {
					next[m], from[i][m] = switched, f
				}
			}
		}
		cost = next
	}

	last := byteMode
	for m := uint8(0); m < modes; m++ {
		if (cost[m]+5)/6 < (cost[last]+5)/6 {
			last = m
		}
	}

	// Walk back from the last character: where the mode changes, the
	// characters after the change are one segment.
	var segments []coding.Encoding
	for i, end := len(s)-1, len(s); i >= 0; i-- {
		previous := from[i][last]
		if i > 0 && previous == last {
			continue
		}
		switch last {
		case numericMode:
			segments = append(segments, numeric(s[i:end]))
		case alphanumericMode:
			segments = append(segments, coding.Alpha(s[i:end]))
		default:
			segments = append(segments, coding.String(s[i:end]))
		}
		end, last = i, previous
	}
	slices.Reverse(segments)
	return segments
}

// kanji is QR Kanji mode, a string type that implements coding.Encoding, as
// coding.Num does. Each character is two bytes of Shift JIS, as the printer
// reads them. No ^CI converts barcode data (see zpl.CharacterSet), so Kanji
// data is the bytes the label sends.
type kanji string

func (s kanji) Check() error {
	if len(s)%2 != 0 {
		return errors.New("kanji data has an odd number of bytes")
	}
	for i := 0; i < len(s); i += 2 {
		c := uint(s[i])<<8 | uint(s[i+1])
		inRange := c >= 0x8140 && c <= 0x9FFC || c >= 0xE040 && c <= 0xEBBF
		// The standard's ranges let in a pair such as 0x8230, whose second
		// byte no Shift JIS character has. It would read back as another
		// character.
		trail := s[i+1] >= 0x40 && s[i+1] <= 0xFC && s[i+1] != 0x7F
		if !inRange || !trail {
			return fmt.Errorf("kanji data holds %#04x, which is outside the standard's Kanji ranges", c)
		}
	}
	return nil
}

// countBits is the size of a Kanji segment's character count in version v.
func (kanji) countBits(v coding.Version) int {
	switch {
	case v <= 9:
		return 8
	case v <= 26:
		return 10
	}
	return 12
}

func (s kanji) Bits(v coding.Version) int {
	return 4 + s.countBits(v) + 13*(len(s)/2)
}

func (s kanji) Encode(b *coding.Bits, v coding.Version) {
	b.Write(0b1000, 4)
	// A character is two bytes, so the count is half the length.
	b.Write(uint(len(s))/2, s.countBits(v))
	for i := 0; i < len(s); i += 2 {
		c := uint(s[i])<<8 | uint(s[i+1])
		if c <= 0x9FFC {
			c -= 0x8140
		} else {
			c -= 0xC140
		}
		b.Write((c>>8)*0xC0+(c&0xFF), 13)
	}
}

// structuredAppend is the mixed mode header. The QR standard calls it
// structured append: this symbol's number, how many symbols hold the message
// and the parity of the whole message.
type structuredAppend zpl.QRMixedMode

func (s structuredAppend) Check() error {
	if s.Divisions < 2 || s.Divisions > 16 || s.Code < 1 || s.Code > s.Divisions {
		return fmt.Errorf("mixed mode symbol %d of %d: the count is 2 to 16, and the number is 1 to the count", s.Code, s.Divisions)
	}
	return nil
}

func (s structuredAppend) Bits(coding.Version) int { return 20 }

func (s structuredAppend) Encode(b *coding.Bits, _ coding.Version) {
	b.Write(0b0011, 4)
	b.Write(uint(s.Code-1), 4)      //nolint:gosec // Check holds Code to 1-16
	b.Write(uint(s.Divisions-1), 4) //nolint:gosec // Check holds Divisions to 2-16
	b.Write(uint(s.Parity), 8)
}

// encodeQR builds the smallest symbol that holds segments at level. Of the
// eight masks it takes the one with the lowest qrPenalty, the first of them on
// a tie.
func encodeQR(level coding.Level, segments []coding.Encoding) (*coding.Code, error) {
	// The versions are tried in order, not searched: a character count
	// takes more bits from versions 10 and 27, so a larger version can fail
	// to hold what a smaller one holds.
	var v coding.Version
	for v = coding.MinVersion; v <= coding.MaxVersion; v++ {
		bits := 0
		for _, segment := range segments {
			bits += segment.Bits(v)
		}
		if bits <= v.DataBytes(level)*8 {
			break
		}
	}
	// When no version holds the segments, v is one past the last version,
	// and NewPlan refuses it.
	var best *coding.Code
	bestPenalty := math.MaxInt
	for mask := coding.Mask(0); mask < 8; mask++ {
		plan, err := coding.NewPlan(v, level, mask)
		if err != nil {
			return nil, err
		}
		code, err := plan.Encode(segments...)
		if err != nil {
			return nil, err
		}
		if penalty := qrPenalty(code); penalty < bestPenalty {
			best, bestPenalty = code, penalty
		}
	}
	return best, nil
}

// qrPenalty scores a symbol by the first two penalty rules of ISO/IEC 18004:
// 3 for each run of five or more modules of one color in a row or a column,
// plus 1 for each module past five, and 3 for each 2 by 2 block of one color.
// Scored on the codewords a Zebra printed, the lowest score gives the printed
// mask for 34 of the 55 QR codes we scanned. The full penalty of the standard
// gives it for 33, and mask 0 for 23 (issue 128).
func qrPenalty(code *coding.Code) int {
	n := code.Size
	runs := func(dark func(i int) bool) int {
		penalty, run := 0, 1
		for i := 1; i <= n; i++ {
			if i < n && dark(i) == dark(i-1) {
				run++
				continue
			}
			if run >= 5 {
				penalty += 3 + run - 5
			}
			run = 1
		}
		return penalty
	}
	penalty := 0
	for a := 0; a < n; a++ {
		penalty += runs(func(i int) bool { return code.Black(i, a) })
		penalty += runs(func(i int) bool { return code.Black(a, i) })
	}
	for y := 1; y < n; y++ {
		for x := 1; x < n; x++ {
			here := code.Black(x, y)
			if here == code.Black(x-1, y) && here == code.Black(x, y-1) && here == code.Black(x-1, y-1) {
				penalty += 3
			}
		}
	}
	return penalty
}

// rotateImage90CW rotates an image 90 degrees clockwise.
func rotateImage90CW(img image.Image) image.Image {
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	rotated := image.NewRGBA(image.Rect(0, 0, h, w))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			rotated.Set(h-1-y, x, img.At(bounds.Min.X+x, bounds.Min.Y+y))
		}
	}
	return rotated
}

// rotateImage180 rotates an image 180 degrees.
func rotateImage180(img image.Image) image.Image {
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	rotated := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			rotated.Set(w-1-x, h-1-y, img.At(bounds.Min.X+x, bounds.Min.Y+y))
		}
	}
	return rotated
}

// rotateImage270CW rotates an image 270 degrees clockwise (90 counter-clockwise).
func rotateImage270CW(img image.Image) image.Image {
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	rotated := image.NewRGBA(image.Rect(0, 0, h, w))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			rotated.Set(y, w-1-x, img.At(bounds.Min.X+x, bounds.Min.Y+y))
		}
	}
	return rotated
}
