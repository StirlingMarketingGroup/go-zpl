package zpl

import (
	"strconv"
	"strings"
	"testing"
)

func TestScalableFont(t *testing.T) {
	tests := []struct {
		name    string
		font    *ScalableFont
		wantZPL string
	}{
		{
			name:    "font 0 normal",
			font:    NewScalableFont(Font0, 30, 30),
			wantZPL: "^A0N,30,30",
		},
		{
			name:    "font A rotated 90",
			font:    NewScalableFont(FontA, 50, 40).WithOrientation(OrientationRotated90),
			wantZPL: "^AAR,50,40",
		},
		{
			name:    "no font writes no letter",
			font:    &ScalableFont{Height: 60},
			wantZPL: "^A,60,0",
		},
		{
			// A letter after ^A is the font, so a NUL stands where it goes.
			name:    "no font, rotated 90",
			font:    &ScalableFont{Height: 60, Orientation: OrientationRotated90},
			wantZPL: "^A\x00R,60,0",
		},
		{
			name:    "font E inverted",
			font:    NewScalableFont(FontE, 100, 80).WithOrientation(OrientationRotated180),
			wantZPL: "^AEI,100,80",
		},
		{
			name:    "no orientation",
			font:    &ScalableFont{Font: Font0, Height: 30, Width: 20},
			wantZPL: "^A0,30,20",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.font.ZPL(); got != tt.wantZPL {
				t.Errorf("ZPL() = %s, want %s", got, tt.wantZPL)
			}
		})
	}
}

func TestChangeFont(t *testing.T) {
	tests := []struct {
		name    string
		cf      *ChangeFont
		wantZPL string
	}{
		{
			name:    "change to font 0",
			cf:      NewChangeFont(Font0, 30, 30),
			wantZPL: "^CF0,30,30",
		},
		{
			name:    "change to font B",
			cf:      NewChangeFont(FontB, 20, 15),
			wantZPL: "^CFB,20,15",
		},
		{
			name:    "size with no font",
			cf:      &ChangeFont{Height: 60},
			wantZPL: "^CF,60,0",
		},
		{
			name:    "font with no size",
			cf:      &ChangeFont{Font: Font0, OmitSize: true},
			wantZPL: "^CF0",
		},
		{
			name:    "neither font nor size",
			cf:      &ChangeFont{OmitSize: true},
			wantZPL: "^CF",
		},
		{
			name:    "a size set on a command that named none",
			cf:      &ChangeFont{Font: Font0, Height: 60, OmitSize: true},
			wantZPL: "^CF0,60,0",
		},
		{
			name:    "a width set on a command that named no size",
			cf:      &ChangeFont{Font: Font0, Width: 20, OmitSize: true},
			wantZPL: "^CF0,0,20",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.cf.ZPL(); got != tt.wantZPL {
				t.Errorf("ZPL() = %s, want %s", got, tt.wantZPL)
			}
		})
	}
}

func TestCharacterSet(t *testing.T) {
	tests := []struct {
		name    string
		cs      *CharacterSet
		wantZPL string
	}{
		{
			name:    "USA charset",
			cs:      NewCharacterSet(CharSetUSA),
			wantZPL: "^CI0",
		},
		{
			name:    "UTF-8",
			cs:      NewCharacterSet(CharSetUTF8),
			wantZPL: "^CI28",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.cs.ZPL(); got != tt.wantZPL {
				t.Errorf("ZPL() = %s, want %s", got, tt.wantZPL)
			}
		})
	}
}

func TestCharacterSetEncoding(t *testing.T) {
	tests := []struct {
		characterSet int
		data         string
		text         string
	}{
		{13, "PRIORITY MAIL\xa9", "PRIORITY MAIL®"},
		{0, "PRIORITY MAIL\xa9", "PRIORITY MAIL®"},
		{27, "ADVANTAGE\x99", "ADVANTAGE™"},
		{28, "™", "™"},
		{28, "caf\xe9", "caf\xe9"}, // bytes that are not UTF-8 pass through
	}
	for _, tt := range tests {
		t.Run(strconv.Itoa(tt.characterSet), func(t *testing.T) {
			textEncoding, err := CharacterSetEncoding(tt.characterSet)
			if err != nil {
				t.Fatal(err)
			}
			if text, err := textEncoding.NewDecoder().String(tt.data); err != nil || text != tt.text {
				t.Errorf("decoded %q as %q, %v, want %q", tt.data, text, err, tt.text)
			}
			if data, err := textEncoding.NewEncoder().String(tt.text); err != nil || data != tt.data {
				t.Errorf("encoded %q as %q, %v, want %q", tt.text, data, err, tt.data)
			}
		})
	}

	// A character the set has no byte for is an error, not a stand-in byte.
	for _, characterSet := range []int{13, 27} {
		textEncoding, err := CharacterSetEncoding(characterSet)
		if err != nil {
			t.Fatal(err)
		}
		if data, err := textEncoding.NewEncoder().String("Łódź"); err == nil {
			t.Errorf("set %d encoded Łódź as %q", characterSet, data)
		}
	}

	for _, characterSet := range []int{-1, 14, 26, 29, 31, 36} {
		if _, err := CharacterSetEncoding(characterSet); err == nil || !strings.Contains(err.Error(), strconv.Itoa(characterSet)) {
			t.Errorf("set %d: error %v", characterSet, err)
		}
	}
}

func TestFontConstants(t *testing.T) {
	fonts := map[Font]rune{
		FontA: 'A',
		FontB: 'B',
		FontC: 'C',
		FontD: 'D',
		FontE: 'E',
		FontF: 'F',
		FontG: 'G',
		FontH: 'H',
		Font0: '0',
	}

	for font, expected := range fonts {
		if rune(font) != expected {
			t.Errorf("Font %c expected to be %c", font, expected)
		}
	}
}
