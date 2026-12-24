package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func runGitTest(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func initTestRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	runGitTest(t, dir, "init", "-b", "main")
	runGitTest(t, dir, "config", "user.name", "Test User")
	runGitTest(t, dir, "config", "user.email", "test@example.com")
	return dir
}

func writeTestFile(t *testing.T, dir, relPath, content string) {
	t.Helper()
	full := filepath.Join(dir, relPath)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", full, err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", full, err)
	}
}

func TestCheckGitInstalled(t *testing.T) {
	if err := CheckGitInstalled(); err != nil {
		t.Fatalf("CheckGitInstalled failed: %v", err)
	}
}

func TestInspectRepo_NotARepo(t *testing.T) {
	dir := t.TempDir()
	client := NewClient(dir)
	state, err := client.InspectRepo(context.Background())
	if err != nil {
		t.Fatalf("InspectRepo error: %v", err)
	}
	if state.Kind != KindNotARepo {
		t.Errorf("Kind = %v, want %v", state.Kind, KindNotARepo)
	}
}

func TestInspectRepo_UnbornStageUnstageCommit(t *testing.T) {
	ctx := context.Background()
	dir := initTestRepo(t)
	client := NewClient(dir)

	state, err := client.InspectRepo(ctx)
	if err != nil {
		t.Fatalf("InspectRepo: %v", err)
	}
	if state.Kind != KindUnborn {
		t.Errorf("Kind = %v, want %v", state.Kind, KindUnborn)
	}
	if state.Branch != "main" {
		t.Errorf("Branch = %q, want main", state.Branch)
	}

	commits, err := client.ListCommits(ctx, "", 10)
	if err != nil {
		t.Fatalf("ListCommits on unborn: %v", err)
	}
	if len(commits) != 0 {
		t.Errorf("expected 0 commits on unborn, got %d", len(commits))
	}

	writeTestFile(t, dir, "hello.txt", "world\n")
	if err := client.StageFile(ctx, "hello.txt"); err != nil {
		t.Fatalf("StageFile: %v", err)
	}

	if err := client.UnstageFile(ctx, "hello.txt"); err != nil {
		t.Fatalf("UnstageFile on unborn: %v", err)
	}
	statuses, err := client.ListStatus(ctx)
	if err != nil || len(statuses) != 1 || !statuses[0].IsUntracked {
		t.Fatalf("expected untracked hello.txt after unstage, got %+v (err=%v)", statuses, err)
	}

	if err := client.StageFile(ctx, "hello.txt"); err != nil {
		t.Fatalf("StageFile: %v", err)
	}
	if err := client.Commit(ctx, "initial commit"); err != nil {
		t.Fatalf("Commit: %v", err)
	}

	state, err = client.InspectRepo(ctx)
	if err != nil {
		t.Fatalf("InspectRepo after commit: %v", err)
	}
	if state.Kind != KindNormal {
		t.Errorf("Kind = %v, want %v", state.Kind, KindNormal)
	}
	if state.HeadHash == "" || state.LastCommit != "initial commit" {
		t.Errorf("unexpected HeadHash=%q LastCommit=%q", state.HeadHash, state.LastCommit)
	}
	if state.ChangedCount != 0 {
		t.Errorf("ChangedCount = %d, want 0", state.ChangedCount)
	}
}

func TestInspectRepo_Subdir(t *testing.T) {
	ctx := context.Background()
	dir := initTestRepo(t)
	writeTestFile(t, dir, "sub/nested/file.txt", "v1\n")
	runGitTest(t, dir, "add", ".")
	runGitTest(t, dir, "commit", "-m", "init")

	writeTestFile(t, dir, "sub/nested/file.txt", "v2\n")
	subdir := filepath.Join(dir, "sub", "nested")
	client := NewClient(subdir)

	state, err := client.InspectRepo(ctx)
	if err != nil {
		t.Fatalf("InspectRepo from subdir: %v", err)
	}
	if state.RootDir != dir {
		t.Errorf("RootDir = %q, want %q", state.RootDir, dir)
	}
	if state.ChangedCount != 1 {
		t.Errorf("ChangedCount = %d, want 1", state.ChangedCount)
	}

	statuses, err := client.ListStatus(ctx)
	if err != nil || len(statuses) != 1 {
		t.Fatalf("ListStatus from subdir: %+v (err=%v)", statuses, err)
	}
	diff, err := client.DiffFile(ctx, statuses[0])
	if err != nil {
		t.Fatalf("DiffFile from subdir: %v", err)
	}
	if !strings.Contains(diff, "+v2") || !strings.Contains(diff, "-v1") {
		t.Errorf("unexpected diff:\n%s", diff)
	}
}

func TestInspectRepo_DetachedHEAD(t *testing.T) {
	ctx := context.Background()
	dir := initTestRepo(t)
	writeTestFile(t, dir, "a.txt", "1\n")
	runGitTest(t, dir, "add", ".")
	runGitTest(t, dir, "commit", "-m", "c1")
	writeTestFile(t, dir, "a.txt", "2\n")
	runGitTest(t, dir, "add", ".")
	runGitTest(t, dir, "commit", "-m", "c2")

	runGitTest(t, dir, "checkout", "HEAD~1")

	client := NewClient(dir)
	state, err := client.InspectRepo(ctx)
	if err != nil {
		t.Fatalf("InspectRepo detached: %v", err)
	}
	if state.Kind != KindDetached {
		t.Errorf("Kind = %v, want %v", state.Kind, KindDetached)
	}
	if state.HeadHash == "" || state.LastCommit != "c1" {
		t.Errorf("HeadHash=%q LastCommit=%q, want c1", state.HeadHash, state.LastCommit)
	}
}

func TestBranches_CreateSwitchDeleteAndCommits(t *testing.T) {
	ctx := context.Background()
	dir := initTestRepo(t)
	writeTestFile(t, dir, "base.txt", "base\n")
	runGitTest(t, dir, "add", ".")
	runGitTest(t, dir, "commit", "-m", "base commit")

	client := NewClient(dir)
	if err := client.CreateBranch(ctx, "feature/test"); err != nil {
		t.Fatalf("CreateBranch: %v", err)
	}
	writeTestFile(t, dir, "feat.txt", "feat\n")
	if err := client.StageFile(ctx, "feat.txt"); err != nil {
		t.Fatalf("StageFile: %v", err)
	}
	if err := client.Commit(ctx, "feat commit"); err != nil {
		t.Fatalf("Commit: %v", err)
	}

	branches, err := client.ListBranches(ctx, false)
	if err != nil {
		t.Fatalf("ListBranches: %v", err)
	}
	if len(branches) != 2 {
		t.Fatalf("got %d branches, want 2", len(branches))
	}

	commits, err := client.ListCommits(ctx, "feature/test", 10)
	if err != nil {
		t.Fatalf("ListCommits: %v", err)
	}
	if len(commits) != 2 || commits[0].Subject != "feat commit" {
		t.Errorf("unexpected commits: %+v", commits)
	}

	if err := client.SwitchBranch(ctx, "main"); err != nil {
		t.Fatalf("SwitchBranch: %v", err)
	}
	if err := client.DeleteBranch(ctx, "feature/test", false); err == nil {
		t.Error("expected non-force delete of unmerged branch to fail")
	}
	if err := client.DeleteBranch(ctx, "feature/test", true); err != nil {
		t.Fatalf("force DeleteBranch: %v", err)
	}
}

func TestMergeConflictAndResolution(t *testing.T) {
	ctx := context.Background()
	dir := initTestRepo(t)
	writeTestFile(t, dir, "conflict.txt", "line 1\n")
	runGitTest(t, dir, "add", ".")
	runGitTest(t, dir, "commit", "-m", "base")

	client := NewClient(dir)
	if err := client.CreateBranch(ctx, "theirs"); err != nil {
		t.Fatalf("CreateBranch: %v", err)
	}
	writeTestFile(t, dir, "conflict.txt", "from theirs\n")
	runGitTest(t, dir, "add", ".")
	runGitTest(t, dir, "commit", "-m", "theirs change")

	if err := client.SwitchBranch(ctx, "main"); err != nil {
		t.Fatalf("SwitchBranch main: %v", err)
	}
	writeTestFile(t, dir, "conflict.txt", "from ours\n")
	runGitTest(t, dir, "add", ".")
	runGitTest(t, dir, "commit", "-m", "ours change")

	res, err := client.MergeBranch(ctx, "theirs")
	if err != nil {
		t.Fatalf("MergeBranch returned unexpected error: %v", err)
	}
	if !res.Conflicted {
		t.Fatalf("expected Conflicted=true, got false (output=%q)", res.Output)
	}
	if len(res.Conflicts) != 1 || res.Conflicts[0] != "conflict.txt" {
		t.Fatalf("unexpected Conflicts: %v", res.Conflicts)
	}

	statuses, err := client.ListStatus(ctx)
	if err != nil || len(statuses) != 1 || !statuses[0].IsConflicted {
		t.Fatalf("expected conflicted status, got %+v (err=%v)", statuses, err)
	}

	diff, err := client.DiffFile(ctx, statuses[0])
	if err != nil {
		t.Fatalf("DiffFile on conflict: %v", err)
	}
	if !strings.Contains(diff, "<<<<<<<") || !strings.Contains(diff, ">>>>>>>") {
		t.Errorf("expected conflict markers in diff, got:\n%s", diff)
	}

	if err := client.ResolveConflict(ctx, "conflict.txt", SideTheirs); err != nil {
		t.Fatalf("ResolveConflict: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(dir, "conflict.txt"))
	if err != nil {
		t.Fatalf("read resolved file: %v", err)
	}
	if string(data) != "from theirs\n" {
		t.Errorf("resolved content = %q, want %q", string(data), "from theirs\n")
	}

	if err := client.Commit(ctx, "resolve conflict"); err != nil {
		t.Fatalf("Commit after resolution: %v", err)
	}

	state, err := client.InspectRepo(ctx)
	if err != nil {
		t.Fatalf("InspectRepo: %v", err)
	}
	if state.ConflictCount != 0 || state.ChangedCount != 0 {
		t.Errorf("expected clean repo after resolution, got %+v", state)
	}
}

func TestDiffFile_StagedUnstagedUntrackedUnicode(t *testing.T) {
	ctx := context.Background()
	dir := initTestRepo(t)
	writeTestFile(t, dir, "tracked file.txt", "one\n")
	runGitTest(t, dir, "add", ".")
	runGitTest(t, dir, "commit", "-m", "init")

	writeTestFile(t, dir, "tracked file.txt", "two\n")
	runGitTest(t, dir, "add", "tracked file.txt")
	writeTestFile(t, dir, "tracked file.txt", "three\n")

	writeTestFile(t, dir, "café/notas finais.txt", "olá mundo\n")

	client := NewClient(dir)
	statuses, err := client.ListStatus(ctx)
	if err != nil {
		t.Fatalf("ListStatus: %v", err)
	}
	if len(statuses) != 2 {
		t.Fatalf("got %d statuses, want 2: %+v", len(statuses), statuses)
	}

	for _, st := range statuses {
		diff, err := client.DiffFile(ctx, st)
		if err != nil {
			t.Fatalf("DiffFile(%s): %v", st.Path, err)
		}
		if st.IsUntracked {
			if !strings.Contains(diff, "+olá mundo") {
				t.Errorf("untracked diff missing content:\n%s", diff)
			}
		} else {
			if !strings.Contains(diff, "=== Staged ===") || !strings.Contains(diff, "=== Unstaged ===") {
				t.Errorf("MM diff missing staged/unstaged sections:\n%s", diff)
			}
		}
	}
}

func TestStashPushAndPop(t *testing.T) {
	ctx := context.Background()
	dir := initTestRepo(t)
	writeTestFile(t, dir, "f.txt", "v1\n")
	runGitTest(t, dir, "add", ".")
	runGitTest(t, dir, "commit", "-m", "init")

	writeTestFile(t, dir, "f.txt", "v2\n")
	writeTestFile(t, dir, "untracked.txt", "temp\n")

	client := NewClient(dir)
	if err := client.StashPush(ctx, "wip"); err != nil {
		t.Fatalf("StashPush: %v", err)
	}
	state, err := client.InspectRepo(ctx)
	if err != nil || state.ChangedCount != 0 {
		t.Fatalf("expected clean repo after stash, got %+v (err=%v)", state, err)
	}

	if err := client.StashPop(ctx); err != nil {
		t.Fatalf("StashPop: %v", err)
	}
	state, err = client.InspectRepo(ctx)
	if err != nil || state.ChangedCount != 2 {
		t.Fatalf("expected 2 changed files after stash pop, got %+v (err=%v)", state, err)
	}
}

func TestDiscardFile(t *testing.T) {
	ctx := context.Background()
	dir := initTestRepo(t)
	writeTestFile(t, dir, "a.txt", "original\n")
	runGitTest(t, dir, "add", ".")
	runGitTest(t, dir, "commit", "-m", "init")

	writeTestFile(t, dir, "a.txt", "modified\n")
	writeTestFile(t, dir, "new.txt", "untracked\n")

	client := NewClient(dir)
	statuses, err := client.ListStatus(ctx)
	if err != nil {
		t.Fatalf("ListStatus: %v", err)
	}
	for _, st := range statuses {
		if err := client.DiscardFile(ctx, st); err != nil {
			t.Fatalf("DiscardFile(%s): %v", st.Path, err)
		}
	}

	state, err := client.InspectRepo(ctx)
	if err != nil || state.ChangedCount != 0 {
		t.Fatalf("expected 0 changes after discard, got %+v (err=%v)", state, err)
	}
}

func TestFetchAndPull_LocalBareRemote(t *testing.T) {
	ctx := context.Background()
	bare := t.TempDir()
	runGitTest(t, bare, "init", "--bare", "-b", "main")

	repoA := initTestRepo(t)
	runGitTest(t, repoA, "remote", "add", "origin", bare)
	writeTestFile(t, repoA, "readme.txt", "v1\n")
	runGitTest(t, repoA, "add", ".")
	runGitTest(t, repoA, "commit", "-m", "c1")
	runGitTest(t, repoA, "push", "-u", "origin", "main")

	repoBParent := t.TempDir()
	repoB := filepath.Join(repoBParent, "clone")
	cmd := exec.Command("git", "clone", bare, repoB)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("clone failed: %v\n%s", err, string(out))
	}
	runGitTest(t, repoB, "config", "user.name", "User B")
	runGitTest(t, repoB, "config", "user.email", "b@example.com")

	writeTestFile(t, repoA, "readme.txt", "v2\n")
	runGitTest(t, repoA, "add", ".")
	runGitTest(t, repoA, "commit", "-m", "c2")
	runGitTest(t, repoA, "push")

	clientB := NewClient(repoB)
	if err := clientB.Fetch(ctx); err != nil {
		t.Fatalf("Fetch: %v", err)
	}

	state, err := clientB.InspectRepo(ctx)
	if err != nil {
		t.Fatalf("InspectRepo: %v", err)
	}
	if state.Behind != 1 {
		t.Errorf("Behind = %d, want 1", state.Behind)
	}

	branches, err := clientB.ListBranches(ctx, true)
	if err != nil {
		t.Fatalf("ListBranches(includeRemote=true): %v", err)
	}
	hasRemote := false
	for _, b := range branches {
		if b.IsRemote && b.Name == "origin/main" {
			hasRemote = true
		}
	}
	if !hasRemote {
		t.Errorf("expected origin/main in remote branches: %+v", branches)
	}

	if err := clientB.Pull(ctx); err != nil {
		t.Fatalf("Pull: %v", err)
	}
	state, err = clientB.InspectRepo(ctx)
	if err != nil {
		t.Fatalf("InspectRepo after pull: %v", err)
	}
	if state.Behind != 0 || state.LastCommit != "c2" {
		t.Errorf("unexpected state after pull: %+v", state)
	}
	if state.Upstream != "origin/main" {
		t.Errorf("Upstream = %q, want origin/main", state.Upstream)
	}
}

func TestPush_WithAndWithoutUpstream_AndLastCommand(t *testing.T) {
	ctx := context.Background()
	bare := t.TempDir()
	runGitTest(t, bare, "init", "--bare", "-b", "main")

	repo := initTestRepo(t)
	runGitTest(t, repo, "remote", "add", "origin", bare)
	writeTestFile(t, repo, "a.txt", "v1\n")
	runGitTest(t, repo, "add", ".")
	runGitTest(t, repo, "commit", "-m", "c1")

	client := NewClient(repo)
	if _, err := client.InspectRepo(ctx); err != nil {
		t.Fatalf("InspectRepo: %v", err)
	}
	if got := client.LastCommand(); got != "git status --porcelain=v1 --branch" {
		t.Errorf("initial LastCommand = %q", got)
	}

	// First push without upstream -> should push -u origin main
	msg, err := client.Push(ctx)
	if err != nil {
		t.Fatalf("Push without upstream: %v", err)
	}
	if !strings.Contains(msg, "origin/main") {
		t.Errorf("expected upstream message, got %q", msg)
	}
	if got := client.LastCommand(); got != "git push -u origin main" {
		t.Errorf("LastCommand after first push = %q", got)
	}

	// Second commit + push with upstream already configured
	writeTestFile(t, repo, "a.txt", "v2\n")
	if err := client.StageFile(ctx, "a.txt"); err != nil {
		t.Fatalf("StageFile: %v", err)
	}
	if got := client.LastCommand(); got != "git --literal-pathspecs add -- a.txt" {
		t.Errorf("LastCommand after stage = %q", got)
	}
	if err := client.Commit(ctx, "second commit"); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if got := client.LastCommand(); got != `git commit -m "second commit"` {
		t.Errorf("LastCommand after commit = %q", got)
	}

	state, err := client.InspectRepo(ctx)
	if err != nil {
		t.Fatalf("InspectRepo: %v", err)
	}
	if state.Ahead != 1 || state.Upstream != "origin/main" {
		t.Errorf("expected Ahead=1 Upstream=origin/main, got %+v", state)
	}

	msg, err = client.Push(ctx)
	if err != nil {
		t.Fatalf("Push with upstream: %v", err)
	}
	if msg != "Push concluído" {
		t.Errorf("unexpected push message: %q", msg)
	}
	if got := client.LastCommand(); got != "git push" {
		t.Errorf("LastCommand after push = %q", got)
	}
}

func TestShowCommit_RevertAndCherryPick(t *testing.T) {
	ctx := context.Background()
	dir := initTestRepo(t)
	writeTestFile(t, dir, "app.txt", "line1\n")
	runGitTest(t, dir, "add", ".")
	runGitTest(t, dir, "commit", "-m", "initial")

	client := NewClient(dir)
	if err := client.CreateBranch(ctx, "feat"); err != nil {
		t.Fatalf("CreateBranch: %v", err)
	}
	writeTestFile(t, dir, "feat.txt", "hello feat\n")
	if err := client.StageFile(ctx, "feat.txt"); err != nil {
		t.Fatalf("StageFile: %v", err)
	}
	if err := client.Commit(ctx, "add feat"); err != nil {
		t.Fatalf("Commit: %v", err)
	}

	featCommits, err := client.ListCommits(ctx, "feat", 5)
	if err != nil || len(featCommits) == 0 {
		t.Fatalf("ListCommits feat: %v", err)
	}
	featHash := featCommits[0].Hash

	diff, err := client.ShowCommit(ctx, featHash)
	if err != nil {
		t.Fatalf("ShowCommit: %v", err)
	}
	if !strings.Contains(diff, "add feat") || !strings.Contains(diff, "+hello feat") {
		t.Errorf("unexpected ShowCommit output:\n%s", diff)
	}
	if strings.Contains(diff, "test@example.com") || strings.Contains(diff, "<test@example.com>") {
		t.Errorf("ShowCommit output should not contain author email:\n%s", diff)
	}

	if err := client.SwitchBranch(ctx, "main"); err != nil {
		t.Fatalf("SwitchBranch main: %v", err)
	}
	if err := client.CherryPick(ctx, featHash); err != nil {
		t.Fatalf("CherryPick: %v", err)
	}
	if got := client.LastCommand(); got != "git cherry-pick "+featHash {
		t.Errorf("LastCommand after cherry-pick = %q", got)
	}

	mainCommits, err := client.ListCommits(ctx, "main", 5)
	if err != nil || len(mainCommits) < 2 || mainCommits[0].Subject != "add feat" {
		t.Fatalf("expected cherry-picked commit on main, got %+v (err=%v)", mainCommits, err)
	}

	if err := client.RevertCommit(ctx, mainCommits[0].Hash); err != nil {
		t.Fatalf("RevertCommit: %v", err)
	}
	if got := client.LastCommand(); got != "git revert --no-edit "+mainCommits[0].Hash {
		t.Errorf("LastCommand after revert = %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "feat.txt")); !os.IsNotExist(err) {
		t.Errorf("expected feat.txt to be removed after revert")
	}
}

func TestStashListShowApplyPopDrop(t *testing.T) {
	ctx := context.Background()
	dir := initTestRepo(t)
	writeTestFile(t, dir, "a.txt", "base\n")
	runGitTest(t, dir, "add", ".")
	runGitTest(t, dir, "commit", "-m", "init")

	client := NewClient(dir)

	writeTestFile(t, dir, "a.txt", "first change\n")
	if err := client.StashPush(ctx, "stash one"); err != nil {
		t.Fatalf("StashPush 1: %v", err)
	}
	writeTestFile(t, dir, "a.txt", "second change\n")
	if err := client.StashPush(ctx, "stash two"); err != nil {
		t.Fatalf("StashPush 2: %v", err)
	}

	stashes, err := client.ListStashes(ctx)
	if err != nil {
		t.Fatalf("ListStashes: %v", err)
	}
	if len(stashes) != 2 {
		t.Fatalf("got %d stashes, want 2: %+v", len(stashes), stashes)
	}
	if !strings.Contains(stashes[0].Message, "stash two") || !strings.Contains(stashes[1].Message, "stash one") {
		t.Errorf("unexpected stash messages: %+v", stashes)
	}

	diff, err := client.ShowStash(ctx, "stash@{1}")
	if err != nil {
		t.Fatalf("ShowStash: %v", err)
	}
	if !strings.Contains(diff, "+first change") {
		t.Errorf("ShowStash missing expected diff:\n%s", diff)
	}

	if err := client.StashApply(ctx, "stash@{1}"); err != nil {
		t.Fatalf("StashApply: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "a.txt"))
	if err != nil || string(data) != "first change\n" {
		t.Fatalf("expected first change after StashApply, got %q (err=%v)", string(data), err)
	}

	// Clean working tree before dropping & popping
	runGitTest(t, dir, "checkout", "--", "a.txt")

	if err := client.StashDrop(ctx, "stash@{1}"); err != nil {
		t.Fatalf("StashDrop: %v", err)
	}
	stashes, err = client.ListStashes(ctx)
	if err != nil || len(stashes) != 1 {
		t.Fatalf("expected 1 stash after drop, got %+v (err=%v)", stashes, err)
	}

	if err := client.StashPopRef(ctx, "stash@{0}"); err != nil {
		t.Fatalf("StashPopRef: %v", err)
	}
	stashes, err = client.ListStashes(ctx)
	if err != nil || len(stashes) != 0 {
		t.Fatalf("expected 0 stashes after pop, got %+v (err=%v)", stashes, err)
	}
	data, _ = os.ReadFile(filepath.Join(dir, "a.txt"))
	if string(data) != "second change\n" {
		t.Errorf("expected second change after pop, got %q", string(data))
	}
}

func TestApplyAndDiscardHunk(t *testing.T) {
	ctx := context.Background()
	dir := initTestRepo(t)

	var origLines []string
	for i := 1; i <= 25; i++ {
		origLines = append(origLines, "line")
	}
	origLines[1] = "alpha"
	origLines[23] = "omega"
	writeTestFile(t, dir, "multi.txt", strings.Join(origLines, "\n")+"\n")
	runGitTest(t, dir, "add", ".")
	runGitTest(t, dir, "commit", "-m", "init")

	modLines := append([]string(nil), origLines...)
	modLines[1] = "ALPHA_MOD"
	modLines[23] = "OMEGA_MOD"
	writeTestFile(t, dir, "multi.txt", strings.Join(modLines, "\n")+"\n")

	client := NewClient(dir)
	rawDiff := runGitTest(t, dir, "diff", "--", "multi.txt")

	// Extract headers + individual hunks
	hunk1Idx := strings.Index(rawDiff, "@@")
	hunk2Idx := strings.LastIndex(rawDiff, "@@ -")
	if hunk1Idx < 0 || hunk2Idx <= hunk1Idx {
		t.Fatalf("expected 2 hunks in diff:\n%s", rawDiff)
	}
	headers := rawDiff[:hunk1Idx]
	hunk1Patch := headers + rawDiff[hunk1Idx:hunk2Idx]
	hunk2Patch := headers + rawDiff[hunk2Idx:] + "\n"

	if err := client.ApplyHunkCached(ctx, hunk1Patch, false); err != nil {
		t.Fatalf("ApplyHunkCached stage hunk1: %v", err)
	}

	stagedDiff, err := client.DiffStaged(ctx)
	if err != nil {
		t.Fatalf("DiffStaged: %v", err)
	}
	if !strings.Contains(stagedDiff, "+ALPHA_MOD") || strings.Contains(stagedDiff, "+OMEGA_MOD") {
		t.Errorf("expected only hunk1 staged, got:\n%s", stagedDiff)
	}

	// Discard unstaged hunk2 while keeping staged hunk1
	if err := client.DiscardHunk(ctx, hunk2Patch, false); err != nil {
		t.Fatalf("DiscardHunk hunk2: %v", err)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "multi.txt"))
	if !strings.Contains(string(data), "ALPHA_MOD") || strings.Contains(string(data), "OMEGA_MOD") {
		t.Errorf("expected ALPHA_MOD preserved and OMEGA_MOD discarded, got:\n%s", string(data))
	}

	// Unstage hunk1
	if err := client.ApplyHunkCached(ctx, hunk1Patch, true); err != nil {
		t.Fatalf("ApplyHunkCached reverse hunk1: %v", err)
	}
	stagedDiff, _ = client.DiffStaged(ctx)
	if strings.TrimSpace(stagedDiff) != "" {
		t.Errorf("expected empty staged diff after unstage hunk1, got:\n%s", stagedDiff)
	}
}

func TestCommitFilesDiffAndPagination(t *testing.T) {
	ctx := context.Background()
	dir := initTestRepo(t)

	for i := 1; i <= 5; i++ {
		writeTestFile(t, dir, "a.txt", strings.Repeat("a", i)+"\n")
		writeTestFile(t, dir, "b.txt", strings.Repeat("b", i)+"\n")
		runGitTest(t, dir, "add", ".")
		runGitTest(t, dir, "commit", "-m", "commit "+string(rune('0'+i)))
	}
	runGitTest(t, dir, "tag", "v1.0.0")

	client := NewClient(dir)
	page1, err := client.ListCommitsPage(ctx, "", 2, 0)
	if err != nil || len(page1) != 2 {
		t.Fatalf("page1 got %d (err=%v)", len(page1), err)
	}
	if !strings.Contains(page1[0].Decorations, "v1.0.0") {
		t.Errorf("expected tag decoration on HEAD commit, got %q", page1[0].Decorations)
	}

	page2, err := client.ListCommitsPage(ctx, "", 2, 2)
	if err != nil || len(page2) != 2 {
		t.Fatalf("page2 got %d (err=%v)", len(page2), err)
	}
	if page1[0].Hash == page2[0].Hash || page2[0].Subject != "commit 3" {
		t.Errorf("unexpected page2: %+v", page2)
	}

	files, err := client.ListCommitFiles(ctx, page1[0].Hash)
	if err != nil || len(files) != 2 {
		t.Fatalf("ListCommitFiles got %+v (err=%v)", files, err)
	}

	fileDiff, err := client.DiffCommitFile(ctx, page1[0].Hash, "a.txt")
	if err != nil {
		t.Fatalf("DiffCommitFile: %v", err)
	}
	if !strings.Contains(fileDiff, "a.txt") || strings.Contains(fileDiff, "b.txt") {
		t.Errorf("expected diff scoped to a.txt only, got:\n%s", fileDiff)
	}
}

func TestActiveOp_MergeRebaseContinueAbort(t *testing.T) {
	ctx := context.Background()
	dir := initTestRepo(t)
	writeTestFile(t, dir, "f.txt", "base\n")
	runGitTest(t, dir, "add", ".")
	runGitTest(t, dir, "commit", "-m", "base")

	client := NewClient(dir)
	if err := client.CreateBranch(ctx, "topic"); err != nil {
		t.Fatalf("CreateBranch: %v", err)
	}
	writeTestFile(t, dir, "f.txt", "topic\n")
	runGitTest(t, dir, "add", ".")
	runGitTest(t, dir, "commit", "-m", "topic change")

	if err := client.SwitchBranch(ctx, "main"); err != nil {
		t.Fatalf("SwitchBranch: %v", err)
	}
	writeTestFile(t, dir, "f.txt", "main\n")
	runGitTest(t, dir, "add", ".")
	runGitTest(t, dir, "commit", "-m", "main change")

	// Merge conflict -> OpMerge -> Abort
	res, err := client.MergeBranch(ctx, "topic")
	if err != nil || !res.Conflicted {
		t.Fatalf("expected conflicted merge, got res=%+v err=%v", res, err)
	}
	state, err := client.InspectRepo(ctx)
	if err != nil || state.ActiveOp != OpMerge {
		t.Fatalf("expected ActiveOp=OpMerge, got %v (err=%v)", state.ActiveOp, err)
	}
	if err := client.AbortActiveOp(ctx, OpMerge); err != nil {
		t.Fatalf("AbortActiveOp merge: %v", err)
	}
	state, _ = client.InspectRepo(ctx)
	if state.ActiveOp != OpNone {
		t.Fatalf("expected OpNone after abort, got %v", state.ActiveOp)
	}

	// Merge conflict -> Resolve -> Continue
	res, err = client.MergeBranch(ctx, "topic")
	if err != nil || !res.Conflicted {
		t.Fatalf("expected conflicted merge 2, got res=%+v err=%v", res, err)
	}
	if err := client.ResolveConflict(ctx, "f.txt", SideTheirs); err != nil {
		t.Fatalf("ResolveConflict: %v", err)
	}
	if err := client.ContinueActiveOp(ctx, OpMerge); err != nil {
		t.Fatalf("ContinueActiveOp merge: %v", err)
	}
	state, _ = client.InspectRepo(ctx)
	if state.ActiveOp != OpNone || state.ChangedCount != 0 {
		t.Fatalf("expected clean OpNone after continue, got %+v", state)
	}

	// Rebase conflict on topic -> OpRebase -> Abort
	if err := client.SwitchBranch(ctx, "topic"); err != nil {
		t.Fatalf("SwitchBranch topic: %v", err)
	}
	writeTestFile(t, dir, "f.txt", "topic2\n")
	runGitTest(t, dir, "add", ".")
	runGitTest(t, dir, "commit", "-m", "topic2")

	// Switch back to create divergence with main
	runGitTest(t, dir, "checkout", "main")
	writeTestFile(t, dir, "f.txt", "main2\n")
	runGitTest(t, dir, "add", ".")
	runGitTest(t, dir, "commit", "-m", "main2")
	runGitTest(t, dir, "checkout", "topic")

	rebaseRes, err := client.RebaseBranch(ctx, "main")
	if err != nil || !rebaseRes.Conflicted {
		t.Fatalf("expected rebase conflict, got res=%+v err=%v", rebaseRes, err)
	}
	state, _ = client.InspectRepo(ctx)
	if state.ActiveOp != OpRebase {
		t.Fatalf("expected ActiveOp=OpRebase, got %v", state.ActiveOp)
	}
	if err := client.AbortActiveOp(ctx, OpRebase); err != nil {
		t.Fatalf("AbortActiveOp rebase: %v", err)
	}
	state, _ = client.InspectRepo(ctx)
	if state.ActiveOp != OpNone {
		t.Fatalf("expected OpNone after rebase abort, got %v", state.ActiveOp)
	}
}

func TestBranches_RemoteTrackRenameAndRebase(t *testing.T) {
	ctx := context.Background()
	bare := t.TempDir()
	runGitTest(t, bare, "init", "--bare", "-b", "main")

	repoA := initTestRepo(t)
	runGitTest(t, repoA, "remote", "add", "origin", bare)
	writeTestFile(t, repoA, "a.txt", "base\n")
	runGitTest(t, repoA, "add", ".")
	runGitTest(t, repoA, "commit", "-m", "base")
	runGitTest(t, repoA, "push", "-u", "origin", "main")

	runGitTest(t, repoA, "checkout", "-b", "remote-feat")
	writeTestFile(t, repoA, "r.txt", "remote\n")
	runGitTest(t, repoA, "add", ".")
	runGitTest(t, repoA, "commit", "-m", "remote feat")
	runGitTest(t, repoA, "push", "-u", "origin", "remote-feat")

	repoBParent := t.TempDir()
	repoB := filepath.Join(repoBParent, "clone")
	cmd := exec.Command("git", "clone", bare, repoB)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("clone failed: %v\n%s", err, string(out))
	}
	runGitTest(t, repoB, "config", "user.name", "User B")
	runGitTest(t, repoB, "config", "user.email", "b@example.com")

	clientB := NewClient(repoB)
	if err := clientB.SwitchBranch(ctx, "origin/remote-feat"); err != nil {
		t.Fatalf("SwitchBranch remote-feat: %v", err)
	}
	state, err := clientB.InspectRepo(ctx)
	if err != nil {
		t.Fatalf("InspectRepo: %v", err)
	}
	if state.Branch != "remote-feat" || state.Upstream != "origin/remote-feat" {
		t.Errorf("expected tracked local branch remote-feat -> origin/remote-feat, got %+v", state)
	}

	if err := clientB.RenameBranch(ctx, "remote-feat", "local-renamed"); err != nil {
		t.Fatalf("RenameBranch: %v", err)
	}
	state, _ = clientB.InspectRepo(ctx)
	if state.Branch != "local-renamed" {
		t.Errorf("expected renamed branch local-renamed, got %q", state.Branch)
	}

	// Clean rebase on main
	runGitTest(t, repoB, "checkout", "main")
	writeTestFile(t, repoB, "m.txt", "main new\n")
	runGitTest(t, repoB, "add", ".")
	runGitTest(t, repoB, "commit", "-m", "main new")
	runGitTest(t, repoB, "checkout", "local-renamed")

	rebaseRes, err := clientB.RebaseBranch(ctx, "main")
	if err != nil || rebaseRes.Conflicted {
		t.Fatalf("expected clean rebase, got res=%+v err=%v", rebaseRes, err)
	}
	if _, err := os.Stat(filepath.Join(repoB, "m.txt")); err != nil {
		t.Errorf("expected m.txt after rebase: %v", err)
	}
}

func TestDiffFileWithContext_FullFile(t *testing.T) {
	ctx := context.Background()
	dir := initTestRepo(t)

	var lines []string
	for i := 1; i <= 30; i++ {
		lines = append(lines, fmt.Sprintf("line %d", i))
	}
	writeTestFile(t, dir, "long.txt", strings.Join(lines, "\n")+"\n")
	runGitTest(t, dir, "add", ".")
	runGitTest(t, dir, "commit", "-m", "init long")

	lines[14] = "line 15 edited"
	writeTestFile(t, dir, "long.txt", strings.Join(lines, "\n")+"\n")

	client := NewClient(dir)
	statuses, err := client.ListStatus(ctx)
	if err != nil || len(statuses) != 1 {
		t.Fatalf("ListStatus: %+v (err=%v)", statuses, err)
	}

	focused, err := client.DiffFileWithContext(ctx, statuses[0], false)
	if err != nil {
		t.Fatalf("DiffFileWithContext focused: %v", err)
	}
	if strings.Contains(focused, " line 1\n") || strings.Contains(focused, " line 30\n") {
		t.Fatalf("expected focused diff to omit distant context lines:\n%s", focused)
	}

	full, err := client.DiffFileWithContext(ctx, statuses[0], true)
	if err != nil {
		t.Fatalf("DiffFileWithContext full: %v", err)
	}
	for _, want := range []string{" line 1\n", "-line 15\n", "+line 15 edited\n", " line 30\n"} {
		if !strings.Contains(full, want) {
			t.Errorf("full diff missing %q:\n%s", want, full)
		}
	}
}

func TestDiffFileWithContext_FullFileStagedAndUnstaged(t *testing.T) {
	ctx := context.Background()
	dir := initTestRepo(t)

	var lines []string
	for i := 1; i <= 30; i++ {
		lines = append(lines, fmt.Sprintf("line %d", i))
	}
	writeTestFile(t, dir, "both.txt", strings.Join(lines, "\n")+"\n")
	runGitTest(t, dir, "add", ".")
	runGitTest(t, dir, "commit", "-m", "init both")

	lines[4] = "line 5 staged"
	writeTestFile(t, dir, "both.txt", strings.Join(lines, "\n")+"\n")
	runGitTest(t, dir, "add", "both.txt")

	lines[24] = "line 25 unstaged"
	writeTestFile(t, dir, "both.txt", strings.Join(lines, "\n")+"\n")

	client := NewClient(dir)
	statuses, err := client.ListStatus(ctx)
	if err != nil || len(statuses) != 1 {
		t.Fatalf("ListStatus: %+v (err=%v)", statuses, err)
	}

	full, err := client.DiffFileWithContext(ctx, statuses[0], true)
	if err != nil {
		t.Fatalf("DiffFileWithContext full: %v", err)
	}
	if strings.Contains(full, "=== Staged ===") || strings.Contains(full, "=== Unstaged ===") {
		t.Fatalf("expected single unified full-file diff vs HEAD without section duplication:\n%s", full)
	}
	for _, want := range []string{" line 1\n", "+line 5 staged\n", "+line 25 unstaged\n", " line 30\n"} {
		if !strings.Contains(full, want) {
			t.Errorf("full diff missing %q:\n%s", want, full)
		}
	}
}

func TestSaveResolvedConflict_WritesAndStages(t *testing.T) {
	ctx := context.Background()
	dir := initTestRepo(t)
	writeTestFile(t, dir, "app.txt", "top\nconflict\nbottom\n")
	runGitTest(t, dir, "add", ".")
	runGitTest(t, dir, "commit", "-m", "base")

	client := NewClient(dir)
	if err := client.CreateBranch(ctx, "feat"); err != nil {
		t.Fatalf("CreateBranch: %v", err)
	}
	writeTestFile(t, dir, "app.txt", "top\nfrom feat\nbottom\n")
	runGitTest(t, dir, "add", ".")
	runGitTest(t, dir, "commit", "-m", "feat")

	if err := client.SwitchBranch(ctx, "main"); err != nil {
		t.Fatalf("SwitchBranch: %v", err)
	}
	writeTestFile(t, dir, "app.txt", "top\nfrom main\nbottom\n")
	runGitTest(t, dir, "add", ".")
	runGitTest(t, dir, "commit", "-m", "main")

	res, err := client.MergeBranch(ctx, "feat")
	if err != nil || !res.Conflicted {
		t.Fatalf("expected conflict, got res=%+v err=%v", res, err)
	}

	snap, err := client.ReadConflictSnapshot(ctx, "app.txt")
	if err != nil || snap.IsBinary {
		t.Fatalf("ReadConflictSnapshot: isBin=%v err=%v", snap.IsBinary, err)
	}
	cf := ParseConflictFile("app.txt", snap.Content)
	if len(cf.Blocks) != 1 {
		t.Fatalf("got %d blocks, want 1", len(cf.Blocks))
	}
	cf.ResolveBlock(0, ChoiceBoth)
	resolved, err := cf.BuildResolvedContent()
	if err != nil {
		t.Fatalf("BuildResolvedContent: %v", err)
	}
	if err := client.SaveResolvedConflict(ctx, "app.txt", snap.Version, resolved); err != nil {
		t.Fatalf("SaveResolvedConflict: %v", err)
	}

	disk, err := os.ReadFile(filepath.Join(dir, "app.txt"))
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if strings.Contains(string(disk), "<<<<<<<") || string(disk) != "top\nfrom main\nfrom feat\nbottom\n" {
		t.Fatalf("unexpected file on disk: %q", string(disk))
	}

	statuses, err := client.ListStatus(ctx)
	if err != nil || len(statuses) != 1 {
		t.Fatalf("ListStatus: %+v (err=%v)", statuses, err)
	}
	if statuses[0].IsConflicted || !statuses[0].IsStaged {
		t.Fatalf("expected staged non-conflicted file, got %+v", statuses[0])
	}
}

func TestAddToGitignore(t *testing.T) {
	dir := initTestRepo(t)
	client := NewClient(dir)
	ctx := context.Background()

	added, err := client.AddToGitignore(ctx, "debug.log")
	if err != nil || !added {
		t.Fatalf("expected added=true, err=nil; got added=%v, err=%v", added, err)
	}

	added, err = client.AddToGitignore(ctx, "debug.log")
	if err != nil || added {
		t.Fatalf("expected added=false, err=nil for duplicate; got added=%v, err=%v", added, err)
	}

	gitignorePath := filepath.Join(dir, ".gitignore")
	if err := os.WriteFile(gitignorePath, []byte("*.tmp"), 0o644); err != nil {
		t.Fatal(err)
	}
	added, err = client.AddToGitignore(ctx, "build/out.bin")
	if err != nil || !added {
		t.Fatalf("expected added=true, err=nil; got added=%v, err=%v", added, err)
	}
	data, err := os.ReadFile(gitignorePath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "*.tmp\n/build/out.bin\n" {
		t.Fatalf("unexpected .gitignore content: %q", string(data))
	}

	if _, err := client.AddToGitignore(ctx, "   "); err == nil {
		t.Fatal("expected error for empty path")
	}
}

func TestStashEntry_RejectsChangedStashList(t *testing.T) {
	ctx := context.Background()
	dir := initTestRepo(t)
	writeTestFile(t, dir, "a.txt", "base\n")
	runGitTest(t, dir, "add", ".")
	runGitTest(t, dir, "commit", "-m", "init")

	client := NewClient(dir)
	writeTestFile(t, dir, "a.txt", "first stash\n")
	if err := client.StashPush(ctx, "first"); err != nil {
		t.Fatalf("StashPush first: %v", err)
	}

	stashes, err := client.ListStashes(ctx)
	if err != nil || len(stashes) != 1 {
		t.Fatalf("ListStashes: %+v err=%v", stashes, err)
	}
	selected := stashes[0]
	if selected.Hash == "" {
		t.Fatalf("expected non-empty Hash in StashEntry: %+v", selected)
	}

	// Simulate another tool pushing a new stash between selection and confirmation.
	writeTestFile(t, dir, "a.txt", "external stash\n")
	runGitTest(t, dir, "stash", "push", "-u", "-m", "external")

	if err := client.StashDropEntry(ctx, selected); !errors.Is(err, ErrStashChanged) {
		t.Fatalf("StashDropEntry expected ErrStashChanged, got %v", err)
	}
	if err := client.StashApplyEntry(ctx, selected); !errors.Is(err, ErrStashChanged) {
		t.Fatalf("StashApplyEntry expected ErrStashChanged, got %v", err)
	}
	if err := client.StashPopEntry(ctx, selected); !errors.Is(err, ErrStashChanged) {
		t.Fatalf("StashPopEntry expected ErrStashChanged, got %v", err)
	}

	after, err := client.ListStashes(ctx)
	if err != nil || len(after) != 2 {
		t.Fatalf("expected both stashes intact, got %+v err=%v", after, err)
	}
	if after[1].Hash != selected.Hash || !strings.Contains(after[0].Message, "external") {
		t.Fatalf("unexpected stashes after rejected drop: %+v", after)
	}
}

func TestShowStash_IncludesUntrackedAndListStashesFlags(t *testing.T) {
	ctx := context.Background()
	dir := initTestRepo(t)
	writeTestFile(t, dir, "tracked.txt", "base\n")
	runGitTest(t, dir, "add", ".")
	runGitTest(t, dir, "commit", "-m", "init")

	client := NewClient(dir)

	// Stash 1: only tracked modification (should NOT report untracked).
	writeTestFile(t, dir, "tracked.txt", "changed\n")
	if err := client.StashPush(ctx, "tracked only"); err != nil {
		t.Fatalf("StashPush tracked: %v", err)
	}

	// Stash 2: only untracked new file.
	writeTestFile(t, dir, "novo.txt", "conteudo novo\n")
	if err := client.StashPush(ctx, "untracked only"); err != nil {
		t.Fatalf("StashPush untracked: %v", err)
	}

	stashes, err := client.ListStashes(ctx)
	if err != nil || len(stashes) != 2 {
		t.Fatalf("ListStashes: %+v err=%v", stashes, err)
	}
	if !stashes[0].HasUntracked || stashes[0].UntrackedCount != 1 {
		t.Fatalf("expected stash@{0} HasUntracked=true count=1, got %+v", stashes[0])
	}
	if stashes[1].HasUntracked || stashes[1].UntrackedCount != 0 {
		t.Fatalf("expected stash@{1} HasUntracked=false count=0, got %+v", stashes[1])
	}

	preview, err := client.ShowStash(ctx, "stash@{0}")
	if err != nil {
		t.Fatalf("ShowStash: %v", err)
	}
	if !strings.Contains(preview, "novo.txt") || !strings.Contains(preview, "+conteudo novo") {
		t.Fatalf("ShowStash missing untracked file name or content:\n%s", preview)
	}
}

func TestSaveResolvedConflict_RejectsExternalEditAndDoesNotStage(t *testing.T) {
	ctx := context.Background()
	dir := initTestRepo(t)
	writeTestFile(t, dir, "app.txt", "top\nbase\nbottom\n")
	runGitTest(t, dir, "add", ".")
	runGitTest(t, dir, "commit", "-m", "base")

	client := NewClient(dir)
	if err := client.CreateBranch(ctx, "feat"); err != nil {
		t.Fatalf("CreateBranch: %v", err)
	}
	writeTestFile(t, dir, "app.txt", "top\nfeat\nbottom\n")
	runGitTest(t, dir, "add", ".")
	runGitTest(t, dir, "commit", "-m", "feat")

	if err := client.SwitchBranch(ctx, "main"); err != nil {
		t.Fatalf("SwitchBranch: %v", err)
	}
	writeTestFile(t, dir, "app.txt", "top\nmain\nbottom\n")
	runGitTest(t, dir, "add", ".")
	runGitTest(t, dir, "commit", "-m", "main")

	res, err := client.MergeBranch(ctx, "feat")
	if err != nil || !res.Conflicted {
		t.Fatalf("expected conflict, got res=%+v err=%v", res, err)
	}

	snap, err := client.ReadConflictSnapshot(ctx, "app.txt")
	if err != nil || snap.Version == "" {
		t.Fatalf("ReadConflictSnapshot: snap=%+v err=%v", snap, err)
	}

	// External editor modifies file while resolver is open.
	externalContent := "external editor work\n"
	writeTestFile(t, dir, "app.txt", externalContent)

	err = client.SaveResolvedConflict(ctx, "app.txt", snap.Version, "stale resolution\n")
	var changedErr *ConflictFileChangedError
	if !errors.As(err, &changedErr) || !errors.Is(err, ErrConflictFileChanged) {
		t.Fatalf("expected ConflictFileChangedError, got %v", err)
	}
	if changedErr.DiskContent != externalContent {
		t.Fatalf("expected DiskContent=%q, got %q", externalContent, changedErr.DiskContent)
	}

	disk, _ := os.ReadFile(filepath.Join(dir, "app.txt"))
	if string(disk) != externalContent {
		t.Fatalf("external edit was overwritten: got %q", string(disk))
	}
	statuses, err := client.ListStatus(ctx)
	if err != nil || len(statuses) != 1 || !statuses[0].IsConflicted {
		t.Fatalf("expected file to remain conflicted and unstaged, got %+v err=%v", statuses, err)
	}

	// Empty version must be rejected.
	if err := client.SaveResolvedConflict(ctx, "app.txt", "", "x\n"); !errors.Is(err, ErrConflictFileChanged) {
		t.Fatalf("expected ErrConflictFileChanged for empty version, got %v", err)
	}

	// Saving with matching version replaces atomically and preserves permissions.
	absPath := filepath.Join(dir, "app.txt")
	if err := os.Chmod(absPath, 0o755); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	snap2, err := client.ReadConflictSnapshot(ctx, "app.txt")
	if err != nil {
		t.Fatalf("ReadConflictSnapshot 2: %v", err)
	}
	if err := client.SaveResolvedConflict(ctx, "app.txt", snap2.Version, "clean resolved\n"); err != nil {
		t.Fatalf("SaveResolvedConflict matching version: %v", err)
	}
	info, err := os.Stat(absPath)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if info.Mode().Perm() != 0o755 {
		t.Fatalf("expected mode 0755 preserved, got %o", info.Mode().Perm())
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("readdir: %v", err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".ygg-conflict-") {
			t.Fatalf("leftover temp file: %s", e.Name())
		}
	}
}

func TestLiteralPathspecs_WildcardFilenames(t *testing.T) {
	ctx := context.Background()
	dir := initTestRepo(t)
	writeTestFile(t, dir, "relatorio*.txt", "base star\n")
	writeTestFile(t, dir, "relatorio1.txt", "base one\n")
	writeTestFile(t, dir, "orig*.txt", "orig star\n")
	writeTestFile(t, dir, "orig1.txt", "orig one\n")
	runGitTest(t, dir, "add", "--", "relatorio*.txt", "relatorio1.txt", "orig*.txt", "orig1.txt")
	runGitTest(t, dir, "commit", "-m", "init")

	client := NewClient(dir)

	// Modify both files and verify StageFile affects only relatorio*.txt.
	writeTestFile(t, dir, "relatorio*.txt", "mod star\n")
	writeTestFile(t, dir, "relatorio1.txt", "mod one\n")
	if err := client.StageFile(ctx, "relatorio*.txt"); err != nil {
		t.Fatalf("StageFile: %v", err)
	}
	statuses, _ := client.ListStatus(ctx)
	byPath := map[string]FileStatus{}
	for _, st := range statuses {
		byPath[st.Path] = st
	}
	if !byPath["relatorio*.txt"].IsStaged || byPath["relatorio1.txt"].IsStaged {
		t.Fatalf("StageFile globbed sibling file: %+v", byPath)
	}

	// Verify DiffFileWithContext scopes only to relatorio*.txt.
	diff, err := client.DiffFileWithContext(ctx, byPath["relatorio*.txt"], false)
	if err != nil {
		t.Fatalf("DiffFileWithContext: %v", err)
	}
	if !strings.Contains(diff, "mod star") || strings.Contains(diff, "mod one") {
		t.Fatalf("DiffFileWithContext leaked sibling file:\n%s", diff)
	}

	// Stage both, then verify UnstageFile affects only relatorio*.txt.
	if err := client.StageFile(ctx, "relatorio1.txt"); err != nil {
		t.Fatalf("StageFile relatorio1: %v", err)
	}
	if err := client.UnstageFile(ctx, "relatorio*.txt"); err != nil {
		t.Fatalf("UnstageFile: %v", err)
	}
	statuses, _ = client.ListStatus(ctx)
	byPath = map[string]FileStatus{}
	for _, st := range statuses {
		byPath[st.Path] = st
	}
	if byPath["relatorio*.txt"].IsStaged || !byPath["relatorio1.txt"].IsStaged {
		t.Fatalf("UnstageFile globbed sibling file: %+v", byPath)
	}

	// Commit relatorio1.txt so we also verify DiffCommitFileWithContext & DiscardFile.
	runGitTest(t, dir, "commit", "-m", "update one")
	writeTestFile(t, dir, "relatorio*.txt", "mod star 2\n")
	writeTestFile(t, dir, "relatorio1.txt", "mod one 2\n")
	if err := client.DiscardFile(ctx, FileStatus{Path: "relatorio*.txt", IsUnstaged: true, WorkStatus: 'M'}); err != nil {
		t.Fatalf("DiscardFile: %v", err)
	}
	starData, _ := os.ReadFile(filepath.Join(dir, "relatorio*.txt"))
	oneData, _ := os.ReadFile(filepath.Join(dir, "relatorio1.txt"))
	if string(starData) != "base star\n" || string(oneData) != "mod one 2\n" {
		t.Fatalf("DiscardFile affected wrong file: star=%q one=%q", string(starData), string(oneData))
	}

	// Commit wildcard file and check DiffCommitFileWithContext.
	writeTestFile(t, dir, "relatorio*.txt", "committed star\n")
	writeTestFile(t, dir, "relatorio1.txt", "committed one\n")
	runGitTest(t, dir, "add", "-A")
	runGitTest(t, dir, "commit", "-m", "both committed")
	headHash := runGitTest(t, dir, "rev-parse", "HEAD")
	cdiff, err := client.DiffCommitFileWithContext(ctx, headHash, "relatorio*.txt", false)
	if err != nil {
		t.Fatalf("DiffCommitFileWithContext: %v", err)
	}
	if !strings.Contains(cdiff, "committed star") || strings.Contains(cdiff, "committed one") {
		t.Fatalf("DiffCommitFileWithContext leaked sibling:\n%s", cdiff)
	}

	// Rename with wildcard in both sides must not unstage sibling orig1.txt.
	runGitTest(t, dir, "mv", "orig*.txt", "dest*.txt")
	writeTestFile(t, dir, "orig1.txt", "orig one staged\n")
	runGitTest(t, dir, "add", "--", "orig1.txt")
	statuses, _ = client.ListStatus(ctx)
	var renameStatus FileStatus
	for _, st := range statuses {
		if st.IndexStatus == 'R' && st.Path == "dest*.txt" {
			renameStatus = st
		}
	}
	if renameStatus.OldPath != "orig*.txt" {
		t.Fatalf("expected rename orig*.txt -> dest*.txt, got %+v", statuses)
	}
	if err := client.UnstageFileStatus(ctx, renameStatus); err != nil {
		t.Fatalf("UnstageFileStatus rename: %v", err)
	}
	statuses, _ = client.ListStatus(ctx)
	byPath = map[string]FileStatus{}
	for _, st := range statuses {
		byPath[st.Path] = st
	}
	if byPath["orig*.txt"].IsStaged || !byPath["orig1.txt"].IsStaged {
		t.Fatalf("wildcard rename unstage touched sibling: %+v", byPath)
	}
}

func TestUnstageFileStatus_RenameAndCopy(t *testing.T) {
	ctx := context.Background()
	dir := initTestRepo(t)
	writeTestFile(t, dir, "a.txt", "rename content\n")
	writeTestFile(t, dir, "orig.txt", "copy content\n")
	runGitTest(t, dir, "add", ".")
	runGitTest(t, dir, "commit", "-m", "init")

	client := NewClient(dir)

	// Stage rename a.txt -> b.txt
	runGitTest(t, dir, "mv", "a.txt", "b.txt")
	statuses, err := client.ListStatus(ctx)
	if err != nil || len(statuses) != 1 || statuses[0].IndexStatus != 'R' {
		t.Fatalf("expected single staged rename, got %+v err=%v", statuses, err)
	}
	if err := client.UnstageFileStatus(ctx, statuses[0]); err != nil {
		t.Fatalf("UnstageFileStatus rename: %v", err)
	}
	statuses, err = client.ListStatus(ctx)
	if err != nil {
		t.Fatalf("ListStatus after unstage: %v", err)
	}
	for _, st := range statuses {
		if st.IsStaged {
			t.Fatalf("expected no staged deletion remaining after unstaging rename, got %+v", statuses)
		}
	}
	data, err := os.ReadFile(filepath.Join(dir, "b.txt"))
	if err != nil || string(data) != "rename content\n" {
		t.Fatalf("expected b.txt preserved on disk, got %q err=%v", string(data), err)
	}

	// Stage copy orig.txt -> copy.txt (simulate staged C status explicitly)
	writeTestFile(t, dir, "copy.txt", "copy content\n")
	if err := client.StageFile(ctx, "copy.txt"); err != nil {
		t.Fatalf("StageFile copy: %v", err)
	}
	copyStatus := FileStatus{Path: "copy.txt", OldPath: "orig.txt", IndexStatus: 'C', IsStaged: true}
	if err := client.UnstageFileStatus(ctx, copyStatus); err != nil {
		t.Fatalf("UnstageFileStatus copy: %v", err)
	}
	statuses, _ = client.ListStatus(ctx)
	for _, st := range statuses {
		if st.Path == "orig.txt" {
			t.Fatalf("unstaging copy must leave orig.txt untouched, got %+v", statuses)
		}
		if st.Path == "copy.txt" && !st.IsUntracked {
			t.Fatalf("expected copy.txt untracked after unstage, got %+v", st)
		}
	}
}

func TestDiscardFile_RejectsStagedOnlyTracked(t *testing.T) {
	ctx := context.Background()
	dir := initTestRepo(t)
	writeTestFile(t, dir, "tracked.txt", "base\n")
	writeTestFile(t, dir, "both.txt", "base\n")
	writeTestFile(t, dir, "del.txt", "bye\n")
	runGitTest(t, dir, "add", ".")
	runGitTest(t, dir, "commit", "-m", "init")

	client := NewClient(dir)

	// Staged-only modification.
	writeTestFile(t, dir, "tracked.txt", "staged only\n")
	runGitTest(t, dir, "add", "tracked.txt")

	// Staged-only deletion.
	runGitTest(t, dir, "rm", "del.txt")

	// Staged + unstaged edits.
	writeTestFile(t, dir, "both.txt", "staged edit\n")
	runGitTest(t, dir, "add", "both.txt")
	writeTestFile(t, dir, "both.txt", "unstaged edit\n")

	statuses, err := client.ListStatus(ctx)
	if err != nil {
		t.Fatalf("ListStatus: %v", err)
	}
	byPath := map[string]FileStatus{}
	for _, st := range statuses {
		byPath[st.Path] = st
	}

	if err := client.DiscardFile(ctx, byPath["tracked.txt"]); !errors.Is(err, ErrStagedOnlyDiscard) {
		t.Fatalf("expected ErrStagedOnlyDiscard for M , got %v", err)
	}
	if err := client.DiscardFile(ctx, byPath["del.txt"]); !errors.Is(err, ErrStagedOnlyDiscard) {
		t.Fatalf("expected ErrStagedOnlyDiscard for D , got %v", err)
	}

	if err := client.DiscardFile(ctx, byPath["both.txt"]); err != nil {
		t.Fatalf("DiscardFile on MM: %v", err)
	}
	bothData, _ := os.ReadFile(filepath.Join(dir, "both.txt"))
	if string(bothData) != "staged edit\n" {
		t.Fatalf("expected staged edit preserved after working-tree discard, got %q", string(bothData))
	}
}

func TestAddToGitignore_RootAnchoredAndEscaped(t *testing.T) {
	ctx := context.Background()
	dir := initTestRepo(t)
	client := NewClient(dir)

	targets := []string{
		"notas.txt",
		"#rascunho.txt",
		"!manter.txt",
		"a*b.txt",
		"c[1].txt",
		"espaco.txt ",
	}
	nonIgnored := []string{
		"sub/notas.txt",
		"sub/#rascunho.txt",
		"a1b.txt",
		"c1.txt",
	}

	for _, rel := range append(targets, nonIgnored...) {
		writeTestFile(t, dir, rel, "x\n")
	}

	for _, rel := range targets {
		added, err := client.AddToGitignore(ctx, rel)
		if err != nil || !added {
			t.Fatalf("AddToGitignore(%q): added=%v err=%v", rel, added, err)
		}
		addedDup, err := client.AddToGitignore(ctx, rel)
		if err != nil || addedDup {
			t.Fatalf("AddToGitignore duplicate(%q): added=%v err=%v", rel, addedDup, err)
		}
	}

	checkIgnored := func(rel string) bool {
		cmd := exec.Command("git", "-C", dir, "check-ignore", "-q", "--", rel)
		return cmd.Run() == nil
	}

	for _, rel := range targets {
		if !checkIgnored(rel) {
			gi, _ := os.ReadFile(filepath.Join(dir, ".gitignore"))
			t.Errorf("expected %q to be ignored; .gitignore:\n%s", rel, string(gi))
		}
	}
	for _, rel := range nonIgnored {
		if checkIgnored(rel) {
			gi, _ := os.ReadFile(filepath.Join(dir, ".gitignore"))
			t.Errorf("expected %q NOT to be ignored; .gitignore:\n%s", rel, string(gi))
		}
	}

	if _, err := client.AddToGitignore(ctx, "bad\nentry"); err == nil {
		t.Fatal("expected error for newline in gitignore entry")
	}
}

func TestSwitchBranch_RemoteUpstreamMismatch(t *testing.T) {
	ctx := context.Background()
	originBare := t.TempDir()
	forkBare := t.TempDir()
	runGitTest(t, originBare, "init", "--bare", "-b", "main")
	runGitTest(t, forkBare, "init", "--bare", "-b", "main")

	seed := initTestRepo(t)
	writeTestFile(t, seed, "base.txt", "base\n")
	runGitTest(t, seed, "add", ".")
	runGitTest(t, seed, "commit", "-m", "base")
	runGitTest(t, seed, "remote", "add", "origin", originBare)
	runGitTest(t, seed, "remote", "add", "fork", forkBare)
	runGitTest(t, seed, "push", "-u", "origin", "main")
	runGitTest(t, seed, "push", "fork", "main")

	runGitTest(t, seed, "checkout", "-b", "feature")
	writeTestFile(t, seed, "origin-only.txt", "from origin\n")
	runGitTest(t, seed, "add", ".")
	runGitTest(t, seed, "commit", "-m", "origin feature")
	runGitTest(t, seed, "push", "origin", "feature")

	runGitTest(t, seed, "checkout", "main")
	runGitTest(t, seed, "branch", "-D", "feature")
	runGitTest(t, seed, "checkout", "-b", "feature")
	writeTestFile(t, seed, "fork-only.txt", "from fork\n")
	runGitTest(t, seed, "add", ".")
	runGitTest(t, seed, "commit", "-m", "fork feature")
	runGitTest(t, seed, "push", "fork", "feature")

	local := filepath.Join(t.TempDir(), "work")
	if out, err := exec.Command("git", "clone", originBare, local).CombinedOutput(); err != nil {
		t.Fatalf("clone: %v\n%s", err, string(out))
	}
	runGitTest(t, local, "config", "user.name", "Work")
	runGitTest(t, local, "config", "user.email", "work@example.com")
	runGitTest(t, local, "remote", "add", "fork", forkBare)
	runGitTest(t, local, "fetch", "fork")

	client := NewClient(local)
	// Create local 'feature' tracking 'origin/feature', then return to 'main'.
	if err := client.SwitchBranch(ctx, "origin/feature"); err != nil {
		t.Fatalf("SwitchBranch origin/feature: %v", err)
	}
	if err := client.SwitchBranch(ctx, "main"); err != nil {
		t.Fatalf("SwitchBranch main: %v", err)
	}

	// Selecting fork/feature must NOT silently switch to local 'feature'.
	err := client.SwitchBranch(ctx, "fork/feature")
	var conflictErr *RemoteBranchConflictError
	if !errors.As(err, &conflictErr) {
		t.Fatalf("expected RemoteBranchConflictError, got %v", err)
	}
	if conflictErr.RemoteRef != "fork/feature" || conflictErr.LocalName != "feature" || conflictErr.LocalUpstream != "origin/feature" {
		t.Fatalf("unexpected conflict error: %+v", conflictErr)
	}
	state, _ := client.InspectRepo(ctx)
	if state.Branch != "main" {
		t.Fatalf("expected HEAD to remain on main, got %q", state.Branch)
	}

	if err := client.CheckBranchSwitch(ctx, "fork/feature"); !errors.As(err, &conflictErr) {
		t.Fatalf("CheckBranchSwitch expected RemoteBranchConflictError, got %v", err)
	}

	// Matching remote still switches cleanly.
	if err := client.SwitchBranch(ctx, "origin/feature"); err != nil {
		t.Fatalf("SwitchBranch matching origin/feature: %v", err)
	}
	if _, err := os.Stat(filepath.Join(local, "origin-only.txt")); err != nil {
		t.Fatalf("expected origin-only.txt on origin/feature: %v", err)
	}

	// Creating a new local tracking branch for fork/feature checks out fork's history.
	if err := client.CreateTrackingBranch(ctx, "fork-feature", "fork/feature"); err != nil {
		t.Fatalf("CreateTrackingBranch: %v", err)
	}
	state, _ = client.InspectRepo(ctx)
	if state.Branch != "fork-feature" || state.Upstream != "fork/feature" {
		t.Fatalf("expected fork-feature -> fork/feature, got %+v", state)
	}
	if _, err := os.Stat(filepath.Join(local, "fork-only.txt")); err != nil {
		t.Fatalf("expected fork-only.txt on fork-feature: %v", err)
	}
}
