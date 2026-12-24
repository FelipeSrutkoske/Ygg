package git

type RepoKind int

const (
	KindNormal RepoKind = iota
	KindDetached
	KindUnborn
	KindNotARepo
)

func (k RepoKind) String() string {
	switch k {
	case KindNormal:
		return "normal"
	case KindDetached:
		return "detached"
	case KindUnborn:
		return "unborn"
	case KindNotARepo:
		return "not_a_repo"
	default:
		return "unknown"
	}
}

type ActiveOpKind int

const (
	OpNone ActiveOpKind = iota
	OpMerge
	OpRebase
	OpCherryPick
	OpRevert
)

func (k ActiveOpKind) Label() string {
	switch k {
	case OpMerge:
		return "MERGE EM ANDAMENTO"
	case OpRebase:
		return "REBASE EM ANDAMENTO"
	case OpCherryPick:
		return "CHERRY-PICK EM ANDAMENTO"
	case OpRevert:
		return "REVERT EM ANDAMENTO"
	default:
		return ""
	}
}

type RepoState struct {
	RootDir       string
	RepoName      string
	Kind          RepoKind
	ActiveOp      ActiveOpKind
	Branch        string
	Upstream      string
	HeadHash      string
	LastCommit    string
	Ahead         int
	Behind        int
	ChangedCount  int
	ConflictCount int
	StagedCount   int
}

type Branch struct {
	Name         string
	IsCurrent    bool
	IsRemote     bool
	Upstream     string
	Ahead        int
	Behind       int
	LastHash     string
	LastSubject  string
	RelativeDate string
}

type FileStatus struct {
	Path         string
	OldPath      string
	IndexStatus  byte
	WorkStatus   byte
	IsConflicted bool
	IsUntracked  bool
	IsStaged     bool
	IsUnstaged   bool
}

// IsStagedOnlyTracked reports whether the file is tracked and has only staged changes
// (excluding newly added files with IndexStatus 'A').
func (f FileStatus) IsStagedOnlyTracked() bool {
	return f.IsStaged && !f.IsUnstaged && !f.IsUntracked && !f.IsConflicted && f.IndexStatus != 'A'
}

type Commit struct {
	Hash         string
	Subject      string
	Author       string
	RelativeDate string
	Decorations  string
}

type CommitFile struct {
	Status  string
	Path    string
	OldPath string
}

type StashEntry struct {
	Index          int
	Ref            string
	Hash           string
	Message        string
	RelativeDate   string
	HasUntracked   bool
	UntrackedCount int
	parentHashes   []string
}

// ConflictSnapshot captures a conflicted file's content and revision fingerprint at load time.
type ConflictSnapshot struct {
	Path     string
	Content  string
	IsBinary bool
	Version  string
}

type MergeResult struct {
	Conflicted bool
	Conflicts  []string
	Output     string
}

type ConflictSide int

const (
	SideOurs ConflictSide = iota
	SideTheirs
)
