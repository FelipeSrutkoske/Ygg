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
	file        git.ConflictFile
	isBinary    bool
	activeBlock int
	viewport    viewport.Model
	feedback    string
}

func newConflictResolver(path, raw string, isBinary bool) conflictResolverState {
	vp := viewport.New()
	cf := git.ParseConflictFile(path, raw)
	return conflictResolverState{
		file:        cf,
		isBinary:    isBinary,
		activeBlock: 0,
		viewport:    vp,
	}
}

func (m *Model) openConflictResolver(path, raw string, isBinary bool) {
	m.conflict = newConflictResolver(path, raw, isBinary)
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

func (m Model) renderConflictFallbackBody(width int) string {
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
		m.modal = modalNone
		return m, nil
	}
	if k == "e" {
		return m, openEditorCmd(m.state.RootDir, path)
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
		m.conflict.feedback = "Todos marcados como Sua versao — pressione Enter para salvar"
		m.syncConflictResolverViewport()
	case "T":
		m.conflict.file.ResolveAll(git.ChoiceTheirs)
		m.conflict.feedback = "Todos marcados como Versao recebida — pressione Enter para salvar"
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
		if !m.conflict.file.AllResolved() {
			rem := len(m.conflict.file.Blocks) - m.conflict.file.ResolvedCount()
			if rem == 1 {
				m.conflict.feedback = "Ainda falta 1 conflito — resolva todos antes de salvar"
			} else {
				m.conflict.feedback = fmt.Sprintf("Ainda faltam %d conflitos — resolva todos antes de salvar", rem)
			}
			if next := m.conflict.file.NextUnresolved(0); next >= 0 {
				m.conflict.activeBlock = next
			}
			m.syncConflictResolverViewport()
			m.conflict.viewport.GotoTop()
			return m, nil
		}
		resolved, err := m.conflict.file.BuildResolvedContent()
		if err != nil {
			m.conflict.feedback = err.Error()
			m.syncConflictResolverViewport()
			return m, nil
		}
		m.modal = modalNone
		m.loading = true
		return m, tea.Batch(m.spinner.Tick, saveResolvedConflictCmd(m.client, path, resolved))
	}
	return m, nil
}

func (m Model) renderConflictResolverModal() string {
	modalW := max(40, m.width-4)
	modalH := max(10, m.height-2)
	innerW := max(32, modalW-4)
	innerH := max(4, modalH-2)

	title := fmt.Sprintf("Resolver Conflitos :: %s", m.conflict.file.Path)

	var progressBadge string
	total := len(m.conflict.file.Blocks)
	if !m.conflict.isBinary && total > 0 {
		resolved := m.conflict.file.ResolvedCount()
		var dots strings.Builder
		for i, b := range m.conflict.file.Blocks {
			if i > 0 {
				dots.WriteByte(' ')
			}
			if b.Choice != git.ChoiceUnresolved {
				dots.WriteString("●")
			} else {
				dots.WriteString("○")
			}
		}
		if resolved == total {
			progressBadge = m.styles.conflictResolvedBadge.Render(fmt.Sprintf("✓ %d/%d resolvidos — Enter para salvar", resolved, total))
		} else {
			progressBadge = m.styles.conflictPendingBadge.Render(fmt.Sprintf("%s  %d/%d resolvidos", dots.String(), resolved, total))
		}
	}

	badgeW := lipgloss.Width(progressBadge)
	titleMaxW := max(12, innerW-badgeW-2)
	headerLine := m.styles.modalTitle.Render(truncateText(title, titleMaxW))
	if progressBadge != "" {
		headerLine = clampSingleLine(headerLine+"  "+progressBadge, innerW)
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

	controls := "[1] Sua  [2] Recebida  [3] Ambas  [u] Desfazer  [n/N] Conflito  [A/T] Todos  [Enter] Salvar  [e] $EDITOR  [Esc] Voltar"
	if m.conflict.isBinary || total == 0 {
		controls = "[1] Manter nossa versao  [2] Aceitar recebida  [e] $EDITOR  [Esc] Voltar"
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
	if len(cf.Blocks) == 0 {
		return clampSingleLine(m.styles.modalWarn.Render("Conflito estrutural detectado. Pressione Enter para resolver."), width)
	}

	countLabel := "1 conflito encontrado neste arquivo"
	if len(cf.Blocks) > 1 {
		countLabel = fmt.Sprintf("%d conflitos encontrados neste arquivo", len(cf.Blocks))
	}

	out := []string{
		clampSingleLine(m.styles.conflictPendingBadge.Render("⚠ "+countLabel)+"  "+m.styles.itemMuted.Render("Enter para resolver"), width),
		m.styles.itemMuted.Render(strings.Repeat("─", width)),
	}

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
