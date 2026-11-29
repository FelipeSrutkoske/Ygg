package git

import (
	"errors"
	"strings"
)

var errUnresolvedConflicts = errors.New("existem blocos de conflito pendentes")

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
	LineEnding         string
	HasTrailingNewline bool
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

	for i, rawLine := range rawLines {
		line := strings.TrimSuffix(rawLine, "\r")
		lineNum := i + 1

		switch state {
		case stateNormal:
			if strings.HasPrefix(line, "<<<<<<<") {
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
			} else {
				normalBuf = append(normalBuf, line)
			}

		case stateOurs:
			rawBlockBuf = append(rawBlockBuf, line)
			switch {
			case strings.HasPrefix(line, "|||||||"):
				state = stateBase
			case strings.HasPrefix(line, "======="):
				state = stateTheirs
			default:
				curBlock.OursLines = append(curBlock.OursLines, line)
			}

		case stateBase:
			rawBlockBuf = append(rawBlockBuf, line)
			if strings.HasPrefix(line, "=======") {
				state = stateTheirs
			} else {
				curBlock.BaseLines = append(curBlock.BaseLines, line)
			}

		case stateTheirs:
			rawBlockBuf = append(rawBlockBuf, line)
			if strings.HasPrefix(line, ">>>>>>>") {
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
			} else {
				curBlock.TheirsLines = append(curBlock.TheirsLines, line)
			}
		}
	}

	if state != stateNormal && len(rawBlockBuf) > 0 {
		normalBuf = append(normalBuf, rawBlockBuf...)
	}
	flushNormal()

	return cf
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

// AllResolved reports whether every conflict block in the file has been resolved.
func (cf *ConflictFile) AllResolved() bool {
	return cf.ResolvedCount() == len(cf.Blocks)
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

// BuildResolvedContent reconstructs the resolved file text, returning an error if any block is unresolved.
func (cf *ConflictFile) BuildResolvedContent() (string, error) {
	if !cf.AllResolved() {
		return "", errUnresolvedConflicts
	}

	var outLines []string
	for _, seg := range cf.Segments {
		if !seg.IsBlock {
			outLines = append(outLines, seg.Lines...)
			continue
		}
		b := cf.Blocks[seg.BlockIdx]
		switch b.Choice {
		case ChoiceOurs:
			outLines = append(outLines, b.OursLines...)
		case ChoiceTheirs:
			outLines = append(outLines, b.TheirsLines...)
		case ChoiceBoth:
			outLines = append(outLines, b.OursLines...)
			outLines = append(outLines, b.TheirsLines...)
		default:
			return "", errUnresolvedConflicts
		}
	}

	if len(outLines) == 0 {
		return "", nil
	}
	res := strings.Join(outLines, cf.LineEnding)
	if cf.HasTrailingNewline {
		res += cf.LineEnding
	}
	return res, nil
}
