package format

import "strings"

// DividerLine returns a line of '-' of the given width.
// Width <= 0 is treated as 1.
func DividerLine(width int) string {
	if width <= 0 {
		width = 1
	}
	return strings.Repeat("-", width)
}
