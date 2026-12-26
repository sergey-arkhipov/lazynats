package contentview

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"lazynats/internal/ui/theme"
)

func TestEmojiSelectorStrippedOnlyFromView(t *testing.T) {
	const body = `"reason": "thanks ❤` + "\uFE0F" + `"`

	m := New(theme.Default())
	m.SetSize(60, 10)
	m.SetContent("subject ⚠\uFE0F", "", body)

	assert.NotContains(t, m.View(), "\uFE0F")
	assert.Contains(t, m.View(), "❤")
	assert.Equal(t, body, m.Body(), "copied text must stay original")
}
