package devtools

import (
	"strings"
	"unicode"
)

// jsSpace is what JavaScript's \s and trim treat as space.
func jsSpace(r rune) bool { return r == 0xFEFF || (r != 0x85 && unicode.IsSpace(r)) }

func jsTrim(s string) string { return strings.TrimFunc(s, jsSpace) }
