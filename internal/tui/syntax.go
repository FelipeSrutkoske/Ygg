package tui

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
	chromaStyles "github.com/alecthomas/chroma/v2/styles"
)

type tokenStyle struct {
	fgHex  string
	bold   bool
	italic bool
}

type syntaxStyleKey struct {
	fgHex    string
	bgKey    uint64
	emphBg   uint64
	bold     bool
	italic   bool
	emph     bool
	hasFallb bool
}

type syntaxHighlighter struct {
	lexer      chroma.Lexer
	style      *chroma.Style
	fgCache    map[chroma.TokenType]tokenStyle
	styleCache map[syntaxStyleKey]lipgloss.Style
}

func colorKey(c color.Color) uint64 {
	if c == nil {
		return 0
	}
	r, g, b, a := c.RGBA()
	return (uint64(r>>8) << 24) | (uint64(g>>8) << 16) | (uint64(b>>8) << 8) | uint64(a>>8) | (1 << 32)
}

func newSyntaxHighlighter(filename, chromaStyleName string) *syntaxHighlighter {
	filename = strings.TrimSpace(filename)
	if filename == "" {
		return nil
	}
	lexer := lexers.Match(filename)
	if lexer == nil {
		return nil
	}
	lexer = chroma.Coalesce(lexer)

	st := chromaStyles.Get(chromaStyleName)
	if st == nil {
		st = chromaStyles.Fallback
	}

	return &syntaxHighlighter{
		lexer:      lexer,
		style:      st,
		fgCache:    make(map[chroma.TokenType]tokenStyle),
		styleCache: make(map[syntaxStyleKey]lipgloss.Style),
	}
}

func (h *syntaxHighlighter) styleForToken(tt chroma.TokenType) tokenStyle {
	if cached, ok := h.fgCache[tt]; ok {
		return cached
	}
	entry := h.style.Get(tt)
	ts := tokenStyle{
		bold:   entry.Bold == chroma.Yes,
		italic: entry.Italic == chroma.Yes,
	}
	if entry.Colour.IsSet() {
		ts.fgHex = entry.Colour.String()
	}
	h.fgCache[tt] = ts
	return ts
}

func (h *syntaxHighlighter) cachedLipglossStyle(
	fgHex string,
	bg color.Color,
	emphBg color.Color,
	fallbackFg color.Color,
	bold, italic, emph bool,
) lipgloss.Style {
	key := syntaxStyleKey{
		fgHex:    fgHex,
		bgKey:    colorKey(bg),
		emphBg:   colorKey(emphBg),
		bold:     bold,
		italic:   italic,
		emph:     emph,
		hasFallb: fallbackFg != nil,
	}
	if st, ok := h.styleCache[key]; ok {
		return st
	}

	style := lipgloss.NewStyle()
	if emph && emphBg != nil {
		style = style.Background(emphBg).Bold(true)
		if fallbackFg != nil {
			style = style.Foreground(fallbackFg)
		}
	} else {
		if bg != nil {
			style = style.Background(bg)
		}
		if fgHex != "" {
			style = style.Foreground(lipgloss.Color(fgHex))
		} else if fallbackFg != nil {
			style = style.Foreground(fallbackFg)
		}
		if bold {
			style = style.Bold(true)
		}
		if italic {
			style = style.Italic(true)
		}
	}
	h.styleCache[key] = style
	return style
}

func (h *syntaxHighlighter) renderLine(
	text string,
	codeW int,
	bg color.Color,
	emphBg color.Color,
	fallbackFg color.Color,
	span intraSpan,
	padToWidth bool,
) string {
	if codeW <= 0 {
		return ""
	}

	fitted := fitRunesWidth(" "+text, codeW)
	fittedRunes := []rune(fitted)
	maxCodeRunes := max(0, len(fittedRunes)-1)

	runeStyles := make([]tokenStyle, maxCodeRunes)
	if maxCodeRunes > 0 {
		iter, err := h.lexer.Tokenise(nil, text)
		if err == nil {
			pos := 0
			for tok := iter(); tok != chroma.EOF && pos < maxCodeRunes; tok = iter() {
				ts := h.styleForToken(tok.Type)
				for range []rune(tok.Value) {
					if pos >= maxCodeRunes {
						break
					}
					runeStyles[pos] = ts
					pos++
				}
			}
		}
	}

	type runKey struct {
		fgHex  string
		bold   bool
		italic bool
		emph   bool
	}

	var b strings.Builder
	var curKey runKey
	var curBuf strings.Builder
	hasRun := false

	flushRun := func() {
		if !hasRun || curBuf.Len() == 0 {
			return
		}
		st := h.cachedLipglossStyle(curKey.fgHex, bg, emphBg, fallbackFg, curKey.bold, curKey.italic, curKey.emph)
		b.WriteString(st.Render(curBuf.String()))
		curBuf.Reset()
	}

	for i, r := range fittedRunes {
		var ts tokenStyle
		if i > 0 && i-1 < len(runeStyles) {
			ts = runeStyles[i-1]
		}
		isEmph := span.ok && i >= span.start+1 && i < span.end+1
		key := runKey{
			fgHex:  ts.fgHex,
			bold:   ts.bold,
			italic: ts.italic,
			emph:   isEmph,
		}
		if !hasRun {
			curKey = key
			hasRun = true
		} else if key != curKey {
			flushRun()
			curKey = key
		}
		curBuf.WriteRune(r)
	}
	flushRun()

	var usedW int
	if isPrintableASCII(fitted) {
		usedW = len(fitted)
	} else {
		usedW = lipgloss.Width(fitted)
	}
	if padToWidth || bg != nil {
		if rem := codeW - usedW; rem > 0 {
			padStr := strings.Repeat(" ", rem)
			if bg != nil {
				b.WriteString(h.cachedLipglossStyle("", bg, nil, nil, false, false, false).Render(padStr))
			} else {
				b.WriteString(padStr)
			}
		}
	}

	return b.String()
}
