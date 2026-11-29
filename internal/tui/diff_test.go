package tui

import (
	"fmt"
	"strings"
	"testing"
)

func TestParseUnifiedDiff_LineNumbersAndCounts(t *testing.T) {
	raw := `diff --git a/main.go b/main.go
index 1111111..2222222 100644
--- a/main.go
+++ b/main.go
@@ -10,4 +10,5 @@ func hello() {
 	fmt.Println("keep")
-	fmt.Println("old")
+	fmt.Println("new1")
+	fmt.Println("new2")
 	return
`

	parsed := parseUnifiedDiff(raw)
	if parsed.added != 2 {
		t.Errorf("added = %d, want 2", parsed.added)
	}
	if parsed.removed != 1 {
		t.Errorf("removed = %d, want 1", parsed.removed)
	}

	var foundOld, foundNew1, foundNew2 bool
	for _, dl := range parsed.lines {
		if dl.kind == lineDel && strings.Contains(dl.text, `"old"`) {
			foundOld = true
			if dl.oldNum != 11 {
				t.Errorf("oldNum = %d, want 11", dl.oldNum)
			}
		}
		if dl.kind == lineAdd && strings.Contains(dl.text, `"new1"`) {
			foundNew1 = true
			if dl.newNum != 11 {
				t.Errorf("newNum = %d, want 11", dl.newNum)
			}
		}
		if dl.kind == lineAdd && strings.Contains(dl.text, `"new2"`) {
			foundNew2 = true
			if dl.newNum != 12 {
				t.Errorf("newNum = %d, want 12", dl.newNum)
			}
		}
	}

	if !foundOld || !foundNew1 || !foundNew2 {
		t.Fatalf("missing expected diff lines: old=%v new1=%v new2=%v", foundOld, foundNew1, foundNew2)
	}
}

func TestRenderVSCodeDiff_UnifiedAndSideBySide(t *testing.T) {
	raw := `diff --git a/app.txt b/app.txt
--- a/app.txt
+++ b/app.txt
@@ -1,3 +1,3 @@
 alpha
-beta
+BETA
 gamma
`
	st := defaultStyles()

	unified := renderVSCodeUnifiedDiff(raw, 80, st)
	for _, want := range []string{"+1", "-1", "┃-", "┃+", "beta", "BETA", "Unificado"} {
		if !strings.Contains(unified, want) {
			t.Errorf("unified diff missing %q:\n%s", want, unified)
		}
	}

	sideBySide := renderVSCodeSideBySideDiff(raw, 100, st)
	for _, want := range []string{"+1", "-1", "Antes", "Depois", "beta", "BETA", "┃-", "┃+"} {
		if !strings.Contains(sideBySide, want) {
			t.Errorf("side-by-side diff missing %q:\n%s", want, sideBySide)
		}
	}
}

func TestRenderDiff_HidesRawGitMetadata(t *testing.T) {
	raw := `diff --git a/internal/app.go b/internal/app.go
index 1111111..2222222 100644
--- a/internal/app.go
+++ b/internal/app.go
@@ -74,3 +74,4 @@ func renderMain() {
 alpha
-beta
+BETA
+gamma
`
	st := defaultStyles()
	out, _ := renderDiffUnified(raw, 90, diffRenderOpts{filename: "internal/app.go"}, st)
	plain := ansiSeqRe.ReplaceAllString(out, "")

	for _, forbidden := range []string{"diff --git", "index 1111111", "--- a/", "+++ b/", "@@ -"} {
		if strings.Contains(plain, forbidden) {
			t.Errorf("rendered diff leaked raw git metadata %q:\n%s", forbidden, plain)
		}
	}
	for _, want := range []string{"internal/app.go", "Modificado", "Linhas 74", "func renderMain()", "+2", "-1"} {
		if !strings.Contains(plain, want) {
			t.Errorf("rendered diff missing clean element %q:\n%s", want, plain)
		}
	}
}

func TestRenderDiff_CleanStagedUnstagedSections(t *testing.T) {
	raw := "=== Staged ===\n" +
		"diff --git a/app.go b/app.go\n" +
		"--- a/app.go\n" +
		"+++ b/app.go\n" +
		"@@ -1,1 +1,1 @@\n" +
		"-old\n" +
		"+new\n\n" +
		"=== Unstaged ===\n" +
		"diff --git a/app.go b/app.go\n" +
		"--- a/app.go\n" +
		"+++ b/app.go\n" +
		"@@ -5,1 +5,1 @@\n" +
		"-x\n" +
		"+y\n"

	st := defaultStyles()
	out, _ := renderDiffUnified(raw, 90, diffRenderOpts{filename: "app.go"}, st)
	plain := ansiSeqRe.ReplaceAllString(out, "")

	if strings.Contains(plain, "===") {
		t.Errorf("rendered diff leaked raw section markers ===:\n%s", plain)
	}
	if !strings.Contains(plain, "Preparado para commit") || !strings.Contains(plain, "Alteracoes locais") {
		t.Errorf("expected clean Portuguese section badges:\n%s", plain)
	}
}

func TestRenderDiff_FullFileModeSuppressesHunkHeaderAndTracksChangeBlocks(t *testing.T) {
	var body []string
	body = append(body, "diff --git a/full.go b/full.go", "--- a/full.go", "+++ b/full.go", "@@ -1,20 +1,20 @@")
	for i := 1; i <= 20; i++ {
		switch i {
		case 3:
			body = append(body, "-old3", "+new3")
		case 17:
			body = append(body, "-old17", "+new17")
		default:
			body = append(body, fmt.Sprintf(" line%d", i))
		}
	}
	raw := strings.Join(body, "\n") + "\n"

	parsed := parseUnifiedDiff(raw)
	if len(parsed.changeBlocks) != 2 {
		t.Fatalf("got %d changeBlocks, want 2", len(parsed.changeBlocks))
	}

	st := defaultStyles()
	out, offset := renderDiffUnified(raw, 90, diffRenderOpts{
		filename:     "full.go",
		fullFile:     true,
		activeChange: 1,
	}, st)
	plain := ansiSeqRe.ReplaceAllString(out, "")

	if strings.Contains(plain, "Trecho") || strings.Contains(plain, "@@") {
		t.Errorf("full-file mode should suppress hunk headers:\n%s", plain)
	}
	if !strings.Contains(plain, "Arquivo Completo") {
		t.Errorf("expected Arquivo Completo indicator in summary:\n%s", plain)
	}
	if offset < 12 {
		t.Errorf("expected offset >= 12 for second change block, got %d", offset)
	}
}

func TestParseUnifiedDiff_HunkPatchesAndStagedSections(t *testing.T) {
	raw := "=== Staged ===\n" +
		"diff --git a/app.go b/app.go\n" +
		"index 1111111..2222222 100644\n" +
		"--- a/app.go\n" +
		"+++ b/app.go\n" +
		"@@ -1,2 +1,2 @@\n" +
		"-\tprintln(\"a\")\n" +
		"+\tprintln(\"b\")\n" +
		" keep\n" +
		"\n" +
		"=== Unstaged ===\n" +
		"diff --git a/app.go b/app.go\n" +
		"index 2222222..3333333 100644\n" +
		"--- a/app.go\n" +
		"+++ b/app.go\n" +
		"@@ -10,2 +10,2 @@\n" +
		"-\tprintln(\"x\")\n" +
		"+\tprintln(\"y\")\n" +
		" end\n"

	parsed := parseUnifiedDiff(raw)
	if len(parsed.hunks) != 2 {
		t.Fatalf("got %d hunks, want 2", len(parsed.hunks))
	}
	if !parsed.hunks[0].staged {
		t.Errorf("expected hunk 0 to be staged=true")
	}
	if parsed.hunks[1].staged {
		t.Errorf("expected hunk 1 to be staged=false")
	}
	if !strings.Contains(parsed.hunks[0].patch, "-\tprintln(\"a\")\n") {
		t.Errorf("expected original tab preserved in hunk 0 patch:\n%q", parsed.hunks[0].patch)
	}
	if !strings.HasPrefix(parsed.hunks[0].patch, "diff --git a/app.go b/app.go\n") {
		t.Errorf("expected file header in hunk 0 patch:\n%s", parsed.hunks[0].patch)
	}
	if strings.Contains(parsed.hunks[0].patch, "=== Unstaged ===") {
		t.Errorf("hunk 0 patch leaked unstaged header:\n%s", parsed.hunks[0].patch)
	}
}

func TestRenderVSCodeDiff_IntraLineHighlightAndActiveHunk(t *testing.T) {
	prefix, oe, ne, ok := computeIntraLineSpan("value := 100", "value := 250")
	if !ok || prefix != 9 || oe != 12 || ne != 12 {
		t.Fatalf("computeIntraLineSpan = (%d, %d, %d, %v), want (9, 12, 12, true)", prefix, oe, ne, ok)
	}

	raw := `diff --git a/main.go b/main.go
--- a/main.go
+++ b/main.go
@@ -1,2 +1,2 @@
-value := 100
+value := 250
 keep
@@ -10,2 +10,2 @@
-flag := false
+flag := true
 end
`
	st := defaultStyles()
	rendered, offset := renderVSCodeSideBySideDiffHunk(raw, 100, 1, st)
	if offset <= 3 {
		t.Errorf("expected offset > 3 for second hunk, got %d", offset)
	}
	plain := ansiSeqRe.ReplaceAllString(rendered, "")
	if !strings.Contains(plain, "▶ Trecho 2/2") {
		t.Errorf("expected active hunk marker in rendered diff:\n%s", plain)
	}
	if !strings.Contains(plain, "100") || !strings.Contains(plain, "250") {
		t.Errorf("expected intra-line content preserved:\n%s", plain)
	}
}

func TestComputeIntraLineSpan_NeverSplitsWords(t *testing.T) {
	oldLine := "if msg.silent && m.activeTab == tabChanges {"
	newLine := "if m.activeTab == tabChanges {"
	p, oe, ne, ok := computeIntraLineSpan(oldLine, newLine)
	if !ok {
		t.Fatalf("expected ok=true")
	}
	if got := oldLine[p:oe]; got != "msg.silent && " {
		t.Fatalf("highlighted old slice = %q, want %q", got, "msg.silent && ")
	}
	if p != ne {
		t.Fatalf("expected empty new slice highlight (p=%d, ne=%d), got %q", p, ne, newLine[p:ne])
	}
}

func TestComputeBlockSpans_IgnoresWhitespaceOnlyAndUnrelatedIndentedLines(t *testing.T) {
	// 1. gofmt alignment padding only -> neither side gets bright emph highlight
	delSpans, addSpans := computeBlockSpans(
		[]diffLine{{text: "    kind    diffLineKind"}},
		[]diffLine{{text: "    kind       diffLineKind"}},
	)
	if delSpans[0].ok || addSpans[0].ok {
		t.Fatalf("expected whitespace-only gofmt alignment change to not highlight: del=%+v add=%+v", delSpans[0], addSpans[0])
	}

	// 2. Unrelated indented lines sharing only 4 leading spaces -> no highlight
	delSpans2, addSpans2 := computeBlockSpans(
		[]diffLine{{text: "    text    string"}},
		[]diffLine{{text: "    oldCount   int"}},
	)
	if delSpans2[0].ok || addSpans2[0].ok {
		t.Fatalf("expected unrelated indented lines to not highlight: del=%+v add=%+v", delSpans2[0], addSpans2[0])
	}

	// 3. Genuine inline edit -> highlights only the changed token
	delSpans3, addSpans3 := computeBlockSpans(
		[]diffLine{{text: "    if oe != 11 {"}},
		[]diffLine{{text: "    if oe != 12 {"}},
	)
	if !delSpans3[0].ok || !addSpans3[0].ok {
		t.Fatalf("expected genuine inline edit to highlight: del=%+v add=%+v", delSpans3[0], addSpans3[0])
	}
	if got := "    if oe != 11 {"[delSpans3[0].start:delSpans3[0].end]; got != "11" {
		t.Fatalf("del highlight = %q, want %q", got, "11")
	}
	if got := "    if oe != 12 {"[addSpans3[0].start:addSpans3[0].end]; got != "12" {
		t.Fatalf("add highlight = %q, want %q", got, "12")
	}
}
