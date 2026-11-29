package tui

import (
	"strings"
	"testing"

	chromaStyles "github.com/alecthomas/chroma/v2/styles"
	"charm.land/lipgloss/v2"
)

func TestSyntaxHighlighter_AllThemeChromaStylesRegistered(t *testing.T) {
	for _, th := range availableThemes() {
		if _, ok := chromaStyles.Registry[th.ChromaStyle]; !ok {
			t.Errorf("theme %q references unregistered Chroma style %q", th.ID, th.ChromaStyle)
		}
	}
}

func TestSyntaxHighlighter_GoLinePreservesWidthAndHighlights(t *testing.T) {
	st := defaultStyles()
	sh := newSyntaxHighlighter("main.go", st.theme.ChromaStyle)
	if sh == nil {
		t.Fatalf("expected non-nil syntaxHighlighter for main.go")
	}

	// Context line (no background)
	ctxOut := sh.renderLine(`func hello() string { return "world" }`, 50, nil, nil, st.theme.Text, intraSpan{}, false)
	if w := lipgloss.Width(ctxOut); w > 50 {
		t.Fatalf("context line width = %d, want <= 50", w)
	}
	plainCtx := ansiSeqRe.ReplaceAllString(ctxOut, "")
	if !strings.Contains(plainCtx, `func hello()`) || !strings.Contains(plainCtx, `"world"`) {
		t.Fatalf("context plain text altered: %q", plainCtx)
	}

	// Added line with background + intraSpan
	span := intraSpan{start: 5, end: 10, ok: true}
	addOut := sh.renderLine(`func hello() string { return "world" }`, 50, st.theme.DiffAddBg, st.theme.DiffAddEmphBg, st.theme.TextBright, span, true)
	if w := lipgloss.Width(addOut); w != 50 {
		t.Fatalf("added line width = %d, want exactly 50", w)
	}
	plainAdd := ansiSeqRe.ReplaceAllString(addOut, "")
	if !strings.Contains(plainAdd, `func hello()`) {
		t.Fatalf("added plain text altered: %q", plainAdd)
	}
	if !strings.Contains(addOut, "\x1b[") {
		t.Fatalf("expected ANSI styling in highlighted output")
	}
}

func TestSyntaxHighlighter_UnknownExtensionReturnsNil(t *testing.T) {
	sh := newSyntaxHighlighter("README.unknown_ext_xyz", "dracula")
	if sh != nil {
		t.Fatalf("expected nil syntaxHighlighter for unknown extension")
	}
}
