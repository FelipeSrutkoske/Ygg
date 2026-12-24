package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func classifyStatus(st FileStatus) (indexState, workState ActionEffectKind) {
	if st.IsUntracked {
		return EffectClean, EffectUntracked
	}
	switch st.IndexStatus {
	case 'M':
		indexState = EffectStagedModified
	case 'A':
		indexState = EffectStagedAdded
	case 'D':
		indexState = EffectStagedDeleted
	case 'R':
		indexState = EffectStagedRenamed
	case 'C':
		indexState = EffectStagedCopied
	default:
		indexState = EffectClean
	}
	switch st.WorkStatus {
	case 'M':
		workState = EffectWorktreeModified
	case 'D':
		workState = EffectWorktreeDeleted
	default:
		workState = EffectClean
	}
	return indexState, workState
}

func assertPredictionsMatchStatus(t *testing.T, want []EntryPrediction, got []FileStatus) {
	t.Helper()
	if len(want) != len(got) {
		t.Fatalf("status entry count mismatch: predicted=%+v actual=%+v", want, got)
	}
	gotByPath := make(map[string]FileStatus, len(got))
	for _, st := range got {
		gotByPath[st.Path] = st
	}
	for _, w := range want {
		st, ok := gotByPath[w.Path]
		if !ok {
			t.Fatalf("predicted path %q missing from actual status %+v", w.Path, got)
		}
		if w.OldPath != "" && st.OldPath != w.OldPath {
			t.Fatalf("path %q OldPath mismatch: predicted=%q actual=%q", w.Path, w.OldPath, st.OldPath)
		}
		gi, gw := classifyStatus(st)
		if gi != w.IndexState || gw != w.WorkState {
			t.Fatalf("path %q state mismatch: predicted=(%v,%v) actual=(%v,%v) raw=%+v", w.Path, w.IndexState, w.WorkState, gi, gw, st)
		}
	}
}

func TestPreviewFileAction_MatchesActualGitStatus(t *testing.T) {
	ctx := context.Background()

	cases := []struct {
		name   string
		setup  func(t *testing.T, dir string) FileStatus
		action FileAction
	}{
		{
			name: "R unstage",
			setup: func(t *testing.T, dir string) FileStatus {
				writeTestFile(t, dir, "old.txt", "rename me\n")
				runGitTest(t, dir, "add", ".")
				runGitTest(t, dir, "commit", "-m", "init")
				runGitTest(t, dir, "mv", "old.txt", "new.txt")
				sts, err := NewClient(dir).ListStatus(ctx)
				if err != nil || len(sts) != 1 {
					t.Fatalf("setup status: %+v err=%v", sts, err)
				}
				return sts[0]
			},
			action: ActionUnstage,
		},
		{
			name: "R discard blocked",
			setup: func(t *testing.T, dir string) FileStatus {
				writeTestFile(t, dir, "old.txt", "rename me\n")
				runGitTest(t, dir, "add", ".")
				runGitTest(t, dir, "commit", "-m", "init")
				runGitTest(t, dir, "mv", "old.txt", "new.txt")
				sts, _ := NewClient(dir).ListStatus(ctx)
				return sts[0]
			},
			action: ActionDiscard,
		},
		{
			name: "RM stage",
			setup: func(t *testing.T, dir string) FileStatus {
				writeTestFile(t, dir, "old.txt", "line1\nline2\nline3\nline4\n")
				runGitTest(t, dir, "add", ".")
				runGitTest(t, dir, "commit", "-m", "init")
				runGitTest(t, dir, "mv", "old.txt", "new.txt")
				writeTestFile(t, dir, "new.txt", "line1\nline2\nline3\nline4 edited\n")
				sts, _ := NewClient(dir).ListStatus(ctx)
				return sts[0]
			},
			action: ActionStage,
		},
		{
			name: "RM unstage",
			setup: func(t *testing.T, dir string) FileStatus {
				writeTestFile(t, dir, "old.txt", "line1\nline2\n")
				runGitTest(t, dir, "add", ".")
				runGitTest(t, dir, "commit", "-m", "init")
				runGitTest(t, dir, "mv", "old.txt", "new.txt")
				writeTestFile(t, dir, "new.txt", "line1\nline2 edited\n")
				sts, _ := NewClient(dir).ListStatus(ctx)
				return sts[0]
			},
			action: ActionUnstage,
		},
		{
			name: "RM discard",
			setup: func(t *testing.T, dir string) FileStatus {
				writeTestFile(t, dir, "old.txt", "line1\nline2\n")
				runGitTest(t, dir, "add", ".")
				runGitTest(t, dir, "commit", "-m", "init")
				runGitTest(t, dir, "mv", "old.txt", "new.txt")
				writeTestFile(t, dir, "new.txt", "line1\nline2 edited\n")
				sts, _ := NewClient(dir).ListStatus(ctx)
				return sts[0]
			},
			action: ActionDiscard,
		},
		{
			name: "RD stage",
			setup: func(t *testing.T, dir string) FileStatus {
				writeTestFile(t, dir, "old.txt", "line1\n")
				runGitTest(t, dir, "add", ".")
				runGitTest(t, dir, "commit", "-m", "init")
				runGitTest(t, dir, "mv", "old.txt", "new.txt")
				_ = os.Remove(filepath.Join(dir, "new.txt"))
				sts, _ := NewClient(dir).ListStatus(ctx)
				return sts[0]
			},
			action: ActionStage,
		},
		{
			name: "RD unstage",
			setup: func(t *testing.T, dir string) FileStatus {
				writeTestFile(t, dir, "old.txt", "line1\n")
				runGitTest(t, dir, "add", ".")
				runGitTest(t, dir, "commit", "-m", "init")
				runGitTest(t, dir, "mv", "old.txt", "new.txt")
				_ = os.Remove(filepath.Join(dir, "new.txt"))
				sts, _ := NewClient(dir).ListStatus(ctx)
				return sts[0]
			},
			action: ActionUnstage,
		},
		{
			name: "RD discard",
			setup: func(t *testing.T, dir string) FileStatus {
				writeTestFile(t, dir, "old.txt", "line1\n")
				runGitTest(t, dir, "add", ".")
				runGitTest(t, dir, "commit", "-m", "init")
				runGitTest(t, dir, "mv", "old.txt", "new.txt")
				_ = os.Remove(filepath.Join(dir, "new.txt"))
				sts, _ := NewClient(dir).ListStatus(ctx)
				return sts[0]
			},
			action: ActionDiscard,
		},
		{
			name: "MM stage",
			setup: func(t *testing.T, dir string) FileStatus {
				writeTestFile(t, dir, "f.txt", "base\n")
				runGitTest(t, dir, "add", ".")
				runGitTest(t, dir, "commit", "-m", "init")
				writeTestFile(t, dir, "f.txt", "staged\n")
				runGitTest(t, dir, "add", "f.txt")
				writeTestFile(t, dir, "f.txt", "unstaged\n")
				sts, _ := NewClient(dir).ListStatus(ctx)
				return sts[0]
			},
			action: ActionStage,
		},
		{
			name: "MM unstage",
			setup: func(t *testing.T, dir string) FileStatus {
				writeTestFile(t, dir, "f.txt", "base\n")
				runGitTest(t, dir, "add", ".")
				runGitTest(t, dir, "commit", "-m", "init")
				writeTestFile(t, dir, "f.txt", "staged\n")
				runGitTest(t, dir, "add", "f.txt")
				writeTestFile(t, dir, "f.txt", "unstaged\n")
				sts, _ := NewClient(dir).ListStatus(ctx)
				return sts[0]
			},
			action: ActionUnstage,
		},
		{
			name: "MM discard",
			setup: func(t *testing.T, dir string) FileStatus {
				writeTestFile(t, dir, "f.txt", "base\n")
				runGitTest(t, dir, "add", ".")
				runGitTest(t, dir, "commit", "-m", "init")
				writeTestFile(t, dir, "f.txt", "staged\n")
				runGitTest(t, dir, "add", "f.txt")
				writeTestFile(t, dir, "f.txt", "unstaged\n")
				sts, _ := NewClient(dir).ListStatus(ctx)
				return sts[0]
			},
			action: ActionDiscard,
		},
		{
			name: "M staged-only unstage",
			setup: func(t *testing.T, dir string) FileStatus {
				writeTestFile(t, dir, "f.txt", "base\n")
				runGitTest(t, dir, "add", ".")
				runGitTest(t, dir, "commit", "-m", "init")
				writeTestFile(t, dir, "f.txt", "staged\n")
				runGitTest(t, dir, "add", "f.txt")
				sts, _ := NewClient(dir).ListStatus(ctx)
				return sts[0]
			},
			action: ActionUnstage,
		},
		{
			name: "M staged-only discard blocked",
			setup: func(t *testing.T, dir string) FileStatus {
				writeTestFile(t, dir, "f.txt", "base\n")
				runGitTest(t, dir, "add", ".")
				runGitTest(t, dir, "commit", "-m", "init")
				writeTestFile(t, dir, "f.txt", "staged\n")
				runGitTest(t, dir, "add", "f.txt")
				sts, _ := NewClient(dir).ListStatus(ctx)
				return sts[0]
			},
			action: ActionDiscard,
		},
		{
			name: "M unstaged stage",
			setup: func(t *testing.T, dir string) FileStatus {
				writeTestFile(t, dir, "f.txt", "base\n")
				runGitTest(t, dir, "add", ".")
				runGitTest(t, dir, "commit", "-m", "init")
				writeTestFile(t, dir, "f.txt", "mod\n")
				sts, _ := NewClient(dir).ListStatus(ctx)
				return sts[0]
			},
			action: ActionStage,
		},
		{
			name: "M unstaged discard",
			setup: func(t *testing.T, dir string) FileStatus {
				writeTestFile(t, dir, "f.txt", "base\n")
				runGitTest(t, dir, "add", ".")
				runGitTest(t, dir, "commit", "-m", "init")
				writeTestFile(t, dir, "f.txt", "mod\n")
				sts, _ := NewClient(dir).ListStatus(ctx)
				return sts[0]
			},
			action: ActionDiscard,
		},
		{
			name: "AM stage",
			setup: func(t *testing.T, dir string) FileStatus {
				writeTestFile(t, dir, "base.txt", "b\n")
				runGitTest(t, dir, "add", ".")
				runGitTest(t, dir, "commit", "-m", "init")
				writeTestFile(t, dir, "n.txt", "v1\n")
				runGitTest(t, dir, "add", "n.txt")
				writeTestFile(t, dir, "n.txt", "v2\n")
				sts, _ := NewClient(dir).ListStatus(ctx)
				return sts[0]
			},
			action: ActionStage,
		},
		{
			name: "AM unstage",
			setup: func(t *testing.T, dir string) FileStatus {
				writeTestFile(t, dir, "base.txt", "b\n")
				runGitTest(t, dir, "add", ".")
				runGitTest(t, dir, "commit", "-m", "init")
				writeTestFile(t, dir, "n.txt", "v1\n")
				runGitTest(t, dir, "add", "n.txt")
				writeTestFile(t, dir, "n.txt", "v2\n")
				sts, _ := NewClient(dir).ListStatus(ctx)
				return sts[0]
			},
			action: ActionUnstage,
		},
		{
			name: "AM discard",
			setup: func(t *testing.T, dir string) FileStatus {
				writeTestFile(t, dir, "base.txt", "b\n")
				runGitTest(t, dir, "add", ".")
				runGitTest(t, dir, "commit", "-m", "init")
				writeTestFile(t, dir, "n.txt", "v1\n")
				runGitTest(t, dir, "add", "n.txt")
				writeTestFile(t, dir, "n.txt", "v2\n")
				sts, _ := NewClient(dir).ListStatus(ctx)
				return sts[0]
			},
			action: ActionDiscard,
		},
		{
			name: "A staged-only unstage",
			setup: func(t *testing.T, dir string) FileStatus {
				writeTestFile(t, dir, "base.txt", "b\n")
				runGitTest(t, dir, "add", ".")
				runGitTest(t, dir, "commit", "-m", "init")
				writeTestFile(t, dir, "n.txt", "v1\n")
				runGitTest(t, dir, "add", "n.txt")
				sts, _ := NewClient(dir).ListStatus(ctx)
				return sts[0]
			},
			action: ActionUnstage,
		},
		{
			name: "A staged-only discard",
			setup: func(t *testing.T, dir string) FileStatus {
				writeTestFile(t, dir, "base.txt", "b\n")
				runGitTest(t, dir, "add", ".")
				runGitTest(t, dir, "commit", "-m", "init")
				writeTestFile(t, dir, "n.txt", "v1\n")
				runGitTest(t, dir, "add", "n.txt")
				sts, _ := NewClient(dir).ListStatus(ctx)
				return sts[0]
			},
			action: ActionDiscard,
		},
		{
			name: "AD stage",
			setup: func(t *testing.T, dir string) FileStatus {
				writeTestFile(t, dir, "base.txt", "b\n")
				runGitTest(t, dir, "add", ".")
				runGitTest(t, dir, "commit", "-m", "init")
				writeTestFile(t, dir, "n.txt", "v1\n")
				runGitTest(t, dir, "add", "n.txt")
				_ = os.Remove(filepath.Join(dir, "n.txt"))
				sts, _ := NewClient(dir).ListStatus(ctx)
				return sts[0]
			},
			action: ActionStage,
		},
		{
			name: "AD unstage",
			setup: func(t *testing.T, dir string) FileStatus {
				writeTestFile(t, dir, "base.txt", "b\n")
				runGitTest(t, dir, "add", ".")
				runGitTest(t, dir, "commit", "-m", "init")
				writeTestFile(t, dir, "n.txt", "v1\n")
				runGitTest(t, dir, "add", "n.txt")
				_ = os.Remove(filepath.Join(dir, "n.txt"))
				sts, _ := NewClient(dir).ListStatus(ctx)
				return sts[0]
			},
			action: ActionUnstage,
		},
		{
			name: "AD discard",
			setup: func(t *testing.T, dir string) FileStatus {
				writeTestFile(t, dir, "base.txt", "b\n")
				runGitTest(t, dir, "add", ".")
				runGitTest(t, dir, "commit", "-m", "init")
				writeTestFile(t, dir, "n.txt", "v1\n")
				runGitTest(t, dir, "add", "n.txt")
				_ = os.Remove(filepath.Join(dir, "n.txt"))
				sts, _ := NewClient(dir).ListStatus(ctx)
				return sts[0]
			},
			action: ActionDiscard,
		},
		{
			name: "untracked stage",
			setup: func(t *testing.T, dir string) FileStatus {
				writeTestFile(t, dir, "base.txt", "b\n")
				runGitTest(t, dir, "add", ".")
				runGitTest(t, dir, "commit", "-m", "init")
				writeTestFile(t, dir, "u.txt", "new\n")
				sts, _ := NewClient(dir).ListStatus(ctx)
				return sts[0]
			},
			action: ActionStage,
		},
		{
			name: "untracked discard",
			setup: func(t *testing.T, dir string) FileStatus {
				writeTestFile(t, dir, "base.txt", "b\n")
				runGitTest(t, dir, "add", ".")
				runGitTest(t, dir, "commit", "-m", "init")
				writeTestFile(t, dir, "u.txt", "new\n")
				sts, _ := NewClient(dir).ListStatus(ctx)
				return sts[0]
			},
			action: ActionDiscard,
		},
		{
			name: "D staged-only unstage",
			setup: func(t *testing.T, dir string) FileStatus {
				writeTestFile(t, dir, "d.txt", "bye\n")
				runGitTest(t, dir, "add", ".")
				runGitTest(t, dir, "commit", "-m", "init")
				runGitTest(t, dir, "rm", "d.txt")
				sts, _ := NewClient(dir).ListStatus(ctx)
				return sts[0]
			},
			action: ActionUnstage,
		},
		{
			name: "D staged-only discard blocked",
			setup: func(t *testing.T, dir string) FileStatus {
				writeTestFile(t, dir, "d.txt", "bye\n")
				runGitTest(t, dir, "add", ".")
				runGitTest(t, dir, "commit", "-m", "init")
				runGitTest(t, dir, "rm", "d.txt")
				sts, _ := NewClient(dir).ListStatus(ctx)
				return sts[0]
			},
			action: ActionDiscard,
		},
		{
			name: "D unstaged stage",
			setup: func(t *testing.T, dir string) FileStatus {
				writeTestFile(t, dir, "d.txt", "bye\n")
				runGitTest(t, dir, "add", ".")
				runGitTest(t, dir, "commit", "-m", "init")
				_ = os.Remove(filepath.Join(dir, "d.txt"))
				sts, _ := NewClient(dir).ListStatus(ctx)
				return sts[0]
			},
			action: ActionStage,
		},
		{
			name: "D unstaged discard",
			setup: func(t *testing.T, dir string) FileStatus {
				writeTestFile(t, dir, "d.txt", "bye\n")
				runGitTest(t, dir, "add", ".")
				runGitTest(t, dir, "commit", "-m", "init")
				_ = os.Remove(filepath.Join(dir, "d.txt"))
				sts, _ := NewClient(dir).ListStatus(ctx)
				return sts[0]
			},
			action: ActionDiscard,
		},
		{
			name: "MD stage",
			setup: func(t *testing.T, dir string) FileStatus {
				writeTestFile(t, dir, "d.txt", "base\n")
				runGitTest(t, dir, "add", ".")
				runGitTest(t, dir, "commit", "-m", "init")
				writeTestFile(t, dir, "d.txt", "staged\n")
				runGitTest(t, dir, "add", "d.txt")
				_ = os.Remove(filepath.Join(dir, "d.txt"))
				sts, _ := NewClient(dir).ListStatus(ctx)
				return sts[0]
			},
			action: ActionStage,
		},
		{
			name: "MD unstage",
			setup: func(t *testing.T, dir string) FileStatus {
				writeTestFile(t, dir, "d.txt", "base\n")
				runGitTest(t, dir, "add", ".")
				runGitTest(t, dir, "commit", "-m", "init")
				writeTestFile(t, dir, "d.txt", "staged\n")
				runGitTest(t, dir, "add", "d.txt")
				_ = os.Remove(filepath.Join(dir, "d.txt"))
				sts, _ := NewClient(dir).ListStatus(ctx)
				return sts[0]
			},
			action: ActionUnstage,
		},
		{
			name: "MD discard",
			setup: func(t *testing.T, dir string) FileStatus {
				writeTestFile(t, dir, "d.txt", "base\n")
				runGitTest(t, dir, "add", ".")
				runGitTest(t, dir, "commit", "-m", "init")
				writeTestFile(t, dir, "d.txt", "staged\n")
				runGitTest(t, dir, "add", "d.txt")
				_ = os.Remove(filepath.Join(dir, "d.txt"))
				sts, _ := NewClient(dir).ListStatus(ctx)
				return sts[0]
			},
			action: ActionDiscard,
		},
		{
			name: "C copy unstage keeps source intact",
			setup: func(t *testing.T, dir string) FileStatus {
				writeTestFile(t, dir, "orig.txt", "copy content\n")
				runGitTest(t, dir, "add", ".")
				runGitTest(t, dir, "commit", "-m", "init")
				writeTestFile(t, dir, "copy.txt", "copy content\n")
				runGitTest(t, dir, "add", "copy.txt")
				return FileStatus{Path: "copy.txt", OldPath: "orig.txt", IndexStatus: 'C', WorkStatus: ' ', IsStaged: true}
			},
			action: ActionUnstage,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := initTestRepo(t)
			client := NewClient(dir)
			st := tc.setup(t, dir)

			preview := PreviewFileAction(st, tc.action)
			if preview.IndexText == "" || preview.WorkText == "" {
				t.Fatalf("expected non-empty index/work preview text: %+v", preview)
			}

			var err error
			switch tc.action {
			case ActionStage:
				err = client.StageFile(ctx, st.Path)
			case ActionUnstage:
				err = client.UnstageFileStatus(ctx, st)
			case ActionDiscard:
				err = client.DiscardFile(ctx, st)
			}

			if !preview.Allowed {
				if err == nil {
					t.Fatalf("preview marked action disallowed (%s) but git action succeeded", preview.Reason)
				}
				if tc.action == ActionDiscard && st.IsStagedOnlyTracked() && !errors.Is(err, ErrStagedOnlyDiscard) {
					t.Fatalf("expected ErrStagedOnlyDiscard, got %v", err)
				}
				return
			}

			if err != nil {
				t.Fatalf("action failed unexpectedly: %v (preview=%+v)", err, preview)
			}
			after, err := client.ListStatus(ctx)
			if err != nil {
				t.Fatalf("ListStatus after action: %v", err)
			}
			assertPredictionsMatchStatus(t, preview.Entries, after)
		})
	}
}
