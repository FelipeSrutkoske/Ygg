package tui

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"charm.land/lipgloss/v2"
)

type diffLineKind int

const (
	lineHeader diffLineKind = iota
	lineMeta
	lineFileHeader
	lineSection
	lineBinary
	lineHunk
	lineContext
	lineAdd
	lineDel
)

type diffLine struct {
	kind       diffLineKind
	oldNum     int
	newNum     int
	oldCount   int
	newCount   int
	text       string
	heading    string
	filePath   string
	oldPath    string
	fileStatus string
	hunkIdx    int
}

type diffHunk struct {
	index     int
	header    string
	patch     string
	staged    bool
	startLine int
}

type parsedDiff struct {
	added        int
	removed      int
	lines        []diffLine
	hunks        []diffHunk
	changeBlocks []int
}

type diffRenderOpts struct {
	filename     string
	activeHunk   int
	fullFile     bool
	activeChange int
}

type intraSpan struct {
	start int
	end   int
	ok    bool
}

func parseUnifiedDiff(raw string) parsedDiff {
	if strings.TrimSpace(raw) == "" {
		return parsedDiff{}
	}

	rawLines := strings.Split(raw, "\n")
	if len(rawLines) > 0 && rawLines[len(rawLines)-1] == "" {
		rawLines = rawLines[:len(rawLines)-1]
	}

	var res parsedDiff
	inHunk := false
	inStagedSection := false
	oldLine := 0
	newLine := 0
	oldRem := 0
	newRem := 0

	var fileHeaders []string
	var curHunk *diffHunk
	var hunkBuf strings.Builder
	curFileHeaderIdx := -1

	flushHunk := func() {
		if curHunk != nil {
			curHunk.patch = hunkBuf.String()
			res.hunks = append(res.hunks, *curHunk)
			curHunk = nil
			hunkBuf.Reset()
		}
	}

	for _, rawLine := range rawLines {
		rawNoCR := strings.TrimRight(rawLine, "\r")
		line := strings.ReplaceAll(rawNoCR, "\t", "    ")

		if inHunk && rawNoCR == "" && oldRem <= 0 && newRem <= 0 {
			inHunk = false
			flushHunk()
			continue
		}

		switch {
		case isDiffMetaLine(line):
			inHunk = false
			flushHunk()
			switch {
			case line == "=== Staged ===":
				inStagedSection = true
				fileHeaders = nil
				curFileHeaderIdx = -1
				res.lines = append(res.lines, diffLine{kind: lineSection, text: "staged", hunkIdx: -1})
			case line == "=== Unstaged ===":
				inStagedSection = false
				fileHeaders = nil
				curFileHeaderIdx = -1
				res.lines = append(res.lines, diffLine{kind: lineSection, text: "unstaged", hunkIdx: -1})
			case strings.HasPrefix(rawNoCR, "diff --git "):
				fileHeaders = []string{rawNoCR}
				oldP, newP := parseDiffGitPaths(rawNoCR)
				curFileHeaderIdx = len(res.lines)
				res.lines = append(res.lines, diffLine{
					kind:       lineFileHeader,
					filePath:   newP,
					oldPath:    oldP,
					fileStatus: "Modificado",
					hunkIdx:    -1,
				})
			case isPatchHeaderLine(rawNoCR):
				fileHeaders = append(fileHeaders, rawNoCR)
				if curFileHeaderIdx >= 0 {
					switch {
					case strings.HasPrefix(rawNoCR, "new file mode "):
						res.lines[curFileHeaderIdx].fileStatus = "Novo arquivo"
					case strings.HasPrefix(rawNoCR, "deleted file mode "):
						res.lines[curFileHeaderIdx].fileStatus = "Removido"
					case strings.HasPrefix(rawNoCR, "rename from "):
						res.lines[curFileHeaderIdx].fileStatus = "Renomeado"
						res.lines[curFileHeaderIdx].oldPath = strings.TrimSpace(strings.TrimPrefix(rawNoCR, "rename from "))
					case strings.HasPrefix(rawNoCR, "rename to "):
						res.lines[curFileHeaderIdx].fileStatus = "Renomeado"
						res.lines[curFileHeaderIdx].filePath = strings.TrimSpace(strings.TrimPrefix(rawNoCR, "rename to "))
					case strings.HasPrefix(rawNoCR, "copy to "):
						res.lines[curFileHeaderIdx].fileStatus = "Copiado"
						res.lines[curFileHeaderIdx].filePath = strings.TrimSpace(strings.TrimPrefix(rawNoCR, "copy to "))
					}
				}
			case strings.HasPrefix(rawNoCR, "Binary files "):
				res.lines = append(res.lines, diffLine{kind: lineBinary, text: "Arquivo binario alterado (visualizacao de texto indisponivel)", hunkIdx: -1})
			}

		case strings.HasPrefix(line, "@@"):
			flushHunk()
			if o, oc, n, nc, heading, ok := parseHunkHeaderDetails(line); ok {
				oldLine = o
				newLine = n
				oldRem = oc
				newRem = nc
				inHunk = true

				idx := len(res.hunks)
				curHunk = &diffHunk{
					index:     idx,
					header:    rawNoCR,
					staged:    inStagedSection,
					startLine: len(res.lines),
				}
				if len(fileHeaders) > 0 {
					hunkBuf.WriteString(strings.Join(fileHeaders, "\n"))
					hunkBuf.WriteByte('\n')
				}
				hunkBuf.WriteString(rawNoCR)
				hunkBuf.WriteByte('\n')

				res.lines = append(res.lines, diffLine{
					kind:     lineHunk,
					oldNum:   o,
					oldCount: oc,
					newNum:   n,
					newCount: nc,
					heading:  heading,
					text:     line,
					hunkIdx:  idx,
				})
			} else {
				inHunk = false
				res.lines = append(res.lines, diffLine{kind: lineHunk, text: line, hunkIdx: -1})
			}

		case inHunk:
			hIdx := -1
			if curHunk != nil {
				hIdx = curHunk.index
				hunkBuf.WriteString(rawNoCR)
				hunkBuf.WriteByte('\n')
			}
			switch {
			case strings.HasPrefix(line, "+"):
				res.added++
				newRem--
				res.lines = append(res.lines, diffLine{
					kind:    lineAdd,
					newNum:  newLine,
					text:    line[1:],
					hunkIdx: hIdx,
				})
				newLine++
			case strings.HasPrefix(line, "-"):
				res.removed++
				oldRem--
				res.lines = append(res.lines, diffLine{
					kind:    lineDel,
					oldNum:  oldLine,
					text:    line[1:],
					hunkIdx: hIdx,
				})
				oldLine++
			case strings.HasPrefix(line, `\`):
				res.lines = append(res.lines, diffLine{kind: lineMeta, text: "↵ sem quebra de linha no final", hunkIdx: hIdx})
			default:
				text := line
				if strings.HasPrefix(line, " ") {
					text = line[1:]
				}
				oldRem--
				newRem--
				res.lines = append(res.lines, diffLine{
					kind:    lineContext,
					oldNum:  oldLine,
					newNum:  newLine,
					text:    text,
					hunkIdx: hIdx,
				})
				oldLine++
				newLine++
			}

		default:
			res.lines = append(res.lines, diffLine{kind: lineHeader, text: line, hunkIdx: -1})
		}
	}

	flushHunk()

	inChangeBlock := false
	for i, dl := range res.lines {
		if dl.kind == lineDel || dl.kind == lineAdd {
			if !inChangeBlock {
				res.changeBlocks = append(res.changeBlocks, i)
				inChangeBlock = true
			}
		} else {
			inChangeBlock = false
		}
	}

	return res
}

func parseDiffGitPaths(line string) (oldPath, newPath string) {
	rest := strings.TrimSpace(strings.TrimPrefix(line, "diff --git "))
	if rest == "" {
		return "", ""
	}
	if idx := strings.Index(rest, " b/"); idx >= 0 {
		oldPart := strings.TrimPrefix(rest[:idx], "a/")
		newPart := rest[idx+3:]
		return strings.Trim(oldPart, `"`), strings.Trim(newPart, `"`)
	}
	fields := strings.Fields(rest)
	if len(fields) >= 2 {
		return strings.TrimPrefix(strings.Trim(fields[0], `"`), "a/"),
			strings.TrimPrefix(strings.Trim(fields[1], `"`), "b/")
	}
	return "", ""
}

func isPatchHeaderLine(line string) bool {
	prefixes := []string{
		"diff --git ",
		"index ",
		"--- ",
		"+++ ",
		"new file mode ",
		"deleted file mode ",
		"old mode ",
		"new mode ",
		"similarity index ",
		"rename from ",
		"rename to ",
		"copy from ",
		"copy to ",
	}
	for _, p := range prefixes {
		if strings.HasPrefix(line, p) {
			return true
		}
	}
	return false
}

func isDiffMetaLine(line string) bool {
	prefixes := []string{
		"diff --git ",
		"index ",
		"--- ",
		"+++ ",
		"new file mode ",
		"deleted file mode ",
		"old mode ",
		"new mode ",
		"similarity index ",
		"rename from ",
		"rename to ",
		"copy from ",
		"copy to ",
		"Binary files ",
		"=== ",
	}
	for _, p := range prefixes {
		if strings.HasPrefix(line, p) {
			return true
		}
	}
	return false
}

func parseHunkHeader(line string) (oldStart, newStart int, ok bool) {
	o, _, n, _, ok := parseHunkHeaderFull(line)
	return o, n, ok
}

func parseHunkHeaderFull(line string) (oldStart, oldCount, newStart, newCount int, ok bool) {
	o, oc, n, nc, _, ok := parseHunkHeaderDetails(line)
	return o, oc, n, nc, ok
}

func parseHunkHeaderDetails(line string) (oldStart, oldCount, newStart, newCount int, heading string, ok bool) {
	trimmed := strings.TrimPrefix(line, "@@ ")
	rangePart, after, found := strings.Cut(trimmed, " @@")
	if !found {
		return 0, 0, 0, 0, "", false
	}
	heading = strings.TrimSpace(after)

	var gotOld, gotNew bool
	for _, field := range strings.Fields(rangePart) {
		if strings.HasPrefix(field, "-") {
			numStr, cntStr, hasComma := strings.Cut(strings.TrimPrefix(field, "-"), ",")
			if n, err := strconv.Atoi(numStr); err == nil {
				oldStart = n
				oldCount = 1
				if hasComma {
					if c, err := strconv.Atoi(cntStr); err == nil {
						oldCount = c
					}
				}
				gotOld = true
			}
		} else if strings.HasPrefix(field, "+") {
			numStr, cntStr, hasComma := strings.Cut(strings.TrimPrefix(field, "+"), ",")
			if n, err := strconv.Atoi(numStr); err == nil {
				newStart = n
				newCount = 1
				if hasComma {
					if c, err := strconv.Atoi(cntStr); err == nil {
						newCount = c
					}
				}
				gotNew = true
			}
		}
	}
	return oldStart, oldCount, newStart, newCount, heading, gotOld && gotNew
}

func sanitizeDiffText(s string) string {
	s = strings.ReplaceAll(s, "\r", "")
	return strings.ReplaceAll(s, "\t", "    ")
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}

func computeIntraLineSpan(oldStr, newStr string) (prefixLen, oldEnd, newEnd int, ok bool) {
	oldRunes := []rune(oldStr)
	newRunes := []rune(newStr)
	minLen := min(len(oldRunes), len(newRunes))

	for prefixLen < minLen && oldRunes[prefixLen] == newRunes[prefixLen] {
		prefixLen++
	}
	if prefixLen > 0 && isWordRune(oldRunes[prefixLen-1]) {
		midSplit := (prefixLen < len(oldRunes) && isWordRune(oldRunes[prefixLen])) ||
			(prefixLen < len(newRunes) && isWordRune(newRunes[prefixLen]))
		if midSplit {
			for prefixLen > 0 && isWordRune(oldRunes[prefixLen-1]) {
				prefixLen--
			}
		}
	}

	suffixLen := 0
	for suffixLen < len(oldRunes)-prefixLen &&
		suffixLen < len(newRunes)-prefixLen &&
		oldRunes[len(oldRunes)-1-suffixLen] == newRunes[len(newRunes)-1-suffixLen] {
		suffixLen++
	}

	oldEnd = len(oldRunes) - suffixLen
	newEnd = len(newRunes) - suffixLen
	if suffixLen > 0 && isWordRune(oldRunes[oldEnd]) {
		midSplit := (oldEnd > prefixLen && isWordRune(oldRunes[oldEnd-1])) ||
			(newEnd > prefixLen && isWordRune(newRunes[newEnd-1]))
		if midSplit {
			for suffixLen > 0 && isWordRune(oldRunes[len(oldRunes)-suffixLen]) {
				suffixLen--
			}
			oldEnd = len(oldRunes) - suffixLen
			newEnd = len(newRunes) - suffixLen
		}
	}

	if prefixLen+suffixLen < 2 {
		return 0, 0, 0, false
	}
	if prefixLen >= oldEnd && prefixLen >= newEnd {
		return 0, 0, 0, false
	}

	countNonWS := func(rs []rune) int {
		n := 0
		for _, r := range rs {
			if !unicode.IsSpace(r) {
				n++
			}
		}
		return n
	}

	matchedNonWS := countNonWS(oldRunes[:prefixLen]) + countNonWS(oldRunes[oldEnd:])
	oldNonWS := countNonWS(oldRunes)
	newNonWS := countNonWS(newRunes)
	minNonWS := min(oldNonWS, newNonWS)
	if minNonWS == 0 || matchedNonWS < 2 || matchedNonWS*100 < minNonWS*40 {
		return 0, 0, 0, false
	}

	return prefixLen, oldEnd, newEnd, true
}

func renderCodeWithEmph(text string, codeW int, baseStyle, emphStyle lipgloss.Style, span intraSpan) string {
	padded := padRightDisplayWidth(fitRunesWidth(" "+text, codeW), codeW)
	if !span.ok {
		return baseStyle.Render(padded)
	}
	runes := []rune(padded)
	s := min(max(0, span.start+1), len(runes))
	e := min(max(s, span.end+1), len(runes))
	if s >= e {
		return baseStyle.Render(padded)
	}
	var b strings.Builder
	if s > 0 {
		b.WriteString(baseStyle.Render(string(runes[:s])))
	}
	b.WriteString(emphStyle.Render(string(runes[s:e])))
	if e < len(runes) {
		b.WriteString(baseStyle.Render(string(runes[e:])))
	}
	return b.String()
}

func computeBlockSpans(dels, adds []diffLine) ([]intraSpan, []intraSpan) {
	delSpans := make([]intraSpan, len(dels))
	addSpans := make([]intraSpan, len(adds))
	pairs := min(len(dels), len(adds))
	for k := 0; k < pairs; k++ {
		oldText := sanitizeDiffText(dels[k].text)
		newText := sanitizeDiffText(adds[k].text)
		if p, oe, ne, ok := computeIntraLineSpan(oldText, newText); ok {
			oldRunes := []rune(oldText)
			newRunes := []rune(newText)
			if p < oe && strings.TrimSpace(string(oldRunes[p:oe])) != "" {
				delSpans[k] = intraSpan{start: p, end: oe, ok: true}
			}
			if p < ne && strings.TrimSpace(string(newRunes[p:ne])) != "" {
				addSpans[k] = intraSpan{start: p, end: ne, ok: true}
			}
		}
	}
	return delSpans, addSpans
}

func renderDiffSummaryBar(added, removed int, modeLabel string, fullFile bool, st styles) string {
	addBadge := st.diffStatAdd.Render(fmt.Sprintf("+%d", added))
	delBadge := st.diffStatDel.Render(fmt.Sprintf("-%d", removed))
	parts := []string{addBadge, delBadge}
	if modeLabel != "" {
		parts = append(parts, st.itemMuted.Render("· "+modeLabel))
	}
	if fullFile {
		parts = append(parts, st.diffModeBadge.Render("Arquivo Completo"))
	} else {
		parts = append(parts, st.itemMuted.Render("· Focado"))
	}
	return strings.Join(parts, " ")
}

func renderCleanFileHeader(dl diffLine, width int, st styles) string {
	icon := "●"
	switch dl.fileStatus {
	case "Novo arquivo":
		icon = "+"
	case "Removido":
		icon = "-"
	case "Renomeado":
		icon = "⇄"
	}
	name := dl.filePath
	if dl.fileStatus == "Renomeado" && dl.oldPath != "" && dl.oldPath != dl.filePath {
		name = dl.oldPath + " -> " + dl.filePath
	}
	if name == "" {
		name = dl.oldPath
	}
	label := fmt.Sprintf("%s %s  [%s]", icon, name, dl.fileStatus)
	return lipgloss.NewStyle().MaxWidth(width).MaxHeight(1).Render(
		st.diffFileHeader.Render(fitRunesWidth(label, max(1, width-2))),
	)
}

func renderCleanSectionHeader(dl diffLine, width int, st styles) string {
	if dl.text == "staged" {
		return lipgloss.NewStyle().MaxWidth(width).MaxHeight(1).Render(
			st.diffSectionStaged.Render(fitRunesWidth("● Preparado para commit", max(1, width-2))),
		)
	}
	return lipgloss.NewStyle().MaxWidth(width).MaxHeight(1).Render(
		st.diffSectionUnstaged.Render(fitRunesWidth("○ Alteracoes locais", max(1, width-2))),
	)
}

func formatLineSpan(dl diffLine) string {
	start := dl.newNum
	count := dl.newCount
	if start == 0 {
		start = dl.oldNum
		count = dl.oldCount
	}
	if start <= 0 {
		return ""
	}
	if count <= 1 {
		return fmt.Sprintf("Linhas %d", start)
	}
	return fmt.Sprintf("Linhas %d–%d", start, start+count-1)
}

func renderHunkHeaderLine(dl diffLine, width, activeHunk, totalHunks int, st styles) string {
	num := dl.hunkIdx + 1
	if num <= 0 {
		num = 1
	}
	var pill string
	if activeHunk >= 0 && dl.hunkIdx == activeHunk && totalHunks > 0 {
		pill = st.hunkActive.Render(fmt.Sprintf("▶ Trecho %d/%d", activeHunk+1, totalHunks))
	} else if totalHunks > 0 {
		pill = st.diffHunkPill.Render(fmt.Sprintf("Trecho %d/%d", num, totalHunks))
	} else {
		pill = st.diffHunkPill.Render("Trecho")
	}

	pillW := lipgloss.Width(pill)
	if pillW >= width {
		return fitRunesWidth(pill, width)
	}

	var b strings.Builder
	b.WriteString(pill)
	usedW := pillW

	if span := formatLineSpan(dl); span != "" && usedW+2 < width {
		spanText := fitRunesWidth(" "+span, width-usedW)
		b.WriteString(st.diffHunkBar.Render(spanText))
		usedW += lipgloss.Width(spanText)
	}
	if dl.heading != "" && usedW+4 < width {
		headingText := fitRunesWidth(" · "+sanitizeDiffText(dl.heading), width-usedW)
		b.WriteString(st.diffHunkContext.Render(headingText))
		usedW += lipgloss.Width(headingText)
	}
	if rem := width - usedW; rem > 0 {
		b.WriteString(st.diffHunkBar.Render(strings.Repeat(" ", rem)))
	}
	return lipgloss.NewStyle().MaxWidth(width).MaxHeight(1).Render(b.String())
}

func renderVSCodeUnifiedDiff(raw string, width int, st styles) string {
	rendered, _ := renderDiffUnified(raw, width, diffRenderOpts{activeHunk: -1, activeChange: -1}, st)
	return rendered
}

func renderVSCodeUnifiedDiffHunk(raw string, width int, activeHunk int, st styles) (string, int) {
	return renderDiffUnified(raw, width, diffRenderOpts{activeHunk: activeHunk, activeChange: -1}, st)
}

func renderDiffUnified(raw string, width int, opts diffRenderOpts, st styles) (string, int) {
	if strings.TrimSpace(raw) == "" {
		return st.emptyState.Render("Sem alteracoes para exibir."), 0
	}

	width = max(16, width)
	parsed := parseUnifiedDiff(raw)
	out := make([]string, 0, len(parsed.lines)+4)
	summary := lipgloss.NewStyle().MaxWidth(width).MaxHeight(1).Render(
		renderDiffSummaryBar(parsed.added, parsed.removed, "Unificado", opts.fullFile, st),
	)
	out = append(out, summary)
	out = append(out, st.itemMuted.Render(strings.Repeat("─", width)))

	const gutterWidth = 2
	activeOffset := -1
	sh := newSyntaxHighlighter(opts.filename, st.theme.ChromaStyle)

	renderDel := func(dl diffLine, span intraSpan, isChangeFocus bool) string {
		text := sanitizeDiffText(dl.text)
		numStr := fmt.Sprintf("%4d      ", dl.oldNum)
		nums := st.diffLineNum.Render(numStr)
		gGlyph := "┃-"
		if isChangeFocus {
			gGlyph = "▸-"
		}
		gutter := st.diffDelGutter.Render(gGlyph)
		lineCodeW := max(1, width-lipgloss.Width(numStr)-gutterWidth)
		var code string
		if sh != nil {
			code = sh.renderLine(text, lineCodeW, st.theme.DiffDelBg, st.theme.DiffDelEmphBg, st.theme.TextBright, span, true)
		} else {
			code = renderCodeWithEmph(text, lineCodeW, st.diffDelLine, st.diffDelEmph, span)
		}
		return nums + gutter + code
	}

	renderAdd := func(dl diffLine, span intraSpan, isChangeFocus bool) string {
		text := sanitizeDiffText(dl.text)
		numStr := fmt.Sprintf("     %4d ", dl.newNum)
		nums := st.diffLineNum.Render(numStr)
		gGlyph := "┃+"
		if isChangeFocus {
			gGlyph = "▸+"
		}
		gutter := st.diffAddGutter.Render(gGlyph)
		lineCodeW := max(1, width-lipgloss.Width(numStr)-gutterWidth)
		var code string
		if sh != nil {
			code = sh.renderLine(text, lineCodeW, st.theme.DiffAddBg, st.theme.DiffAddEmphBg, st.theme.TextBright, span, true)
		} else {
			code = renderCodeWithEmph(text, lineCodeW, st.diffAddLine, st.diffAddEmph, span)
		}
		return nums + gutter + code
	}

	changeIdx := -1
	lines := parsed.lines
	for i := 0; i < len(lines); {
		dl := lines[i]
		text := sanitizeDiffText(dl.text)
		switch dl.kind {
		case lineFileHeader:
			if dl.filePath != "" {
				sh = newSyntaxHighlighter(dl.filePath, st.theme.ChromaStyle)
			}
			out = append(out, renderCleanFileHeader(dl, width, st))
			i++
		case lineSection:
			out = append(out, renderCleanSectionHeader(dl, width, st))
			i++
		case lineBinary:
			out = append(out, st.modalWarn.Render(fitRunesWidth(text, width)))
			i++
		case lineMeta:
			out = append(out, st.diffMeta.Render(fitRunesWidth(text, width)))
			i++
		case lineHeader:
			out = append(out, renderDiffHeaderLine(text, width, st))
			i++
		case lineHunk:
			if !opts.fullFile {
				if opts.activeHunk >= 0 && dl.hunkIdx == opts.activeHunk && activeOffset < 0 {
					activeOffset = len(out)
				}
				out = append(out, renderHunkHeaderLine(dl, width, opts.activeHunk, len(parsed.hunks), st))
			}
			i++
		case lineContext:
			numStr := fmt.Sprintf("%4d %4d ", dl.oldNum, dl.newNum)
			nums := st.diffLineNum.Render(numStr)
			gutter := st.diffLineNum.Render("│ ")
			lineCodeW := max(1, width-lipgloss.Width(numStr)-gutterWidth)
			var code string
			if sh != nil {
				code = sh.renderLine(text, lineCodeW, nil, nil, st.theme.Text, intraSpan{}, false)
			} else {
				code = st.itemNormal.Render(fitRunesWidth(" "+text, lineCodeW))
			}
			out = append(out, nums+gutter+code)
			i++
		case lineDel, lineAdd:
			changeIdx++
			isFocused := opts.fullFile && opts.activeChange >= 0 && changeIdx == opts.activeChange
			if isFocused && activeOffset < 0 {
				activeOffset = len(out)
			}
			var dels []diffLine
			for i < len(lines) && lines[i].kind == lineDel {
				dels = append(dels, lines[i])
				i++
			}
			var adds []diffLine
			for i < len(lines) && lines[i].kind == lineAdd {
				adds = append(adds, lines[i])
				i++
			}
			delSpans, addSpans := computeBlockSpans(dels, adds)
			marked := false
			for k, d := range dels {
				out = append(out, renderDel(d, delSpans[k], isFocused && !marked))
				marked = true
			}
			for k, a := range adds {
				out = append(out, renderAdd(a, addSpans[k], isFocused && !marked))
				marked = true
			}
		default:
			i++
		}
	}

	if activeOffset < 0 {
		activeOffset = 0
	}
	return strings.Join(out, "\n"), activeOffset
}

func renderVSCodeSideBySideDiff(raw string, width int, st styles) string {
	rendered, _ := renderDiffSideBySide(raw, width, diffRenderOpts{activeHunk: -1, activeChange: -1}, st)
	return rendered
}

func renderVSCodeSideBySideDiffHunk(raw string, width int, activeHunk int, st styles) (string, int) {
	return renderDiffSideBySide(raw, width, diffRenderOpts{activeHunk: activeHunk, activeChange: -1}, st)
}

func renderDiffSideBySide(raw string, width int, opts diffRenderOpts, st styles) (string, int) {
	if strings.TrimSpace(raw) == "" {
		return st.emptyState.Render("Sem alteracoes para exibir."), 0
	}

	width = max(24, width)
	colW := max(10, (width-3)/2)
	totalW := min(width, colW*2+3)

	parsed := parseUnifiedDiff(raw)
	out := make([]string, 0, len(parsed.lines)+4)
	summary := lipgloss.NewStyle().MaxWidth(width).MaxHeight(1).Render(
		renderDiffSummaryBar(parsed.added, parsed.removed, "Lado a Lado", opts.fullFile, st),
	)
	out = append(out, summary)

	leftHdr := st.diffMeta.Render(padRightDisplayWidth("Antes", colW))
	rightHdr := st.diffMeta.Render(padRightDisplayWidth("Depois", colW))
	sep := st.diffLineNum.Render(" │ ")
	out = append(out, leftHdr+sep+rightHdr)
	out = append(out, st.itemMuted.Render(strings.Repeat("─", totalW)))

	sh := newSyntaxHighlighter(opts.filename, st.theme.ChromaStyle)

	renderLeftCell := func(dl *diffLine, span intraSpan, isChangeFocus bool) string {
		if dl == nil {
			return st.diffLineNum.Render(strings.Repeat(" ", colW))
		}
		text := sanitizeDiffText(dl.text)
		numStr := fmt.Sprintf("%4d ", dl.oldNum)
		codeW := max(1, colW-lipgloss.Width(numStr)-2)
		num := st.diffLineNum.Render(numStr)
		switch dl.kind {
		case lineDel:
			gGlyph := "┃-"
			if isChangeFocus {
				gGlyph = "▸-"
			}
			gutter := st.diffDelGutter.Render(gGlyph)
			var code string
			if sh != nil {
				code = sh.renderLine(text, codeW, st.theme.DiffDelBg, st.theme.DiffDelEmphBg, st.theme.TextBright, span, true)
			} else {
				code = renderCodeWithEmph(text, codeW, st.diffDelLine, st.diffDelEmph, span)
			}
			return num + gutter + code
		default:
			gutter := st.diffLineNum.Render("│ ")
			var code string
			if sh != nil {
				code = sh.renderLine(text, codeW, nil, nil, st.theme.Text, intraSpan{}, true)
			} else {
				code = st.itemNormal.Render(padRightDisplayWidth(" "+text, codeW))
			}
			return num + gutter + code
		}
	}

	renderRightCell := func(dl *diffLine, span intraSpan, isChangeFocus bool) string {
		if dl == nil {
			return st.diffLineNum.Render(strings.Repeat(" ", colW))
		}
		text := sanitizeDiffText(dl.text)
		numStr := fmt.Sprintf("%4d ", dl.newNum)
		codeW := max(1, colW-lipgloss.Width(numStr)-2)
		num := st.diffLineNum.Render(numStr)
		switch dl.kind {
		case lineAdd:
			gGlyph := "┃+"
			if isChangeFocus {
				gGlyph = "▸+"
			}
			gutter := st.diffAddGutter.Render(gGlyph)
			var code string
			if sh != nil {
				code = sh.renderLine(text, codeW, st.theme.DiffAddBg, st.theme.DiffAddEmphBg, st.theme.TextBright, span, true)
			} else {
				code = renderCodeWithEmph(text, codeW, st.diffAddLine, st.diffAddEmph, span)
			}
			return num + gutter + code
		default:
			gutter := st.diffLineNum.Render("│ ")
			var code string
			if sh != nil {
				code = sh.renderLine(text, codeW, nil, nil, st.theme.Text, intraSpan{}, true)
			} else {
				code = st.itemNormal.Render(padRightDisplayWidth(" "+text, codeW))
			}
			return num + gutter + code
		}
	}

	activeOffset := -1
	changeIdx := -1
	lines := parsed.lines
	for i := 0; i < len(lines); {
		dl := lines[i]
		switch dl.kind {
		case lineFileHeader:
			if dl.filePath != "" {
				sh = newSyntaxHighlighter(dl.filePath, st.theme.ChromaStyle)
			}
			out = append(out, renderCleanFileHeader(dl, totalW, st))
			i++
		case lineSection:
			out = append(out, renderCleanSectionHeader(dl, totalW, st))
			i++
		case lineBinary:
			out = append(out, st.modalWarn.Render(fitRunesWidth(sanitizeDiffText(dl.text), totalW)))
			i++
		case lineMeta:
			out = append(out, st.diffMeta.Render(fitRunesWidth(sanitizeDiffText(dl.text), totalW)))
			i++
		case lineHeader:
			out = append(out, renderDiffHeaderLine(dl.text, totalW, st))
			i++
		case lineHunk:
			if !opts.fullFile {
				if opts.activeHunk >= 0 && dl.hunkIdx == opts.activeHunk && activeOffset < 0 {
					activeOffset = len(out)
				}
				out = append(out, renderHunkHeaderLine(dl, totalW, opts.activeHunk, len(parsed.hunks), st))
			}
			i++
		case lineContext:
			c := dl
			out = append(out, renderLeftCell(&c, intraSpan{}, false)+sep+renderRightCell(&c, intraSpan{}, false))
			i++
		case lineDel, lineAdd:
			changeIdx++
			isFocused := opts.fullFile && opts.activeChange >= 0 && changeIdx == opts.activeChange
			if isFocused && activeOffset < 0 {
				activeOffset = len(out)
			}
			var dels []diffLine
			for i < len(lines) && lines[i].kind == lineDel {
				dels = append(dels, lines[i])
				i++
			}
			var adds []diffLine
			for i < len(lines) && lines[i].kind == lineAdd {
				adds = append(adds, lines[i])
				i++
			}
			delSpans, addSpans := computeBlockSpans(dels, adds)
			pairs := max(len(dels), len(adds))
			for k := 0; k < pairs; k++ {
				var lPtr, rPtr *diffLine
				var lSpan, rSpan intraSpan
				if k < len(dels) {
					lPtr = &dels[k]
					lSpan = delSpans[k]
				}
				if k < len(adds) {
					rPtr = &adds[k]
					rSpan = addSpans[k]
				}
				out = append(out, renderLeftCell(lPtr, lSpan, isFocused && k == 0)+sep+renderRightCell(rPtr, rSpan, isFocused && k == 0))
			}
		default:
			i++
		}
	}

	if activeOffset < 0 {
		activeOffset = 0
	}
	return strings.Join(out, "\n"), activeOffset
}

func renderDiffHeaderLine(line string, width int, st styles) string {
	trimmed := fitRunesWidth(sanitizeDiffText(line), width)
	switch {
	case strings.HasPrefix(line, "commit "):
		return st.commitHash.Render(trimmed)
	case strings.HasPrefix(line, "Autor:"), strings.HasPrefix(line, "Data:"):
		return st.commitMeta.Render(trimmed)
	default:
		return st.itemNormal.Render(trimmed)
	}
}

func isPrintableASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] > 0x7e {
			return false
		}
	}
	return true
}

func fitRunesWidth(s string, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	if isPrintableASCII(s) {
		if len(s) <= maxWidth {
			return s
		}
		return s[:maxWidth]
	}
	if lipgloss.Width(s) <= maxWidth {
		return s
	}
	var b strings.Builder
	curW := 0
	for _, r := range s {
		var rw int
		if r >= 0x20 && r <= 0x7e {
			rw = 1
		} else {
			rw = lipgloss.Width(string(r))
		}
		if curW+rw > maxWidth {
			break
		}
		b.WriteRune(r)
		curW += rw
	}
	return b.String()
}

func padRightDisplayWidth(s string, targetWidth int) string {
	fitted := fitRunesWidth(s, targetWidth)
	w := lipgloss.Width(fitted)
	if w >= targetWidth {
		return fitted
	}
	return fitted + strings.Repeat(" ", targetWidth-w)
}
