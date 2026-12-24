package tui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/FelipeSrutkoske/Ygg/internal/git"
)

type conflictResolverState struct {
	file               git.ConflictFile
	rawContent         string
	fileVersion        string
	externallyModified bool
	diskContent        string
	diskIsBinary       bool
	showExternalDiff   bool
	reviewing          bool
	isBinary           bool
	activeBlock        int
	viewport           viewport.Model
	feedback           string
}

func newConflictResolver(path, raw, version string, isBinary bool) conflictResolverState {
	vp := viewport.New()
	cf := git.ParseConflictFile(path, raw)
	return conflictResolverState{
		file:        cf,
		rawContent:  raw,
		fileVersion: version,
		isBinary:    isBinary,
		activeBlock: 0,
		viewport:    vp,
	}
}

func (m *Model) openConflictResolver(path, raw, version string, isBinary bool) {
	m.conflict = newConflictResolver(path, raw, version, isBinary)
	m.modal = modalConflictResolver
	m.resizeViewport()
	m.syncConflictResolverViewport()
	m.conflict.viewport.GotoTop()
}

func (m *Model) resizeConflictViewport() {
	if m.width == 0 || m.height == 0 {
		return
	}
	modalW := max(40, m.width-4)
	modalH := max(10, m.height-2)
	innerW := max(32, modalW-4)
	extra := 0
	if m.conflict.feedback != "" {
		extra = 1
	}
	m.conflict.viewport.SetWidth(innerW)
	m.conflict.viewport.SetHeight(max(4, modalH-6-extra))
}

func conflictChoiceLabel(c git.ConflictChoice) string {
	switch c {
	case git.ChoiceOurs:
		return "Sua versao"
	case git.ChoiceTheirs:
		return "Versao recebida"
	case git.ChoiceBoth:
		return "Ambas as versoes"
	default:
		return "Pendente"
	}
}

func (m *Model) syncConflictResolverViewport() {
	m.resizeConflictViewport()
	vpW := max(24, m.conflict.viewport.Width())

	if m.conflict.showExternalDiff {
		m.conflict.viewport.SetContent(m.renderExternalConflictDiff(vpW))
		return
	}

	if m.conflict.reviewing {
		m.conflict.viewport.SetContent(m.renderConflictReview(vpW))
		return
	}

	if m.conflict.isBinary || len(m.conflict.file.Blocks) == 0 {
		m.conflict.viewport.SetContent(m.renderConflictFallbackBody(vpW))
		return
	}

	if m.conflict.activeBlock < 0 {
		m.conflict.activeBlock = 0
	} else if m.conflict.activeBlock >= len(m.conflict.file.Blocks) {
		m.conflict.activeBlock = len(m.conflict.file.Blocks) - 1
	}

	b := m.conflict.file.Blocks[m.conflict.activeBlock]
	total := len(m.conflict.file.Blocks)
	sh := newSyntaxHighlighter(m.conflict.file.Path, m.styles.theme.ChromaStyle)

	var sections []string

	if m.conflict.file.HasIssues() {
		sections = append(sections, m.renderConflictIssuesBanner(vpW))
		sections = append(sections, "")
	}

	// Block header + choice status badge
	var statusBadge string
	if b.Choice == git.ChoiceUnresolved {
		statusBadge = m.styles.conflictPendingBadge.Render("Pendente")
	} else {
		statusBadge = m.styles.conflictResolvedBadge.Render("✓ " + conflictChoiceLabel(b.Choice))
	}
	blockHdr := m.styles.modalTitle.Render(fmt.Sprintf("Conflito %d de %d (Linha %d)", m.conflict.activeBlock+1, total, b.StartLine)) + "  " + statusBadge
	sections = append(sections, clampSingleLine(blockHdr, vpW))

	// Comparison cards (side-by-side on wide terminals, stacked on narrow)
	renderCard := func(title string, lines []string, isOurs bool, cardW int) string {
		innerCardW := max(12, cardW-4)
		var hdrStyle lipgloss.Style
		var borderStyle lipgloss.Style
		var lineBg = m.styles.theme.DiffAddBg
		var lineStyle = m.styles.diffAddLine
		if isOurs {
			hdrStyle = m.styles.conflictOurs
			borderStyle = m.styles.conflictCardOurs
		} else {
			hdrStyle = m.styles.conflictTheirs
			borderStyle = m.styles.conflictCardTheirs
			lineBg = m.styles.theme.SelectionBg
			lineStyle = lipgloss.NewStyle().Foreground(m.styles.theme.Info).Background(lineBg)
		}

		cardLines := []string{
			clampSingleLine(hdrStyle.Render(truncateText(title, innerCardW)), innerCardW),
			m.styles.itemMuted.Render(strings.Repeat("─", innerCardW)),
		}
		if len(lines) == 0 {
			cardLines = append(cardLines, m.styles.emptyState.Render(fitRunesWidth("(vazio — trecho removido)", innerCardW)))
		} else {
			for idx, rawL := range lines {
				cleanL := sanitizeDiffText(rawL)
				num := m.styles.diffLineNum.Render(fmt.Sprintf("%2d ", idx+1))
				codeW := max(1, innerCardW-3)
				var code string
				if sh != nil {
					code = sh.renderLine(cleanL, codeW, lineBg, nil, m.styles.theme.TextBright, intraSpan{}, true)
				} else {
					code = lineStyle.Render(padRightDisplayWidth(" "+cleanL, codeW))
				}
				cardLines = append(cardLines, num+code)
			}
		}
		return borderStyle.Width(cardW).Render(strings.Join(cardLines, "\n"))
	}

	oursTitle := fmt.Sprintf("[1] SUA VERSAO (%s)", b.OursLabel)
	theirsTitle := fmt.Sprintf("[2] VERSAO RECEBIDA (%s)", b.TheirsLabel)
	if vpW >= 92 {
		colW := max(20, (vpW-2)/2)
		leftCard := renderCard(oursTitle, b.OursLines, true, colW)
		rightCard := renderCard(theirsTitle, b.TheirsLines, false, colW)
		sections = append(sections, lipgloss.JoinHorizontal(lipgloss.Top, leftCard, "  ", rightCard))
	} else {
		sections = append(sections, renderCard(oursTitle, b.OursLines, true, vpW))
		sections = append(sections, renderCard(theirsTitle, b.TheirsLines, false, vpW))
	}

	// Context & result preview
	sections = append(sections, "")
	sections = append(sections, clampSingleLine(m.styles.diffMeta.Render("Contexto e resultado final deste trecho:"), vpW))
	sections = append(sections, m.styles.itemMuted.Render(strings.Repeat("─", vpW)))

	beforeCtx, afterCtx := m.conflictBlockContext(m.conflict.activeBlock, 4)
	for _, cl := range beforeCtx {
		sections = append(sections, m.renderConflictContextLine(cl, vpW, sh))
	}

	if b.Choice == git.ChoiceUnresolved {
		prompt := fmt.Sprintf("  [?] Pendente: escolha [1] Sua, [2] Recebida ou [3] Ambas")
		sections = append(sections, clampSingleLine(m.styles.modalWarn.Render(fitRunesWidth(prompt, vpW)), vpW))
	} else {
		var chosen []string
		switch b.Choice {
		case git.ChoiceOurs:
			chosen = b.OursLines
		case git.ChoiceTheirs:
			chosen = b.TheirsLines
		case git.ChoiceBoth:
			chosen = append(append([]string(nil), b.OursLines...), b.TheirsLines...)
		}
		if len(chosen) == 0 {
			sections = append(sections, clampSingleLine(m.styles.emptyState.Render("  (trecho removido no resultado final)"), vpW))
		} else {
			for _, rl := range chosen {
				cleanL := sanitizeDiffText(rl)
				gutter := m.styles.diffAddGutter.Render("✓ ")
				codeW := max(1, vpW-2)
				var code string
				if sh != nil {
					code = sh.renderLine(cleanL, codeW, m.styles.theme.DiffAddBg, nil, m.styles.theme.TextBright, intraSpan{}, true)
				} else {
					code = m.styles.diffAddLine.Render(padRightDisplayWidth(" "+cleanL, codeW))
				}
				sections = append(sections, gutter+code)
			}
		}
	}

	for _, cl := range afterCtx {
		sections = append(sections, m.renderConflictContextLine(cl, vpW, sh))
	}

	m.conflict.viewport.SetContent(strings.Join(sections, "\n"))
}

func (m Model) renderConflictContextLine(line string, width int, sh *syntaxHighlighter) string {
	clean := sanitizeDiffText(line)
	gutter := m.styles.diffLineNum.Render("│ ")
	codeW := max(1, width-2)
	if sh != nil {
		return gutter + sh.renderLine(clean, codeW, nil, nil, m.styles.theme.Text, intraSpan{}, false)
	}
	return gutter + m.styles.itemNormal.Render(fitRunesWidth(" "+clean, codeW))
}

func (m Model) conflictBlockContext(blockIdx, radius int) (before, after []string) {
	segs := m.conflict.file.Segments
	segPos := -1
	for i, seg := range segs {
		if seg.IsBlock && seg.BlockIdx == blockIdx {
			segPos = i
			break
		}
	}
	if segPos < 0 {
		return nil, nil
	}
	if segPos > 0 && !segs[segPos-1].IsBlock {
		prev := segs[segPos-1].Lines
		if len(prev) > radius {
			before = prev[len(prev)-radius:]
		} else {
			before = prev
		}
	}
	if segPos+1 < len(segs) && !segs[segPos+1].IsBlock {
		next := segs[segPos+1].Lines
		if len(next) > radius {
			after = next[:radius]
		} else {
			after = next
		}
	}
	return before, after
}

func (m Model) renderConflictIssuesBanner(width int) string {
	lines := []string{
		clampSingleLine(m.styles.modalWarn.Render(fmt.Sprintf("⚠ %d bloco(s) incompleto(s) ou malformado(s) detectado(s) — finalizacao guiada bloqueada:", len(m.conflict.file.Issues))), width),
	}
	for _, iss := range m.conflict.file.Issues {
		lines = append(lines, clampSingleLine(m.styles.itemMuted.Render(truncateText(fmt.Sprintf("  Linha %d: %s", iss.StartLine, iss.Message), width)), width))
	}
	lines = append(lines, clampSingleLine(m.styles.itemMuted.Render("  Revise manualmente pressionando [e] ($EDITOR)."), width))
	return strings.Join(lines, "\n")
}

func splitDisplayLines(s string) []string {
	if s == "" {
		return nil
	}
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

type conflictDiffLine struct {
	op   byte
	text string
}

func diffLinesUnified(a, b []string) []conflictDiffLine {
	const maxCells = 40000
	n, m := len(a), len(b)
	if n*m > maxCells {
		out := make([]conflictDiffLine, 0, n+m)
		for _, line := range a {
			out = append(out, conflictDiffLine{op: '-', text: line})
		}
		for _, line := range b {
			out = append(out, conflictDiffLine{op: '+', text: line})
		}
		return out
	}

	dp := make([][]int, n+1)
	for i := range dp {
		dp[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}

	var out []conflictDiffLine
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case a[i] == b[j]:
			out = append(out, conflictDiffLine{op: ' ', text: a[i]})
			i++
			j++
		case dp[i+1][j] >= dp[i][j+1]:
			out = append(out, conflictDiffLine{op: '-', text: a[i]})
			i++
		default:
			out = append(out, conflictDiffLine{op: '+', text: b[j]})
			j++
		}
	}
	for ; i < n; i++ {
		out = append(out, conflictDiffLine{op: '-', text: a[i]})
	}
	for ; j < m; j++ {
		out = append(out, conflictDiffLine{op: '+', text: b[j]})
	}
	return out
}

func compactDiffContext(ops []conflictDiffLine, radius int) (rows []conflictDiffLine, hasChanges bool) {
	changed := make([]bool, len(ops))
	for i, op := range ops {
		if op.op == '+' || op.op == '-' {
			changed[i] = true
			hasChanges = true
		}
	}
	if !hasChanges {
		return nil, false
	}

	keep := make([]bool, len(ops))
	for i, isChanged := range changed {
		if !isChanged {
			continue
		}
		start := max(0, i-radius)
		end := min(len(ops)-1, i+radius)
		for k := start; k <= end; k++ {
			keep[k] = true
		}
	}

	inSkip := false
	for i, op := range ops {
		if keep[i] {
			rows = append(rows, op)
			inSkip = false
			continue
		}
		if !inSkip {
			rows = append(rows, conflictDiffLine{op: '.', text: "..."})
			inSkip = true
		}
	}
	return rows, true
}

func formatConflictCounts(s git.ConflictSummary) string {
	resWord := "resolvidos"
	if s.ResolvedBlocks == 1 {
		resWord = "resolvido"
	}
	pendWord := "pendentes"
	if s.PendingBlocks == 1 {
		pendWord = "pendente"
	}
	incWord := "incompletos"
	if s.IncompleteBlocks == 1 {
		incWord = "incompleto"
	}
	return fmt.Sprintf("%d %s · %d %s · %d %s", s.ResolvedBlocks, resWord, s.PendingBlocks, pendWord, s.IncompleteBlocks, incWord)
}

func (m Model) renderOriginDiffPanel(title, originLabel, originText, resolvedText string, width int) string {
	lines := []string{
		clampSingleLine(m.styles.modalTitle.Render(truncateText(title, width)), width),
		m.styles.itemMuted.Render(strings.Repeat("─", width)),
	}
	ops := diffLinesUnified(splitDisplayLines(originText), splitDisplayLines(resolvedText))
	rows, hasChanges := compactDiffContext(ops, 2)
	if !hasChanges {
		lines = append(lines, clampSingleLine(m.styles.emptyState.Render(truncateText("Sem diferencas em relacao a "+originLabel+".", width)), width))
		return strings.Join(lines, "\n")
	}
	for _, op := range rows {
		clean := sanitizeDiffText(op.text)
		switch op.op {
		case '-':
			lines = append(lines, clampSingleLine(m.styles.diffDelLine.Render(padRightDisplayWidth("- "+clean, width)), width))
		case '+':
			lines = append(lines, clampSingleLine(m.styles.diffAddLine.Render(padRightDisplayWidth("+ "+clean, width)), width))
		case '.':
			lines = append(lines, clampSingleLine(m.styles.itemMuted.Render(fitRunesWidth("  ...", width)), width))
		default:
			lines = append(lines, clampSingleLine(m.styles.itemNormal.Render(fitRunesWidth("  "+clean, width)), width))
		}
	}
	return strings.Join(lines, "\n")
}

func (m Model) renderConflictReview(width int) string {
	var sections []string

	if m.conflict.file.HasIssues() {
		sections = append(sections, m.renderConflictIssuesBanner(width), "")
	}

	if len(m.conflict.file.Blocks) > 0 {
		sections = append(sections, clampSingleLine(m.styles.diffMeta.Render("Decisoes por bloco:"), width))
		for i, b := range m.conflict.file.Blocks {
			line := fmt.Sprintf("  Bloco %d/%d (linha %d): %s", i+1, len(m.conflict.file.Blocks), b.StartLine, conflictChoiceLabel(b.Choice))
			style := m.styles.itemNormal
			if b.Choice == git.ChoiceUnresolved {
				style = m.styles.modalWarn
			}
			sections = append(sections, clampSingleLine(style.Render(truncateText(line, width)), width))
		}
		sections = append(sections, "")
	}

	if !m.conflict.file.AllResolved() || m.conflict.file.HasIssues() {
		sections = append(sections,
			clampSingleLine(m.styles.modalWarn.Render(truncateText("Resolva todos os blocos pendentes/incompletos para comparar o resultado final e preparar o arquivo.", width)), width),
			clampSingleLine(m.styles.itemMuted.Render("Pressione [v] ou [Esc] para voltar aos blocos, ou [e] para abrir no $EDITOR."), width),
		)
		return strings.Join(sections, "\n")
	}

	resolved, err := m.conflict.file.BuildResolvedContent()
	if err != nil {
		sections = append(sections, clampSingleLine(m.styles.modalWarn.Render(truncateText(err.Error(), width)), width))
		return strings.Join(sections, "\n")
	}
	oursText, theirsText := m.conflict.file.BuildOriginContents()
	oursLabel := "HEAD"
	theirsLabel := "incoming"
	if len(m.conflict.file.Blocks) > 0 {
		oursLabel = m.conflict.file.Blocks[0].OursLabel
		theirsLabel = m.conflict.file.Blocks[0].TheirsLabel
	}

	oursPanelTitle := fmt.Sprintf("Resultado vs Sua versao (%s)", oursLabel)
	theirsPanelTitle := fmt.Sprintf("Resultado vs Versao recebida (%s)", theirsLabel)
	if width >= 96 {
		colW := max(24, (width-2)/2)
		left := m.renderOriginDiffPanel(oursPanelTitle, "Sua versao", oursText, resolved, colW)
		right := m.renderOriginDiffPanel(theirsPanelTitle, "Versao recebida", theirsText, resolved, colW)
		sections = append(sections, lipgloss.JoinHorizontal(lipgloss.Top, left, "  ", right))
	} else {
		sections = append(sections,
			m.renderOriginDiffPanel(oursPanelTitle, "Sua versao", oursText, resolved, width),
			"",
			m.renderOriginDiffPanel(theirsPanelTitle, "Versao recebida", theirsText, resolved, width),
		)
	}
	return strings.Join(sections, "\n")
}

func (m Model) renderExternalConflictDiff(width int) string {
	lines := []string{
		clampSingleLine(m.styles.modalWarn.Render("Comparacao: versao carregada no resolvedor (-) vs disco atual (+)"), width),
		m.styles.itemMuted.Render(strings.Repeat("─", width)),
	}
	if m.conflict.diskIsBinary {
		lines = append(lines, clampSingleLine(m.styles.modalWarn.Render("O arquivo atual no disco e binario. Pressione [r] para recarregar ou [e] para abrir no $EDITOR."), width))
		return strings.Join(lines, "\n")
	}
	ops := diffLinesUnified(splitDisplayLines(m.conflict.rawContent), splitDisplayLines(m.conflict.diskContent))
	if len(ops) == 0 {
		lines = append(lines, clampSingleLine(m.styles.emptyState.Render("(ambas as versoes estao vazias)"), width))
		return strings.Join(lines, "\n")
	}
	for _, op := range ops {
		clean := sanitizeDiffText(op.text)
		switch op.op {
		case '-':
			lines = append(lines, clampSingleLine(m.styles.diffDelLine.Render(padRightDisplayWidth("- "+clean, width)), width))
		case '+':
			lines = append(lines, clampSingleLine(m.styles.diffAddLine.Render(padRightDisplayWidth("+ "+clean, width)), width))
		default:
			lines = append(lines, clampSingleLine(m.styles.itemNormal.Render(fitRunesWidth("  "+clean, width)), width))
		}
	}
	return strings.Join(lines, "\n")
}

func (m Model) renderConflictFallbackBody(width int) string {
	if !m.conflict.isBinary && m.conflict.file.HasIssues() {
		lines := []string{
			m.renderConflictIssuesBanner(width),
			"",
			m.styles.itemNormal.Render("  [e] Abrir no $EDITOR para revisao manual"),
			m.styles.itemMuted.Render("  [Esc] Voltar"),
		}
		return strings.Join(lines, "\n")
	}
	var msg string
	if m.conflict.isBinary {
		msg = "Este arquivo e binario e nao pode ser mesclado linha a linha."
	} else {
		msg = "Este conflito nao possui marcadores de texto (ex.: arquivo alterado de um lado e removido do outro)."
	}
	lines := []string{
		m.styles.modalWarn.Render(fitRunesWidth(msg, width)),
		"",
		m.styles.modalTitle.Render("Como deseja resolver?"),
		"",
		m.styles.conflictOurs.Render("  [1] Manter nossa versao (HEAD)"),
		m.styles.conflictTheirs.Render("  [2] Aceitar versao recebida"),
		m.styles.itemNormal.Render("  [e] Abrir no $EDITOR"),
		m.styles.itemMuted.Render("  [Esc] Voltar"),
	}
	return strings.Join(lines, "\n")
}

func (m Model) handleConflictResolverKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	path := m.conflict.file.Path

	if k == "esc" || k == "q" {
		if m.conflict.showExternalDiff {
			m.conflict.showExternalDiff = false
			m.syncConflictResolverViewport()
			m.conflict.viewport.GotoTop()
			return m, nil
		}
		if m.conflict.reviewing {
			m.conflict.reviewing = false
			m.conflict.feedback = ""
			m.syncConflictResolverViewport()
			m.conflict.viewport.GotoTop()
			return m, nil
		}
		m.modal = modalNone
		return m, nil
	}
	if k == "e" {
		return m, openEditorCmd(m.state.RootDir, path)
	}
	if m.conflict.externallyModified {
		switch k {
		case "c":
			m.conflict.showExternalDiff = !m.conflict.showExternalDiff
			m.syncConflictResolverViewport()
			m.conflict.viewport.GotoTop()
			return m, nil
		case "r":
			m.loading = true
			return m, tea.Batch(m.spinner.Tick, loadConflictFileCmd(m.client, path))
		case "up", "k":
			m.conflict.viewport.ScrollUp(1)
			return m, nil
		case "down", "j":
			m.conflict.viewport.ScrollDown(1)
			return m, nil
		case "pgup", "ctrl+u", "K":
			m.conflict.viewport.HalfPageUp()
			return m, nil
		case "pgdown", "ctrl+d", "J":
			m.conflict.viewport.HalfPageDown()
			return m, nil
		case "g", "home":
			m.conflict.viewport.GotoTop()
			return m, nil
		case "G", "end":
			m.conflict.viewport.GotoBottom()
			return m, nil
		case "enter", "s":
			m.conflict.feedback = "Arquivo alterado externamente! Pressione [c] para comparar ou [r] para recarregar antes de salvar."
			m.syncConflictResolverViewport()
			return m, nil
		}
		return m, nil
	}

	if !m.conflict.isBinary && m.conflict.file.HasIssues() && len(m.conflict.file.Blocks) == 0 {
		switch k {
		case "v":
			m.conflict.reviewing = !m.conflict.reviewing
			m.conflict.feedback = ""
			m.syncConflictResolverViewport()
			m.conflict.viewport.GotoTop()
		case "enter", "s", "1", "2", "3":
			iss := m.conflict.file.Issues[0]
			m.conflict.feedback = fmt.Sprintf("Conflito incompleto (linha %d): revise manualmente no $EDITOR ('e').", iss.StartLine)
			m.syncConflictResolverViewport()
		}
		return m, nil
	}

	if m.conflict.isBinary || len(m.conflict.file.Blocks) == 0 {
		switch k {
		case "1":
			m.modal = modalNone
			m.loading = true
			return m, tea.Batch(m.spinner.Tick, resolveConflictCmd(m.client, path, git.SideOurs))
		case "2":
			m.modal = modalNone
			m.loading = true
			return m, tea.Batch(m.spinner.Tick, resolveConflictCmd(m.client, path, git.SideTheirs))
		}
		return m, nil
	}

	if m.conflict.reviewing {
		switch k {
		case "v":
			m.conflict.reviewing = false
			m.conflict.feedback = ""
			m.syncConflictResolverViewport()
			m.conflict.viewport.GotoTop()
		case "up", "k":
			m.conflict.viewport.ScrollUp(1)
		case "down", "j":
			m.conflict.viewport.ScrollDown(1)
		case "pgup", "ctrl+u", "K":
			m.conflict.viewport.HalfPageUp()
		case "pgdown", "ctrl+d", "J":
			m.conflict.viewport.HalfPageDown()
		case "g", "home":
			m.conflict.viewport.GotoTop()
		case "G", "end":
			m.conflict.viewport.GotoBottom()
		case "enter", "s":
			if m.conflict.file.HasIssues() {
				iss := m.conflict.file.Issues[0]
				m.conflict.feedback = fmt.Sprintf("Finalizacao guiada bloqueada: conflito incompleto na linha %d (%s). Use [e] $EDITOR.", iss.StartLine, iss.Message)
				m.syncConflictResolverViewport()
				return m, nil
			}
			if !m.conflict.file.AllResolved() {
				s := m.conflict.file.Summary()
				m.conflict.feedback = fmt.Sprintf("Ainda ha %d bloco(s) pendente(s) — volte com [v]/[Esc] para concluir.", s.PendingBlocks)
				m.syncConflictResolverViewport()
				return m, nil
			}
			resolved, err := m.conflict.file.BuildResolvedContent()
			if err != nil {
				m.conflict.feedback = err.Error()
				m.syncConflictResolverViewport()
				return m, nil
			}
			m.loading = true
			return m, tea.Batch(m.spinner.Tick, saveResolvedConflictCmd(m.client, path, m.conflict.fileVersion, resolved))
		}
		return m, nil
	}

	applyChoice := func(choice git.ConflictChoice) {
		m.conflict.file.ResolveBlock(m.conflict.activeBlock, choice)
		m.conflict.feedback = ""
		if next := m.conflict.file.NextUnresolved(m.conflict.activeBlock + 1); next >= 0 {
			m.conflict.activeBlock = next
		}
		m.syncConflictResolverViewport()
		m.conflict.viewport.GotoTop()
	}

	switch k {
	case "v":
		m.conflict.reviewing = true
		m.conflict.feedback = ""
		m.syncConflictResolverViewport()
		m.conflict.viewport.GotoTop()
	case "1":
		applyChoice(git.ChoiceOurs)
	case "2":
		applyChoice(git.ChoiceTheirs)
	case "3":
		applyChoice(git.ChoiceBoth)
	case "u":
		m.conflict.file.ResolveBlock(m.conflict.activeBlock, git.ChoiceUnresolved)
		m.conflict.feedback = "Escolha desfeita neste conflito"
		m.syncConflictResolverViewport()
	case "A":
		m.conflict.file.ResolveAll(git.ChoiceOurs)
		m.conflict.feedback = "Todos marcados como Sua versao — pressione Enter para conferir"
		m.syncConflictResolverViewport()
	case "T":
		m.conflict.file.ResolveAll(git.ChoiceTheirs)
		m.conflict.feedback = "Todos marcados como Versao recebida — pressione Enter para conferir"
		m.syncConflictResolverViewport()
	case "n", "tab", "right":
		if m.conflict.activeBlock < len(m.conflict.file.Blocks)-1 {
			m.conflict.activeBlock++
			m.conflict.feedback = ""
			m.syncConflictResolverViewport()
			m.conflict.viewport.GotoTop()
		}
	case "N", "shift+tab", "left":
		if m.conflict.activeBlock > 0 {
			m.conflict.activeBlock--
			m.conflict.feedback = ""
			m.syncConflictResolverViewport()
			m.conflict.viewport.GotoTop()
		}
	case "up", "k":
		m.conflict.viewport.ScrollUp(1)
	case "down", "j":
		m.conflict.viewport.ScrollDown(1)
	case "pgup", "ctrl+u", "K":
		m.conflict.viewport.HalfPageUp()
	case "pgdown", "ctrl+d", "J":
		m.conflict.viewport.HalfPageDown()
	case "g", "home":
		m.conflict.viewport.GotoTop()
	case "G", "end":
		m.conflict.viewport.GotoBottom()
	case "enter", "s":
		if m.conflict.file.HasIssues() {
			iss := m.conflict.file.Issues[0]
			m.conflict.feedback = fmt.Sprintf("Finalizacao guiada bloqueada: conflito incompleto na linha %d (%s). Use [e] $EDITOR.", iss.StartLine, iss.Message)
			m.syncConflictResolverViewport()
			return m, nil
		}
		if !m.conflict.file.AllResolved() {
			rem := len(m.conflict.file.Blocks) - m.conflict.file.ResolvedCount()
			if rem == 1 {
				m.conflict.feedback = "Ainda falta 1 conflito — resolva todos antes de conferir"
			} else {
				m.conflict.feedback = fmt.Sprintf("Ainda faltam %d conflitos — resolva todos antes de conferir", rem)
			}
			if next := m.conflict.file.NextUnresolved(0); next >= 0 {
				m.conflict.activeBlock = next
			}
			m.syncConflictResolverViewport()
			m.conflict.viewport.GotoTop()
			return m, nil
		}
		m.conflict.reviewing = true
		m.conflict.feedback = "Confira as diferencas com as duas origens — Enter/s para preparar ou v/Esc para voltar."
		m.syncConflictResolverViewport()
		m.conflict.viewport.GotoTop()
		return m, nil
	}
	return m, nil
}

func (m Model) renderConflictResolverModal() string {
	modalW := max(40, m.width-4)
	modalH := max(10, m.height-2)
	innerW := max(32, modalW-4)
	innerH := max(4, modalH-2)

	title := fmt.Sprintf("Resolver Conflitos :: %s", m.conflict.file.Path)
	if m.conflict.reviewing {
		title = fmt.Sprintf("Conferencia :: %s", m.conflict.file.Path)
	}

	var progressSummary string
	total := len(m.conflict.file.Blocks)
	if !m.conflict.isBinary && (total > 0 || m.conflict.file.HasIssues()) {
		s := m.conflict.file.Summary()
		progressSummary = formatConflictCounts(s)
	}

	summaryW := lipgloss.Width(progressSummary)
	titleMaxW := max(12, innerW-summaryW-3)
	headerLine := m.styles.modalTitle.Render(truncateText(title, titleMaxW))
	if progressSummary != "" {
		summaryStyle := m.styles.itemMuted
		if m.conflict.file.HasIssues() {
			summaryStyle = m.styles.modalWarn
		}
		headerLine = clampSingleLine(headerLine+"   "+summaryStyle.Render(progressSummary), innerW)
	} else {
		headerLine = clampSingleLine(headerLine, innerW)
	}

	parts := []string{
		headerLine,
		m.styles.itemMuted.Render(strings.Repeat("─", innerW)),
	}
	if m.conflict.feedback != "" {
		parts = append(parts, clampSingleLine(m.styles.modalWarn.Render(truncateText(m.conflict.feedback, innerW)), innerW))
	}

	controls := "[1] Sua  [2] Recebida  [3] Ambas  [u] Desfazer  [n/N] Conflito  [v] Conferir  [A/T] Todos  [Enter] Conferir  [e] $EDITOR  [Esc] Voltar"
	if m.conflict.externallyModified {
		controls = "[c] Comparar  [r] Recarregar  [e] $EDITOR  [Esc] Voltar"
	} else if m.conflict.reviewing {
		if m.conflict.file.AllResolved() && !m.conflict.file.HasIssues() {
			controls = "[Enter/s] Preparar  [v/Esc] Voltar  [e] $EDITOR  [j/k] Rolar"
		} else {
			controls = "[v/Esc] Voltar  [e] $EDITOR  [j/k] Rolar"
		}
	} else if m.conflict.isBinary || total == 0 {
		if !m.conflict.isBinary && m.conflict.file.HasIssues() {
			controls = "[v] Conferencia  [e] Abrir no $EDITOR  [Esc] Voltar"
		} else {
			controls = "[1] Manter nossa versao  [2] Aceitar recebida  [e] $EDITOR  [Esc] Voltar"
		}
	}

	parts = append(parts,
		m.conflict.viewport.View(),
		m.styles.itemMuted.Render(strings.Repeat("─", innerW)),
		clampSingleLine(m.styles.itemMuted.Render(truncateText(controls, innerW)), innerW),
	)

	content := strings.Join(parts, "\n")
	clamped := clampBoxContent(content, innerW, innerH)
	box := m.styles.paneActive.Width(modalW).Height(modalH).Render(clamped)
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box)
}

func (m Model) renderConflictPreview(raw string, width int) string {
	width = max(16, width)
	if strings.TrimSpace(raw) == "" {
		return clampSingleLine(m.styles.emptyState.Render("Arquivo em conflito vazio ou binario. Pressione Enter para resolver."), width)
	}
	if raw == "(binary file)" {
		return clampSingleLine(m.styles.modalWarn.Render("Arquivo binario em conflito. Pressione Enter para escolher a versao."), width)
	}

	cf := git.ParseConflictFile("", raw)
	if len(cf.Blocks) == 0 && !cf.HasIssues() {
		return clampSingleLine(m.styles.modalWarn.Render("Conflito estrutural detectado. Pressione Enter para resolver."), width)
	}

	var out []string
	if cf.HasIssues() {
		out = append(out, clampSingleLine(m.styles.modalWarn.Render(fmt.Sprintf("⚠ %d bloco(s) incompleto(s) ou malformado(s) — revise no $EDITOR", len(cf.Issues))), width))
		for _, iss := range cf.Issues {
			out = append(out, clampSingleLine(m.styles.itemMuted.Render(truncateText(fmt.Sprintf("  Linha %d: %s", iss.StartLine, iss.Message), width)), width))
		}
		out = append(out, m.styles.itemMuted.Render(strings.Repeat("─", width)))
	}
	if len(cf.Blocks) == 0 {
		return strings.Join(out, "\n")
	}

	countLabel := "1 conflito encontrado neste arquivo"
	if len(cf.Blocks) > 1 {
		countLabel = fmt.Sprintf("%d conflitos encontrados neste arquivo", len(cf.Blocks))
	}

	out = append(out,
		clampSingleLine(m.styles.conflictPendingBadge.Render("⚠ "+countLabel)+"  "+m.styles.itemMuted.Render("Enter para resolver"), width),
		m.styles.itemMuted.Render(strings.Repeat("─", width)),
	)

	for i, b := range cf.Blocks {
		hdr := fmt.Sprintf("─── Conflito %d/%d (Linha %d) ", i+1, len(cf.Blocks), b.StartLine)
		if w := lipgloss.Width(hdr); w < width {
			hdr += strings.Repeat("─", width-w)
		}
		out = append(out, clampSingleLine(m.styles.diffHunk.Render(fitRunesWidth(hdr, width)), width))

		out = append(out, clampSingleLine(m.styles.conflictOurs.Render(fitRunesWidth("  Sua versao ("+b.OursLabel+"):", width)), width))
		if len(b.OursLines) == 0 {
			out = append(out, clampSingleLine(m.styles.emptyState.Render("    (vazio)"), width))
		} else {
			for _, l := range b.OursLines {
				out = append(out, clampSingleLine(m.styles.diffAddLine.Render(padRightDisplayWidth("  + "+sanitizeDiffText(l), width)), width))
			}
		}

		out = append(out, clampSingleLine(m.styles.conflictTheirs.Render(fitRunesWidth("  Versao recebida ("+b.TheirsLabel+"):", width)), width))
		if len(b.TheirsLines) == 0 {
			out = append(out, clampSingleLine(m.styles.emptyState.Render("    (vazio)"), width))
		} else {
			for _, l := range b.TheirsLines {
				out = append(out, clampSingleLine(lipgloss.NewStyle().Foreground(m.styles.theme.Info).Background(m.styles.theme.SelectionBg).Render(padRightDisplayWidth("  ~ "+sanitizeDiffText(l), width)), width))
			}
		}
		out = append(out, "")
	}

	return strings.Join(out, "\n")
}
