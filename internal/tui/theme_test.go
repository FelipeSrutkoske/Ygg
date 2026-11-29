package tui

import "testing"

func TestAvailableThemes_AllBuildValidStyles(t *testing.T) {
	themes := availableThemes()
	if len(themes) < 13 {
		t.Fatalf("expected at least 13 built-in themes, got %d", len(themes))
	}

	seen := make(map[string]bool)
	for _, th := range themes {
		if th.ID == "" || th.Name == "" || th.ChromaStyle == "" {
			t.Fatalf("incomplete theme definition: %+v", th)
		}
		if seen[th.ID] {
			t.Fatalf("duplicate theme ID %q", th.ID)
		}
		seen[th.ID] = true

		resolved := lookupTheme(th.ID)
		if resolved.ID != th.ID {
			t.Fatalf("lookupTheme(%q) = %q, want %q", th.ID, resolved.ID, th.ID)
		}
		st := stylesForTheme(resolved)
		if st.theme.ID != th.ID {
			t.Fatalf("stylesForTheme(%q) did not record theme ID", th.ID)
		}
		if st.branchBadge.Render("main") == "" {
			t.Fatalf("stylesForTheme(%q) rendered empty badge", th.ID)
		}
	}

	fallback := lookupTheme("non-existent-theme")
	if fallback.ID != "charm" {
		t.Fatalf("expected unknown theme to fall back to 'charm', got %q", fallback.ID)
	}
	if idx := themeIndex("CATPPUCCIN"); idx <= 0 {
		t.Fatalf("expected case-insensitive themeIndex for CATPPUCCIN, got %d", idx)
	}
}
