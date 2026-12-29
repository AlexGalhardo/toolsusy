package bot

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestTruncatePreservesValidUTF8AndByteCap(t *testing.T) {
	t.Parallel()

	inputs := []string{
		"Edição concluída com ação e coração!",
		"🎬 Vídeo pronto: edição rápida em Português — São Paulo 🚀🔥✅",
		"😀😀😀😀😀",
		"áéíóúãõçÁÉÍÓÚÃÕÇ",
		"hello world   with trailing spaces   and more text",
	}

	for _, s := range inputs {
		for limit := 0; limit <= len(s)+2; limit++ {
			got := truncate(s, limit)

			if !utf8.ValidString(got) {
				t.Fatalf("truncate(%q, %d) = %q is invalid UTF-8", s, limit, got)
			}

			if len(got) > limit {
				t.Fatalf("truncate(%q, %d) = %q has len %d, exceeds cap %d", s, limit, got, len(got), limit)
			}

			if len(s) <= limit && got != s {
				t.Fatalf("truncate(%q, %d) = %q, want original unchanged", s, limit, got)
			}

			if len(s) > limit && limit >= len("…") && !strings.HasSuffix(got, "…") {
				t.Fatalf("truncate(%q, %d) = %q, want ellipsis suffix", s, limit, got)
			}
		}
	}
}
