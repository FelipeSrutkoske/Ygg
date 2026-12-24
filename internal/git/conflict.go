package git

import (
	"errors"
	"strings"
)

var (
	errUnresolvedConflicts = errors.New("existem blocos de conflito pendentes")
	// ErrMalformedConflict indicates incomplete or malformed conflict markers that require manual review.
	ErrMalformedConflict = errors.New("existem blocos de conflito incompletos ou malformados; revise manualmente no $EDITOR")
)

// ConflictIssue describes an incomplete or malformed conflict marker region.
type ConflictIssue struct {
	StartLine int
	Message   string
}

// ConflictChoice represents the resolution selected for a single conflict block.
type ConflictChoice int

const (
	ChoiceUnresolved ConflictChoice = iota
	ChoiceOurs
	ChoiceTheirs
	ChoiceBoth
)

// ConflictBlock holds one conflict region parsed from Git conflict markers.
type ConflictBlock struct {
	Index       int
	StartLine   int
	EndLine     int
	OursLabel   string
	TheirsLabel string
	BaseLines   []string
	OursLines   []string
	TheirsLines []string
	Choice      ConflictChoice
}

// ConflictSegment represents either an untouched slice of lines or a conflict block.
type ConflictSegment struct {
	IsBlock  bool
	BlockIdx int
	Lines    []string
}

// ConflictFile models a conflicted file as ordered segments and interactive conflict blocks.
type ConflictFile struct {
	Path               string
	Segments           []ConflictSegment
	Blocks             []ConflictBlock
	Issues             []ConflictIssue
	LineEnding         string
	HasTrailingNewline bool
}

func isConflictStartMarker(line string) bool {
	return line == "<<<<<<<" || strings.HasPrefix(line, "<<<<<<< ")
}

func isConflictBaseMarker(line string) bool {
	return line == "|||||||" || strings.HasPrefix(line, "||||||| ")
}

func isConflictSepMarker(line string) bool {
	return line == "======="
}

func isConflictEndMarker(line string) bool {
	return line == ">>>>>>>" || strings.HasPrefix(line, ">>>>>>> ")
}

// ParseConflictFile parses standard diff2 and diff3/zdiff3 conflict markers from content.
func ParseConflictFile(path, content string) ConflictFile {
	lineEnding := "\n"
	if strings.Contains(content, "\r\n") {
		lineEnding = "\r\n"
	}
	hasTrailing := strings.HasSuffix(content, "\n")

	rawLines := strings.Split(content, "\n")
	if hasTrailing && len(rawLines) > 0 && rawLines[len(rawLines)-1] == "" {
		rawLines = rawLines[:len(rawLines)-1]
	}

	cf := ConflictFile{
		Path:               path,
		LineEnding:         lineEnding,
		HasTrailingNewline: hasTrailing,
	}

	const (
		stateNormal = iota
		stateOurs
		stateBase
		stateTheirs
	)

	state := stateNormal
	var normalBuf []string
	var rawBlockBuf []string
	var curBlock ConflictBlock

	flushNormal := func() {
		if len(normalBuf) == 0 {
			return
		}
		copied := make([]string, len(normalBuf))
		copy(copied, normalBuf)
		cf.Segments = append(cf.Segments, ConflictSegment{
			IsBlock: false,
			Lines:   copied,
		})
		normalBuf = normalBuf[:0]
	}

	addIssue := func(lineNum int, msg string) {
		cf.Issues = append(cf.Issues, ConflictIssue{
			StartLine: lineNum,
			Message:   msg,
		})
	}

	startBlock := func(line string, lineNum int) {
		flushNormal()
		label := strings.TrimSpace(strings.TrimPrefix(line, "<<<<<<<"))
		if label == "" {
			label = "HEAD"
		}
		curBlock = ConflictBlock{
			Index:     len(cf.Blocks),
			StartLine: lineNum,
			OursLabel: label,
		}
		rawBlockBuf = []string{line}
		state = stateOurs
	}

	for i, rawLine := range rawLines {
		line := strings.TrimSuffix(rawLine, "\r")
		lineNum := i + 1

		switch state {
		case stateNormal:
			switch {
			case isConflictStartMarker(line):
				startBlock(line, lineNum)
			case isConflictBaseMarker(line):
				addIssue(lineNum, "marcador diff3 '|||||||' sem abertura '<<<<<<<'")
				normalBuf = append(normalBuf, line)
			case isConflictSepMarker(line):
				addIssue(lineNum, "separador '=======' sem abertura '<<<<<<<'")
				normalBuf = append(normalBuf, line)
			case isConflictEndMarker(line):
				addIssue(lineNum, "marcador final '>>>>>>>' sem abertura '<<<<<<<'")
				normalBuf = append(normalBuf, line)
			default:
				normalBuf = append(normalBuf, line)
			}

		case stateOurs:
			switch {
			case isConflictStartMarker(line):
				addIssue(curBlock.StartLine, "bloco de conflito incompleto antes de novo marcador '<<<<<<<'")
				normalBuf = append(normalBuf, rawBlockBuf...)
				rawBlockBuf = nil
				curBlock = ConflictBlock{}
				startBlock(line, lineNum)
			case isConflictEndMarker(line):
				rawBlockBuf = append(rawBlockBuf, line)
				addIssue(curBlock.StartLine, "bloco de conflito sem separador '======='")
				normalBuf = append(normalBuf, rawBlockBuf...)
				rawBlockBuf = nil
				curBlock = ConflictBlock{}
				state = stateNormal
			case isConflictBaseMarker(line):
				rawBlockBuf = append(rawBlockBuf, line)
				state = stateBase
			case isConflictSepMarker(line):
				rawBlockBuf = append(rawBlockBuf, line)
				state = stateTheirs
			default:
				rawBlockBuf = append(rawBlockBuf, line)
				curBlock.OursLines = append(curBlock.OursLines, line)
			}

		case stateBase:
			switch {
			case isConflictStartMarker(line):
				addIssue(curBlock.StartLine, "bloco de conflito diff3 incompleto antes de novo marcador '<<<<<<<'")
				normalBuf = append(normalBuf, rawBlockBuf...)
				rawBlockBuf = nil
				curBlock = ConflictBlock{}
				startBlock(line, lineNum)
			case isConflictBaseMarker(line):
				rawBlockBuf = append(rawBlockBuf, line)
				addIssue(lineNum, "marcador diff3 '|||||||' duplicado no bloco")
			case isConflictEndMarker(line):
				rawBlockBuf = append(rawBlockBuf, line)
				addIssue(curBlock.StartLine, "bloco de conflito diff3 sem separador '======='")
				normalBuf = append(normalBuf, rawBlockBuf...)
				rawBlockBuf = nil
				curBlock = ConflictBlock{}
				state = stateNormal
			case isConflictSepMarker(line):
				rawBlockBuf = append(rawBlockBuf, line)
				state = stateTheirs
			default:
				rawBlockBuf = append(rawBlockBuf, line)
				curBlock.BaseLines = append(curBlock.BaseLines, line)
			}

		case stateTheirs:
			switch {
			case isConflictStartMarker(line):
				addIssue(curBlock.StartLine, "bloco de conflito sem marcador final '>>>>>>>' antes de novo '<<<<<<<'")
				normalBuf = append(normalBuf, rawBlockBuf...)
				rawBlockBuf = nil
				curBlock = ConflictBlock{}
				startBlock(line, lineNum)
			case isConflictBaseMarker(line):
				rawBlockBuf = append(rawBlockBuf, line)
				addIssue(lineNum, "marcador diff3 '|||||||' inesperado apos '======='")
			case isConflictSepMarker(line):
				rawBlockBuf = append(rawBlockBuf, line)
				addIssue(lineNum, "separador '=======' duplicado no bloco")
			case isConflictEndMarker(line):
				rawBlockBuf = append(rawBlockBuf, line)
				label := strings.TrimSpace(strings.TrimPrefix(line, ">>>>>>>"))
				if label == "" {
					label = "incoming"
				}
				curBlock.TheirsLabel = label
				curBlock.EndLine = lineNum
				idx := len(cf.Blocks)
				curBlock.Index = idx
				cf.Blocks = append(cf.Blocks, curBlock)
				cf.Segments = append(cf.Segments, ConflictSegment{
					IsBlock:  true,
					BlockIdx: idx,
				})
				curBlock = ConflictBlock{}
				rawBlockBuf = nil
				state = stateNormal
			default:
				rawBlockBuf = append(rawBlockBuf, line)
				curBlock.TheirsLines = append(curBlock.TheirsLines, line)
			}
		}
	}

	if state != stateNormal && len(rawBlockBuf) > 0 {
		switch state {
		case stateOurs:
			addIssue(curBlock.StartLine, "bloco de conflito incompleto (faltam '=======' e '>>>>>>>')")
		case stateBase:
			addIssue(curBlock.StartLine, "bloco de conflito diff3 incompleto (faltam '=======' e '>>>>>>>')")
		case stateTheirs:
			addIssue(curBlock.StartLine, "bloco de conflito incompleto (falta marcador final '>>>>>>>')")
		}
		normalBuf = append(normalBuf, rawBlockBuf...)
	}
	flushNormal()

	return cf
}

// HasIssues reports whether incomplete or malformed conflict markers were detected.
func (cf *ConflictFile) HasIssues() bool {
	return len(cf.Issues) > 0
}

// ResolvedCount returns how many conflict blocks have a non-empty resolution choice.
func (cf *ConflictFile) ResolvedCount() int {
	count := 0
	for _, b := range cf.Blocks {
		if b.Choice != ChoiceUnresolved {
			count++
		}
	}
	return count
}

// AllResolved reports whether every conflict block in the file has been resolved without marker issues.
func (cf *ConflictFile) AllResolved() bool {
	return !cf.HasIssues() && cf.ResolvedCount() == len(cf.Blocks)
}

// NextUnresolved searches circularly from `from` for the next unresolved block index, or -1 if none.
func (cf *ConflictFile) NextUnresolved(from int) int {
	n := len(cf.Blocks)
	if n == 0 {
		return -1
	}
	if from < 0 {
		from = 0
	}
	for offset := 0; offset < n; offset++ {
		idx := (from + offset) % n
		if cf.Blocks[idx].Choice == ChoiceUnresolved {
			return idx
		}
	}
	return -1
}

// ResolveBlock sets the choice for block idx when idx is within bounds.
func (cf *ConflictFile) ResolveBlock(idx int, choice ConflictChoice) {
	if idx < 0 || idx >= len(cf.Blocks) {
		return
	}
	cf.Blocks[idx].Choice = choice
}

// ResolveAll sets the given choice on every conflict block.
func (cf *ConflictFile) ResolveAll(choice ConflictChoice) {
	for i := range cf.Blocks {
		cf.Blocks[i].Choice = choice
	}
}

// ConflictSummary holds explicit counts of resolved, pending, and incomplete conflict regions.
type ConflictSummary struct {
	TotalBlocks      int
	ResolvedBlocks   int
	PendingBlocks    int
	IncompleteBlocks int
}

// Summary returns counts of total, resolved, pending, and incomplete conflict blocks.
func (cf *ConflictFile) Summary() ConflictSummary {
	resolved := cf.ResolvedCount()
	total := len(cf.Blocks)
	return ConflictSummary{
		TotalBlocks:      total,
		ResolvedBlocks:   resolved,
		PendingBlocks:    total - resolved,
		IncompleteBlocks: len(cf.Issues),
	}
}

func (cf *ConflictFile) buildWithSelector(selectLines func(ConflictBlock) []string) string {
	var outLines []string
	for _, seg := range cf.Segments {
		if !seg.IsBlock {
			outLines = append(outLines, seg.Lines...)
			continue
		}
		outLines = append(outLines, selectLines(cf.Blocks[seg.BlockIdx])...)
	}
	if len(outLines) == 0 {
		return ""
	}
	res := strings.Join(outLines, cf.LineEnding)
	if cf.HasTrailingNewline {
		res += cf.LineEnding
	}
	return res
}

// BuildOriginContents reconstructs full file contents keeping only ours or only theirs for every complete block.
func (cf *ConflictFile) BuildOriginContents() (ours, theirs string) {
	ours = cf.buildWithSelector(func(b ConflictBlock) []string { return b.OursLines })
	theirs = cf.buildWithSelector(func(b ConflictBlock) []string { return b.TheirsLines })
	return ours, theirs
}

// BuildResolvedContent reconstructs the resolved file text, returning an error if any block is unresolved or malformed.
func (cf *ConflictFile) BuildResolvedContent() (string, error) {
	if cf.HasIssues() {
		return "", ErrMalformedConflict
	}
	if !cf.AllResolved() {
		return "", errUnresolvedConflicts
	}

	res := cf.buildWithSelector(func(b ConflictBlock) []string {
		switch b.Choice {
		case ChoiceOurs:
			return b.OursLines
		case ChoiceTheirs:
			return b.TheirsLines
		case ChoiceBoth:
			combined := make([]string, 0, len(b.OursLines)+len(b.TheirsLines))
			combined = append(combined, b.OursLines...)
			combined = append(combined, b.TheirsLines...)
			return combined
		default:
			return nil
		}
	})
	return res, nil
}
