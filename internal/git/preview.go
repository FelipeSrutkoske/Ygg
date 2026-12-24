package git

import "fmt"

// FileAction identifies an index or working-tree operation on a single status entry.
type FileAction int

const (
	ActionStage FileAction = iota
	ActionUnstage
	ActionDiscard
)

// ActionEffectKind describes the expected Git index or working-tree state of a path after an action.
type ActionEffectKind int

const (
	EffectClean ActionEffectKind = iota
	EffectStagedModified
	EffectStagedAdded
	EffectStagedDeleted
	EffectStagedRenamed
	EffectStagedCopied
	EffectWorktreeModified
	EffectWorktreeDeleted
	EffectUntracked
	EffectRemovedFromDisk
)

// EntryPrediction holds the expected post-action state for a single path in Git status.
type EntryPrediction struct {
	Path       string
	OldPath    string
	IndexState ActionEffectKind
	WorkState  ActionEffectKind
}

// ActionPreview describes what will remain in the index and working copy if an action is executed.
type ActionPreview struct {
	Action      FileAction
	ActionLabel string
	Allowed     bool
	Reason      string
	IndexText   string
	WorkText    string
	Entries     []EntryPrediction
}

// PrimaryToggleAction reports whether the stage/unstage toggle stages or unstages the file.
func PrimaryToggleAction(f FileStatus) FileAction {
	if f.IsStaged && !f.IsUnstaged && !f.IsConflicted {
		return ActionUnstage
	}
	return ActionStage
}

// NeedsStagePreview reports whether stage/unstage should display a confirmation preview
// (renames, copies, and files with both staged and unstaged changes).
func NeedsStagePreview(f FileStatus) bool {
	return f.IndexStatus == 'R' || f.IndexStatus == 'C' || (f.IsStaged && f.IsUnstaged && !f.IsConflicted)
}

// PreviewFileAction predicts the resulting index and working-copy states for applying action to file.
func PreviewFileAction(f FileStatus, action FileAction) ActionPreview {
	switch action {
	case ActionStage:
		return previewStageAction(f)
	case ActionUnstage:
		return previewUnstageAction(f)
	case ActionDiscard:
		return previewDiscardAction(f)
	default:
		return ActionPreview{
			Action:  action,
			Allowed: false,
			Reason:  "acao desconhecida",
		}
	}
}

func renameLabel(f FileStatus) string {
	if f.OldPath != "" {
		return fmt.Sprintf("%s -> %s", f.OldPath, f.Path)
	}
	return f.Path
}

func previewStageAction(f FileStatus) ActionPreview {
	p := ActionPreview{
		Action:      ActionStage,
		ActionLabel: "Preparar (stage)",
		Allowed:     true,
	}

	if f.IsConflicted {
		p.IndexText = fmt.Sprintf("Conflito resolvido e preparado para %s", f.Path)
		p.WorkText = "Mantido como esta no disco"
		p.Entries = []EntryPrediction{{Path: f.Path, IndexState: EffectStagedModified, WorkState: EffectClean}}
		return p
	}

	switch {
	case f.IsUntracked:
		p.IndexText = fmt.Sprintf("Novo arquivo '%s' preparado no indice", f.Path)
		p.WorkText = "Limpo (sem alteracoes nao preparadas)"
		p.Entries = []EntryPrediction{{Path: f.Path, IndexState: EffectStagedAdded, WorkState: EffectClean}}

	case f.IndexStatus == 'A':
		switch f.WorkStatus {
		case 'D':
			p.IndexText = fmt.Sprintf("Novo arquivo '%s' removido do indice (ausente no disco)", f.Path)
			p.WorkText = "Limpo (arquivo ausente)"
			p.Entries = nil
		case 'M':
			p.IndexText = fmt.Sprintf("Novo arquivo '%s' preparado no indice com as edicoes atuais", f.Path)
			p.WorkText = "Limpo (sem alteracoes nao preparadas)"
			p.Entries = []EntryPrediction{{Path: f.Path, IndexState: EffectStagedAdded, WorkState: EffectClean}}
		default:
			p.Allowed = false
			p.Reason = "arquivo ja esta totalmente preparado no indice"
			p.IndexText = fmt.Sprintf("Novo arquivo '%s' permanece preparado no indice", f.Path)
			p.WorkText = "Limpo (sem alteracoes nao preparadas)"
			p.Entries = []EntryPrediction{{Path: f.Path, IndexState: EffectStagedAdded, WorkState: EffectClean}}
		}

	case f.IndexStatus == 'R':
		switch f.WorkStatus {
		case 'D':
			p.IndexText = fmt.Sprintf("Exclusao de '%s' preparada no indice ('%s' removido)", f.OldPath, f.Path)
			p.WorkText = "Limpo (origem e destino ausentes)"
			p.Entries = []EntryPrediction{{Path: f.OldPath, IndexState: EffectStagedDeleted, WorkState: EffectClean}}
		case 'M':
			p.IndexText = fmt.Sprintf("Renomeacao '%s' preparada com as edicoes atuais (ou exclusao + adicao se muito alterado)", renameLabel(f))
			p.WorkText = "Limpo (sem alteracoes nao preparadas)"
			p.Entries = []EntryPrediction{{Path: f.Path, OldPath: f.OldPath, IndexState: EffectStagedRenamed, WorkState: EffectClean}}
		default:
			p.Allowed = false
			p.Reason = "renomeacao ja esta totalmente preparada no indice"
			p.IndexText = fmt.Sprintf("Renomeacao '%s' permanece preparada no indice", renameLabel(f))
			p.WorkText = "Limpo (sem alteracoes nao preparadas)"
			p.Entries = []EntryPrediction{{Path: f.Path, OldPath: f.OldPath, IndexState: EffectStagedRenamed, WorkState: EffectClean}}
		}

	case f.IndexStatus == 'C':
		if f.WorkStatus == 'D' {
			p.IndexText = fmt.Sprintf("Copia '%s' removida do indice (origem '%s' intacta)", f.Path, f.OldPath)
			p.WorkText = "Limpo (origem intacta)"
			p.Entries = nil
		} else {
			p.IndexText = fmt.Sprintf("Copia '%s' preparada no indice (origem '%s' intacta)", renameLabel(f), f.OldPath)
			p.WorkText = "Limpo (sem alteracoes nao preparadas)"
			p.Entries = []EntryPrediction{{Path: f.Path, OldPath: f.OldPath, IndexState: EffectStagedCopied, WorkState: EffectClean}}
		}

	case f.WorkStatus == 'D':
		p.IndexText = fmt.Sprintf("Exclusao de '%s' preparada no indice", f.Path)
		p.WorkText = "Limpo (arquivo ausente)"
		p.Entries = []EntryPrediction{{Path: f.Path, IndexState: EffectStagedDeleted, WorkState: EffectClean}}

	case f.IsStaged && f.IsUnstaged:
		p.IndexText = fmt.Sprintf("Modificacao de '%s' preparada com edicoes anteriores e atuais", f.Path)
		p.WorkText = "Limpo (sem alteracoes nao preparadas)"
		p.Entries = []EntryPrediction{{Path: f.Path, IndexState: EffectStagedModified, WorkState: EffectClean}}

	case f.IsUnstaged:
		p.IndexText = fmt.Sprintf("Modificacao de '%s' preparada no indice", f.Path)
		p.WorkText = "Limpo (sem alteracoes nao preparadas)"
		p.Entries = []EntryPrediction{{Path: f.Path, IndexState: EffectStagedModified, WorkState: EffectClean}}

	default:
		p.Allowed = false
		p.Reason = "arquivo ja esta totalmente preparado no indice"
		p.IndexText = fmt.Sprintf("Alteracao de '%s' permanece preparada", f.Path)
		p.WorkText = "Limpo (sem alteracoes nao preparadas)"
	}

	return p
}

func previewUnstageAction(f FileStatus) ActionPreview {
	p := ActionPreview{
		Action:      ActionUnstage,
		ActionLabel: "Remover do indice (unstage)",
		Allowed:     f.IsStaged && !f.IsConflicted,
	}
	if !p.Allowed {
		p.Reason = "arquivo nao possui alteracoes preparadas no indice"
		p.IndexText = "Inalterado (sem alteracoes preparadas)"
		p.WorkText = "Inalterado no disco"
		return p
	}

	switch {
	case f.IndexStatus == 'R' && f.OldPath != "":
		p.IndexText = fmt.Sprintf("Limpo ('%s' restaurado ao HEAD; '%s' fora do indice)", f.OldPath, f.Path)
		if f.WorkStatus == 'D' {
			p.WorkText = fmt.Sprintf("'%s' ausente no disco (exclusao nao preparada); '%s' ausente", f.OldPath, f.Path)
			p.Entries = []EntryPrediction{
				{Path: f.OldPath, IndexState: EffectClean, WorkState: EffectWorktreeDeleted},
			}
		} else {
			p.WorkText = fmt.Sprintf("'%s' ausente no disco (exclusao nao preparada); '%s' mantido como nao rastreado", f.OldPath, f.Path)
			p.Entries = []EntryPrediction{
				{Path: f.OldPath, IndexState: EffectClean, WorkState: EffectWorktreeDeleted},
				{Path: f.Path, IndexState: EffectClean, WorkState: EffectUntracked},
			}
		}

	case f.IndexStatus == 'C' && f.OldPath != "":
		p.IndexText = fmt.Sprintf("Limpo ('%s' removido do indice; origem '%s' intacta)", f.Path, f.OldPath)
		if f.WorkStatus == 'D' {
			p.WorkText = fmt.Sprintf("Origem '%s' intacta; '%s' ausente no disco", f.OldPath, f.Path)
			p.Entries = nil
		} else {
			p.WorkText = fmt.Sprintf("Origem '%s' intacta; '%s' mantido como nao rastreado", f.OldPath, f.Path)
			p.Entries = []EntryPrediction{
				{Path: f.Path, IndexState: EffectClean, WorkState: EffectUntracked},
			}
		}

	case f.IndexStatus == 'A':
		p.IndexText = fmt.Sprintf("Limpo ('%s' removido do indice)", f.Path)
		if f.WorkStatus == 'D' {
			p.WorkText = fmt.Sprintf("'%s' ausente no disco", f.Path)
			p.Entries = nil
		} else {
			p.WorkText = fmt.Sprintf("'%s' mantido no disco como nao rastreado", f.Path)
			p.Entries = []EntryPrediction{{Path: f.Path, IndexState: EffectClean, WorkState: EffectUntracked}}
		}

	case f.IndexStatus == 'D':
		p.IndexText = fmt.Sprintf("Limpo ('%s' restaurado ao HEAD no indice)", f.Path)
		p.WorkText = fmt.Sprintf("'%s' ausente no disco (exclusao nao preparada)", f.Path)
		p.Entries = []EntryPrediction{{Path: f.Path, IndexState: EffectClean, WorkState: EffectWorktreeDeleted}}

	case f.WorkStatus == 'D':
		p.IndexText = fmt.Sprintf("Limpo ('%s' restaurado ao HEAD no indice)", f.Path)
		p.WorkText = fmt.Sprintf("'%s' ausente no disco (exclusao nao preparada)", f.Path)
		p.Entries = []EntryPrediction{{Path: f.Path, IndexState: EffectClean, WorkState: EffectWorktreeDeleted}}

	default:
		p.IndexText = fmt.Sprintf("Limpo ('%s' restaurado ao HEAD no indice)", f.Path)
		p.WorkText = fmt.Sprintf("Edicoes atuais de '%s' mantidas na copia de trabalho (nao preparadas)", f.Path)
		p.Entries = []EntryPrediction{{Path: f.Path, IndexState: EffectClean, WorkState: EffectWorktreeModified}}
	}

	return p
}

func previewDiscardAction(f FileStatus) ActionPreview {
	p := ActionPreview{
		Action:      ActionDiscard,
		ActionLabel: "Descartar alteracoes",
		Allowed:     true,
	}

	if f.IsStagedOnlyTracked() {
		p.Allowed = false
		p.Reason = ErrStagedOnlyDiscard.Error()
		p.IndexText = fmt.Sprintf("Inalterado (alteracao preparada de '%s' preservada no indice)", renameLabel(f))
		p.WorkText = "Inalterado (remova do indice antes de descartar)"
		return p
	}

	switch {
	case f.IsUntracked:
		p.IndexText = "Sem alteracoes no indice"
		p.WorkText = fmt.Sprintf("Arquivo nao rastreado '%s' sera removido permanentemente do disco", f.Path)
		p.Entries = nil

	case f.IsStaged && !f.IsUnstaged && f.IndexStatus == 'A':
		p.IndexText = fmt.Sprintf("Removido do indice e do disco ('%s')", f.Path)
		p.WorkText = fmt.Sprintf("Novo arquivo '%s' sera excluido permanentemente do disco", f.Path)
		p.Entries = nil

	case f.IsStaged && f.IsUnstaged && f.IndexStatus == 'R':
		p.IndexText = fmt.Sprintf("Renomeacao '%s' preservada no indice (staged)", renameLabel(f))
		p.WorkText = fmt.Sprintf("Apenas as alteracoes da copia de trabalho em '%s' serao descartadas (volta a versao preparada)", f.Path)
		p.Entries = []EntryPrediction{{Path: f.Path, OldPath: f.OldPath, IndexState: EffectStagedRenamed, WorkState: EffectClean}}

	case f.IsStaged && f.IsUnstaged && f.IndexStatus == 'C':
		p.IndexText = fmt.Sprintf("Copia '%s' preservada no indice (staged)", renameLabel(f))
		p.WorkText = fmt.Sprintf("Apenas as alteracoes da copia de trabalho em '%s' serao descartadas (volta a versao preparada)", f.Path)
		p.Entries = []EntryPrediction{{Path: f.Path, OldPath: f.OldPath, IndexState: EffectStagedCopied, WorkState: EffectClean}}

	case f.IsStaged && f.IsUnstaged && f.IndexStatus == 'A':
		p.IndexText = fmt.Sprintf("Adicao de '%s' preservada no indice (staged)", f.Path)
		p.WorkText = fmt.Sprintf("Apenas as alteracoes da copia de trabalho em '%s' serao descartadas (volta a versao preparada)", f.Path)
		p.Entries = []EntryPrediction{{Path: f.Path, IndexState: EffectStagedAdded, WorkState: EffectClean}}

	case f.IsStaged && f.IsUnstaged:
		p.IndexText = fmt.Sprintf("As alteracoes ja preparadas de '%s' no indice (staged) serao preservadas", f.Path)
		p.WorkText = fmt.Sprintf("Apenas as alteracoes da copia de trabalho em '%s' serao descartadas (volta a versao preparada)", f.Path)
		p.Entries = []EntryPrediction{{Path: f.Path, IndexState: EffectStagedModified, WorkState: EffectClean}}

	default:
		p.IndexText = "Limpo (sem alteracoes preparadas no indice)"
		p.WorkText = fmt.Sprintf("Alteracoes da copia de trabalho em '%s' serao descartadas (restaurado do indice/HEAD)", f.Path)
		p.Entries = nil
	}

	return p
}
