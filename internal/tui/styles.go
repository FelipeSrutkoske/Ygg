package tui

import "charm.land/lipgloss/v2"

type styles struct {
	theme                 Theme
	headerBox             lipgloss.Style
	paneActive            lipgloss.Style
	paneInactive          lipgloss.Style
	repoName              lipgloss.Style
	branchBadge           lipgloss.Style
	detachedBadge         lipgloss.Style
	unbornBadge           lipgloss.Style
	aheadBehind           lipgloss.Style
	pushBadge             lipgloss.Style
	pullBadge             lipgloss.Style
	stashBadge            lipgloss.Style
	statusClean           lipgloss.Style
	statusDirty           lipgloss.Style
	statusConflict        lipgloss.Style
	tabActive             lipgloss.Style
	tabInactive           lipgloss.Style
	itemNormal            lipgloss.Style
	itemSelected          lipgloss.Style
	itemMuted             lipgloss.Style
	badgeCurrent          lipgloss.Style
	badgeRemote           lipgloss.Style
	badgeConflict         lipgloss.Style
	badgeStaged           lipgloss.Style
	badgeUnstaged         lipgloss.Style
	badgeUntracked        lipgloss.Style
	commitHash            lipgloss.Style
	commitSubject         lipgloss.Style
	commitMeta            lipgloss.Style
	diffAdd               lipgloss.Style
	diffDel               lipgloss.Style
	diffAddLine           lipgloss.Style
	diffDelLine           lipgloss.Style
	diffAddEmph           lipgloss.Style
	diffDelEmph           lipgloss.Style
	diffAddGutter         lipgloss.Style
	diffDelGutter         lipgloss.Style
	diffLineNum           lipgloss.Style
	diffStatAdd           lipgloss.Style
	diffStatDel           lipgloss.Style
	diffHunk              lipgloss.Style
	diffHunkPill          lipgloss.Style
	diffHunkBar           lipgloss.Style
	diffHunkContext       lipgloss.Style
	hunkActive            lipgloss.Style
	diffMeta              lipgloss.Style
	diffFileHeader        lipgloss.Style
	diffHeaderFile        lipgloss.Style
	diffHeaderMode        lipgloss.Style
	diffSectionStaged     lipgloss.Style
	diffSectionUnstaged   lipgloss.Style
	diffModeBadge         lipgloss.Style
	commitRef             lipgloss.Style
	conflictOurs          lipgloss.Style
	conflictSep           lipgloss.Style
	conflictTheirs        lipgloss.Style
	conflictBar           lipgloss.Style
	conflictCardOurs      lipgloss.Style
	conflictCardTheirs    lipgloss.Style
	conflictResolvedBadge lipgloss.Style
	conflictPendingBadge  lipgloss.Style
	bannerInfo            lipgloss.Style
	bannerError           lipgloss.Style
	footer                lipgloss.Style
	cmdBadge              lipgloss.Style
	cmdText               lipgloss.Style
	filterBadge           lipgloss.Style
	modalBox              lipgloss.Style
	modalTitle            lipgloss.Style
	modalWarn             lipgloss.Style
	modalOption           lipgloss.Style
	modalOptionSel        lipgloss.Style
	emptyState            lipgloss.Style
}

func defaultStyles() styles {
	return stylesForTheme(lookupTheme("charm"))
}

func stylesForTheme(t Theme) styles {
	return styles{
		theme: t,
		headerBox: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(t.Accent).
			Padding(0, 1),
		paneActive: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(t.Accent).
			Padding(0, 1),
		paneInactive: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(t.BorderInactive).
			Padding(0, 1),
		repoName: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.TextBright),
		branchBadge: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.TextBright).
			Background(t.Accent).
			Padding(0, 1),
		detachedBadge: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.InvertText).
			Background(t.Highlight).
			Padding(0, 1),
		unbornBadge: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.InvertText).
			Background(t.Info).
			Padding(0, 1),
		aheadBehind: lipgloss.NewStyle().
			Foreground(t.Info).
			Bold(true),
		pushBadge: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.InvertText).
			Background(t.Success).
			Padding(0, 1),
		pullBadge: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.InvertText).
			Background(t.Warning).
			Padding(0, 1),
		stashBadge: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.TextBright).
			Background(t.SelectionBg).
			Padding(0, 1),
		statusClean: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.InvertText).
			Background(t.Success).
			Padding(0, 1),
		statusDirty: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.InvertText).
			Background(t.Warning).
			Padding(0, 1),
		statusConflict: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.TextBright).
			Background(t.Danger).
			Padding(0, 1),
		tabActive: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.TextBright).
			Background(t.Accent).
			Padding(0, 1),
		tabInactive: lipgloss.NewStyle().
			Foreground(t.Muted).
			Padding(0, 1),
		itemNormal: lipgloss.NewStyle().
			Foreground(t.Text),
		itemSelected: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.TextBright).
			Background(t.SelectionBg),
		itemMuted: lipgloss.NewStyle().
			Foreground(t.Muted),
		badgeCurrent: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.Success),
		badgeRemote: lipgloss.NewStyle().
			Foreground(t.Info),
		badgeConflict: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.Danger),
		badgeStaged: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.Success),
		badgeUnstaged: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.Warning),
		badgeUntracked: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.Info),
		commitHash: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.Highlight),
		commitSubject: lipgloss.NewStyle().
			Foreground(t.TextBright),
		commitMeta: lipgloss.NewStyle().
			Foreground(t.Muted),
		diffAdd: lipgloss.NewStyle().
			Foreground(t.DiffAddFg),
		diffDel: lipgloss.NewStyle().
			Foreground(t.DiffDelFg),
		diffAddLine: lipgloss.NewStyle().
			Foreground(t.DiffAddFg).
			Background(t.DiffAddBg),
		diffDelLine: lipgloss.NewStyle().
			Foreground(t.DiffDelFg).
			Background(t.DiffDelBg),
		diffAddEmph: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.TextBright).
			Background(t.DiffAddEmphBg),
		diffDelEmph: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.TextBright).
			Background(t.DiffDelEmphBg),
		diffAddGutter: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.DiffAddGutterFg).
			Background(t.DiffAddGutterBg),
		diffDelGutter: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.DiffDelGutterFg).
			Background(t.DiffDelGutterBg),
		diffLineNum: lipgloss.NewStyle().
			Foreground(t.Muted),
		diffStatAdd: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.InvertText).
			Background(t.Success).
			Padding(0, 1),
		diffStatDel: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.TextBright).
			Background(t.Danger).
			Padding(0, 1),
		diffHunk: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.Info),
		diffHunkPill: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.InvertText).
			Background(t.Info).
			Padding(0, 1),
		diffHunkBar: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.TextBright).
			Background(t.SelectionBg),
		diffHunkContext: lipgloss.NewStyle().
			Italic(true).
			Foreground(t.Muted).
			Background(t.SelectionBg),
		hunkActive: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.InvertText).
			Background(t.Highlight).
			Padding(0, 1),
		diffMeta: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.Muted),
		diffFileHeader: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.TextBright).
			Background(t.SelectionBg).
			Padding(0, 1),
		diffHeaderFile: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.TextBright).
			Background(t.SelectionBg).
			Padding(0, 1),
		diffHeaderMode: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.InvertText).
			Background(t.Accent).
			Padding(0, 1),
		diffSectionStaged: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.InvertText).
			Background(t.Success).
			Padding(0, 1),
		diffSectionUnstaged: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.InvertText).
			Background(t.Warning).
			Padding(0, 1),
		diffModeBadge: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.InvertText).
			Background(t.Info).
			Padding(0, 1),
		commitRef: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.Success),
		conflictOurs: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.Success),
		conflictSep: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.Warning),
		conflictTheirs: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.Info),
		conflictBar: lipgloss.NewStyle().
			Foreground(t.TextBright).
			Background(t.SelectionBg).
			Padding(0, 1),
		conflictCardOurs: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(t.Success).
			Padding(0, 1),
		conflictCardTheirs: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(t.Info).
			Padding(0, 1),
		conflictResolvedBadge: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.InvertText).
			Background(t.Success).
			Padding(0, 1),
		conflictPendingBadge: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.InvertText).
			Background(t.Warning).
			Padding(0, 1),
		bannerInfo: lipgloss.NewStyle().
			Foreground(t.Success),
		bannerError: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.Danger),
		footer: lipgloss.NewStyle().
			Foreground(t.Muted),
		cmdBadge: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.InvertText).
			Background(t.Info).
			Padding(0, 1),
		cmdText: lipgloss.NewStyle().
			Foreground(t.TextBright),
		filterBadge: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.InvertText).
			Background(t.Highlight).
			Padding(0, 1),
		modalBox: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(t.Accent).
			Padding(1, 2),
		modalTitle: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.TextBright),
		modalWarn: lipgloss.NewStyle().
			Foreground(t.Warning),
		modalOption: lipgloss.NewStyle().
			Foreground(t.Text).
			Padding(0, 1),
		modalOptionSel: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.TextBright).
			Background(t.Accent).
			Padding(0, 1),
		emptyState: lipgloss.NewStyle().
			Foreground(t.Muted).
			Italic(true),
	}
}
