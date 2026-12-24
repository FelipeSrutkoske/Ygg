package tui

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/FelipeSrutkoske/Ygg/internal/ai"
	"github.com/FelipeSrutkoske/Ygg/internal/config"
	"github.com/FelipeSrutkoske/Ygg/internal/git"
	"github.com/atotto/clipboard"
)

type tabKind int

const (
	tabChanges tabKind = iota
	tabBranches
	tabCommits
	tabStashes
)

const commitPageSize = 50

type modalKind int

const (
	modalNone modalKind = iota
	modalHelp
	modalCreateBranch
	modalRenameBranch
	modalDeleteBranch
	modalForceDelete
	modalStashSwitch
	modalTrackRemoteBranch
	modalCommit
	modalAPIKey
	modalDiscard
	modalDiscardHunk
	modalActionPreview
	modalCreateStash
	modalDropStash
	modalAbortOp
	modalDiffView
	modalConflictResolver
	modalTheme
	modalRevertCommit
	modalCherryPick
)

type Model struct {
	client             *git.Client
	state              git.RepoState
	branches           []git.Branch
	files              []git.FileStatus
	commits            []git.Commit
	stashes            []git.StashEntry
	commitsRef         string
	commitsHasMore     bool
	loadingMoreCommits bool
	commitFiles        []git.CommitFile
	commitFileIdx      int
	diffText           string
	diffPath           string
	commitDiffText     string
	commitDiffHash     string
	stashDiffText      string
	stashDiffRef       string
	historyCustomRef   string
	activeTab          tabKind
	branchIdx          int
	fileIdx            int
	commitIdx          int
	stashIdx           int
	includeRemote      bool

	filtering   bool
	filterQuery string
	filterInput textinput.Model

	sideBySideDiff    bool
	diffModeSet       bool
	fullFileDiff      bool
	activeHunkIdx     int
	activeChangeIdx   int
	diffModalViewport viewport.Model
	helpViewport      viewport.Model
	conflict          conflictResolverState
	themeIdx          int
	prevThemeID       string
	lastListWheelAt   time.Time
	lastListWheelDir  int
	diffReqSeq        int
	diffLoadedSeq     int
	diffLoadedFull    bool

	modal              modalKind
	apiKeyReturnModal  modalKind
	apiKeyRunGenerate  bool
	modalTarget        string
	modalRemoteRef     string
	modalLocalUpstream string
	modalStash         git.StashEntry
	modalFile          git.FileStatus
	modalAction        git.FileAction
	modalHunkPatch     string
	modalHunkStaged    bool
	returnToDiff       bool
	modalChoice        int
	input              textinput.Model
	commitInput        textarea.Model

	viewport viewport.Model
	spinner  spinner.Model
	help     help.Model
	keys     keyMap
	styles   styles

	width      int
	height     int
	loading    bool
	status     string
	errMsg     string
	lastGitCmd string
	quitting   bool
}

func NewModel(client *git.Client) Model {
	sp := spinner.New(spinner.WithSpinner(spinner.MiniDot))
	vp := viewport.New()
	diffVP := viewport.New()
	helpVP := viewport.New()

	ti := textinput.New()
	ti.CharLimit = 120
	ti.SetWidth(44)

	ca := textarea.New()
	ca.ShowLineNumbers = false
	ca.Prompt = ""
	ca.Placeholder = "Mensagem do commit"
	ca.CharLimit = 500
	ca.SetHeight(4)
	ca.SetWidth(78)
	caStyles := ca.Styles()
	caStyles.Focused.CursorLine = lipgloss.NewStyle()
	caStyles.Blurred.CursorLine = lipgloss.NewStyle()
	ca.SetStyles(caStyles)

	fi := textinput.New()
	fi.CharLimit = 80
	fi.SetWidth(32)
	fi.Placeholder = "digite para filtrar..."

	h := help.New()
	cfg, _ := config.Load()
	th := lookupTheme(cfg.Theme)
	st := stylesForTheme(th)

	return Model{
		client:            client,
		viewport:          vp,
		diffModalViewport: diffVP,
		helpViewport:      helpVP,
		spinner:           sp,
		input:             ti,
		commitInput:       ca,
		filterInput:       fi,
		help:              h,
		keys:              defaultKeyMap(),
		styles:            st,
		sideBySideDiff:    true,
		loading:           true,
	}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, loadRepoCmd(m.client, m.includeRemote), autoRefreshTickCmd())
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.resizeViewport()
		m.help.SetWidth(max(20, msg.Width-8))
		m.syncRightPane()
		if m.modal == modalDiffView {
			m.syncDiffModal()
		} else if m.modal == modalConflictResolver {
			m.syncConflictResolverViewport()
		} else if m.modal == modalHelp {
			m.syncHelpModal()
		} else if m.modal == modalCommit {
			m.commitInput.SetWidth(commitInputWidth(m.width))
		}
		return m, nil

	case spinner.TickMsg:
		if !m.loading {
			return m, nil
		}
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case autoRefreshTickMsg:
		if m.quitting {
			return m, nil
		}
		if m.shouldAutoRefresh() {
			return m, tea.Batch(autoRefreshTickCmd(), loadRepoSilentCmd(m.client, m.includeRemote))
		}
		return m, autoRefreshTickCmd()

	case tea.FocusMsg:
		if !m.quitting && m.shouldAutoRefresh() {
			return m, loadRepoSilentCmd(m.client, m.includeRemote)
		}
		return m, nil

	case repoLoadedMsg:
		if !msg.silent {
			m.loading = false
			if msg.lastCmd != "" {
				m.lastGitCmd = msg.lastCmd
			}
		}
		if msg.err != nil {
			if !msg.silent {
				m.errMsg = msg.err.Error()
			}
			return m, nil
		}
		prevFilePath := ""
		if m.activeTab == tabChanges {
			if vis := m.visibleFiles(); len(vis) > 0 && m.fileIdx >= 0 && m.fileIdx < len(vis) {
				prevFilePath = vis[m.fileIdx].Path
			}
		}
		m.state = msg.state
		m.branches = msg.branches
		m.files = sortStatusFiles(msg.status)
		m.stashes = msg.stashes
		if prevFilePath != "" {
			for i, f := range m.visibleFiles() {
				if f.Path == prevFilePath {
					m.fileIdx = i
					break
				}
			}
		}
		m.clampCursors()
		if m.state.ActiveOp != git.OpNone && m.state.ConflictCount == 0 &&
			strings.HasPrefix(m.status, "Conflito ") && !strings.Contains(m.status, "Pressione 'C'") {
			m.status += " — todos resolvidos! Pressione 'C' para continuar."
		}
		if m.activeTab == tabCommits && m.state.Kind != git.KindNotARepo {
			ref := m.historyRef()
			limit := commitPageSize
			if msg.silent && m.commitsRef == ref && len(m.commits) > limit {
				limit = len(m.commits)
			}
			return m, loadCommitsWithLimitCmd(m.client, ref, limit, msg.silent)
		}
		if m.activeTab == tabChanges && prevFilePath != "" {
			curPath := ""
			if vis := m.visibleFiles(); len(vis) > 0 && m.fileIdx >= 0 && m.fileIdx < len(vis) {
				curPath = vis[m.fileIdx].Path
			}
			if curPath != prevFilePath {
				m.clearLoadedDiff()
				return m, m.refreshSelectionWithSilentCmd(false)
			}
		}
		return m, m.refreshSelectionWithSilentCmd(msg.silent)

	case commitsLoadedMsg:
		switch m.activeTab {
		case tabBranches:
			branches := m.visibleBranches()
			if len(branches) == 0 || msg.ref != branches[m.branchIdx].Name {
				return m, nil
			}
		case tabCommits:
			if msg.ref != m.historyRef() {
				return m, nil
			}
		}
		if msg.silent && (msg.err != nil || m.loadingMoreCommits) {
			return m, nil
		}
		if msg.silent && msg.ref == m.commitsRef && commitsEqual(m.commits, msg.commits) {
			return m, nil
		}
		prevCommitHash := ""
		prevCommitFileIdx := m.commitFileIdx
		prevCommitFiles := m.commitFiles
		sameRef := msg.ref == m.commitsRef
		if sameRef && m.activeTab == tabCommits {
			if vis := m.visibleCommits(); len(vis) > 0 && m.commitIdx >= 0 && m.commitIdx < len(vis) {
				prevCommitHash = vis[m.commitIdx].Hash
			}
		}
		limit := msg.limit
		if limit <= 0 {
			limit = commitPageSize
		}
		m.commitsRef = msg.ref
		m.loadingMoreCommits = false
		m.commitFileIdx = 0
		m.commitFiles = nil
		if msg.err != nil {
			m.commits = nil
			m.commitsHasMore = false
			m.commitDiffText = ""
			m.commitDiffHash = ""
			m.viewport.SetContent(m.styles.bannerError.Render("Erro ao carregar commits: " + msg.err.Error()))
			return m, nil
		}
		m.commits = msg.commits
		m.commitsHasMore = len(msg.commits) >= limit
		keptCommit := false
		if prevCommitHash != "" {
			for i, c := range m.visibleCommits() {
				if c.Hash == prevCommitHash {
					m.commitIdx = i
					keptCommit = true
					break
				}
			}
		}
		m.clampCursors()
		if m.activeTab == tabCommits {
			vis := m.visibleCommits()
			if len(vis) > 0 {
				if msg.silent && keptCommit {
					m.commitFiles = prevCommitFiles
					if prevCommitFileIdx >= 0 && prevCommitFileIdx <= len(prevCommitFiles) {
						m.commitFileIdx = prevCommitFileIdx
					}
					return m, m.loadSelectedCommitFileWithSilentCmd(true)
				}
				return m, loadCommitDiffWithSilentCmd(m.client, vis[m.commitIdx].Hash, msg.silent)
			}
			m.commitDiffText = ""
			m.commitDiffHash = ""
			m.syncRightPane()
			if m.modal == modalDiffView {
				m.syncDiffModal()
			}
			return m, nil
		}
		m.syncRightPane()
		return m, nil

	case moreCommitsLoadedMsg:
		m.loadingMoreCommits = false
		if msg.err != nil {
			m.errMsg = msg.err.Error()
			return m, nil
		}
		if msg.ref != m.historyRef() || msg.skip != len(m.commits) {
			return m, nil
		}
		m.commits = append(m.commits, msg.commits...)
		m.commitsHasMore = len(msg.commits) >= commitPageSize
		if len(msg.commits) > 0 && m.commitIdx < len(m.commits)-1 {
			m.commitIdx++
			m.commitFileIdx = 0
			m.commitFiles = nil
			return m, m.refreshSelectionCmd()
		}
		return m, nil

	case diffDebounceMsg:
		if msg.seq != m.diffReqSeq || m.activeTab != tabChanges {
			return m, nil
		}
		files := m.visibleFiles()
		if len(files) == 0 || m.fileIdx < 0 || m.fileIdx >= len(files) {
			return m, nil
		}
		return m, loadDiffSeqCmd(m.client, m.activeTab, files[m.fileIdx], m.fullFileDiff, m.diffReqSeq, false)

	case diffLoadedMsg:
		if msg.tab != m.activeTab || m.activeTab != tabChanges {
			return m, nil
		}
		if msg.reqSeq != m.diffReqSeq {
			return m, nil
		}
		if msg.fullFile != m.fullFileDiff {
			return m, nil
		}
		files := m.visibleFiles()
		if len(files) == 0 || m.fileIdx < 0 || m.fileIdx >= len(files) || files[m.fileIdx].Path != msg.path {
			return m, nil
		}
		if msg.silent {
			if msg.err != nil {
				return m, nil
			}
			if msg.path == m.diffPath && msg.reqSeq == m.diffLoadedSeq && msg.fullFile == m.diffLoadedFull && msg.diff == m.diffText {
				return m, nil
			}
		}
		m.diffPath = msg.path
		m.diffLoadedSeq = msg.reqSeq
		m.diffLoadedFull = msg.fullFile
		if msg.err != nil {
			m.diffText = ""
			m.viewport.SetContent(m.styles.bannerError.Render("Erro ao carregar diff: " + msg.err.Error()))
			if m.modal == modalDiffView {
				m.diffModalViewport.SetContent(m.styles.bannerError.Render("Erro ao carregar diff: " + msg.err.Error()))
			}
			return m, nil
		}
		prevOffset := m.viewport.YOffset()
		prevModalOffset := m.diffModalViewport.YOffset()
		m.diffText = msg.diff
		m.syncRightPane()
		if msg.silent {
			m.viewport.SetYOffset(prevOffset)
		}
		if m.modal == modalDiffView && m.activeTab == tabChanges {
			m.syncDiffModal()
			if msg.silent {
				m.diffModalViewport.SetYOffset(prevModalOffset)
			}
		}
		return m, nil

	case commitDiffLoadedMsg:
		if m.activeTab != tabCommits {
			return m, nil
		}
		commits := m.visibleCommits()
		if len(commits) == 0 || m.commitIdx < 0 || m.commitIdx >= len(commits) || commits[m.commitIdx].Hash != msg.hash {
			return m, nil
		}
		if msg.silent {
			if msg.err != nil {
				return m, nil
			}
			if msg.hash == m.commitDiffHash && msg.fileIdx == m.commitFileIdx && msg.diff == m.commitDiffText {
				return m, nil
			}
		}
		m.commitDiffHash = msg.hash
		m.commitFiles = msg.files
		if msg.fileIdx <= 0 || msg.fileIdx > len(msg.files) {
			m.commitFileIdx = 0
		} else {
			m.commitFileIdx = msg.fileIdx
		}
		if msg.err != nil {
			m.commitDiffText = ""
			m.viewport.SetContent(m.styles.bannerError.Render("Erro ao carregar diff do commit: " + msg.err.Error()))
			if m.modal == modalDiffView {
				m.diffModalViewport.SetContent(m.styles.bannerError.Render("Erro ao carregar diff do commit: " + msg.err.Error()))
			}
			return m, nil
		}
		prevOffset := m.viewport.YOffset()
		prevModalOffset := m.diffModalViewport.YOffset()
		m.commitDiffText = msg.diff
		m.syncRightPane()
		if msg.silent {
			m.viewport.SetYOffset(prevOffset)
		}
		if m.modal == modalDiffView && m.activeTab == tabCommits {
			m.syncDiffModal()
			if msg.silent {
				m.diffModalViewport.SetYOffset(prevModalOffset)
			} else {
				m.diffModalViewport.GotoTop()
			}
		}
		return m, nil

	case stashDiffLoadedMsg:
		if m.activeTab != tabStashes {
			return m, nil
		}
		stashes := m.visibleStashes()
		if len(stashes) == 0 || m.stashIdx < 0 || m.stashIdx >= len(stashes) || stashes[m.stashIdx].Ref != msg.ref {
			return m, nil
		}
		if msg.silent {
			if msg.err != nil {
				return m, nil
			}
			if msg.ref == m.stashDiffRef && msg.diff == m.stashDiffText {
				return m, nil
			}
		}
		m.stashDiffRef = msg.ref
		if msg.err != nil {
			m.stashDiffText = ""
			m.viewport.SetContent(m.styles.bannerError.Render("Erro ao carregar stash: " + msg.err.Error()))
			if m.modal == modalDiffView && m.activeTab == tabStashes {
				m.diffModalViewport.SetContent(m.styles.bannerError.Render("Erro ao carregar stash: " + msg.err.Error()))
			}
			return m, nil
		}
		prevOffset := m.viewport.YOffset()
		prevModalOffset := m.diffModalViewport.YOffset()
		m.stashDiffText = msg.diff
		m.syncRightPane()
		if msg.silent {
			m.viewport.SetYOffset(prevOffset)
		}
		if m.modal == modalDiffView && m.activeTab == tabStashes {
			m.syncDiffModal()
			if msg.silent {
				m.diffModalViewport.SetYOffset(prevModalOffset)
			} else {
				m.diffModalViewport.GotoTop()
			}
		}
		return m, nil

	case actionDoneMsg:
		m.loading = false
		if msg.lastCmd != "" {
			m.lastGitCmd = msg.lastCmd
		}
		if msg.err != nil {
			var remoteConflict *git.RemoteBranchConflictError
			if errors.As(msg.err, &remoteConflict) {
				m.openTrackRemoteBranchModal(remoteConflict)
				return m, nil
			}
			m.errMsg = msg.err.Error()
			m.status = ""
			if errors.Is(msg.err, git.ErrStashChanged) {
				return m, m.reloadRepo()
			}
			return m, nil
		}
		m.errMsg = ""
		m.status = msg.message
		return m, m.reloadRepo()

	case conflictSaveDoneMsg:
		m.loading = false
		if msg.lastCmd != "" {
			m.lastGitCmd = msg.lastCmd
		}
		if msg.err != nil {
			var changedErr *git.ConflictFileChangedError
			if errors.As(msg.err, &changedErr) {
				m.conflict.externallyModified = true
				m.conflict.reviewing = false
				m.conflict.diskContent = changedErr.DiskContent
				m.conflict.diskIsBinary = changedErr.IsBinary
				m.conflict.showExternalDiff = false
				m.conflict.feedback = "Arquivo alterado externamente! Nada foi gravado. [c] Comparar  [r] Recarregar  [e] $EDITOR"
				m.syncConflictResolverViewport()
				return m, nil
			}
			if errors.Is(msg.err, git.ErrConflictFileChanged) {
				m.conflict.externallyModified = true
				m.conflict.reviewing = false
				m.conflict.feedback = "Arquivo alterado externamente! Nada foi gravado. [r] Recarregar  [e] $EDITOR"
				m.syncConflictResolverViewport()
				return m, nil
			}
			m.conflict.feedback = msg.err.Error()
			m.syncConflictResolverViewport()
			return m, nil
		}
		m.modal = modalNone
		m.errMsg = ""
		m.status = fmt.Sprintf("Conflito salvo e preparado: %s", msg.path)
		return m, m.reloadRepo()

	case commitMsgGeneratedMsg:
		m.loading = false
		if msg.err != nil {
			if errors.Is(msg.err, ai.ErrUnauthorized) {
				m.openAPIKeyModal(modalCommit, true, msg.err.Error())
				return m, nil
			}
			m.errMsg = msg.err.Error()
			return m, nil
		}
		m.errMsg = ""
		m.commitInput.SetWidth(commitInputWidth(m.width))
		m.commitInput.SetValue(msg.message)
		m.commitInput.MoveToBegin()
		return m, nil

	case mergeDoneMsg:
		m.loading = false
		if msg.lastCmd != "" {
			m.lastGitCmd = msg.lastCmd
		}
		if msg.err != nil {
			m.errMsg = msg.err.Error()
			m.status = ""
			return m, nil
		}
		m.errMsg = ""
		if msg.res.Conflicted {
			m.activeTab = tabChanges
			if msg.isRebase {
				m.status = fmt.Sprintf(
					"Conflitos no rebase sobre %s (%d arquivo(s)). Resolva e pressione 'C' para continuar.",
					msg.branch,
					len(msg.res.Conflicts),
				)
			} else {
				m.status = fmt.Sprintf(
					"Conflitos ao mesclar %s (%d arquivo(s)). Resolva na aba Alteracoes & Conflitos.",
					msg.branch,
					len(msg.res.Conflicts),
				)
			}
		} else {
			if msg.isRebase {
				m.status = fmt.Sprintf("Rebase sobre %s concluido com sucesso", msg.branch)
			} else {
				m.status = fmt.Sprintf("Branch %s mesclada com sucesso", msg.branch)
			}
		}
		return m, m.reloadRepo()

	case deleteBranchErrMsg:
		m.loading = false
		if msg.lastCmd != "" {
			m.lastGitCmd = msg.lastCmd
		}
		if !msg.force {
			m.modal = modalForceDelete
			m.modalTarget = msg.branch
			m.errMsg = ""
			return m, nil
		}
		m.errMsg = msg.err.Error()
		return m, nil

	case conflictFileLoadedMsg:
		m.loading = false
		if msg.err != nil {
			m.errMsg = msg.err.Error()
			return m, nil
		}
		m.errMsg = ""
		m.openConflictResolver(msg.path, msg.content, msg.version, msg.isBinary)
		return m, nil

	case editorFinishedMsg:
		if msg.err != nil {
			m.errMsg = "Erro ao abrir editor: " + msg.err.Error()
		}
		return m, m.reloadRepo()

	case tea.PasteMsg:
		if m.filtering {
			var cmd tea.Cmd
			m.filterInput, cmd = m.filterInput.Update(msg)
			m.filterQuery = strings.TrimSpace(m.filterInput.Value())
			m.clampCursors()
			return m, tea.Batch(cmd, m.refreshSelectionCmd())
		}
		switch m.modal {
		case modalAPIKey:
			var cmd tea.Cmd
			m.input, cmd = m.input.Update(tea.PasteMsg{Content: strings.TrimSpace(msg.Content)})
			return m, cmd
		case modalCreateBranch, modalRenameBranch, modalTrackRemoteBranch, modalCreateStash, modalCommit:
			var cmd tea.Cmd
			m.input, cmd = m.input.Update(msg)
			return m, cmd
		}
		return m, nil

	case tea.MouseWheelMsg:
		return m.handleMouseWheel(msg)

	case tea.KeyPressMsg:
		if m.modal != modalNone {
			return m.handleModalKey(msg)
		}
		if m.filtering {
			return m.handleFilterKey(msg)
		}
		return m.handleKey(msg)
	}

	return m, nil
}

func (m *Model) reloadRepo() tea.Cmd {
	m.loading = true
	return tea.Batch(m.spinner.Tick, loadRepoCmd(m.client, m.includeRemote))
}

func (m Model) shouldAutoRefresh() bool {
	return !m.loading && !m.filtering && (m.modal == modalNone || m.modal == modalDiffView)
}

func commitsEqual(a, b []git.Commit) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Hash != b[i].Hash || a[i].Decorations != b[i].Decorations {
			return false
		}
	}
	return true
}

func (m *Model) openTrackRemoteBranchModal(conflict *git.RemoteBranchConflictError) {
	m.errMsg = ""
	m.status = ""
	m.modal = modalTrackRemoteBranch
	m.modalTarget = conflict.LocalName
	m.modalRemoteRef = conflict.RemoteRef
	m.modalLocalUpstream = conflict.LocalUpstream
	suggested := strings.ReplaceAll(conflict.RemoteRef, "/", "-")
	m.input.EchoMode = textinput.EchoNormal
	m.input.SetValue(suggested)
	m.input.CursorEnd()
	m.input.Placeholder = "nome-da-branch-local"
	m.input.Focus()
}

func (m *Model) clearLoadedDiff() {
	m.diffText = ""
	m.diffPath = ""
	m.diffLoadedSeq = 0
	m.diffLoadedFull = m.fullFileDiff
}

func (m Model) diffMatchesSelectedFile(f git.FileStatus) bool {
	return m.activeTab == tabChanges &&
		m.diffPath == f.Path &&
		m.diffLoadedSeq == m.diffReqSeq &&
		m.diffLoadedFull == m.fullFileDiff
}

func (m *Model) openAPIKeyModal(returnTo modalKind, runGenerate bool, errMsg string) {
	m.apiKeyReturnModal = returnTo
	m.apiKeyRunGenerate = runGenerate
	m.errMsg = errMsg
	m.modal = modalAPIKey
	m.input.SetValue("")
	m.input.Placeholder = "cole sua chave de API..."
	m.input.EchoMode = textinput.EchoPassword
	m.input.EchoCharacter = '•'
	m.input.Focus()
}

func (m Model) historyRef() string {
	return m.historyCustomRef
}

func (m Model) visibleBranches() []git.Branch {
	q := strings.ToLower(strings.TrimSpace(m.filterQuery))
	if q == "" {
		return m.branches
	}
	var out []git.Branch
	for _, b := range m.branches {
		if strings.Contains(strings.ToLower(b.Name), q) {
			out = append(out, b)
		}
	}
	return out
}

func (m Model) visibleFiles() []git.FileStatus {
	q := strings.ToLower(strings.TrimSpace(m.filterQuery))
	if q == "" {
		return m.files
	}
	var out []git.FileStatus
	for _, f := range m.files {
		if strings.Contains(strings.ToLower(f.Path), q) ||
			strings.Contains(strings.ToLower(f.OldPath), q) {
			out = append(out, f)
		}
	}
	return out
}

func (m Model) visibleCommits() []git.Commit {
	q := strings.ToLower(strings.TrimSpace(m.filterQuery))
	if q == "" {
		return m.commits
	}
	var out []git.Commit
	for _, c := range m.commits {
		if strings.Contains(strings.ToLower(c.Hash), q) ||
			strings.Contains(strings.ToLower(c.Subject), q) ||
			strings.Contains(strings.ToLower(c.Author), q) ||
			strings.Contains(strings.ToLower(c.Decorations), q) {
			out = append(out, c)
		}
	}
	return out
}

func (m Model) visibleStashes() []git.StashEntry {
	q := strings.ToLower(strings.TrimSpace(m.filterQuery))
	if q == "" {
		return m.stashes
	}
	var out []git.StashEntry
	for _, st := range m.stashes {
		if strings.Contains(strings.ToLower(st.Ref), q) ||
			strings.Contains(strings.ToLower(st.Message), q) ||
			strings.Contains(strings.ToLower(st.RelativeDate), q) {
			out = append(out, st)
		}
	}
	return out
}

func (m *Model) clampCursors() {
	branches := m.visibleBranches()
	if len(branches) == 0 {
		m.branchIdx = 0
	} else if m.branchIdx >= len(branches) {
		m.branchIdx = len(branches) - 1
	}

	files := m.visibleFiles()
	if len(files) == 0 {
		m.fileIdx = 0
	} else if m.fileIdx >= len(files) {
		m.fileIdx = len(files) - 1
	}

	commits := m.visibleCommits()
	if len(commits) == 0 {
		m.commitIdx = 0
	} else if m.commitIdx >= len(commits) {
		m.commitIdx = len(commits) - 1
	}

	stashes := m.visibleStashes()
	if len(stashes) == 0 {
		m.stashIdx = 0
	} else if m.stashIdx >= len(stashes) {
		m.stashIdx = len(stashes) - 1
	}
}

func (m *Model) refreshSelectionCmd() tea.Cmd {
	return m.refreshSelectionWithSilentCmd(false)
}

func (m *Model) refreshSelectionWithSilentCmd(silent bool) tea.Cmd {
	if m.state.Kind == git.KindNotARepo {
		return nil
	}

	switch m.activeTab {
	case tabBranches:
		branches := m.visibleBranches()
		if len(branches) == 0 {
			m.commits = nil
			m.commitsRef = ""
			m.syncRightPane()
			return nil
		}
		targetRef := branches[m.branchIdx].Name
		limit := commitPageSize
		if silent && m.commitsRef == targetRef && len(m.commits) > limit {
			limit = len(m.commits)
		}
		if !silent && m.commitsRef != targetRef {
			m.commits = nil
			m.commitsRef = ""
			m.syncRightPane()
		}
		return loadCommitsWithLimitCmd(m.client, targetRef, limit, silent)

	case tabChanges:
		files := m.visibleFiles()
		if len(files) == 0 {
			m.clearLoadedDiff()
			m.syncRightPane()
			return nil
		}
		selected := files[m.fileIdx]
		if !silent {
			m.diffReqSeq++
			if m.diffPath != selected.Path || m.diffLoadedFull != m.fullFileDiff {
				m.clearLoadedDiff()
				m.syncRightPane()
				if m.modal == modalDiffView {
					m.syncDiffModal()
				}
			}
		} else if m.diffReqSeq == 0 {
			m.diffReqSeq = 1
		}
		return loadDiffSeqCmd(m.client, m.activeTab, selected, m.fullFileDiff, m.diffReqSeq, silent)

	case tabCommits:
		commits := m.visibleCommits()
		if len(commits) == 0 {
			m.commitDiffText = ""
			m.commitDiffHash = ""
			m.commitFiles = nil
			m.commitFileIdx = 0
			m.syncRightPane()
			return nil
		}
		return m.loadSelectedCommitFileWithSilentCmd(silent)

	case tabStashes:
		stashes := m.visibleStashes()
		if len(stashes) == 0 {
			m.stashDiffText = ""
			m.stashDiffRef = ""
			m.syncRightPane()
			return nil
		}
		return loadStashDiffWithSilentCmd(m.client, stashes[m.stashIdx].Ref, silent)
	}

	return nil
}

func (m *Model) loadSelectedCommitFileCmd() tea.Cmd {
	return m.loadSelectedCommitFileWithSilentCmd(false)
}

func (m *Model) loadSelectedCommitFileWithSilentCmd(silent bool) tea.Cmd {
	commits := m.visibleCommits()
	if len(commits) == 0 {
		return nil
	}
	hash := commits[m.commitIdx].Hash
	if m.commitFileIdx <= 0 || m.commitFileIdx > len(m.commitFiles) {
		return loadCommitDiffWithSilentCmd(m.client, hash, silent)
	}
	return loadCommitFileDiffWithSilentCmd(m.client, hash, m.commitFileIdx, m.commitFiles, m.fullFileDiff, silent)
}

func (m *Model) openDiffModal() {
	if !m.diffModeSet {
		m.sideBySideDiff = m.width >= 100
	}
	m.activeHunkIdx = 0
	m.activeChangeIdx = 0
	m.modal = modalDiffView
	m.syncDiffModal()
	m.diffModalViewport.GotoTop()
}

func (m Model) handleFilterKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.filtering = false
		m.filterQuery = ""
		m.filterInput.SetValue("")
		m.filterInput.Blur()
		m.clampCursors()
		return m, m.refreshSelectionCmd()
	case "enter":
		m.filtering = false
		m.filterInput.Blur()
		return m, nil
	default:
		var cmd tea.Cmd
		m.filterInput, cmd = m.filterInput.Update(msg)
		m.filterQuery = strings.TrimSpace(m.filterInput.Value())
		m.clampCursors()
		return m, tea.Batch(cmd, m.refreshSelectionCmd())
	}
}

func (m Model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if key.Matches(msg, m.keys.Quit) {
		m.quitting = true
		return m, tea.Quit
	}
	if key.Matches(msg, m.keys.Help) {
		m.openHelpModal()
		return m, nil
	}
	if key.Matches(msg, m.keys.Refresh) {
		m.errMsg = ""
		m.status = "Atualizando..."
		return m, m.reloadRepo()
	}
	if key.Matches(msg, m.keys.ConfigureAPIKey) {
		m.openAPIKeyModal(modalNone, false, "")
		return m, nil
	}
	if key.Matches(msg, m.keys.Theme) {
		m.prevThemeID = m.styles.theme.ID
		m.themeIdx = themeIndex(m.prevThemeID)
		m.modal = modalTheme
		return m, nil
	}
	if msg.String() == "esc" && m.filterQuery != "" {
		m.filterQuery = ""
		m.filterInput.SetValue("")
		m.clampCursors()
		return m, m.refreshSelectionCmd()
	}

	if m.state.Kind == git.KindNotARepo {
		return m, nil
	}

	switch {
	case key.Matches(msg, m.keys.ContinueOp):
		if m.state.ActiveOp == git.OpNone {
			return m, nil
		}
		if m.state.ConflictCount > 0 {
			m.errMsg = "Resolva todos os conflitos antes de continuar"
			return m, nil
		}
		m.loading = true
		m.errMsg = ""
		m.status = "Continuando " + m.state.ActiveOp.Label() + "..."
		return m, tea.Batch(m.spinner.Tick, continueOpCmd(m.client, m.state.ActiveOp))
	case key.Matches(msg, m.keys.AbortOp):
		if m.state.ActiveOp == git.OpNone {
			return m, nil
		}
		m.modal = modalAbortOp
		m.modalTarget = m.state.ActiveOp.Label()
		return m, nil
	case key.Matches(msg, m.keys.Filter):
		m.filtering = true
		m.filterInput.SetValue(m.filterQuery)
		m.filterInput.Focus()
		return m, nil
	case key.Matches(msg, m.keys.NextTab):
		switch m.activeTab {
		case tabChanges:
			m.activeTab = tabBranches
			return m, m.refreshSelectionCmd()
		case tabBranches:
			m.activeTab = tabCommits
			if m.commitsRef != m.historyRef() {
				m.commits = nil
				m.commitsRef = ""
			}
			m.syncRightPane()
			return m, loadCommitsCmd(m.client, m.historyRef())
		case tabCommits:
			m.activeTab = tabStashes
			return m, m.refreshSelectionCmd()
		default:
			m.activeTab = tabChanges
			return m, m.refreshSelectionCmd()
		}
	case key.Matches(msg, m.keys.Tab1):
		if m.activeTab != tabChanges {
			m.activeTab = tabChanges
			return m, m.refreshSelectionCmd()
		}
		return m, nil
	case key.Matches(msg, m.keys.Tab2):
		if m.activeTab != tabBranches {
			m.activeTab = tabBranches
			return m, m.refreshSelectionCmd()
		}
		return m, nil
	case key.Matches(msg, m.keys.Tab3):
		if m.activeTab != tabCommits {
			m.activeTab = tabCommits
			if m.commitsRef != m.historyRef() {
				m.commits = nil
				m.commitsRef = ""
			}
			m.syncRightPane()
			return m, loadCommitsCmd(m.client, m.historyRef())
		}
		return m, nil
	case key.Matches(msg, m.keys.Tab4):
		if m.activeTab != tabStashes {
			m.activeTab = tabStashes
			return m, m.refreshSelectionCmd()
		}
		return m, nil
	case key.Matches(msg, m.keys.Fetch):
		m.loading = true
		m.errMsg = ""
		m.status = "Executando fetch..."
		return m, tea.Batch(m.spinner.Tick, fetchCmd(m.client))
	case key.Matches(msg, m.keys.Pull):
		if m.activeTab == tabStashes {
			return m.handleStashesKey(msg)
		}
		m.loading = true
		m.errMsg = ""
		m.status = "Executando pull..."
		return m, tea.Batch(m.spinner.Tick, pullCmd(m.client))
	case key.Matches(msg, m.keys.Push):
		m.loading = true
		m.errMsg = ""
		m.status = "Executando push..."
		return m, tea.Batch(m.spinner.Tick, pushCmd(m.client))
	case key.Matches(msg, m.keys.PageUp):
		m.viewport.HalfPageUp()
		return m, nil
	case key.Matches(msg, m.keys.PageDown):
		m.viewport.HalfPageDown()
		return m, nil
	}

	switch m.activeTab {
	case tabBranches:
		return m.handleBranchKey(msg)
	case tabChanges:
		return m.handleChangesKey(msg)
	case tabCommits:
		return m.handleCommitsKey(msg)
	case tabStashes:
		return m.handleStashesKey(msg)
	}
	return m, nil
}

func (m Model) handleBranchKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	branches := m.visibleBranches()
	switch {
	case key.Matches(msg, m.keys.Up):
		if m.branchIdx > 0 {
			m.branchIdx--
			return m, m.refreshSelectionCmd()
		}
	case key.Matches(msg, m.keys.Down):
		if m.branchIdx < len(branches)-1 {
			m.branchIdx++
			return m, m.refreshSelectionCmd()
		}
	case key.Matches(msg, m.keys.Top):
		if len(branches) > 0 && m.branchIdx != 0 {
			m.branchIdx = 0
			return m, m.refreshSelectionCmd()
		}
	case key.Matches(msg, m.keys.Bottom):
		if len(branches) > 0 && m.branchIdx != len(branches)-1 {
			m.branchIdx = len(branches) - 1
			return m, m.refreshSelectionCmd()
		}
	case key.Matches(msg, m.keys.ToggleRemotes):
		m.includeRemote = !m.includeRemote
		return m, m.reloadRepo()
	case key.Matches(msg, m.keys.NewBranch):
		m.modal = modalCreateBranch
		m.input.EchoMode = textinput.EchoNormal
		m.input.SetValue("")
		m.input.Placeholder = "nome-da-nova-branch"
		m.input.Focus()
		return m, nil
	case key.Matches(msg, m.keys.RenameBranch):
		if len(branches) == 0 {
			return m, nil
		}
		b := branches[m.branchIdx]
		if b.IsRemote {
			m.errMsg = "Renomeacao disponivel apenas para branches locais"
			return m, nil
		}
		m.modal = modalRenameBranch
		m.modalTarget = b.Name
		m.input.EchoMode = textinput.EchoNormal
		m.input.SetValue(b.Name)
		m.input.CursorEnd()
		m.input.Placeholder = "novo-nome-da-branch"
		m.input.Focus()
		return m, nil
	case key.Matches(msg, m.keys.Switch):
		if len(branches) == 0 {
			return m, nil
		}
		b := branches[m.branchIdx]
		if b.IsCurrent {
			return m, nil
		}
		if m.state.ChangedCount > 0 || m.state.ConflictCount > 0 {
			m.modal = modalStashSwitch
			m.modalTarget = b.Name
			m.modalChoice = 0
			return m, nil
		}
		m.loading = true
		return m, tea.Batch(m.spinner.Tick, switchBranchCmd(m.client, b.Name))
	case key.Matches(msg, m.keys.DeleteBranch):
		if len(branches) == 0 {
			return m, nil
		}
		b := branches[m.branchIdx]
		if b.IsCurrent {
			m.errMsg = "Nao e possivel excluir a branch atual"
			return m, nil
		}
		if b.IsRemote {
			m.errMsg = "Exclusao disponivel apenas para branches locais"
			return m, nil
		}
		m.modal = modalDeleteBranch
		m.modalTarget = b.Name
		return m, nil
	case key.Matches(msg, m.keys.MergeBranch):
		if len(branches) == 0 {
			return m, nil
		}
		b := branches[m.branchIdx]
		if b.IsCurrent {
			return m, nil
		}
		m.loading = true
		m.errMsg = ""
		m.status = fmt.Sprintf("Mesclando %s...", b.Name)
		return m, tea.Batch(m.spinner.Tick, mergeBranchCmd(m.client, b.Name))
	case key.Matches(msg, m.keys.RebaseBranch):
		if len(branches) == 0 {
			return m, nil
		}
		b := branches[m.branchIdx]
		if b.IsCurrent {
			return m, nil
		}
		m.loading = true
		m.errMsg = ""
		m.status = fmt.Sprintf("Fazendo rebase sobre %s...", b.Name)
		return m, tea.Batch(m.spinner.Tick, rebaseBranchCmd(m.client, b.Name))
	}
	return m, nil
}

func (m Model) handleChangesKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	files := m.visibleFiles()
	switch {
	case key.Matches(msg, m.keys.Up):
		if m.fileIdx > 0 {
			m.fileIdx--
			return m, m.refreshSelectionCmd()
		}
	case key.Matches(msg, m.keys.Down):
		if m.fileIdx < len(files)-1 {
			m.fileIdx++
			return m, m.refreshSelectionCmd()
		}
	case key.Matches(msg, m.keys.Top):
		if len(files) > 0 && m.fileIdx != 0 {
			m.fileIdx = 0
			return m, m.refreshSelectionCmd()
		}
	case key.Matches(msg, m.keys.Bottom):
		if len(files) > 0 && m.fileIdx != len(files)-1 {
			m.fileIdx = len(files) - 1
			return m, m.refreshSelectionCmd()
		}
	case key.Matches(msg, m.keys.ViewDiff):
		if len(files) == 0 {
			return m, nil
		}
		f := files[m.fileIdx]
		if f.IsConflicted {
			return m, loadConflictFileCmd(m.client, f.Path)
		}
		m.openDiffModal()
		return m, nil
	case key.Matches(msg, m.keys.OpenEditor):
		if len(files) > 0 {
			return m, openEditorCmd(m.state.RootDir, files[m.fileIdx].Path)
		}
		return m, nil
	case key.Matches(msg, m.keys.ToggleFullFile):
		m.fullFileDiff = !m.fullFileDiff
		m.activeChangeIdx = 0
		if m.fullFileDiff {
			m.status = "Modo arquivo completo ativado"
		} else {
			m.status = "Modo focado (apenas trechos)"
		}
		return m, m.refreshSelectionCmd()
	case key.Matches(msg, m.keys.Stage):
		if len(files) == 0 {
			return m, nil
		}
		f := files[m.fileIdx]
		if git.NeedsStagePreview(f) {
			m.modal = modalActionPreview
			m.modalFile = f
			m.modalAction = git.PrimaryToggleAction(f)
			m.modalTarget = f.Path
			return m, nil
		}
		m.loading = true
		return m, tea.Batch(m.spinner.Tick, toggleStageCmd(m.client, f))
	case key.Matches(msg, m.keys.RevertCommit):
		if len(files) == 0 {
			return m, nil
		}
		f := files[m.fileIdx]
		m.modal = modalActionPreview
		m.modalFile = f
		m.modalAction = git.PrimaryToggleAction(f)
		m.modalTarget = f.Path
		return m, nil
	case key.Matches(msg, m.keys.StageAll):
		if len(m.files) == 0 {
			return m, nil
		}
		allStaged := true
		for _, f := range m.files {
			if !f.IsStaged || f.IsUnstaged || f.IsUntracked || f.IsConflicted {
				allStaged = false
				break
			}
		}
		m.loading = true
		return m, tea.Batch(m.spinner.Tick, toggleStageAllCmd(m.client, allStaged))
	case key.Matches(msg, m.keys.Commit):
		if m.state.ConflictCount > 0 {
			m.errMsg = "Resolva os conflitos antes de fazer commit"
			return m, nil
		}
		if m.state.StagedCount == 0 {
			m.errMsg = "Nenhum arquivo preparado (staged). Pressione Espaco ou 's' antes de commitar."
			return m, nil
		}
		m.modal = modalCommit
		m.commitInput.SetWidth(commitInputWidth(m.width))
		m.commitInput.SetValue("")
		m.commitInput.Focus()
		return m, nil
	case key.Matches(msg, m.keys.Stash):
		if m.state.ChangedCount > 0 {
			m.modal = modalCreateStash
			m.input.EchoMode = textinput.EchoNormal
			m.input.SetValue("")
			m.input.Placeholder = "Mensagem do stash (opcional)"
			m.input.Focus()
			return m, nil
		}
		m.activeTab = tabStashes
		if len(m.stashes) == 0 {
			m.status = "Nenhum stash salvo no repositorio"
		}
		return m, m.refreshSelectionCmd()
	case key.Matches(msg, m.keys.Discard):
		if len(files) == 0 {
			return m, nil
		}
		f := files[m.fileIdx]
		if f.IsStagedOnlyTracked() {
			m.errMsg = "Arquivo possui apenas alteracoes preparadas (staged). Use Espaco/s para remover do indice antes de descartar."
			m.status = ""
			return m, nil
		}
		m.modal = modalDiscard
		m.modalFile = f
		m.modalTarget = f.Path
		return m, nil
	case key.Matches(msg, m.keys.Ignore):
		if len(files) == 0 {
			return m, nil
		}
		m.loading = true
		return m, tea.Batch(m.spinner.Tick, addToGitignoreCmd(m.client, files[m.fileIdx]))
	}
	return m, nil
}

func (m Model) handleCommitsKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	commits := m.visibleCommits()
	switch {
	case key.Matches(msg, m.keys.Up):
		if m.commitIdx > 0 {
			m.commitIdx--
			m.commitFileIdx = 0
			m.commitFiles = nil
			return m, m.refreshSelectionCmd()
		}
	case key.Matches(msg, m.keys.Down):
		if m.commitIdx < len(commits)-1 {
			m.commitIdx++
			m.commitFileIdx = 0
			m.commitFiles = nil
			return m, m.refreshSelectionCmd()
		}
		if m.filterQuery == "" && m.commitsHasMore && !m.loadingMoreCommits && len(m.commits) > 0 {
			m.loadingMoreCommits = true
			return m, loadMoreCommitsCmd(m.client, m.historyRef(), len(m.commits), 50)
		}
	case key.Matches(msg, m.keys.Top):
		if len(commits) > 0 && m.commitIdx != 0 {
			m.commitIdx = 0
			m.commitFileIdx = 0
			m.commitFiles = nil
			return m, m.refreshSelectionCmd()
		}
	case key.Matches(msg, m.keys.Bottom):
		if len(commits) > 0 && m.commitIdx != len(commits)-1 {
			m.commitIdx = len(commits) - 1
			m.commitFileIdx = 0
			m.commitFiles = nil
			return m, m.refreshSelectionCmd()
		}
		if m.filterQuery == "" && m.commitsHasMore && !m.loadingMoreCommits && len(m.commits) > 0 {
			m.loadingMoreCommits = true
			return m, loadMoreCommitsCmd(m.client, m.historyRef(), len(m.commits), 50)
		}
	case key.Matches(msg, m.keys.CommitPrevFile):
		if len(m.commitFiles) > 0 && m.commitFileIdx > 0 {
			m.commitFileIdx--
			return m, m.loadSelectedCommitFileCmd()
		}
	case key.Matches(msg, m.keys.CommitNextFile):
		if len(m.commitFiles) > 0 && m.commitFileIdx < len(m.commitFiles) {
			m.commitFileIdx++
			return m, m.loadSelectedCommitFileCmd()
		}
	case key.Matches(msg, m.keys.ViewDiff):
		if len(commits) == 0 {
			return m, nil
		}
		m.openDiffModal()
		return m, nil
	case key.Matches(msg, m.keys.ToggleFullFile):
		if len(commits) > 0 && m.commitFileIdx > 0 {
			m.fullFileDiff = !m.fullFileDiff
			m.activeChangeIdx = 0
			return m, m.loadSelectedCommitFileCmd()
		}
		return m, nil
	case key.Matches(msg, m.keys.RevertCommit):
		if len(commits) == 0 {
			return m, nil
		}
		m.modal = modalRevertCommit
		m.modalTarget = commits[m.commitIdx].Hash
		return m, nil
	case key.Matches(msg, m.keys.CherryPick):
		if len(commits) == 0 {
			return m, nil
		}
		m.modal = modalCherryPick
		m.modalTarget = commits[m.commitIdx].Hash
		return m, nil
	case key.Matches(msg, m.keys.ToggleCommitBranch):
		if m.historyCustomRef != "" {
			m.historyCustomRef = ""
			m.status = "Historico: exibindo HEAD atual"
		} else if branches := m.visibleBranches(); len(branches) > 0 {
			idx := min(m.branchIdx, len(branches)-1)
			m.historyCustomRef = branches[idx].Name
			m.status = fmt.Sprintf("Historico: exibindo branch %s", m.historyCustomRef)
		} else if len(m.branches) > 0 {
			m.historyCustomRef = m.branches[0].Name
			m.status = fmt.Sprintf("Historico: exibindo branch %s", m.historyCustomRef)
		}
		m.commitIdx = 0
		m.commitFileIdx = 0
		m.commitFiles = nil
		return m, loadCommitsCmd(m.client, m.historyRef())
	}
	return m, nil
}

func (m Model) handleStashesKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	stashes := m.visibleStashes()
	switch {
	case key.Matches(msg, m.keys.Up):
		if m.stashIdx > 0 {
			m.stashIdx--
			return m, m.refreshSelectionCmd()
		}
	case key.Matches(msg, m.keys.Down):
		if m.stashIdx < len(stashes)-1 {
			m.stashIdx++
			return m, m.refreshSelectionCmd()
		}
	case key.Matches(msg, m.keys.Top):
		if len(stashes) > 0 && m.stashIdx != 0 {
			m.stashIdx = 0
			return m, m.refreshSelectionCmd()
		}
	case key.Matches(msg, m.keys.Bottom):
		if len(stashes) > 0 && m.stashIdx != len(stashes)-1 {
			m.stashIdx = len(stashes) - 1
			return m, m.refreshSelectionCmd()
		}
	case key.Matches(msg, m.keys.ViewDiff):
		if len(stashes) == 0 {
			return m, nil
		}
		m.openDiffModal()
		return m, nil
	case key.Matches(msg, m.keys.NewBranch), key.Matches(msg, m.keys.Stash):
		if m.state.ChangedCount == 0 {
			m.errMsg = "Nenhuma alteracao local para salvar em stash"
			return m, nil
		}
		m.modal = modalCreateStash
		m.input.EchoMode = textinput.EchoNormal
		m.input.SetValue("")
		m.input.Placeholder = "Mensagem do stash (opcional)"
		m.input.Focus()
		return m, nil
	case key.Matches(msg, m.keys.ApplyStash):
		if len(stashes) == 0 {
			return m, nil
		}
		m.loading = true
		return m, tea.Batch(m.spinner.Tick, stashApplyEntryCmd(m.client, stashes[m.stashIdx]))
	case key.Matches(msg, m.keys.Pull):
		if len(stashes) == 0 {
			return m, nil
		}
		m.loading = true
		return m, tea.Batch(m.spinner.Tick, stashPopEntryCmd(m.client, stashes[m.stashIdx]))
	case key.Matches(msg, m.keys.Discard):
		if len(stashes) == 0 {
			return m, nil
		}
		m.modal = modalDropStash
		m.modalStash = stashes[m.stashIdx]
		m.modalTarget = stashes[m.stashIdx].Ref
		return m, nil
	}
	return m, nil
}

func (m Model) handleModalKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	k := msg.String()

	switch m.modal {
	case modalHelp:
		switch k {
		case "esc", "?", "h", "q", "enter":
			m.modal = modalNone
		case "up", "k":
			m.helpViewport.ScrollUp(1)
		case "down", "j":
			m.helpViewport.ScrollDown(1)
		case "pgup", "ctrl+u", "K":
			m.helpViewport.HalfPageUp()
		case "pgdown", "ctrl+d", "J":
			m.helpViewport.HalfPageDown()
		case "g", "home":
			m.helpViewport.GotoTop()
		case "G", "end":
			m.helpViewport.GotoBottom()
		}
		return m, nil

	case modalConflictResolver:
		return m.handleConflictResolverKey(msg)

	case modalDiffView:
		switch {
		case k == "esc" || k == "q" || k == "enter":
			m.modal = modalNone
			return m, nil
		case key.Matches(msg, m.keys.Refresh):
			m.errMsg = ""
			m.status = "Atualizando..."
			return m, m.reloadRepo()
		case key.Matches(msg, m.keys.ToggleDiffMode):
			m.diffModeSet = true
			m.sideBySideDiff = !m.sideBySideDiff
			m.syncDiffModal()
			return m, nil
		case key.Matches(msg, m.keys.ToggleFullFile):
			if m.activeTab == tabChanges || (m.activeTab == tabCommits && m.commitFileIdx > 0) {
				m.fullFileDiff = !m.fullFileDiff
				m.activeChangeIdx = 0
				if m.activeTab == tabChanges {
					return m, m.refreshSelectionCmd()
				}
				return m, m.loadSelectedCommitFileCmd()
			}
			return m, nil
		case k == "up" || k == "k":
			m.diffModalViewport.ScrollUp(1)
			return m, nil
		case k == "down" || k == "j":
			m.diffModalViewport.ScrollDown(1)
			return m, nil
		case k == "pgup" || k == "ctrl+u" || k == "K":
			m.diffModalViewport.HalfPageUp()
			return m, nil
		case k == "pgdown" || k == "ctrl+d" || k == "J":
			m.diffModalViewport.HalfPageDown()
			return m, nil
		case k == "g" || k == "home":
			m.diffModalViewport.GotoTop()
			return m, nil
		case k == "G" || k == "end":
			m.diffModalViewport.GotoBottom()
			return m, nil
		case k == "n" || k == "tab":
			if m.activeTab == tabChanges {
				parsed := parseUnifiedDiff(m.diffText)
				if m.fullFileDiff {
					if len(parsed.changeBlocks) > 0 && m.activeChangeIdx < len(parsed.changeBlocks)-1 {
						m.activeChangeIdx++
						m.syncDiffModalWithScroll(true)
					}
				} else if len(parsed.hunks) > 0 && m.activeHunkIdx < len(parsed.hunks)-1 {
					m.activeHunkIdx++
					m.syncDiffModalWithScroll(true)
				}
			}
			return m, nil
		case k == "N" || k == "shift+tab":
			if m.activeTab == tabChanges {
				if m.fullFileDiff {
					if m.activeChangeIdx > 0 {
						m.activeChangeIdx--
						m.syncDiffModalWithScroll(true)
					}
				} else if m.activeHunkIdx > 0 {
					m.activeHunkIdx--
					m.syncDiffModalWithScroll(true)
				}
			}
			return m, nil
		case k == "[":
			if m.activeTab == tabChanges {
				if m.fileIdx > 0 {
					m.fileIdx--
					m.activeHunkIdx = 0
					m.activeChangeIdx = 0
					return m, m.refreshSelectionCmd()
				}
			} else if m.activeTab == tabCommits {
				if m.commitIdx > 0 {
					m.commitIdx--
					m.commitFileIdx = 0
					m.commitFiles = nil
					return m, m.refreshSelectionCmd()
				}
			} else if m.activeTab == tabStashes {
				if m.stashIdx > 0 {
					m.stashIdx--
					return m, m.refreshSelectionCmd()
				}
			}
			return m, nil
		case k == "]":
			if m.activeTab == tabChanges {
				files := m.visibleFiles()
				if m.fileIdx < len(files)-1 {
					m.fileIdx++
					m.activeHunkIdx = 0
					m.activeChangeIdx = 0
					return m, m.refreshSelectionCmd()
				}
			} else if m.activeTab == tabCommits {
				commits := m.visibleCommits()
				if m.commitIdx < len(commits)-1 {
					m.commitIdx++
					m.commitFileIdx = 0
					m.commitFiles = nil
					return m, m.refreshSelectionCmd()
				}
			} else if m.activeTab == tabStashes {
				stashes := m.visibleStashes()
				if m.stashIdx < len(stashes)-1 {
					m.stashIdx++
					return m, m.refreshSelectionCmd()
				}
			}
			return m, nil
		case k == "left" || k == "F":
			if m.activeTab == tabCommits && len(m.commitFiles) > 0 && m.commitFileIdx > 0 {
				m.commitFileIdx--
				m.diffModalViewport.GotoTop()
				return m, m.loadSelectedCommitFileCmd()
			}
			return m, nil
		case k == "right" || k == "f":
			if m.activeTab == tabCommits && len(m.commitFiles) > 0 && m.commitFileIdx < len(m.commitFiles) {
				m.commitFileIdx++
				m.diffModalViewport.GotoTop()
				return m, m.loadSelectedCommitFileCmd()
			}
			return m, nil
		case key.Matches(msg, m.keys.Stage):
			if m.activeTab == tabChanges {
				files := m.visibleFiles()
				if len(files) > 0 {
					f := files[m.fileIdx]
					if !f.IsUntracked && !f.IsConflicted && !m.diffMatchesSelectedFile(f) {
						m.status = "Aguarde o diff do arquivo selecionado carregar antes de agir por trecho"
						return m, nil
					}
					if m.fullFileDiff && !f.IsUntracked && !f.IsConflicted {
						m.status = "Modo arquivo completo: use 'S' para stage do arquivo ou 'a' para stage por trecho"
						return m, nil
					}
					parsed := parseUnifiedDiff(m.diffText)
					if len(parsed.hunks) > 0 && !f.IsUntracked && !f.IsConflicted {
						idx := min(max(0, m.activeHunkIdx), len(parsed.hunks)-1)
						h := parsed.hunks[idx]
						isStagedHunk := h.staged || (f.IsStaged && !f.IsUnstaged)
						m.loading = true
						return m, tea.Batch(m.spinner.Tick, applyHunkCmd(m.client, f.Path, h.patch, isStagedHunk))
					}
					m.loading = true
					return m, tea.Batch(m.spinner.Tick, toggleStageCmd(m.client, f))
				}
			}
			return m, nil
		case key.Matches(msg, m.keys.StageAll):
			if m.activeTab == tabChanges {
				files := m.visibleFiles()
				if len(files) > 0 {
					m.loading = true
					return m, tea.Batch(m.spinner.Tick, toggleStageCmd(m.client, files[m.fileIdx]))
				}
			}
			return m, nil
		case key.Matches(msg, m.keys.Discard):
			if m.activeTab == tabChanges {
				files := m.visibleFiles()
				if len(files) > 0 {
					f := files[m.fileIdx]
					if !f.IsUntracked && !f.IsConflicted && !m.diffMatchesSelectedFile(f) {
						m.status = "Aguarde o diff do arquivo selecionado carregar antes de descartar trecho"
						return m, nil
					}
					if m.fullFileDiff && !f.IsUntracked && !f.IsConflicted {
						m.status = "Pressione 'a' para voltar ao modo focado e descartar um trecho"
						return m, nil
					}
					parsed := parseUnifiedDiff(m.diffText)
					if len(parsed.hunks) > 0 && !f.IsUntracked && !f.IsConflicted {
						idx := min(max(0, m.activeHunkIdx), len(parsed.hunks)-1)
						h := parsed.hunks[idx]
						m.modal = modalDiscardHunk
						m.modalTarget = fmt.Sprintf("%s (Trecho %d/%d)", f.Path, idx+1, len(parsed.hunks))
						m.modalFile = f
						m.modalHunkPatch = h.patch
						m.modalHunkStaged = h.staged || (f.IsStaged && !f.IsUnstaged)
						m.returnToDiff = true
						return m, nil
					}
				}
			}
			return m, nil
		case key.Matches(msg, m.keys.OpenEditor):
			if m.activeTab == tabChanges {
				files := m.visibleFiles()
				if len(files) > 0 {
					return m, openEditorCmd(m.state.RootDir, files[m.fileIdx].Path)
				}
			}
			return m, nil
		}
		return m, nil

	case modalCreateBranch:
		switch k {
		case "esc":
			m.modal = modalNone
			m.input.Blur()
			return m, nil
		case "enter":
			name := strings.TrimSpace(m.input.Value())
			m.modal = modalNone
			m.input.Blur()
			if name == "" {
				return m, nil
			}
			m.loading = true
			return m, tea.Batch(m.spinner.Tick, createBranchCmd(m.client, name))
		default:
			var cmd tea.Cmd
			m.input, cmd = m.input.Update(msg)
			return m, cmd
		}

	case modalRenameBranch:
		switch k {
		case "esc":
			m.modal = modalNone
			m.input.Blur()
			return m, nil
		case "enter":
			newName := strings.TrimSpace(m.input.Value())
			oldName := m.modalTarget
			m.modal = modalNone
			m.input.Blur()
			if newName == "" || newName == oldName {
				return m, nil
			}
			m.loading = true
			return m, tea.Batch(m.spinner.Tick, renameBranchCmd(m.client, oldName, newName))
		default:
			var cmd tea.Cmd
			m.input, cmd = m.input.Update(msg)
			return m, cmd
		}

	case modalTrackRemoteBranch:
		switch k {
		case "esc":
			m.modal = modalNone
			m.input.Blur()
			return m, nil
		case "enter":
			localName := strings.TrimSpace(m.input.Value())
			remoteRef := m.modalRemoteRef
			m.modal = modalNone
			m.input.Blur()
			if localName == "" {
				return m, nil
			}
			m.loading = true
			return m, tea.Batch(m.spinner.Tick, createTrackingBranchCmd(m.client, localName, remoteRef))
		default:
			var cmd tea.Cmd
			m.input, cmd = m.input.Update(msg)
			return m, cmd
		}

	case modalCreateStash:
		switch k {
		case "esc":
			m.modal = modalNone
			m.input.Blur()
			return m, nil
		case "enter":
			message := strings.TrimSpace(m.input.Value())
			m.modal = modalNone
			m.input.Blur()
			m.loading = true
			return m, tea.Batch(m.spinner.Tick, stashPushMsgCmd(m.client, message))
		default:
			var cmd tea.Cmd
			m.input, cmd = m.input.Update(msg)
			return m, cmd
		}

	case modalCommit:
		switch k {
		case "esc":
			m.modal = modalNone
			m.commitInput.Blur()
			return m, nil
		case "ctrl+k":
			m.openAPIKeyModal(modalCommit, false, "")
			return m, nil
		case "ctrl+g":
			cfg, err := config.Load()
			if err != nil {
				m.errMsg = fmt.Sprintf("Erro ao carregar configuracao: %v", err)
				return m, nil
			}
			if strings.TrimSpace(cfg.AIAPIKey) == "" {
				m.openAPIKeyModal(modalCommit, true, "")
				return m, nil
			}
			m.loading = true
			m.errMsg = ""
			return m, tea.Batch(m.spinner.Tick, generateCommitMsgCmd(m.client, cfg.AIAPIKey, cfg.AIModel))
		case "enter":
			message := strings.TrimSpace(m.commitInput.Value())
			m.modal = modalNone
			m.commitInput.Blur()
			if message == "" {
				m.errMsg = "A mensagem do commit nao pode estar vazia"
				return m, nil
			}
			m.loading = true
			return m, tea.Batch(m.spinner.Tick, commitCmd(m.client, message))
		default:
			var cmd tea.Cmd
			m.commitInput, cmd = m.commitInput.Update(msg)
			return m, cmd
		}

	case modalAPIKey:
		switch k {
		case "esc":
			m.input.EchoMode = textinput.EchoNormal
			m.input.SetValue("")
			m.errMsg = ""
			m.modal = m.apiKeyReturnModal
			m.input.Blur()
			if m.modal == modalCommit {
				m.commitInput.SetWidth(commitInputWidth(m.width))
				m.commitInput.Focus()
			}
			return m, nil
		case "ctrl+v", "ctrl+shift+v":
			if text, err := clipboard.ReadAll(); err == nil {
				text = strings.TrimSpace(text)
				m.input.SetValue(m.input.Value() + text)
				m.input.CursorEnd()
			}
			return m, nil
		case "enter":
			apiKey := strings.TrimSpace(m.input.Value())
			if apiKey == "" {
				m.errMsg = "A chave de API nao pode estar vazia"
				return m, nil
			}
			cfg, _ := config.Load()
			cfg.AIAPIKey = apiKey
			if err := config.Save(cfg); err != nil {
				m.errMsg = fmt.Sprintf("Erro ao salvar chave: %v", err)
				return m, nil
			}
			m.input.EchoMode = textinput.EchoNormal
			m.input.Placeholder = "Mensagem do commit"
			m.input.SetValue("")
			m.errMsg = ""
			if m.apiKeyReturnModal == modalCommit {
				m.modal = modalCommit
				m.input.Blur()
				m.commitInput.SetWidth(commitInputWidth(m.width))
				m.commitInput.Focus()
				if m.apiKeyRunGenerate {
					m.loading = true
					return m, tea.Batch(m.spinner.Tick, generateCommitMsgCmd(m.client, cfg.AIAPIKey, cfg.AIModel))
				}
				m.status = "Chave de API salva com sucesso"
				return m, nil
			}
			m.modal = modalNone
			m.input.Blur()
			m.status = "Chave de API salva com sucesso"
			return m, nil
		default:
			var cmd tea.Cmd
			m.input, cmd = m.input.Update(msg)
			return m, cmd
		}

	case modalDeleteBranch:
		switch k {
		case "esc", "n", "N":
			m.modal = modalNone
			return m, nil
		case "enter", "s", "S", "y", "Y":
			target := m.modalTarget
			m.modal = modalNone
			m.loading = true
			return m, tea.Batch(m.spinner.Tick, deleteBranchCmd(m.client, target, false))
		}
		return m, nil

	case modalForceDelete:
		switch k {
		case "esc", "n", "N":
			m.modal = modalNone
			return m, nil
		case "enter", "f", "F", "s", "S", "y", "Y":
			target := m.modalTarget
			m.modal = modalNone
			m.loading = true
			return m, tea.Batch(m.spinner.Tick, deleteBranchCmd(m.client, target, true))
		}
		return m, nil

	case modalDiscard:
		switch k {
		case "esc", "n", "N":
			m.modal = modalNone
			return m, nil
		case "enter", "s", "S", "y", "Y":
			f := m.modalFile
			m.modal = modalNone
			m.loading = true
			return m, tea.Batch(m.spinner.Tick, discardFileCmd(m.client, f))
		}
		return m, nil

	case modalActionPreview:
		f := m.modalFile
		switch k {
		case "esc", "n", "N", "q", "v":
			m.modal = modalNone
			return m, nil
		case "enter", "s", "S":
			preview := git.PreviewFileAction(f, m.modalAction)
			if !preview.Allowed {
				m.errMsg = preview.Reason
				m.modal = modalNone
				return m, nil
			}
			m.modal = modalNone
			m.loading = true
			switch m.modalAction {
			case git.ActionUnstage:
				return m, tea.Batch(m.spinner.Tick, unstageFileCmd(m.client, f))
			case git.ActionDiscard:
				return m, tea.Batch(m.spinner.Tick, discardFileCmd(m.client, f))
			default:
				return m, tea.Batch(m.spinner.Tick, toggleStageCmd(m.client, f))
			}
		case "u":
			if f.IsStaged && !f.IsConflicted {
				m.modal = modalNone
				m.loading = true
				return m, tea.Batch(m.spinner.Tick, unstageFileCmd(m.client, f))
			}
			return m, nil
		case "x":
			preview := git.PreviewFileAction(f, git.ActionDiscard)
			if !preview.Allowed {
				m.errMsg = preview.Reason
				m.modal = modalNone
				return m, nil
			}
			m.modal = modalDiscard
			m.modalTarget = f.Path
			return m, nil
		}
		return m, nil

	case modalDiscardHunk:
		switch k {
		case "esc", "n", "N":
			if m.returnToDiff {
				m.modal = modalDiffView
			} else {
				m.modal = modalNone
			}
			m.returnToDiff = false
			return m, nil
		case "enter", "s", "S", "y", "Y":
			path := m.modalFile.Path
			patch := m.modalHunkPatch
			staged := m.modalHunkStaged
			if m.returnToDiff {
				m.modal = modalDiffView
			} else {
				m.modal = modalNone
			}
			m.returnToDiff = false
			m.loading = true
			return m, tea.Batch(m.spinner.Tick, discardHunkCmd(m.client, path, patch, staged))
		}
		return m, nil

	case modalDropStash:
		switch k {
		case "esc", "n", "N":
			m.modal = modalNone
			return m, nil
		case "enter", "s", "S", "y", "Y":
			entry := m.modalStash
			m.modal = modalNone
			m.loading = true
			return m, tea.Batch(m.spinner.Tick, stashDropEntryCmd(m.client, entry))
		}
		return m, nil

	case modalAbortOp:
		switch k {
		case "esc", "n", "N":
			m.modal = modalNone
			return m, nil
		case "enter", "s", "S", "y", "Y":
			op := m.state.ActiveOp
			m.modal = modalNone
			m.loading = true
			return m, tea.Batch(m.spinner.Tick, abortOpCmd(m.client, op))
		}
		return m, nil

	case modalRevertCommit:
		switch k {
		case "esc", "n", "N":
			m.modal = modalNone
			return m, nil
		case "enter", "s", "S", "y", "Y":
			target := m.modalTarget
			m.modal = modalNone
			m.loading = true
			return m, tea.Batch(m.spinner.Tick, revertCommitCmd(m.client, target))
		}
		return m, nil

	case modalCherryPick:
		switch k {
		case "esc", "n", "N":
			m.modal = modalNone
			return m, nil
		case "enter", "s", "S", "y", "Y":
			target := m.modalTarget
			m.modal = modalNone
			m.loading = true
			return m, tea.Batch(m.spinner.Tick, cherryPickCmd(m.client, target))
		}
		return m, nil

	case modalTheme:
		themes := availableThemes()
		switch k {
		case "esc", "q":
			m.styles = stylesForTheme(lookupTheme(m.prevThemeID))
			m.modal = modalNone
			m.syncRightPane()
			return m, nil
		case "up", "k":
			if m.themeIdx > 0 {
				m.themeIdx--
				m.styles = stylesForTheme(themes[m.themeIdx])
				m.syncRightPane()
			}
			return m, nil
		case "down", "j":
			if m.themeIdx < len(themes)-1 {
				m.themeIdx++
				m.styles = stylesForTheme(themes[m.themeIdx])
				m.syncRightPane()
			}
			return m, nil
		case "enter":
			chosen := themes[m.themeIdx]
			cfg, _ := config.Load()
			cfg.Theme = chosen.ID
			if err := config.Save(cfg); err != nil {
				m.errMsg = fmt.Sprintf("Erro ao salvar tema: %v", err)
			} else {
				m.errMsg = ""
				m.status = "Tema alterado para " + chosen.Name
			}
			m.styles = stylesForTheme(chosen)
			m.modal = modalNone
			m.syncRightPane()
			return m, nil
		}
		return m, nil

	case modalStashSwitch:
		switch k {
		case "esc":
			m.modal = modalNone
			return m, nil
		case "up", "k":
			if m.modalChoice > 0 {
				m.modalChoice--
			}
			return m, nil
		case "down", "j":
			if m.modalChoice < 2 {
				m.modalChoice++
			}
			return m, nil
		case "1":
			m.modalChoice = 0
			return m.execStashSwitch()
		case "2":
			m.modalChoice = 1
			return m.execStashSwitch()
		case "3":
			m.modal = modalNone
			return m, nil
		case "enter":
			return m.execStashSwitch()
		}
		return m, nil
	}

	return m, nil
}

func (m Model) execStashSwitch() (tea.Model, tea.Cmd) {
	target := m.modalTarget
	choice := m.modalChoice
	m.modal = modalNone
	switch choice {
	case 0:
		m.loading = true
		return m, tea.Batch(m.spinner.Tick, stashAndSwitchCmd(m.client, target))
	case 1:
		m.loading = true
		return m, tea.Batch(m.spinner.Tick, switchBranchCmd(m.client, target))
	default:
		return m, nil
	}
}

func (m Model) handleMouseWheel(msg tea.MouseWheelMsg) (tea.Model, tea.Cmd) {
	mouse := msg.Mouse()
	var delta int
	switch mouse.Button {
	case tea.MouseWheelUp:
		delta = -1
	case tea.MouseWheelDown:
		delta = 1
	default:
		return m, nil
	}

	const wheelLines = 1
	const listWheelBurstCooldown = 50 * time.Millisecond

	switch m.modal {
	case modalHelp:
		if delta < 0 {
			m.helpViewport.ScrollUp(wheelLines)
		} else {
			m.helpViewport.ScrollDown(wheelLines)
		}
		return m, nil
	case modalDiffView:
		if delta < 0 {
			m.diffModalViewport.ScrollUp(wheelLines)
		} else {
			m.diffModalViewport.ScrollDown(wheelLines)
		}
		return m, nil
	case modalConflictResolver:
		if delta < 0 {
			m.conflict.viewport.ScrollUp(wheelLines)
		} else {
			m.conflict.viewport.ScrollDown(wheelLines)
		}
		return m, nil
	case modalNone:
		if m.state.Kind == git.KindNotARepo {
			return m, nil
		}
		leftW, leftH, _, _ := m.paneDimensions()
		overRight := (m.width >= 90 && mouse.X >= leftW) || (m.width < 90 && mouse.Y >= 3+leftH)
		if overRight {
			if delta < 0 {
				m.viewport.ScrollUp(wheelLines)
			} else {
				m.viewport.ScrollDown(wheelLines)
			}
			return m, nil
		}
		now := time.Now()
		if !m.lastListWheelAt.IsZero() && m.lastListWheelDir == delta && now.Sub(m.lastListWheelAt) < listWheelBurstCooldown {
			return m, nil
		}
		switch m.activeTab {
		case tabChanges:
			files := m.visibleFiles()
			next := m.fileIdx + delta
			if next >= 0 && next < len(files) && next != m.fileIdx {
				m.fileIdx = next
				m.lastListWheelAt = now
				m.lastListWheelDir = delta
				m.diffReqSeq++
				m.clearLoadedDiff()
				m.syncRightPane()
				return m, diffDebounceCmd(m.diffReqSeq)
			}
		case tabBranches:
			branches := m.visibleBranches()
			next := m.branchIdx + delta
			if next >= 0 && next < len(branches) && next != m.branchIdx {
				m.branchIdx = next
				m.lastListWheelAt = now
				m.lastListWheelDir = delta
				return m, m.refreshSelectionCmd()
			}
		case tabCommits:
			commits := m.visibleCommits()
			next := m.commitIdx + delta
			if next >= 0 && next < len(commits) && next != m.commitIdx {
				m.commitIdx = next
				m.commitFileIdx = 0
				m.commitFiles = nil
				m.lastListWheelAt = now
				m.lastListWheelDir = delta
				return m, m.refreshSelectionCmd()
			}
		case tabStashes:
			stashes := m.visibleStashes()
			next := m.stashIdx + delta
			if next >= 0 && next < len(stashes) && next != m.stashIdx {
				m.stashIdx = next
				m.lastListWheelAt = now
				m.lastListWheelDir = delta
				return m, m.refreshSelectionCmd()
			}
		}
	}
	return m, nil
}

func fileSortGroup(f git.FileStatus) int {
	if f.IsConflicted {
		return 0
	}
	if f.IsUntracked || f.IndexStatus == 'A' {
		return 2
	}
	return 1
}

func sortStatusFiles(files []git.FileStatus) []git.FileStatus {
	if len(files) <= 1 {
		return files
	}
	out := make([]git.FileStatus, len(files))
	copy(out, files)
	sort.SliceStable(out, func(i, j int) bool {
		gi, gj := fileSortGroup(out[i]), fileSortGroup(out[j])
		if gi != gj {
			return gi < gj
		}
		li := strings.ToLower(out[i].Path)
		lj := strings.ToLower(out[j].Path)
		if li != lj {
			return li < lj
		}
		return out[i].Path < out[j].Path
	})
	return out
}
