package zpl

import (
	"strings"
)

// EscapeFieldData replaces each ^ in s with _5E and each ~ with _7E.
//
// Deprecated: [FieldData] and the barcode commands write a ^ and a ~ in their
// data as ^FH hex escapes themselves, so text in field data cannot start a
// command. Text passed through EscapeFieldData first prints its replacements
// as written: "a^b" prints as "a_5Eb".
func EscapeFieldData(s string) string {
	s = strings.ReplaceAll(s, "^", "_5E")
	s = strings.ReplaceAll(s, "~", "_7E")
	return s
}

// MustEscapeFieldData reports whether s holds a ^ or a ~. Despite its name,
// it does not panic.
//
// Deprecated: see [EscapeFieldData].
func MustEscapeFieldData(s string) bool {
	return strings.ContainsAny(s, "^~")
}
