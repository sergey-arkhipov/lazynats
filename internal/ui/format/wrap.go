package format

import (
	"strings"

	"github.com/muesli/reflow/wrap"
)

// HardWrap first does normal word-wrap (break on spaces), then forces a
// character-level break on any line that's still too wide — this covers
// unbroken tokens like NATS subjects or long URLs that have no spaces
// for lipgloss's word-wrap to break on. ANSI-aware, so JSON syntax
// highlighting in the body survives wrapping intact.
func HardWrap(s string, width int) string {
	if width <= 0 {
		return s
	}
	return wrap.String(s, width)
}

// StripEmojiSelector removes U+FE0F (emoji presentation selector) before
// display. With it, lipgloss counts "❤️" as 2 columns while many terminals
// draw 1, which shifts the panel border. Without it both agree. The body
// itself is not changed, so "y" copies the original text.
func StripEmojiSelector(s string) string {
	return strings.ReplaceAll(s, "\uFE0F", "")
}
