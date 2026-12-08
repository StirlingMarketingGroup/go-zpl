package render

import (
	"errors"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	zpl "github.com/StirlingMarketingGroup/go-zpl"
)

// maxicodeDecoderPath builds the Rust maxicode-decode binary and returns its
// path.
//
// It skips the test when cargo is not installed. In CI it fails the test
// instead: a round trip that skips there runs nowhere, and a change that
// breaks the symbol would pass.
//
// It runs cargo every time, because a binary left by an earlier run may be
// older than the tool's source or lock file. Cargo rebuilds only what
// changed. With --locked the build fails when Cargo.lock does not match
// Cargo.toml, and with --target-dir the binary lands where this function
// looks, whatever CARGO_TARGET_DIR says.
func maxicodeDecoderPath(t *testing.T) string {
	t.Helper()

	if _, err := exec.LookPath("cargo"); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("cargo not found: CI must run the MaxiCode round-trip test (install Rust: https://rustup.rs)")
		}
		t.Skip("cargo not found, skipping MaxiCode round-trip test")
	}

	dir := filepath.Join("..", "rust", "maxicode-decode")
	bin := filepath.Join(dir, "target", "release", "maxicode-decode")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}

	cmd := exec.Command("cargo", "build", "--release", "--locked", "--target-dir", "target")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("cargo build maxicode-decode: %v\n%s", err, out)
	}

	return bin
}

// decodeMaxiCode saves the image as a PNG and decodes it using the Rust decoder.
// Returns the raw decoded bytes (including control characters).
func decodeMaxiCode(t *testing.T, img image.Image) []byte {
	t.Helper()

	bin := maxicodeDecoderPath(t)

	tmp, err := os.CreateTemp("", "maxicode-*.png")
	if err != nil {
		t.Fatalf("create temp file: %v", err)
	}
	defer os.Remove(tmp.Name())

	if err := png.Encode(tmp, img); err != nil {
		tmp.Close()
		t.Fatalf("encode png: %v", err)
	}
	tmp.Close()

	cmd := exec.Command(bin, tmp.Name())
	out, err := cmd.Output()
	if err != nil {
		stderr := ""
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			stderr = string(ee.Stderr)
		}
		t.Fatalf("maxicode-decode failed: %v\n%s", err, stderr)
	}

	return out
}

func TestMaxiCodeMode2RoundTrip(t *testing.T) {
	// UPS Mode 2 MaxiCode in the US layout. All of the data is made up.
	// Primary prefix: service(003) + country(840) + postal(123456789)
	// The encoding library should receive: [)>\x1e01\x1d96{postal}\x1d{country}\x1d{service}\x1d{tracking}...
	//
	// The 07 section is 45 characters long, counting the CR that ends it.
	// With it the secondary message takes 84 codewords, all that a Mode 2
	// symbol holds: 81 characters and one shift each for "[", ">" and EOT.
	// The Mode 4 fallback cannot hold this data, so the test fails if the
	// encoder leaves Mode 2.
	//
	// The section holds every digit and punctuation mark of Code Set A, a
	// space, FS, GS and CR. It has no run of nine digits: the encoder packs
	// such a run into six codewords, and the symbol would no longer be full.
	zplCode := "^XA^FO0,0^BD2^FH_^FD003840123456789" +
		"[)>_1E01_1D961Z98765432_1DUPSN_1DXYZ789" +
		"_1E07ALL_1CMADE_1DUP DATA\"#$%&'()*+,-./" +
		"01234:56789END_0D_1E_04^FS^XZ"

	label, err := zpl.Parse(zplCode)
	if err != nil {
		t.Fatalf("parse ZPL: %v", err)
	}

	renderer := New(zpl.DPI203).WithSize(300, 300)
	img, err := renderer.Render(label)
	if err != nil {
		t.Fatalf("render: %v", err)
	}

	decoded := decodeMaxiCode(t, img)

	expected := "[)>\x1e01\x1d96123456789\x1d840\x1d003\x1d" +
		"1Z98765432\x1dUPSN\x1dXYZ789" +
		"\x1e07ALL\x1cMADE\x1dUP DATA\"#$%&'()*+,-./" +
		"01234:56789END\x0d\x1e\x04"

	if string(decoded) != expected {
		t.Errorf("MaxiCode Mode 2 round-trip mismatch\ngot:  %q\nwant: %q", string(decoded), expected)
	}
}

func TestMaxiCodeMode2DifferentZIP(t *testing.T) {
	// Second Mode 2 test with different postal/service data to verify
	// the primary prefix parsing works for various inputs.
	// Primary: service(065) + country(840) + postal(902100000) = ZIP 90210
	zplCode := "^XA^FO0,0^BD2^FH_^FD065840902100000" +
		"[)>_1E01_1D961Z12345678_1DUPSN_1DABC123" +
		"_1E07TEST_0D_1E_04^FS^XZ"

	label, err := zpl.Parse(zplCode)
	if err != nil {
		t.Fatalf("parse ZPL: %v", err)
	}

	renderer := New(zpl.DPI203).WithSize(300, 300)
	img, err := renderer.Render(label)
	if err != nil {
		t.Fatalf("render: %v", err)
	}

	decoded := decodeMaxiCode(t, img)

	expected := "[)>\x1e01\x1d96902100000\x1d840\x1d065\x1d" +
		"1Z12345678\x1dUPSN\x1dABC123" +
		"\x1e07TEST\x0d\x1e\x04"

	if string(decoded) != expected {
		t.Errorf("MaxiCode Mode 2 round-trip mismatch\ngot:  %q\nwant: %q", string(decoded), expected)
	}
}

func TestMaxiCodeMode2FiveDigitZip(t *testing.T) {
	// Mode 2 with 5-digit ZIP. Should be padded with 0000.
	// Primary: service(001) + country(840) + postal(12345)
	zplCode := "^XA^FO0,0^BD2^FH_^FD00184012345" +
		"[)>_1E01_1D961Z12345678_1DUPSN_1DABC123" +
		"_1E07TEST_0D_1E_04^FS^XZ"

	label, err := zpl.Parse(zplCode)
	if err != nil {
		t.Fatalf("parse ZPL: %v", err)
	}

	renderer := New(zpl.DPI203).WithSize(300, 300)
	img, err := renderer.Render(label)
	if err != nil {
		t.Fatalf("render: %v", err)
	}

	decoded := decodeMaxiCode(t, img)

	// Expect 12345 padded to 123450000
	expected := "[)>\x1e01\x1d96123450000\x1d840\x1d001\x1d" +
		"1Z12345678\x1dUPSN\x1dABC123" +
		"\x1e07TEST\x0d\x1e\x04"

	if string(decoded) != expected {
		t.Errorf("MaxiCode Mode 2 5-digit ZIP round-trip mismatch\ngot:  %q\nwant: %q", string(decoded), expected)
	}
}

func TestMaxiCodeMode2NonUSCountry(t *testing.T) {
	// Mode 2 with country=000 (dummy data like testdata/visual/ups_import_control/label.zpl).
	// The upstream library rejects this (requires country=840), but our
	// internal fork accepts any country code to match real Zebra behavior.
	zplCode := "^XA^FO0,0^BD2^FH_^FD000000000000000" +
		"[)>_1E01_1D961Z00000001_1DUPSN_1D00A00A" +
		"_1E07Y+0*0A.AA'AA#A0A%'_0DAAA0.00" +
		"_1C*0AAA'A_1C0AA000$&A_0D_1E_04^FS^XZ"

	label, err := zpl.Parse(zplCode)
	if err != nil {
		t.Fatalf("parse ZPL: %v", err)
	}

	renderer := New(zpl.DPI203).WithSize(300, 300)
	img, err := renderer.Render(label)
	if err != nil {
		t.Fatalf("render: %v", err)
	}

	decoded := decodeMaxiCode(t, img)
	decodedStr := string(decoded)

	// With the internal fork, Mode 2 encoding succeeds.
	// The decoded data should include the postal/country/service from the primary
	// plus the full secondary data including format 07 section.
	expected := "[)>\x1e01\x1d96000000000\x1d000\x1d000\x1d" +
		"1Z00000001\x1dUPSN\x1d00A00A" +
		"\x1e07Y+0*0A.AA'AA#A0A%'\x0dAAA0.00" +
		"\x1c*0AAA'A\x1c0AA000$&A\x0d\x1e\x04"

	if decodedStr != expected {
		t.Errorf("MaxiCode Mode 2 non-US round-trip mismatch\ngot:  %q\nwant: %q", decodedStr, expected)
	}
}

func TestMaxiCodeReconstructData(t *testing.T) {
	// Unit test for the data reconstruction logic.
	tests := []struct {
		name string
		data string
		mode zpl.MaxiCodeMode
		want string
	}{
		{
			name: "mode 2 valid US",
			data: "003840123456789[)>\x1e01\x1d961Z98765432\x1dUPSN\x1dXYZ789\x1e07DATA\x1e\x04",
			mode: zpl.MaxiCodeMode2,
			want: "[)>\x1e01\x1d96123456789\x1d840\x1d003\x1d1Z98765432\x1dUPSN\x1dXYZ789\x1e07DATA\x1e\x04",
		},
		{
			name: "mode 2 different zip",
			data: "065840902100000[)>\x1e01\x1d961Z12345678\x1dUPSN\x1dABC123\x1e07TEST\x1e\x04",
			mode: zpl.MaxiCodeMode2,
			want: "[)>\x1e01\x1d96902100000\x1d840\x1d065\x1d1Z12345678\x1dUPSN\x1dABC123\x1e07TEST\x1e\x04",
		},
		{
			name: "mode 2 5-digit zip",
			data: "00184012345[)>\x1e01\x1d961Z12345678\x1dUPSN\x1dABC123\x1e07TEST\x1e\x04",
			mode: zpl.MaxiCodeMode2,
			want: "[)>\x1e01\x1d96123450000\x1d840\x1d001\x1d1Z12345678\x1dUPSN\x1dABC123\x1e07TEST\x1e\x04",
		},
		{
			name: "mode 3 international",
			data: "086999AB1234[)>\x1e01\x1d96TRACK1\x1dSCAC\x1dSHIP01\x1e\x04",
			mode: zpl.MaxiCodeMode3,
			want: "[)>\x1e01\x1d96AB1234\x1d999\x1d086\x1dTRACK1\x1dSCAC\x1dSHIP01\x1e\x04",
		},
		{
			name: "no SCM header - pass through",
			data: "some random data without header",
			mode: zpl.MaxiCodeMode2,
			want: "some random data without header",
		},
		{
			name: "mode 4 - pass through",
			data: "003840123456789[)>\x1e01\x1d96data",
			mode: zpl.MaxiCodeMode4,
			want: "003840123456789[)>\x1e01\x1d96data",
		},
		{
			name: "primary too short",
			data: "0038[)>\x1e01\x1d96data",
			mode: zpl.MaxiCodeMode2,
			want: "0038[)>\x1e01\x1d96data",
		},
		{
			name: "primary too long - pass through",
			data: "0038401234567891234[)>\x1e01\x1d96data",
			mode: zpl.MaxiCodeMode2,
			want: "0038401234567891234[)>\x1e01\x1d96data",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := reconstructMaxiCodeData(tt.data, tt.mode)
			if got != tt.want {
				t.Errorf("reconstructMaxiCodeData()\ngot:  %q\nwant: %q", got, tt.want)
			}
		})
	}
}
