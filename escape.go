package zpl

import (
	"strings"
)

// EscapeFieldData replaces each ^ in s with _5E and each ~ with _7E, so that
// untrusted text in the field data of a built label cannot start a ZPL
// command:
//
//	label.TextField(x, y, zpl.Font0, 30, 30, zpl.EscapeFieldData(userInput))
//
// The replacements are ^FH hex escapes. A printer turns them back into ^ and
// ~ only in a field that has a ^FH command with the default indicator, _.
// There it also decodes every other _ followed by two hex digits: "_41"
// prints as "A". No command in this package writes ^FH for a text field, so
// in a built label the replacements print as written: "a^b" prints as
// "a_5Eb".
//
// To change the data of a parsed field, use [Label.SetFieldData]. It writes
// the escapes that the field's own ^FH takes, and returns an error for a ^ in
// a field that has no ^FH.
func EscapeFieldData(s string) string {
	s = strings.ReplaceAll(s, "^", "_5E")
	s = strings.ReplaceAll(s, "~", "_7E")
	return s
}

// MustEscapeFieldData reports whether s holds a ^ or a ~, the characters
// [EscapeFieldData] replaces. Despite its name, it does not panic.
func MustEscapeFieldData(s string) bool {
	return strings.ContainsAny(s, "^~")
}
