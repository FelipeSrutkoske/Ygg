package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/FelipeSrutkoske/Ygg/internal/git"
)

func TestConflictResolver_StepByStepAndAutoAdvance(t *testing.T) {
	m := setupLoadedTestModel()
	raw := strings.Join([]string{
		"package main",
		"",
		"<<<<<<< HEAD",
		"const a = 1",
		"=======",
		"const a = 2",
		">>>>>>> feat/x",
		"",
		"func mid() {}",
		"",
		"<<<<<<< HEAD",
		"println(\"a\")",
		"=======",
		"println(\"b\")",
		">>>>>>> feat/x",
		"",
	}, "\n")

	m.openConflictResolver("main.go", raw, "v1", false)
	if m.modal != modalConflictResolver {
		t.Fatalf("expected modalConflictResolver, got %v", m.modal)
	}
	if len(m.conflict.file.Blocks) != 2 || m.conflict.activeBlock != 0 {
		t.Fatalf("unexpected conflict state: blocks=%d active=%d", len(m.conflict.file.Blocks), m.conflict.activeBlock)
	}

	// Press '1' on block 0 -> ChoiceOurs and auto-advances to block 1
	updated, _ := m.Update(keyRune('1'))
	m = updated.(Model)
	if m.conflict.file.Blocks[0].Choice != git.ChoiceOurs {
		t.Fatalf("expected block 0 ChoiceOurs, got %v", m.conflict.file.Blocks[0].Choice)
	}
	if m.conflict.activeBlock != 1 {
		t.Fatalf("expected auto-advance to activeBlock=1, got %d", m.conflict.activeBlock)
	}

	// Try saving with Enter before block 1 is resolved -> stays in modal with feedback
	updated, cmd := m.Update(keySpecial(tea.KeyEnter))
	m = updated.(Model)
	if cmd != nil {
		t.Fatalf("expected nil cmd when saving incomplete conflict")
	}
	if m.modal != modalConflictResolver {
		t.Fatalf("expected to stay in modalConflictResolver")
	}
	if !strings.Contains(strings.ToLower(m.conflict.feedback), "falta") {
		t.Fatalf("expected feedback warning about remaining conflict, got %q", m.conflict.feedback)
	}

	// Press '3' on block 1 -> ChoiceBoth
	updated, _ = m.Update(keyRune('3'))
	m = updated.(Model)
	if m.conflict.file.Blocks[1].Choice != git.ChoiceBoth {
		t.Fatalf("expected block 1 ChoiceBoth, got %v", m.conflict.file.Blocks[1].Choice)
	}

	// Undo with 'u' -> back to ChoiceUnresolved
	updated, _ = m.Update(keyRune('u'))
	m = updated.(Model)
	if m.conflict.file.Blocks[1].Choice != git.ChoiceUnresolved || m.conflict.file.AllResolved() {
		t.Fatalf("expected block 1 ChoiceUnresolved after 'u'")
	}

	// Press '2' -> ChoiceTheirs, now all resolved
	updated, _ = m.Update(keyRune('2'))
	m = updated.(Model)
	if !m.conflict.file.AllResolved() {
		t.Fatalf("expected AllResolved=true")
	}

	// Enter saves resolved file -> keeps modal open while saving, then closes on conflictSaveDoneMsg
	updated, cmd = m.Update(keySpecial(tea.KeyEnter))
	m = updated.(Model)
	if cmd == nil {
		t.Fatalf("expected non-nil saveResolvedConflictCmd on Enter when all resolved")
	}
	if !m.loading || m.modal != modalConflictResolver {
		t.Fatalf("expected loading=true and modal open while save completes, got loading=%v modal=%v", m.loading, m.modal)
	}
	updated, reloadCmd := m.Update(conflictSaveDoneMsg{path: "main.go"})
	m = updated.(Model)
	if m.modal != modalNone || reloadCmd == nil {
		t.Fatalf("expected modalNone and reloadCmd after save succeeds, got modal=%v reload=%v", m.modal, reloadCmd != nil)
	}
}

func TestConflictResolver_FallbackNoMarkers(t *testing.T) {
	m := setupLoadedTestModel()
	m.openConflictResolver("img.png", "", "v-bin", true)

	rendered := ansiSeqRe.ReplaceAllString(m.renderConflictResolverModal(), "")
	if !strings.Contains(rendered, "Manter nossa versao") || !strings.Contains(rendered, "Aceitar versao recebida") {
		t.Fatalf("expected fallback options in binary/markerless conflict modal:\n%s", rendered)
	}

	updated, cmd := m.Update(keyRune('1'))
	m = updated.(Model)
	if cmd == nil || m.modal != modalNone {
		t.Fatalf("expected resolve cmd and modalNone after choosing fallback '1', got cmd=%v modal=%v", cmd != nil, m.modal)
	}
}

func TestConflictResolver_LayoutAlignmentAndResponsive(t *testing.T) {
	raw := strings.Join([]string{
		"line 1",
		"<<<<<<< HEAD",
		"ours := \"hello\"",
		"=======",
		"theirs := \"world\"",
		">>>>>>> feat/ui",
		"line 2",
		"",
	}, "\n")

	for _, sz := range []struct{ w, h int }{{80, 24}, {120, 36}} {
		m := setupLoadedTestModel()
		updated, _ := m.Update(tea.WindowSizeMsg{Width: sz.w, Height: sz.h})
		m = updated.(Model)
		m.openConflictResolver("main.go", raw, "v1", false)

		modal := m.renderConflictResolverModal()
		plain := ansiSeqRe.ReplaceAllString(modal, "")
		if strings.Contains(plain, "<<<<<<<") || strings.Contains(plain, ">>>>>>>") {
			t.Errorf("%dx%d: conflict modal leaked raw markers:\n%s", sz.w, sz.h, plain)
		}
		if !strings.Contains(plain, "SUA VERSAO") || !strings.Contains(plain, "VERSAO RECEBIDA") {
			t.Errorf("%dx%d: conflict modal missing clear Portuguese headers:\n%s", sz.w, sz.h, plain)
		}

		// Extract inner box rendered at modalW x modalH
		modalW := max(40, sz.w-4)
		modalH := max(10, sz.h-2)
		_ = modalW
		_ = modalH
		lines := strings.Split(plain, "\n")
		if len(lines) != sz.h {
			t.Errorf("%dx%d: rendered modal height = %d, want %d", sz.w, sz.h, len(lines), sz.h)
		}
	}
}

func TestConflictPreview_CleanSummaryInRightPane(t *testing.T) {
	m := setupLoadedTestModel()
	raw := strings.Join([]string{
		"top",
		"<<<<<<< HEAD",
		"ours code",
		"=======",
		"theirs code",
		">>>>>>> feat",
		"bottom",
	}, "\n")

	out := ansiSeqRe.ReplaceAllString(m.renderConflictPreview(raw, 72), "")
	if strings.Contains(out, "<<<<<<<") || strings.Contains(out, ">>>>>>>") {
		t.Fatalf("conflict preview leaked raw markers:\n%s", out)
	}
	for _, want := range []string{"1 conflito", "Sua versao", "Versao recebida", "ours code", "theirs code", "Enter"} {
		if !strings.Contains(out, want) {
			t.Errorf("conflict preview missing %q:\n%s", want, out)
		}
	}
}

func TestConflictResolver_ExternalModificationBlocksSaveAndCompares(t *testing.T) {
	m := setupLoadedTestModel()
	raw := "top\n<<<<<<< HEAD\nours\n=======\ntheirs\n>>>>>>> feat\nbottom\n"
	m.openConflictResolver("app.txt", raw, "ver-original", false)

	// Resolve block and simulate external modification error on save.
	updated, _ := m.Update(keyRune('1'))
	m = updated.(Model)
	updated, saveCmd := m.Update(keySpecial(tea.KeyEnter))
	m = updated.(Model)
	if saveCmd == nil {
		t.Fatalf("expected saveCmd when resolved")
	}
	if m.modal != modalConflictResolver {
		t.Fatalf("expected modalConflictResolver to stay open until save completes")
	}

	updated, _ = m.Update(conflictSaveDoneMsg{
		path: "app.txt",
		err: &git.ConflictFileChangedError{
			Path:        "app.txt",
			DiskContent: "top\nedited externally\nbottom\n",
		},
	})
	m = updated.(Model)
	if m.modal != modalConflictResolver || !m.conflict.externallyModified {
		t.Fatalf("expected modal open with externallyModified=true")
	}

	// Saving again must be blocked.
	updated, blockedCmd := m.Update(keySpecial(tea.KeyEnter))
	m = updated.(Model)
	if blockedCmd != nil {
		t.Fatalf("expected nil cmd when trying to save externally modified conflict")
	}

	// Pressing 'c' shows comparison between loaded and disk contents.
	updated, _ = m.Update(keyRune('c'))
	m = updated.(Model)
	view := ansiSeqRe.ReplaceAllString(m.renderConflictResolverModal(), "")
	if !strings.Contains(view, "edited externally") || !strings.Contains(view, "Comparacao") {
		t.Fatalf("expected external diff comparison in modal:\n%s", view)
	}

	// Pressing 'r' triggers reload command.
	updated, reloadCmd := m.Update(keyRune('r'))
	_ = updated.(Model)
	if reloadCmd == nil {
		t.Fatalf("expected non-nil reload cmd on 'r'")
	}
}

func TestConflictResolver_IncompleteBlockDisablesGuidedSave(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		{
			name: "diff2 valid plus truncated",
			raw:  "<<<<<<< HEAD\na\n=======\nb\n>>>>>>> feat\nmid\n<<<<<<< HEAD\nx\n=======\ny\n",
		},
		{
			name: "diff3 valid plus truncated",
			raw:  "<<<<<<< HEAD\na\n||||||| base\n0\n=======\nb\n>>>>>>> feat\nmid\n<<<<<<< HEAD\nx\n||||||| base\n1\n=======\ny\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := setupLoadedTestModel()
			m.openConflictResolver("broken.txt", tc.raw, "v1", false)

			// Resolve the single complete block.
			updated, _ := m.Update(keyRune('1'))
			m = updated.(Model)

			modal := ansiSeqRe.ReplaceAllString(m.renderConflictResolverModal(), "")
			if strings.Contains(modal, "Enter para salvar") {
				t.Fatalf("modal must not advertise Enter para salvar when incomplete block exists:\n%s", modal)
			}
			if !strings.Contains(modal, "incompleto") {
				t.Fatalf("modal should warn about incomplete block:\n%s", modal)
			}

			updated, cmd := m.Update(keySpecial(tea.KeyEnter))
			m = updated.(Model)
			if cmd != nil {
				t.Fatalf("expected nil cmd on Enter with incomplete conflict block")
			}
			if m.modal != modalConflictResolver {
				t.Fatalf("expected modal to remain open")
			}
		})
	}

	// Only truncated block (0 complete blocks): fallback checkout --ours/--theirs must also be disabled.
	m := setupLoadedTestModel()
	m.openConflictResolver("only_broken.txt", "<<<<<<< HEAD\na\n=======\nb\n", "v1", false)
	for _, k := range []rune{'1', '2'} {
		_, cmd := m.Update(keyRune(k))
		if cmd != nil {
			t.Fatalf("expected fallback key %q blocked for malformed conflict file", string(k))
		}
	}
}
