package git

import (
	"errors"
	"strings"
	"testing"
)

func TestParseConflictFile_MultiBlockAndBuild(t *testing.T) {
	raw := strings.Join([]string{
		"package main",
		"",
		"<<<<<<< HEAD",
		"const mode = \"ours\"",
		"=======",
		"const mode = \"theirs\"",
		">>>>>>> feat/new-mode",
		"",
		"func middle() {}",
		"",
		"<<<<<<< HEAD",
		"println(\"a\")",
		"=======",
		"println(\"b\")",
		">>>>>>> feat/new-mode",
		"func end() {}",
		"",
	}, "\n")

	cf := ParseConflictFile("main.go", raw)
	if len(cf.Blocks) != 2 {
		t.Fatalf("got %d blocks, want 2", len(cf.Blocks))
	}
	if cf.Blocks[0].OursLabel != "HEAD" || cf.Blocks[0].TheirsLabel != "feat/new-mode" {
		t.Fatalf("unexpected labels: ours=%q theirs=%q", cf.Blocks[0].OursLabel, cf.Blocks[0].TheirsLabel)
	}
	if cf.Blocks[0].StartLine != 3 || cf.Blocks[0].EndLine != 7 {
		t.Fatalf("unexpected line span for block 0: %d..%d", cf.Blocks[0].StartLine, cf.Blocks[0].EndLine)
	}
	if cf.AllResolved() {
		t.Fatalf("expected AllResolved() == false initially")
	}
	if _, err := cf.BuildResolvedContent(); err == nil {
		t.Fatalf("expected BuildResolvedContent to fail while unresolved")
	}

	cf.ResolveBlock(0, ChoiceOurs)
	if cf.ResolvedCount() != 1 || cf.AllResolved() {
		t.Fatalf("expected 1 resolved and AllResolved=false, got count=%d all=%v", cf.ResolvedCount(), cf.AllResolved())
	}
	if _, err := cf.BuildResolvedContent(); err == nil {
		t.Fatalf("expected BuildResolvedContent to fail while block 1 unresolved")
	}

	cf.ResolveBlock(1, ChoiceBoth)
	if !cf.AllResolved() {
		t.Fatalf("expected AllResolved=true")
	}

	got, err := cf.BuildResolvedContent()
	if err != nil {
		t.Fatalf("BuildResolvedContent failed: %v", err)
	}

	want := strings.Join([]string{
		"package main",
		"",
		"const mode = \"ours\"",
		"",
		"func middle() {}",
		"",
		"println(\"a\")",
		"println(\"b\")",
		"func end() {}",
		"",
	}, "\n")
	if got != want {
		t.Fatalf("resolved content mismatch:\ngot:\n%s\nwant:\n%s", got, want)
	}
}

func TestParseConflictFile_Diff3Style(t *testing.T) {
	raw := strings.Join([]string{
		"header",
		"<<<<<<< ours-branch",
		"ours line 1",
		"ours line 2",
		"||||||| merged common ancestors",
		"base line 1",
		"=======",
		"theirs line 1",
		">>>>>>> theirs-branch",
		"footer",
		"",
	}, "\n")

	cf := ParseConflictFile("file.txt", raw)
	if len(cf.Blocks) != 1 {
		t.Fatalf("got %d blocks, want 1", len(cf.Blocks))
	}
	b := cf.Blocks[0]
	if len(b.OursLines) != 2 || b.OursLines[0] != "ours line 1" || b.OursLines[1] != "ours line 2" {
		t.Fatalf("unexpected OursLines: %#v", b.OursLines)
	}
	if len(b.BaseLines) != 1 || b.BaseLines[0] != "base line 1" {
		t.Fatalf("unexpected BaseLines: %#v", b.BaseLines)
	}
	if len(b.TheirsLines) != 1 || b.TheirsLines[0] != "theirs line 1" {
		t.Fatalf("unexpected TheirsLines: %#v", b.TheirsLines)
	}

	cf.ResolveBlock(0, ChoiceOurs)
	got, err := cf.BuildResolvedContent()
	if err != nil {
		t.Fatalf("BuildResolvedContent: %v", err)
	}
	if strings.Contains(got, "base line 1") {
		t.Fatalf("base line leaked into resolved output:\n%s", got)
	}
	want := "header\nours line 1\nours line 2\nfooter\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestParseConflictFile_PreservesCRLFAndNoTrailingNewline(t *testing.T) {
	raw := "first\r\n<<<<<<<\r\na\r\n=======\r\nb\r\n>>>>>>>\r\nlast"
	cf := ParseConflictFile("win.txt", raw)
	if cf.LineEnding != "\r\n" {
		t.Fatalf("LineEnding = %q, want \\r\\n", cf.LineEnding)
	}
	if cf.HasTrailingNewline {
		t.Fatalf("expected HasTrailingNewline = false")
	}
	if len(cf.Blocks) != 1 {
		t.Fatalf("got %d blocks, want 1", len(cf.Blocks))
	}
	if cf.Blocks[0].OursLabel != "HEAD" || cf.Blocks[0].TheirsLabel != "incoming" {
		t.Fatalf("unexpected default labels: ours=%q theirs=%q", cf.Blocks[0].OursLabel, cf.Blocks[0].TheirsLabel)
	}
	cf.ResolveBlock(0, ChoiceTheirs)
	got, err := cf.BuildResolvedContent()
	if err != nil {
		t.Fatalf("BuildResolvedContent: %v", err)
	}
	want := "first\r\nb\r\nlast"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestParseConflictFile_NoMarkers(t *testing.T) {
	raw := "line 1\nline 2\n"
	cf := ParseConflictFile("clean.txt", raw)
	if len(cf.Blocks) != 0 {
		t.Fatalf("expected 0 blocks, got %d", len(cf.Blocks))
	}
	if len(cf.Segments) != 1 || cf.Segments[0].IsBlock || len(cf.Segments[0].Lines) != 2 {
		t.Fatalf("unexpected segments: %+v", cf.Segments)
	}
	got, err := cf.BuildResolvedContent()
	if err != nil {
		t.Fatalf("BuildResolvedContent: %v", err)
	}
	if got != raw {
		t.Fatalf("got %q, want %q", got, raw)
	}
}

func TestConflictFile_NextUnresolvedAndResolveAll(t *testing.T) {
	raw := strings.Join([]string{
		"<<<<<<< A",
		"1",
		"=======",
		"2",
		">>>>>>> B",
		"<<<<<<< A",
		"3",
		"=======",
		"4",
		">>>>>>> B",
		"<<<<<<< A",
		"5",
		"=======",
		"6",
		">>>>>>> B",
		"",
	}, "\n")

	cf := ParseConflictFile("multi.txt", raw)
	if len(cf.Blocks) != 3 {
		t.Fatalf("got %d blocks, want 3", len(cf.Blocks))
	}

	cf.ResolveBlock(1, ChoiceOurs)
	if got := cf.NextUnresolved(1); got != 2 {
		t.Fatalf("NextUnresolved(1) = %d, want 2", got)
	}
	cf.ResolveBlock(2, ChoiceTheirs)
	if got := cf.NextUnresolved(2); got != 0 {
		t.Fatalf("NextUnresolved(2) circular = %d, want 0", got)
	}

	cf.ResolveAll(ChoiceTheirs)
	if !cf.AllResolved() || cf.NextUnresolved(0) != -1 {
		t.Fatalf("expected all resolved and NextUnresolved=-1")
	}

	// Undo block 1
	cf.ResolveBlock(1, ChoiceUnresolved)
	if cf.AllResolved() || cf.NextUnresolved(0) != 1 {
		t.Fatalf("expected block 1 unresolved after undo")
	}
	if _, err := cf.BuildResolvedContent(); !errors.Is(err, errUnresolvedConflicts) && err == nil {
		t.Fatalf("expected error on unresolved block")
	}
}

func TestParseConflictFile_IncompleteAndMalformedBlocks(t *testing.T) {
	tests := []struct {
		name string
		raw  string
	}{
		{
			name: "diff2 valid plus missing closing marker",
			raw: strings.Join([]string{
				"top",
				"<<<<<<< HEAD",
				"ours 1",
				"=======",
				"theirs 1",
				">>>>>>> feat",
				"mid",
				"<<<<<<< HEAD",
				"ours 2",
				"=======",
				"theirs 2",
			}, "\n") + "\n",
		},
		{
			name: "diff3 valid plus missing closing marker",
			raw: strings.Join([]string{
				"top",
				"<<<<<<< HEAD",
				"ours 1",
				"||||||| base",
				"base 1",
				"=======",
				"theirs 1",
				">>>>>>> feat",
				"mid",
				"<<<<<<< HEAD",
				"ours 2",
				"||||||| base",
				"base 2",
				"=======",
				"theirs 2",
			}, "\n") + "\n",
		},
		{
			name: "diff2 truncated before separator",
			raw:  "<<<<<<< HEAD\nours only\n",
		},
		{
			name: "diff3 truncated in base section",
			raw:  "<<<<<<< HEAD\nours\n||||||| base\nbase only\n",
		},
		{
			name: "nested opening marker before closing",
			raw:  "<<<<<<< HEAD\nours 1\n<<<<<<< HEAD\nours 2\n=======\ntheirs 2\n>>>>>>> feat\n",
		},
		{
			name: "orphan closing marker",
			raw:  "normal\n>>>>>>> feat\n",
		},
		{
			name: "orphan separator marker",
			raw:  "normal\n=======\n",
		},
		{
			name: "orphan base marker",
			raw:  "normal\n||||||| merged common ancestors\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cf := ParseConflictFile("conflict.txt", tc.raw)
			if !cf.HasIssues() {
				t.Fatalf("expected HasIssues()=true, got issues=%+v blocks=%+v", cf.Issues, cf.Blocks)
			}
			for i := range cf.Blocks {
				cf.ResolveBlock(i, ChoiceOurs)
			}
			if cf.AllResolved() {
				t.Fatalf("expected AllResolved()=false when malformed blocks exist")
			}
			if _, err := cf.BuildResolvedContent(); !errors.Is(err, ErrMalformedConflict) {
				t.Fatalf("expected ErrMalformedConflict, got %v", err)
			}
		})
	}
}

func TestConflictFile_SummaryAndOriginContents(t *testing.T) {
	raw := strings.Join([]string{
		"header",
		"<<<<<<< HEAD",
		"ours 1",
		"=======",
		"theirs 1",
		">>>>>>> feat",
		"middle",
		"<<<<<<< HEAD",
		"ours 2",
		"=======",
		"theirs 2",
		">>>>>>> feat",
		"<<<<<<< HEAD",
		"truncated",
		"=======",
		"missing end",
	}, "\n") + "\n"

	cf := ParseConflictFile("f.go", raw)
	s := cf.Summary()
	if s.TotalBlocks != 2 || s.ResolvedBlocks != 0 || s.PendingBlocks != 2 || s.IncompleteBlocks != 1 {
		t.Fatalf("unexpected initial summary: %+v", s)
	}
	cf.ResolveBlock(0, ChoiceOurs)
	s = cf.Summary()
	if s.ResolvedBlocks != 1 || s.PendingBlocks != 1 || s.IncompleteBlocks != 1 {
		t.Fatalf("unexpected partial summary: %+v", s)
	}

	// Clean CRLF file with no trailing newline preserves formatting in origin outputs.
	cleanRaw := "top\r\n<<<<<<< HEAD\r\noursA\r\n=======\r\ntheirsA\r\n>>>>>>> topic\r\nend"
	clean := ParseConflictFile("w.txt", cleanRaw)
	ours, theirs := clean.BuildOriginContents()
	if ours != "top\r\noursA\r\nend" {
		t.Fatalf("unexpected ours content: %q", ours)
	}
	if theirs != "top\r\ntheirsA\r\nend" {
		t.Fatalf("unexpected theirs content: %q", theirs)
	}
}
