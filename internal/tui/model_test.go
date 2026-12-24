package tui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/FelipeSrutkoske/Ygg/internal/ai"
	"github.com/FelipeSrutkoske/Ygg/internal/config"
	"github.com/FelipeSrutkoske/Ygg/internal/git"
)

var ansiSeqRe = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func keyRune(r rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, Text: string(r)}
}

func keySpecial(code rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: code}
}

func setupLoadedTestModel() Model {
	m := NewModel(git.NewClient("."))
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	m = updated.(Model)

	updated, _ = m.Update(repoLoadedMsg{
		state: git.RepoState{
			RepoName:     "ygg",
			Kind:         git.KindNormal,
			Branch:       "main",
			Upstream:     "origin/main",
			Ahead:        2,
			Behind:       1,
			ChangedCount: 2,
		},
		branches: []git.Branch{
			{Name: "main", IsCurrent: true, Upstream: "origin/main", Ahead: 2, Behind: 1},
			{Name: "feat/diff", IsCurrent: false},
		},
		status: []git.FileStatus{
			{Path: "main.go", IsUnstaged: true, WorkStatus: 'M'},
			{Path: "README.md", IsStaged: true, IndexStatus: 'M'},
		},
		lastCmd: "git status --porcelain=v1 --branch",
	})
	m = updated.(Model)

	updated, _ = m.Update(commitsLoadedMsg{
		ref: "",
		commits: []git.Commit{
			{Hash: "abc1234", Subject: "feat: add push", Author: "Felipe", RelativeDate: "2 hours ago"},
			{Hash: "def5678", Subject: "fix: parser", Author: "Ana", RelativeDate: "1 day ago"},
		},
	})
	return updated.(Model)
}

func TestTabSwitching_AndHistoryTab(t *testing.T) {
	m := setupLoadedTestModel()
	if m.activeTab != tabChanges {
		t.Fatalf("expected initial tabChanges, got %v", m.activeTab)
	}

	// Tab -> Branches
	updated, _ := m.Update(keySpecial(tea.KeyTab))
	m = updated.(Model)
	if m.activeTab != tabBranches {
		t.Fatalf("expected tabBranches after Tab, got %v", m.activeTab)
	}

	// Tab -> Commits (Histórico)
	updated, cmd := m.Update(keySpecial(tea.KeyTab))
	m = updated.(Model)
	if m.activeTab != tabCommits {
		t.Fatalf("expected tabCommits after second Tab, got %v", m.activeTab)
	}
	if cmd == nil {
		t.Errorf("expected loadCommitsCmd when entering tabCommits")
	}

	// Direct jump with '1', '2', '3', '4'
	updated, _ = m.Update(keyRune('1'))
	m = updated.(Model)
	if m.activeTab != tabChanges {
		t.Fatalf("expected tabChanges after '1', got %v", m.activeTab)
	}

	updated, _ = m.Update(keyRune('2'))
	m = updated.(Model)
	if m.activeTab != tabBranches {
		t.Fatalf("expected tabBranches after '2', got %v", m.activeTab)
	}

	updated, _ = m.Update(keyRune('3'))
	m = updated.(Model)
	if m.activeTab != tabCommits {
		t.Fatalf("expected tabCommits after '3', got %v", m.activeTab)
	}

	updated, _ = m.Update(keyRune('4'))
	m = updated.(Model)
	if m.activeTab != tabStashes {
		t.Fatalf("expected tabStashes after '4', got %v", m.activeTab)
	}
}

func TestQuickFilter_AcrossTabs(t *testing.T) {
	m := setupLoadedTestModel()
	updated, _ := m.Update(keyRune('2'))
	m = updated.(Model)

	// Start filtering in Branches tab
	updated, _ = m.Update(keyRune('/'))
	m = updated.(Model)
	if !m.filtering {
		t.Fatalf("expected filtering=true after '/'")
	}

	for _, r := range "feat" {
		updated, _ = m.Update(keyRune(r))
		m = updated.(Model)
	}
	if m.filterQuery != "feat" {
		t.Fatalf("filterQuery = %q, want feat", m.filterQuery)
	}
	visBranches := m.visibleBranches()
	if len(visBranches) != 1 || visBranches[0].Name != "feat/diff" {
		t.Fatalf("unexpected visibleBranches: %+v", visBranches)
	}

	// Enter keeps filterQuery active while leaving typing mode
	updated, _ = m.Update(keySpecial(tea.KeyEnter))
	m = updated.(Model)
	if m.filtering {
		t.Fatalf("expected filtering=false after Enter")
	}
	if m.filterQuery != "feat" {
		t.Fatalf("expected filterQuery to stay 'feat' after Enter, got %q", m.filterQuery)
	}

	// Esc clears the filter
	updated, _ = m.Update(keySpecial(tea.KeyEscape))
	m = updated.(Model)
	if m.filterQuery != "" {
		t.Fatalf("expected filterQuery cleared after Esc, got %q", m.filterQuery)
	}
	if len(m.visibleBranches()) != 2 {
		t.Fatalf("expected all 2 branches after clearing filter, got %d", len(m.visibleBranches()))
	}
}

func TestDiffModal_VSCodeToggleAndClose(t *testing.T) {
	m := setupLoadedTestModel()

	updated, _ := m.Update(keyRune('1'))
	m = updated.(Model)

	updated, _ = m.Update(diffLoadedMsg{
		tab:    tabChanges,
		path:   "main.go",
		reqSeq: m.diffReqSeq,
		diff:   "diff --git a/main.go b/main.go\n--- a/main.go\n+++ b/main.go\n@@ -1,2 +1,2 @@\n-oldLine\n+newLine\n keep\n",
	})
	m = updated.(Model)

	// Open diff modal with Enter
	updated, _ = m.Update(keySpecial(tea.KeyEnter))
	m = updated.(Model)
	if m.modal != modalDiffView {
		t.Fatalf("expected modalDiffView after Enter, got %v", m.modal)
	}
	if !m.sideBySideDiff {
		t.Fatalf("expected sideBySideDiff=true on 120-col terminal")
	}

	viewSideBySide := ansiSeqRe.ReplaceAllString(m.renderDiffModal(), "")
	if !strings.Contains(viewSideBySide, "[Lado a Lado]") || !strings.Contains(viewSideBySide, "Antes") {
		t.Errorf("expected side-by-side diff modal content, got:\n%s", viewSideBySide)
	}

	// Toggle to unified with 'l'
	updated, _ = m.Update(keyRune('l'))
	m = updated.(Model)
	if m.sideBySideDiff {
		t.Fatalf("expected sideBySideDiff=false after 'l'")
	}
	viewUnified := ansiSeqRe.ReplaceAllString(m.renderDiffModal(), "")
	if !strings.Contains(viewUnified, "[Unificado]") || !strings.Contains(viewUnified, "Unificado") {
		t.Errorf("expected unified diff modal content, got:\n%s", viewUnified)
	}

	// Close with Esc
	updated, _ = m.Update(keySpecial(tea.KeyEscape))
	m = updated.(Model)
	if m.modal != modalNone {
		t.Fatalf("expected modalNone after Esc, got %v", m.modal)
	}
}

func TestHeaderAndFooter_UpstreamAndCommandPreview(t *testing.T) {
	m := setupLoadedTestModel()
	updated, _ := m.Update(actionDoneMsg{
		message: "Push concluido",
		lastCmd: "git push -u origin main",
	})
	m = updated.(Model)

	header := m.renderHeader()
	for _, want := range []string{"origin/main", "↑2 push (P)", "↓1 pull (p)"} {
		if !strings.Contains(header, want) {
			t.Errorf("header missing %q:\n%s", want, header)
		}
	}

	footer := m.renderFooter()
	if !strings.Contains(footer, "Executado: git push -u origin main") {
		t.Errorf("footer missing command preview:\n%s", footer)
	}
}

func assertClosedBox(t *testing.T, name, rendered string, wantW, wantH int) {
	t.Helper()
	if gotW := lipgloss.Width(rendered); gotW != wantW {
		t.Errorf("%s width = %d, want %d\n%s", name, gotW, wantW, rendered)
	}
	if gotH := lipgloss.Height(rendered); gotH != wantH {
		t.Errorf("%s height = %d, want %d\n%s", name, gotH, wantH, rendered)
	}
	lines := strings.Split(rendered, "\n")
	if len(lines) == 0 {
		t.Fatalf("%s rendered empty", name)
	}
	first := ansiSeqRe.ReplaceAllString(lines[0], "")
	last := ansiSeqRe.ReplaceAllString(lines[len(lines)-1], "")
	if !strings.HasPrefix(first, "╭") || !strings.HasSuffix(first, "╮") {
		t.Errorf("%s top border malformed: %q", name, first)
	}
	if !strings.HasPrefix(last, "╰") || !strings.HasSuffix(last, "╯") {
		t.Errorf("%s bottom border malformed: %q", name, last)
	}
}

func TestPaneAlignment_AllTabsAndSizes(t *testing.T) {
	longSubj := "✨ feat: " + strings.Repeat("extremely_long_commit_subject_with_unicode_çã_and_tabs\t", 3) + " 🚀"
	longAuthor := "Felipe Srutkoske With A Very Long Author Name For Testing Overflow"

	var commits []git.Commit
	for i := 0; i < 40; i++ {
		commits = append(commits, git.Commit{
			Hash:         fmt.Sprintf("abc%04d", i),
			Subject:      fmt.Sprintf("[%02d] %s", i, longSubj),
			Author:       longAuthor,
			RelativeDate: "2 days ago",
		})
	}

	var branches []git.Branch
	for i := 0; i < 30; i++ {
		branches = append(branches, git.Branch{
			Name:     fmt.Sprintf("feature/very-long-branch-name-for-alignment-testing-%02d", i),
			IsRemote: i%3 == 0,
			Ahead:    i,
			Behind:   i % 5,
		})
	}
	branches[0].IsCurrent = true
	branches[0].Upstream = "origin/main"

	var files []git.FileStatus
	files = append(files, git.FileStatus{
		Path:         "internal/tui/very/deep/nested/conflicted_file_with_super_long_name.go",
		IsConflicted: true,
	})
	for i := 1; i < 25; i++ {
		files = append(files, git.FileStatus{
			Path:       fmt.Sprintf("internal/pkg/module_%02d/subpackage/extremely_long_file_name_to_test_wrapping.go", i),
			IsStaged:   i%2 == 0,
			IsUnstaged: i%2 == 1,
		})
	}

	longCodeLine := "\t\treturn fmt.Sprintf(\"%s\", " + strings.Repeat("veryLongVariableName+", 10) + "\"end\")"
	stressDiff := fmt.Sprintf(`diff --git a/internal/tui/views.go b/internal/tui/views.go
index 1111111..2222222 100644
--- a/internal/tui/views.go
+++ b/internal/tui/views.go
@@ -12000,4 +12000,5 @@ func veryLongFunctionSignatureWithManyParametersThatExceedsPaneWidth(ctx context.Context, cfg Config) error {
 %s
-%s
+%s
+%s
 %s
`, longCodeLine, longCodeLine, longCodeLine, longCodeLine, longCodeLine)

	conflictDiff := strings.Join([]string{
		"<<<<<<< HEAD",
		longCodeLine,
		"=======",
		longCodeLine,
		">>>>>>> feature/branch",
	}, "\n")

	sizes := []struct {
		w, h int
	}{
		{80, 24},
		{120, 36},
		{190, 48},
		{260, 65},
	}

	for _, sz := range sizes {
		for _, filtering := range []bool{false, true} {
			for _, tab := range []tabKind{tabBranches, tabChanges, tabCommits, tabStashes} {
				m := NewModel(git.NewClient("."))
				updated, _ := m.Update(tea.WindowSizeMsg{Width: sz.w, Height: sz.h})
				m = updated.(Model)

				updated, _ = m.Update(repoLoadedMsg{
					state: git.RepoState{
						RepoName:      "ygg-stress-repo-name",
						Kind:          git.KindNormal,
						ActiveOp:      git.OpMerge,
						Branch:        branches[0].Name,
						Upstream:      "origin/very-long-upstream-branch-name",
						Ahead:         3,
						Behind:        2,
						ChangedCount:  len(files),
						ConflictCount: 1,
					},
					branches: branches,
					status:   files,
					stashes: []git.StashEntry{
						{Index: 0, Ref: "stash@{0}", Message: "WIP on " + longSubj, RelativeDate: "5 minutes ago"},
						{Index: 1, Ref: "stash@{1}", Message: "very-long stash message for filter alignment", RelativeDate: "2 days ago"},
					},
					lastCmd: "git status --porcelain=v1 --branch --verbose",
				})
				m = updated.(Model)
				m.commits = commits
				m.commitFiles = []git.CommitFile{
					{Status: "M", Path: "internal/tui/views.go"},
					{Status: "A", Path: "internal/git/new_file.go"},
				}
				m.commitFileIdx = 1
				m.activeTab = tab
				m.filtering = filtering
				m.filterQuery = "very-long"

				cases := []struct {
					label   string
					fileIdx int
					diff    string
				}{
					{label: "normal", fileIdx: 1, diff: stressDiff},
				}
				if tab == tabChanges {
					cases = append(cases, struct {
						label   string
						fileIdx int
						diff    string
					}{label: "conflict", fileIdx: 0, diff: conflictDiff})
				}

				for _, tc := range cases {
					m.fileIdx = tc.fileIdx
					m.diffText = tc.diff
					m.commitDiffText = stressDiff
					m.stashDiffText = stressDiff
					m.syncRightPane()

					t.Run(fmt.Sprintf("%dx%d_tab%d_filter%v_%s", sz.w, sz.h, tab, filtering, tc.label), func(t *testing.T) {
						header := m.renderHeader()
						if lipgloss.Height(header) != 3 {
							t.Errorf("header height = %d, want 3\n%s", lipgloss.Height(header), header)
						}
						if lipgloss.Width(header) != sz.w {
							t.Errorf("header width = %d, want %d\n%s", lipgloss.Width(header), sz.w, header)
						}

						leftW, leftH, rightW, rightH := m.paneDimensions()
						left := m.renderLeftPane(leftW, leftH)
						right := m.renderRightPane(rightW, rightH)

						assertClosedBox(t, "left", left, leftW, leftH)
						assertClosedBox(t, "right", right, rightW, rightH)

						if sz.w >= 90 && lipgloss.Height(left) != lipgloss.Height(right) {
							t.Errorf("left height (%d) != right height (%d)", lipgloss.Height(left), lipgloss.Height(right))
						}

						mainView := m.renderMain()
						if gotH := lipgloss.Height(mainView); gotH != sz.h {
							t.Errorf("main view height = %d, want %d", gotH, sz.h)
						}
					})
				}
			}
		}
	}
}

func TestCommitList_AllRowsVisibleAndTabLabel(t *testing.T) {
	m := setupLoadedTestModel()
	m.commits = []git.Commit{
		{Hash: "aaa1111", Subject: "first", Author: "Alice", RelativeDate: "1m ago"},
		{Hash: "\nbbb2222", Subject: "second", Author: "Bob", RelativeDate: "2m ago"},
		{Hash: "\r\nccc3333", Subject: "third", Author: "Carol", RelativeDate: "3m ago"},
	}
	m.activeTab = tabCommits
	m.commitIdx = 2

	renderedList := ansiSeqRe.ReplaceAllString(m.renderCommitList(60, 10), "")
	for _, want := range []string{"aaa1111", "bbb2222", "ccc3333"} {
		if !strings.Contains(renderedList, want) {
			t.Errorf("renderCommitList missing hash %q:\n%s", want, renderedList)
		}
	}

	tabsRow := ansiSeqRe.ReplaceAllString(m.renderTabsRow(44), "")
	if !strings.Contains(tabsRow, "[2] Branch") {
		t.Errorf("expected '[2] Branch' in tabs row, got %q", tabsRow)
	}
	if strings.Contains(tabsRow, "]Br") {
		t.Errorf("unexpected 'Br' abbreviation in tabs row, got %q", tabsRow)
	}
}

func TestTabsRow_NeverAbbreviatesBranchToBr(t *testing.T) {
	m := setupLoadedTestModel()
	abbreviatedBr := regexp.MustCompile(`\bBr\b|\]Br\b`)
	for _, w := range []int{28, 32, 36, 40, 46, 60} {
		row := ansiSeqRe.ReplaceAllString(m.renderTabsRow(w), "")
		if !strings.Contains(row, "Branch") {
			t.Errorf("width %d: expected 'Branch' in tabs row, got %q", w, row)
		}
		if abbreviatedBr.MatchString(row) {
			t.Errorf("width %d: unexpected 'Br' abbreviation in tabs row, got %q", w, row)
		}
	}
}

func TestTab4_StashNavigationAndModals(t *testing.T) {
	m := setupLoadedTestModel()
	m.stashes = []git.StashEntry{
		{Index: 0, Ref: "stash@{0}", Message: "wip first", RelativeDate: "2 mins ago"},
		{Index: 1, Ref: "stash@{1}", Message: "wip second", RelativeDate: "1 hour ago"},
	}

	// Jump to tab 4 (Stashes)
	updated, _ := m.Update(keyRune('4'))
	m = updated.(Model)
	if m.activeTab != tabStashes {
		t.Fatalf("expected tabStashes after '4', got %v", m.activeTab)
	}

	// Move down to second stash
	updated, _ = m.Update(keyRune('j'))
	m = updated.(Model)
	if m.stashIdx != 1 {
		t.Fatalf("expected stashIdx=1 after 'j', got %d", m.stashIdx)
	}

	// Open drop stash modal with 'x'
	updated, _ = m.Update(keyRune('x'))
	m = updated.(Model)
	if m.modal != modalDropStash || m.modalTarget != "stash@{1}" {
		t.Fatalf("expected modalDropStash for stash@{1}, got modal=%v target=%q", m.modal, m.modalTarget)
	}
	updated, _ = m.Update(keySpecial(tea.KeyEscape))
	m = updated.(Model)
	if m.modal != modalNone {
		t.Fatalf("expected modalNone after Esc")
	}

	// Switch to Changes tab ('1') and press 'z' -> modalCreateStash
	updated, _ = m.Update(keyRune('1'))
	m = updated.(Model)
	updated, _ = m.Update(keyRune('z'))
	m = updated.(Model)
	if m.modal != modalCreateStash {
		t.Fatalf("expected modalCreateStash on dirty repo, got %v", m.modal)
	}
}

func TestDiffModal_HunkNavigationAndDiscardModal(t *testing.T) {
	m := setupLoadedTestModel()
	updated, _ := m.Update(keyRune('1'))
	m = updated.(Model)

	twoHunkDiff := `diff --git a/main.go b/main.go
--- a/main.go
+++ b/main.go
@@ -1,2 +1,2 @@
-old1
+new1
 keep
@@ -10,2 +10,2 @@
-old2
+new2
 end
`
	updated, _ = m.Update(diffLoadedMsg{tab: tabChanges, path: "main.go", reqSeq: m.diffReqSeq, diff: twoHunkDiff})
	m = updated.(Model)

	updated, _ = m.Update(keySpecial(tea.KeyEnter))
	m = updated.(Model)
	if m.modal != modalDiffView || m.activeHunkIdx != 0 {
		t.Fatalf("expected modalDiffView with hunk 0, got modal=%v hunk=%d", m.modal, m.activeHunkIdx)
	}

	// Next hunk with 'n'
	updated, _ = m.Update(keyRune('n'))
	m = updated.(Model)
	if m.activeHunkIdx != 1 {
		t.Fatalf("expected activeHunkIdx=1 after 'n', got %d", m.activeHunkIdx)
	}

	// Open discard hunk confirmation with 'x'
	updated, _ = m.Update(keyRune('x'))
	m = updated.(Model)
	if m.modal != modalDiscardHunk || !strings.Contains(m.modalTarget, "Trecho 2/2") {
		t.Fatalf("expected modalDiscardHunk for Trecho 2/2, got modal=%v target=%q", m.modal, m.modalTarget)
	}

	// Esc cancels back to diff modal
	updated, _ = m.Update(keySpecial(tea.KeyEscape))
	m = updated.(Model)
	if m.modal != modalDiffView {
		t.Fatalf("expected return to modalDiffView after Esc, got %v", m.modal)
	}
}

func TestCommitsTab_FileBarDecorationsAndActiveOp(t *testing.T) {
	m := setupLoadedTestModel()
	m.state.ActiveOp = git.OpRebase

	header := ansiSeqRe.ReplaceAllString(m.renderHeader(), "")
	if !strings.Contains(header, "REBASE EM ANDAMENTO") {
		t.Errorf("expected REBASE EM ANDAMENTO in header, got:\n%s", header)
	}

	// Press 'A' to open abort confirmation modal
	updated, _ := m.Update(keyRune('A'))
	m = updated.(Model)
	if m.modal != modalAbortOp {
		t.Fatalf("expected modalAbortOp after 'A', got %v", m.modal)
	}
	updated, _ = m.Update(keySpecial(tea.KeyEscape))
	m = updated.(Model)

	// Switch to tabCommits and load commit files + decorations
	updated, _ = m.Update(keyRune('3'))
	m = updated.(Model)
	m.commits[0].Decorations = "HEAD -> main, tag: v1.2.0"

	commitList := ansiSeqRe.ReplaceAllString(m.renderCommitList(90, 12), "")
	if !strings.Contains(commitList, "tag: v1.2.0") {
		t.Errorf("expected commit decoration in commit list:\n%s", commitList)
	}

	updated, _ = m.Update(commitDiffLoadedMsg{
		hash: "abc1234",
		files: []git.CommitFile{
			{Status: "M", Path: "main.go"},
			{Status: "A", Path: "helper.go"},
		},
		diff: "diff --git a/main.go b/main.go\n--- a/main.go\n+++ b/main.go\n@@ -1 +1 @@\n-a\n+b\n",
	})
	m = updated.(Model)

	updated, cmd := m.Update(keySpecial(tea.KeyRight))
	m = updated.(Model)
	if m.commitFileIdx != 1 || cmd == nil {
		t.Fatalf("expected commitFileIdx=1 and cmd != nil after Right, got idx=%d cmd=%v", m.commitFileIdx, cmd)
	}

	right := ansiSeqRe.ReplaceAllString(m.renderRightPane(70, 20), "")
	if !strings.Contains(right, "Arq 1/2: M main.go") {
		t.Errorf("expected commit file bar in right pane:\n%s", right)
	}
}

func TestBranchesTab_RenameModal(t *testing.T) {
	m := setupLoadedTestModel()
	updated, _ := m.Update(keyRune('2'))
	m = updated.(Model)
	updated, _ = m.Update(keyRune('M'))
	m = updated.(Model)
	if m.modal != modalRenameBranch || m.modalTarget != "main" {
		t.Fatalf("expected modalRenameBranch for main, got modal=%v target=%q", m.modal, m.modalTarget)
	}
	if m.input.Value() != "main" {
		t.Errorf("expected input pre-filled with 'main', got %q", m.input.Value())
	}
}

func TestAutoRefresh_TickAndFocus_PreservesScrollAndSkipsDuringInputModal(t *testing.T) {
	m := setupLoadedTestModel()
	updated, _ := m.Update(keyRune('1'))
	m = updated.(Model)

	// Load a long diff so viewport can scroll
	var lines []string
	lines = append(lines, "diff --git a/main.go b/main.go", "--- a/main.go", "+++ b/main.go", "@@ -1,40 +1,40 @@")
	for i := 0; i < 40; i++ {
		lines = append(lines, fmt.Sprintf("+line %d", i))
	}
	longDiff := strings.Join(lines, "\n") + "\n"
	updated, _ = m.Update(diffLoadedMsg{tab: tabChanges, path: "main.go", reqSeq: m.diffReqSeq, diff: longDiff})
	m = updated.(Model)
	m.viewport.SetYOffset(5)

	// Silent diffLoadedMsg with same content should preserve scroll
	updated, _ = m.Update(diffLoadedMsg{tab: tabChanges, path: "main.go", reqSeq: m.diffReqSeq, diff: longDiff, silent: true})
	m = updated.(Model)
	if m.viewport.YOffset() != 5 {
		t.Fatalf("expected YOffset=5 preserved on unchanged silent diff, got %d", m.viewport.YOffset())
	}

	// Silent diffLoadedMsg with updated content should preserve scroll
	updated, _ = m.Update(diffLoadedMsg{tab: tabChanges, path: "main.go", reqSeq: m.diffReqSeq, diff: longDiff + "+extra\n", silent: true})
	m = updated.(Model)
	if m.viewport.YOffset() != 5 {
		t.Fatalf("expected YOffset=5 preserved on updated silent diff, got %d", m.viewport.YOffset())
	}

	// FocusMsg triggers refresh cmd when idle
	_, focusCmd := m.Update(tea.FocusMsg{})
	if focusCmd == nil {
		t.Fatalf("expected FocusMsg to trigger silent refresh cmd")
	}

	// AutoRefreshTickMsg triggers refresh cmd when idle
	_, tickCmd := m.Update(autoRefreshTickMsg{})
	if tickCmd == nil {
		t.Fatalf("expected autoRefreshTickMsg to return batch cmd")
	}

	// Open commit modal: shouldAutoRefresh becomes false
	m.state.StagedCount = 1
	updated, _ = m.Update(keyRune('c'))
	m = updated.(Model)
	if m.shouldAutoRefresh() {
		t.Fatalf("expected shouldAutoRefresh()=false when modalCommit is open")
	}
	_, focusWhileModal := m.Update(tea.FocusMsg{})
	if focusWhileModal != nil {
		t.Fatalf("expected nil cmd on FocusMsg while modalCommit is open")
	}
}

func TestAPIKeyModal_CtrlK_Paste_AndUnauthorizedRePrompt(t *testing.T) {
	tmpCfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmpCfg)
	t.Setenv("AI_API_KEY", "")

	m := setupLoadedTestModel()

	// Ctrl+K opens modalAPIKey from main screen
	updated, _ := m.Update(tea.KeyPressMsg{Code: 'k', Mod: tea.ModCtrl})
	m = updated.(Model)
	if m.modal != modalAPIKey {
		t.Fatalf("expected modalAPIKey after Ctrl+K, got %v", m.modal)
	}

	// PasteMsg trims whitespace and populates input
	updated, _ = m.Update(tea.PasteMsg{Content: "  nvapi-test-12345678  \n"})
	m = updated.(Model)
	if m.input.Value() != "nvapi-test-12345678" {
		t.Fatalf("expected trimmed pasted key, got %q", m.input.Value())
	}

	// Enter saves key and returns to modalNone
	updated, _ = m.Update(keySpecial(tea.KeyEnter))
	m = updated.(Model)
	if m.modal != modalNone {
		t.Fatalf("expected modalNone after saving key, got %v", m.modal)
	}
	cfg, err := config.Load()
	if err != nil || cfg.AIAPIKey != "nvapi-test-12345678" {
		t.Fatalf("expected saved key in config, got %q (err=%v)", cfg.AIAPIKey, err)
	}

	// Unauthorized error from AI generation re-opens modalAPIKey
	m.modal = modalCommit
	updated, _ = m.Update(commitMsgGeneratedMsg{err: ai.ErrUnauthorized})
	m = updated.(Model)
	if m.modal != modalAPIKey || m.apiKeyReturnModal != modalCommit {
		t.Fatalf("expected modalAPIKey returning to modalCommit on 401/403, got modal=%v return=%v", m.modal, m.apiKeyReturnModal)
	}
	if !strings.Contains(m.renderModal(), "401/403") {
		t.Errorf("expected 401/403 error rendered in modalAPIKey")
	}
}

func TestFullFileDiffToggle_MainAndModal(t *testing.T) {
	m := setupLoadedTestModel()
	if m.fullFileDiff {
		t.Fatalf("expected fullFileDiff=false initially")
	}

	// Press 'a' in Changes tab -> enables fullFileDiff and returns reload cmd
	updated, cmd := m.Update(keyRune('a'))
	m = updated.(Model)
	if !m.fullFileDiff || cmd == nil {
		t.Fatalf("expected fullFileDiff=true and non-nil cmd after 'a', got full=%v cmd=%v", m.fullFileDiff, cmd != nil)
	}

	var lines []string
	lines = append(lines, "diff --git a/main.go b/main.go", "--- a/main.go", "+++ b/main.go", "@@ -1,20 +1,20 @@")
	for i := 1; i <= 20; i++ {
		switch i {
		case 3:
			lines = append(lines, "-old3", "+new3")
		case 17:
			lines = append(lines, "-old17", "+new17")
		default:
			lines = append(lines, fmt.Sprintf(" line%d", i))
		}
	}
	updated, _ = m.Update(diffLoadedMsg{tab: tabChanges, path: "main.go", fullFile: true, reqSeq: m.diffReqSeq, diff: strings.Join(lines, "\n") + "\n"})
	m = updated.(Model)

	updated, _ = m.Update(keySpecial(tea.KeyEnter))
	m = updated.(Model)
	if m.modal != modalDiffView || m.activeChangeIdx != 0 {
		t.Fatalf("expected modalDiffView with activeChangeIdx=0, got modal=%v idx=%d", m.modal, m.activeChangeIdx)
	}

	updated, _ = m.Update(keyRune('n'))
	m = updated.(Model)
	if m.activeChangeIdx != 1 {
		t.Fatalf("expected activeChangeIdx=1 after 'n' in full-file mode, got %d", m.activeChangeIdx)
	}

	// 'a' inside modal toggles fullFileDiff back off
	updated, cmd = m.Update(keyRune('a'))
	m = updated.(Model)
	if m.fullFileDiff || cmd == nil {
		t.Fatalf("expected fullFileDiff=false and reload cmd after 'a' in modal")
	}
}

func TestMouseWheel_ScrollsRightPaneAndModals(t *testing.T) {
	m := setupLoadedTestModel()
	var lines []string
	lines = append(lines, "diff --git a/main.go b/main.go", "--- a/main.go", "+++ b/main.go", "@@ -1,60 +1,60 @@")
	for i := 0; i < 60; i++ {
		lines = append(lines, fmt.Sprintf("+line %d", i))
	}
	updated, _ := m.Update(diffLoadedMsg{tab: tabChanges, path: "main.go", reqSeq: m.diffReqSeq, diff: strings.Join(lines, "\n") + "\n"})
	m = updated.(Model)

	// Scroll right pane with mouse wheel down (X=90 is inside right pane at width 120)
	updated, _ = m.Update(tea.MouseWheelMsg{X: 90, Y: 15, Button: tea.MouseWheelDown})
	m = updated.(Model)
	if m.viewport.YOffset() == 0 {
		t.Fatalf("expected right pane viewport to scroll down on mouse wheel")
	}

	// Scroll left pane with mouse wheel down (X=5 is inside left pane)
	updated, _ = m.Update(tea.MouseWheelMsg{X: 5, Y: 10, Button: tea.MouseWheelDown})
	m = updated.(Model)
	if m.fileIdx != 1 {
		t.Fatalf("expected fileIdx=1 after mouse wheel down on left pane, got %d", m.fileIdx)
	}

	// Deliver diff for the newly selected file before scrolling modalDiffView
	updated, _ = m.Update(diffLoadedMsg{tab: tabChanges, path: "README.md", reqSeq: m.diffReqSeq, diff: strings.Join(lines, "\n") + "\n"})
	m = updated.(Model)

	// Open modalDiffView and scroll with mouse wheel
	updated, _ = m.Update(keySpecial(tea.KeyEnter))
	m = updated.(Model)
	updated, _ = m.Update(tea.MouseWheelMsg{X: 50, Y: 15, Button: tea.MouseWheelDown})
	m = updated.(Model)
	if m.diffModalViewport.YOffset() == 0 {
		t.Fatalf("expected diffModalViewport to scroll down on mouse wheel")
	}
}

func TestThemeModal_LivePreviewSaveAndCancel(t *testing.T) {
	tmpCfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmpCfg)
	t.Setenv("AI_API_KEY", "")
	t.Setenv("YGG_THEME", "")
	if err := config.Save(config.Config{AIAPIKey: "keep-secret-key", Theme: "charm"}); err != nil {
		t.Fatalf("seed config: %v", err)
	}

	m := setupLoadedTestModel()
	if m.styles.theme.ID != "charm" {
		t.Fatalf("expected initial theme 'charm', got %q", m.styles.theme.ID)
	}

	// Open theme modal with 'T'
	updated, _ := m.Update(keyRune('T'))
	m = updated.(Model)
	if m.modal != modalTheme {
		t.Fatalf("expected modalTheme after 'T', got %v", m.modal)
	}

	// Move down -> live preview changes theme
	updated, _ = m.Update(keyRune('j'))
	m = updated.(Model)
	previewID := m.styles.theme.ID
	if previewID == "charm" {
		t.Fatalf("expected live preview to switch theme on 'j'")
	}

	// Cancel with Esc -> restores previous theme
	updated, _ = m.Update(keySpecial(tea.KeyEscape))
	m = updated.(Model)
	if m.modal != modalNone || m.styles.theme.ID != "charm" {
		t.Fatalf("expected modalNone and restored theme 'charm', got modal=%v theme=%q", m.modal, m.styles.theme.ID)
	}

	// Re-open, select previewID, confirm with Enter -> persists without wiping AIAPIKey
	updated, _ = m.Update(keyRune('T'))
	m = updated.(Model)
	updated, _ = m.Update(keyRune('j'))
	m = updated.(Model)
	updated, _ = m.Update(keySpecial(tea.KeyEnter))
	m = updated.(Model)
	if m.modal != modalNone || m.styles.theme.ID != previewID {
		t.Fatalf("expected theme %q applied and modal closed", previewID)
	}

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	if cfg.Theme != previewID || cfg.AIAPIKey != "keep-secret-key" {
		t.Fatalf("expected persisted theme=%q and preserved AIAPIKey, got %+v", previewID, cfg)
	}
}

func TestMouseWheel_LeftListThrottlesBurstToSingleStep(t *testing.T) {
	m := setupLoadedTestModel()
	var files []git.FileStatus
	for i := 0; i < 12; i++ {
		files = append(files, git.FileStatus{Path: fmt.Sprintf("f%02d.go", i), IsUnstaged: true, WorkStatus: 'M'})
	}
	m.files = files

	// Single mouse wheel click emits a burst of 5 events within <40ms -> moves exactly 1 row
	for i := 0; i < 5; i++ {
		updated, _ := m.Update(tea.MouseWheelMsg{X: 5, Y: 10, Button: tea.MouseWheelDown})
		m = updated.(Model)
	}
	if m.fileIdx != 1 {
		t.Fatalf("expected fileIdx=1 after 5-event click burst, got %d", m.fileIdx)
	}

	// Next fast click (>=50ms later) with 5-event burst -> moves exactly 1 more row
	m.lastListWheelAt = time.Now().Add(-60 * time.Millisecond)
	for i := 0; i < 5; i++ {
		updated, _ := m.Update(tea.MouseWheelMsg{X: 5, Y: 10, Button: tea.MouseWheelDown})
		m = updated.(Model)
	}
	if m.fileIdx != 2 {
		t.Fatalf("expected fileIdx=2 after second click burst, got %d", m.fileIdx)
	}

	// Immediate direction reversal -> moves back to 1 right away
	updated, _ := m.Update(tea.MouseWheelMsg{X: 5, Y: 10, Button: tea.MouseWheelUp})
	m = updated.(Model)
	if m.fileIdx != 1 {
		t.Fatalf("expected fileIdx=1 on immediate wheel reversal, got %d", m.fileIdx)
	}
}

func TestMouseWheel_DebouncesDiffLoadAndDropsStaleDiffs(t *testing.T) {
	m := setupLoadedTestModel()
	m.diffText = "current"

	prevSeq := m.diffReqSeq
	updated, cmd := m.Update(tea.MouseWheelMsg{X: 5, Y: 10, Button: tea.MouseWheelDown})
	m = updated.(Model)
	if m.fileIdx != 1 || m.diffReqSeq != prevSeq+1 || cmd == nil {
		t.Fatalf("expected fileIdx=1, incremented diffReqSeq, and debounce cmd; got idx=%d seq=%d cmd=%v", m.fileIdx, m.diffReqSeq, cmd != nil)
	}

	// Stale diff from earlier reqSeq must be ignored
	updated, _ = m.Update(diffLoadedMsg{path: "main.go", diff: "stale-diff", reqSeq: m.diffReqSeq - 1})
	m = updated.(Model)
	if m.diffText == "stale-diff" {
		t.Fatalf("expected stale diffLoadedMsg to be dropped")
	}

	// Stale debounce tick must return nil cmd
	updated, staleCmd := m.Update(diffDebounceMsg{seq: m.diffReqSeq - 1})
	m = updated.(Model)
	if staleCmd != nil {
		t.Fatalf("expected nil cmd for stale diffDebounceMsg")
	}

	// Matching debounce tick triggers git diff load cmd
	updated, loadCmd := m.Update(diffDebounceMsg{seq: m.diffReqSeq})
	_ = updated.(Model)
	if loadCmd == nil {
		t.Fatalf("expected non-nil load cmd for current diffDebounceMsg")
	}
}

func TestStageFile_PreservesOrderAndCursorPosition(t *testing.T) {
	m := setupLoadedTestModel()
	updated, _ := m.Update(repoLoadedMsg{
		state: git.RepoState{RepoName: "ygg", Kind: git.KindNormal, Branch: "main", ChangedCount: 4},
		status: []git.FileStatus{
			{Path: "z.go", IsUnstaged: true, WorkStatus: 'M'},
			{Path: "m.go", IsUntracked: true, IndexStatus: '?', WorkStatus: '?'},
			{Path: "a.go", IsUnstaged: true, WorkStatus: 'M'},
			{Path: "b.go", IsUntracked: true, IndexStatus: '?', WorkStatus: '?'},
		},
	})
	m = updated.(Model)

	wantOrder := []string{"a.go", "z.go", "b.go", "m.go"}
	for i, want := range wantOrder {
		if m.files[i].Path != want {
			t.Fatalf("initial grouped order[%d] = %q, want %q (full=%+v)", i, m.files[i].Path, want, m.files)
		}
	}

	// Stage new file b.go (index 2) -> stays in new-files group at index 2
	m.fileIdx = 2
	updated, _ = m.Update(repoLoadedMsg{
		state: git.RepoState{RepoName: "ygg", Kind: git.KindNormal, Branch: "main", ChangedCount: 4, StagedCount: 1},
		status: []git.FileStatus{
			{Path: "b.go", IsStaged: true, IndexStatus: 'A'},
			{Path: "z.go", IsUnstaged: true, WorkStatus: 'M'},
			{Path: "a.go", IsUnstaged: true, WorkStatus: 'M'},
			{Path: "m.go", IsUntracked: true, IndexStatus: '?', WorkStatus: '?'},
		},
	})
	m = updated.(Model)

	for i, want := range wantOrder {
		if m.files[i].Path != want {
			t.Fatalf("after staging new file, order[%d] = %q, want %q", i, m.files[i].Path, want)
		}
	}
	if m.fileIdx != 2 {
		t.Fatalf("expected b.go to stay selected at index 2, got %d", m.fileIdx)
	}

	// Stage modified file a.go (index 0) -> stays at index 0
	m.fileIdx = 0
	updated, _ = m.Update(repoLoadedMsg{
		state: git.RepoState{RepoName: "ygg", Kind: git.KindNormal, Branch: "main", ChangedCount: 4, StagedCount: 2},
		status: []git.FileStatus{
			{Path: "a.go", IsStaged: true, IndexStatus: 'M'},
			{Path: "b.go", IsStaged: true, IndexStatus: 'A'},
			{Path: "z.go", IsUnstaged: true, WorkStatus: 'M'},
			{Path: "m.go", IsUntracked: true, IndexStatus: '?', WorkStatus: '?'},
		},
	})
	m = updated.(Model)
	if m.files[0].Path != "a.go" || m.fileIdx != 0 {
		t.Fatalf("expected a.go to stay at index 0, got idx=%d files=%+v", m.fileIdx, m.files)
	}
}

func TestHelpKeyH_OpensAndClosesGuideModal(t *testing.T) {
	m := setupLoadedTestModel()

	updated, _ := m.Update(keyRune('h'))
	m = updated.(Model)
	if m.modal != modalHelp {
		t.Fatalf("expected modalHelp after 'h', got %v", m.modal)
	}

	rendered := ansiSeqRe.ReplaceAllString(m.renderHelpModal(), "")
	for _, want := range []string{"Geral & Navegacao", "Alteracoes & Diff", "Branch", "Conflitos", "Espaco / s"} {
		if !strings.Contains(rendered, want) {
			t.Errorf("help guide missing %q:\n%s", want, rendered)
		}
	}

	// Narrow 80x24 layout stacks cleanly and supports vertical scrolling with j/k
	updated, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m = updated.(Model)
	updated, _ = m.Update(keyRune('j'))
	m = updated.(Model)
	if m.helpViewport.YOffset() == 0 {
		t.Fatalf("expected helpViewport to scroll down on 'j' in 80x24")
	}

	updated, _ = m.Update(keyRune('h'))
	m = updated.(Model)
	if m.modal != modalNone {
		t.Fatalf("expected modalNone after closing help with 'h', got %v", m.modal)
	}
}

func TestLeftPaneHints_NoEllipsisAtStandardWidths(t *testing.T) {
	m := setupLoadedTestModel()
	m.stashes = []git.StashEntry{{Index: 0, Ref: "stash@{0}", Message: "wip", RelativeDate: "1m"}}

	for _, w := range []int{34, 42} {
		checks := map[string]string{
			"files":    ansiSeqRe.ReplaceAllString(m.renderFileList(w, 10), ""),
			"branches": ansiSeqRe.ReplaceAllString(m.renderBranchList(w, 10), ""),
			"commits":  ansiSeqRe.ReplaceAllString(m.renderCommitList(w, 10), ""),
			"stashes":  ansiSeqRe.ReplaceAllString(m.renderStashList(w, 10), ""),
		}
		for name, out := range checks {
			lines := strings.Split(out, "\n")
			hintLine := lines[len(lines)-1]
			if !strings.Contains(hintLine, "h:help") {
				t.Errorf("%s width %d: expected 'h:help' in hint line %q", name, w, hintLine)
			}
			if strings.Contains(hintLine, "...") {
				t.Errorf("%s width %d: unexpected ellipsis in hint line %q", name, w, hintLine)
			}
		}
	}
}

func TestIgnoreKeybindAddsFileToGitignore(t *testing.T) {
	emptyModel := NewModel(git.NewClient(t.TempDir()))
	_, cmd := emptyModel.Update(keyRune('i'))
	if cmd != nil {
		t.Fatalf("expected nil cmd on empty file list")
	}

	m := setupLoadedTestModel()
	if !key.Matches(keyRune('i'), m.keys.Ignore) {
		t.Fatalf("expected 'i' to match m.keys.Ignore")
	}
	help := ansiSeqRe.ReplaceAllString(m.renderHelpGuideContent(100), "")
	if !strings.Contains(help, ".gitignore") {
		t.Fatalf("expected help guide to mention .gitignore")
	}

	updated, cmd := m.Update(keyRune('i'))
	if cmd == nil {
		t.Fatalf("expected non-nil cmd when pressing 'i' with selected file")
	}
	if !updated.(Model).loading {
		t.Fatalf("expected loading=true after pressing 'i'")
	}
}

func TestAddToGitignoreCmd(t *testing.T) {
	dir := t.TempDir()
	cmd := exec.Command("git", "-C", dir, "init", "-b", "main")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init failed: %v\n%s", err, string(out))
	}
	if err := os.WriteFile(filepath.Join(dir, "secret.env"), []byte("KEY=1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	client := git.NewClient(dir)

	msg := addToGitignoreCmd(client, git.FileStatus{Path: "secret.env", IsUntracked: true})().(actionDoneMsg)
	if msg.err != nil || !strings.Contains(msg.message, "Adicionado ao .gitignore") {
		t.Fatalf("unexpected msg for untracked: %+v", msg)
	}

	msgDup := addToGitignoreCmd(client, git.FileStatus{Path: "secret.env", IsUntracked: true})().(actionDoneMsg)
	if msgDup.err != nil || !strings.Contains(msgDup.message, "Já está no .gitignore") {
		t.Fatalf("unexpected msg for duplicate: %+v", msgDup)
	}

	msgTracked := addToGitignoreCmd(client, git.FileStatus{Path: "tracked.txt", IsUnstaged: true})().(actionDoneMsg)
	if msgTracked.err != nil || !strings.Contains(msgTracked.message, "já rastreado") {
		t.Fatalf("unexpected msg for tracked file: %+v", msgTracked)
	}
}

func TestCommitModalFixedWidthAndCursorStart(t *testing.T) {
	m := setupLoadedTestModel()
	m.state.StagedCount = 2
	m.modal = modalCommit
	m.commitInput.SetWidth(commitInputWidth(m.width))
	m.loading = true

	loadingView := ansiSeqRe.ReplaceAllString(m.renderModal(), "")
	var loadingBoxWidth int
	for _, line := range strings.Split(loadingView, "\n") {
		if strings.Contains(line, "╭") && strings.Contains(line, "╮") {
			loadingBoxWidth = lipgloss.Width(strings.TrimSpace(line))
			break
		}
	}

	generated := "feat: improve update flow and build metadata version reporting across commands"
	updated, _ := m.Update(commitMsgGeneratedMsg{message: generated})
	m = updated.(Model)

	if m.commitInput.Line() != 0 || m.commitInput.Column() != 0 {
		t.Fatalf("expected cursor at start (0,0), got (%d,%d)", m.commitInput.Line(), m.commitInput.Column())
	}

	doneView := ansiSeqRe.ReplaceAllString(m.renderModal(), "")
	var doneBoxWidth int
	for _, line := range strings.Split(doneView, "\n") {
		if strings.Contains(line, "╭") && strings.Contains(line, "╮") {
			doneBoxWidth = lipgloss.Width(strings.TrimSpace(line))
			break
		}
	}

	if loadingBoxWidth == 0 || loadingBoxWidth != doneBoxWidth {
		t.Fatalf("expected constant modal width, got loading=%d done=%d", loadingBoxWidth, doneBoxWidth)
	}
	if !strings.Contains(doneView, "feat: improve update flow") || !strings.Contains(doneView, "across") || !strings.Contains(doneView, "commands") {
		t.Fatalf("expected full wrapped generated message to be visible in modal:\n%s", doneView)
	}
}

func TestBranchesTab_IgnoresStaleCommitsLoadedMsg(t *testing.T) {
	m := setupLoadedTestModel()

	// Switch to [2] Branches (starts on branch 0: "main").
	updated, _ := m.Update(keyRune('2'))
	m = updated.(Model)
	if m.activeTab != tabBranches {
		t.Fatalf("expected tabBranches, got %v", m.activeTab)
	}
	if len(m.commits) != 0 {
		t.Fatalf("expected stale commits to be cleared while loading main, got %d", len(m.commits))
	}
	if got := ansiSeqRe.ReplaceAllString(m.renderCommitLog(60), ""); !strings.Contains(got, "Carregando commits") {
		t.Fatalf("expected loading indicator while commitsRef != selected branch, got %q", got)
	}

	mainCommits := []git.Commit{
		{Hash: "111aaaa", Subject: "main commit", Author: "Felipe", RelativeDate: "1 hour ago"},
	}
	featCommits := []git.Commit{
		{Hash: "222bbbb", Subject: "feat/diff exclusive commit", Author: "Felipe", RelativeDate: "5 mins ago"},
	}

	// Move to feat/diff, then back to main.
	updated, _ = m.Update(keySpecial(tea.KeyDown))
	m = updated.(Model)
	if m.branchIdx != 1 {
		t.Fatalf("expected branchIdx=1, got %d", m.branchIdx)
	}
	updated, _ = m.Update(keySpecial(tea.KeyUp))
	m = updated.(Model)
	if m.branchIdx != 0 {
		t.Fatalf("expected branchIdx=0, got %d", m.branchIdx)
	}

	// Load main commits.
	updated, _ = m.Update(commitsLoadedMsg{ref: "main", commits: mainCommits})
	m = updated.(Model)
	if m.commitsRef != "main" || len(m.commits) != 1 || m.commits[0].Subject != "main commit" {
		t.Fatalf("expected main commits, got ref=%q commits=%+v", m.commitsRef, m.commits)
	}

	// Late/stale response from feat/diff must be ignored while main is selected.
	updated, _ = m.Update(commitsLoadedMsg{ref: "feat/diff", commits: featCommits})
	m = updated.(Model)
	if m.commitsRef != "main" || len(m.commits) != 1 || m.commits[0].Subject != "main commit" {
		t.Fatalf("stale feat/diff commits overwrote main: ref=%q commits=%+v", m.commitsRef, m.commits)
	}
}

func TestDiffLoaded_SilentStaleResponseDroppedAndActionsBlocked(t *testing.T) {
	m := setupLoadedTestModel()
	diffA := "diff --git a/main.go b/main.go\n--- a/main.go\n+++ b/main.go\n@@ -1 +1 @@\n-oldA\n+newA\n"
	diffB := "diff --git a/README.md b/README.md\n--- a/README.md\n+++ b/README.md\n@@ -1 +1 @@\n-oldB\n+newB\n"

	seqA := m.diffReqSeq
	// Move to file B (README.md) -> bumps diffReqSeq and clears loaded diff.
	updated, _ := m.Update(keySpecial(tea.KeyDown))
	m = updated.(Model)
	seqB := m.diffReqSeq
	if m.fileIdx != 1 || seqB == seqA {
		t.Fatalf("expected fileIdx=1 and bumped seq, got idx=%d seqA=%d seqB=%d", m.fileIdx, seqA, seqB)
	}

	// Open diff modal before B finishes loading: hunk actions must be blocked.
	updated, _ = m.Update(keySpecial(tea.KeyEnter))
	m = updated.(Model)
	if rendered := ansiSeqRe.ReplaceAllString(m.diffModalViewport.View(), ""); strings.Contains(rendered, "newA") {
		t.Fatalf("stale A diff leaked under B title while loading:\n%s", rendered)
	}
	updated, stageBlockedCmd := m.Update(keyRune('s'))
	m = updated.(Model)
	if stageBlockedCmd != nil {
		t.Fatalf("expected stage hunk blocked until B diff loads")
	}
	updated, discardBlockedCmd := m.Update(keyRune('x'))
	m = updated.(Model)
	if discardBlockedCmd != nil || m.modal != modalDiffView {
		t.Fatalf("expected discard hunk blocked until B diff loads")
	}

	// Response for B arrives.
	updated, _ = m.Update(diffLoadedMsg{tab: tabChanges, path: "README.md", reqSeq: seqB, diff: diffB})
	m = updated.(Model)

	// Late SILENT response for A arrives afterwards -> must be dropped completely.
	updated, _ = m.Update(diffLoadedMsg{tab: tabChanges, path: "main.go", reqSeq: seqA, diff: diffA, silent: true})
	m = updated.(Model)
	if m.diffPath != "README.md" || m.diffText != diffB {
		t.Fatalf("silent stale A overwrote B: path=%q diff=%q", m.diffPath, m.diffText)
	}

	// Wrong-tab response must also be dropped.
	updated, _ = m.Update(diffLoadedMsg{tab: tabCommits, path: "README.md", reqSeq: seqB, diff: "wrong-tab", silent: true})
	m = updated.(Model)
	if m.diffText != diffB {
		t.Fatalf("wrong-tab diff overwrote B: %q", m.diffText)
	}

	modalPlain := ansiSeqRe.ReplaceAllString(m.renderDiffModal(), "")
	if !strings.Contains(modalPlain, "README.md") || !strings.Contains(modalPlain, "newB") || strings.Contains(modalPlain, "newA") {
		t.Fatalf("diff modal title/content mismatch:\n%s", modalPlain)
	}

	// Discard hunk targets README.md (B), not main.go (A).
	updated, _ = m.Update(keyRune('x'))
	m = updated.(Model)
	if m.modal != modalDiscardHunk || m.modalFile.Path != "README.md" || !strings.Contains(m.modalHunkPatch, "newB") {
		t.Fatalf("discard hunk targeted wrong file/patch: modal=%v file=%q patch=%q", m.modal, m.modalFile.Path, m.modalHunkPatch)
	}
}

func TestCommitsAutoRefresh_PreservesPaginationAndSelectionByHash(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, string(out))
		}
	}
	run("init", "-b", "main")
	run("config", "user.name", "Test")
	run("config", "user.email", "t@e")
	if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte("0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", ".")
	run("commit", "-m", "c0")

	m := NewModel(git.NewClient(dir))
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	m = updated.(Model)
	updated, _ = m.Update(repoLoadedMsg{state: git.RepoState{RepoName: "ygg", Kind: git.KindNormal, Branch: "main"}})
	m = updated.(Model)
	updated, _ = m.Update(keyRune('3'))
	m = updated.(Model)

	makeCommits := func(prefix string, start, count int) []git.Commit {
		out := make([]git.Commit, count)
		for i := 0; i < count; i++ {
			id := fmt.Sprintf("%s%03d", prefix, start+i)
			out[i] = git.Commit{Hash: id, Subject: "commit " + id, Author: "A", RelativeDate: "1m"}
		}
		return out
	}

	page1 := makeCommits("h", 0, 50)
	page2 := makeCommits("h", 50, 50)

	updated, _ = m.Update(commitsLoadedMsg{ref: "", limit: 50, commits: page1})
	m = updated.(Model)
	updated, _ = m.Update(moreCommitsLoadedMsg{ref: "", skip: 50, commits: page2})
	m = updated.(Model)
	if len(m.commits) != 100 || !m.commitsHasMore {
		t.Fatalf("expected 100 loaded commits with hasMore=true, got len=%d hasMore=%v", len(m.commits), m.commitsHasMore)
	}

	m.commitIdx = 75
	selectedHash := m.commits[75].Hash

	// Silent repo refresh must request the full loaded window (100, not 50).
	updated, refreshCmd := m.Update(repoLoadedMsg{state: git.RepoState{RepoName: "ygg", Kind: git.KindNormal, Branch: "main"}, silent: true})
	m = updated.(Model)
	if refreshCmd == nil {
		t.Fatalf("expected silent commit refresh cmd")
	}
	if refreshedMsg, ok := refreshCmd().(commitsLoadedMsg); !ok || refreshedMsg.limit != 100 {
		t.Fatalf("expected silent commitsLoadedMsg with limit=100, got %#v", refreshedMsg)
	}

	// Same 100 commits: cursor remains at 75 on the same hash.
	updated, _ = m.Update(commitsLoadedMsg{ref: "", limit: 100, commits: append([]git.Commit(nil), m.commits...), silent: true})
	m = updated.(Model)
	if m.commitIdx != 75 || m.commits[m.commitIdx].Hash != selectedHash {
		t.Fatalf("unchanged refresh moved cursor: idx=%d hash=%q want=%q", m.commitIdx, m.commits[m.commitIdx].Hash, selectedHash)
	}

	// One new commit prepended: cursor follows the same commit to index 76.
	withNew := append([]git.Commit{{Hash: "hnew", Subject: "new head", Author: "A", RelativeDate: "now"}}, m.commits[:99]...)
	updated, _ = m.Update(commitsLoadedMsg{ref: "", limit: 100, commits: withNew, silent: true})
	m = updated.(Model)
	if len(m.commits) != 100 || !m.commitsHasMore {
		t.Fatalf("expected 100 commits and hasMore=true after new commit, got len=%d hasMore=%v", len(m.commits), m.commitsHasMore)
	}
	if m.commitIdx != 76 || m.commits[m.commitIdx].Hash != selectedHash {
		t.Fatalf("expected selected commit %q tracked at idx 76, got idx=%d hash=%q", selectedHash, m.commitIdx, m.commits[m.commitIdx].Hash)
	}
}

func TestDiscardModal_StagedOnlyDisabledAndPartialCopyAccurate(t *testing.T) {
	m := setupLoadedTestModel()
	m.files = []git.FileStatus{
		{Path: "staged_only.go", IsStaged: true, IndexStatus: 'M'},
		{Path: "partial.go", IsStaged: true, IsUnstaged: true, IndexStatus: 'M', WorkStatus: 'M'},
		{Path: "new_staged.go", IsStaged: true, IndexStatus: 'A'},
		{Path: "untracked.go", IsUntracked: true, IndexStatus: '?', WorkStatus: '?'},
	}

	// Staged-only tracked file: discard must NOT open modal.
	m.fileIdx = 0
	updated, _ := m.Update(keyRune('x'))
	m = updated.(Model)
	if m.modal != modalNone || !strings.Contains(strings.ToLower(m.errMsg), "staged") {
		t.Fatalf("expected staged-only discard disabled with clear error, got modal=%v err=%q", m.modal, m.errMsg)
	}

	// Partially staged file (MM): modal must state working-tree only and staged preserved.
	m.fileIdx = 1
	updated, _ = m.Update(keyRune('x'))
	m = updated.(Model)
	if m.modal != modalDiscard {
		t.Fatalf("expected modalDiscard for MM file")
	}
	mmView := ansiSeqRe.ReplaceAllString(m.renderModal(), "")
	if !strings.Contains(mmView, "copia de trabalho") || !strings.Contains(mmView, "preservadas") {
		t.Fatalf("MM discard modal must explain what is discarded vs preserved:\n%s", mmView)
	}
	updated, _ = m.Update(keySpecial(tea.KeyEscape))
	m = updated.(Model)

	// Newly added staged file (A ): modal says removed from index and disk.
	m.fileIdx = 2
	updated, _ = m.Update(keyRune('x'))
	m = updated.(Model)
	addedView := ansiSeqRe.ReplaceAllString(m.renderModal(), "")
	if !strings.Contains(addedView, "indice e do disco") {
		t.Fatalf("A discard modal inaccurate:\n%s", addedView)
	}
	updated, _ = m.Update(keySpecial(tea.KeyEscape))
	m = updated.(Model)

	// Untracked file (??): modal says untracked removal.
	m.fileIdx = 3
	updated, _ = m.Update(keyRune('x'))
	m = updated.(Model)
	untrackedView := ansiSeqRe.ReplaceAllString(m.renderModal(), "")
	if !strings.Contains(untrackedView, "nao rastreado") {
		t.Fatalf("untracked discard modal inaccurate:\n%s", untrackedView)
	}
}

func TestDropStashModal_ShowsHashAndUntrackedWarning(t *testing.T) {
	m := setupLoadedTestModel()
	m.stashes = []git.StashEntry{
		{Index: 0, Ref: "stash@{0}", Hash: "deadbeef1234567890", Message: "wip", RelativeDate: "1m", HasUntracked: true, UntrackedCount: 2},
	}

	updated, _ := m.Update(keyRune('4'))
	m = updated.(Model)
	updated, _ = m.Update(keyRune('x'))
	m = updated.(Model)

	if m.modal != modalDropStash || m.modalStash.Hash != "deadbeef1234567890" {
		t.Fatalf("expected modalDropStash storing full hash, got modal=%v stash=%+v", m.modal, m.modalStash)
	}
	view := ansiSeqRe.ReplaceAllString(m.renderModal(), "")
	if !strings.Contains(view, "deadbee") || !strings.Contains(view, "2 arquivos nao rastreados") {
		t.Fatalf("drop stash modal missing hash or untracked warning:\n%s", view)
	}

	// ErrStashChanged triggers reload.
	updated, reloadCmd := m.Update(actionDoneMsg{err: git.ErrStashChanged})
	m = updated.(Model)
	if reloadCmd == nil || !strings.Contains(m.errMsg, "stashes mudou") {
		t.Fatalf("expected reloadCmd and error message on ErrStashChanged, got cmd=%v err=%q", reloadCmd != nil, m.errMsg)
	}
}

func TestBranchSwitch_OpensTrackRemoteModalOnConflict(t *testing.T) {
	m := setupLoadedTestModel()
	updated, _ := m.Update(actionDoneMsg{
		err: &git.RemoteBranchConflictError{
			RemoteRef:     "fork/feature",
			LocalName:     "feature",
			LocalUpstream: "origin/feature",
		},
	})
	m = updated.(Model)
	if m.modal != modalTrackRemoteBranch {
		t.Fatalf("expected modalTrackRemoteBranch, got %v", m.modal)
	}
	if m.input.Value() != "fork-feature" {
		t.Fatalf("expected suggested local name fork-feature, got %q", m.input.Value())
	}
	view := ansiSeqRe.ReplaceAllString(m.renderModal(), "")
	if !strings.Contains(view, "origin/feature") || !strings.Contains(view, "fork/feature") {
		t.Fatalf("track remote modal missing divergence details:\n%s", view)
	}
	updated, cmd := m.Update(keySpecial(tea.KeyEnter))
	m = updated.(Model)
	if cmd == nil || m.modal != modalNone {
		t.Fatalf("expected createTrackingBranchCmd on Enter, got cmd=%v modal=%v", cmd != nil, m.modal)
	}
}

func TestToggleStageCmd_UnstagesRenameBothPaths(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, string(out))
		}
	}
	run("init", "-b", "main")
	run("config", "user.name", "Test")
	run("config", "user.email", "t@e")
	if err := os.WriteFile(filepath.Join(dir, "old.txt"), []byte("hello rename\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", ".")
	run("commit", "-m", "init")
	run("mv", "old.txt", "new.txt")

	client := git.NewClient(dir)
	statuses, err := client.ListStatus(t.Context())
	if err != nil || len(statuses) != 1 {
		t.Fatalf("ListStatus: %+v err=%v", statuses, err)
	}
	msg := toggleStageCmd(client, statuses[0])().(actionDoneMsg)
	if msg.err != nil {
		t.Fatalf("toggleStageCmd failed: %v", msg.err)
	}

	after, err := client.ListStatus(t.Context())
	if err != nil {
		t.Fatalf("ListStatus after: %v", err)
	}
	for _, st := range after {
		if st.IsStaged {
			t.Fatalf("expected no staged deletion after unstaging rename, got %+v", after)
		}
	}
	data, err := os.ReadFile(filepath.Join(dir, "new.txt"))
	if err != nil || string(data) != "hello rename\n" {
		t.Fatalf("expected new.txt preserved on disk, got %q err=%v", string(data), err)
	}
}

func TestActionPreviewModal_RenameAndPartialChanges(t *testing.T) {
	m := setupLoadedTestModel()
	m.files = []git.FileStatus{
		{Path: "new.txt", OldPath: "old.txt", IndexStatus: 'R', WorkStatus: ' ', IsStaged: true},
		{Path: "new2.txt", OldPath: "old2.txt", IndexStatus: 'R', WorkStatus: 'M', IsStaged: true, IsUnstaged: true},
		{Path: "both.go", IndexStatus: 'M', WorkStatus: 'M', IsStaged: true, IsUnstaged: true},
		{Path: "simple.go", IndexStatus: ' ', WorkStatus: 'M', IsUnstaged: true},
	}

	// Rename (R ): pressing 's' opens preview modal before unstaging.
	m.fileIdx = 0
	updated, cmd := m.Update(keyRune('s'))
	m = updated.(Model)
	if m.modal != modalActionPreview || cmd != nil {
		t.Fatalf("expected modalActionPreview without immediate cmd for R rename, got modal=%v cmd=%v", m.modal, cmd != nil)
	}
	rView := ansiSeqRe.ReplaceAllString(m.renderModal(), "")
	for _, want := range []string{"old.txt -> new.txt", "No indice (staged):", "Na copia de trabalho:", "nao rastreado", "Indisponivel:"} {
		if !strings.Contains(rView, want) {
			t.Errorf("R preview modal missing %q:\n%s", want, rView)
		}
	}
	updated, _ = m.Update(keySpecial(tea.KeyEscape))
	m = updated.(Model)
	if m.modal != modalNone {
		t.Fatalf("expected Esc to close action preview")
	}

	// Confirming R unstage executes command.
	updated, _ = m.Update(keyRune('s'))
	m = updated.(Model)
	updated, unstageCmd := m.Update(keySpecial(tea.KeyEnter))
	m = updated.(Model)
	if unstageCmd == nil || m.modal != modalNone {
		t.Fatalf("expected unstage command after confirming preview")
	}

	// Rename + edit (RM): preview shows stage, unstage, and discard outcomes.
	m.fileIdx = 1
	updated, _ = m.Update(keyRune('s'))
	m = updated.(Model)
	rmView := ansiSeqRe.ReplaceAllString(m.renderModal(), "")
	for _, want := range []string{"old2.txt -> new2.txt", "Preparar (stage)", "[u] Remover do indice", "[x] Descartar alteracoes"} {
		if !strings.Contains(rmView, want) {
			t.Errorf("RM preview modal missing %q:\n%s", want, rmView)
		}
	}
	updated, _ = m.Update(keySpecial(tea.KeyEscape))
	m = updated.(Model)

	// Partial edit (MM): pressing 'u' inside preview runs unstage directly.
	m.fileIdx = 2
	updated, _ = m.Update(keyRune('s'))
	m = updated.(Model)
	if m.modal != modalActionPreview {
		t.Fatalf("expected modalActionPreview for MM")
	}
	updated, mmUnstageCmd := m.Update(keyRune('u'))
	m = updated.(Model)
	if mmUnstageCmd == nil || m.modal != modalNone {
		t.Fatalf("expected unstage cmd from 'u' inside MM preview")
	}

	// Simple unstaged file: 's' acts immediately; 'v' opens preview explicitly.
	m.fileIdx = 3
	updated, _ = m.Update(keyRune('v'))
	m = updated.(Model)
	if m.modal != modalActionPreview {
		t.Fatalf("expected 'v' on Changes tab to open modalActionPreview")
	}
	updated, _ = m.Update(keySpecial(tea.KeyEscape))
	m = updated.(Model)
	updated, simpleCmd := m.Update(keyRune('s'))
	m = updated.(Model)
	if m.modal != modalNone || simpleCmd == nil {
		t.Fatalf("expected simple ' M' file to stage immediately on 's'")
	}
}
