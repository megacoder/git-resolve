package conflict

import (
	"fmt"
	"strings"
)

// DefaultMinMarkerLen is the default minimum number of repeated marker
// characters (<, |, =, >) recognized as a conflict marker. Setting this to 5
// supports standard Git 7-character markers (<<<<<<<), Git's configurable
// longer markers, and 5-character markers (<<<<<).
const DefaultMinMarkerLen = 5

// Line represents a single line from the input along with its exact line ending
// ("\n", "\r\n", or "" for a final line without a trailing newline).
type Line struct {
	Text   string
	Ending string
}

// String returns the line reconstructed with its original line ending.
func (l Line) String() string {
	return l.Text + l.Ending
}

// Conflict represents a single conflict block delimited by Git/diff conflict markers.
type Conflict struct {
	Index       int    // 1-based conflict index within the document
	StartLine   int    // 1-based line number of the opening <<<<<<< marker
	EndLine     int    // 1-based line number of the closing >>>>>>> marker
	MarkerLen   int    // number of repeated characters in this conflict's markers
	OursLabel   string // optional label on the opening marker (e.g. "HEAD")
	BaseLabel   string // optional label on the diff3 base marker
	TheirsLabel string // optional label on the closing marker (e.g. "feature-branch")
	HasBase     bool   // true when a diff3/zdiff3 ||||||| section is present
	Ours        []Line // lines belonging to "mine" / "ours"
	Base        []Line // lines belonging to common ancestor (when HasBase is true)
	Theirs      []Line // lines belonging to "theirs"
	Raw         []Line // original conflict lines including markers
}

// Segment is either a run of plain (non-conflicted) lines or a single Conflict.
type Segment struct {
	Plain    []Line
	Conflict *Conflict
}

// IsConflict reports whether the segment represents a conflict block.
func (s Segment) IsConflict() bool {
	return s.Conflict != nil
}

// ContextLine pairs a 1-based line number with its text (without line ending).
type ContextLine struct {
	LineNum int
	Text    string
}

// Document is the parsed representation of an input file.
type Document struct {
	Segments  []Segment
	Conflicts []*Conflict
	Lines     []Line
}

// ParseOptions configures conflict marker parsing.
type ParseOptions struct {
	// MinMarkerLen sets the minimum marker length (defaults to DefaultMinMarkerLen when <= 0).
	MinMarkerLen int
}

// ParseError describes a malformed or unclosed conflict marker block.
type ParseError struct {
	Line    int
	Message string
}

func (e *ParseError) Error() string {
	return fmt.Sprintf("line %d: %s", e.Line, e.Message)
}

type parseState int

const (
	stateNormal parseState = iota
	stateOurs
	stateBase
	stateTheirs
)

// Parse scans raw input text and parses all conflict blocks into a Document.
// It supports both standard 2-way Git markers (<<< / === / >>>) and diff3/zdiff3
// 3-way markers (<<< / ||| / === / >>>), while preserving exact line endings.
func Parse(input string, opts ParseOptions) (*Document, error) {
	minLen := opts.MinMarkerLen
	if minLen <= 0 {
		minLen = DefaultMinMarkerLen
	}

	lines := splitLines(input)
	doc := &Document{
		Lines: lines,
	}

	state := stateNormal
	var plainBuf []Line
	var current *Conflict

	flushPlain := func() {
		if len(plainBuf) > 0 {
			doc.Segments = append(doc.Segments, Segment{Plain: plainBuf})
			plainBuf = nil
		}
	}

	for idx, line := range lines {
		lineNum := idx + 1

		switch state {
		case stateNormal:
			if mLen, label, ok := matchOpenMarker(line.Text, minLen); ok {
				flushPlain()
				current = &Conflict{
					Index:     len(doc.Conflicts) + 1,
					StartLine: lineNum,
					MarkerLen: mLen,
					OursLabel: label,
					Raw:       []Line{line},
				}
				state = stateOurs
				continue
			}
			plainBuf = append(plainBuf, line)

		case stateOurs:
			current.Raw = append(current.Raw, line)

			if label, ok := matchBaseMarker(line.Text, current.MarkerLen); ok {
				current.HasBase = true
				current.BaseLabel = label
				state = stateBase
				continue
			}
			if matchSepMarker(line.Text, current.MarkerLen) {
				state = stateTheirs
				continue
			}
			if mLen, _, ok := matchOpenMarker(line.Text, minLen); ok && mLen == current.MarkerLen {
				return nil, &ParseError{
					Line:    lineNum,
					Message: fmt.Sprintf("unexpected nested opening marker inside conflict started at line %d", current.StartLine),
				}
			}
			if _, ok := matchCloseMarker(line.Text, current.MarkerLen); ok {
				return nil, &ParseError{
					Line:    lineNum,
					Message: fmt.Sprintf("closing marker found before separator '===' for conflict started at line %d", current.StartLine),
				}
			}
			current.Ours = append(current.Ours, line)

		case stateBase:
			current.Raw = append(current.Raw, line)

			if matchSepMarker(line.Text, current.MarkerLen) {
				state = stateTheirs
				continue
			}
			if _, ok := matchBaseMarker(line.Text, current.MarkerLen); ok {
				return nil, &ParseError{
					Line:    lineNum,
					Message: fmt.Sprintf("duplicate base marker inside conflict started at line %d", current.StartLine),
				}
			}
			if _, ok := matchCloseMarker(line.Text, current.MarkerLen); ok {
				return nil, &ParseError{
					Line:    lineNum,
					Message: fmt.Sprintf("closing marker found before separator '===' for conflict started at line %d", current.StartLine),
				}
			}
			current.Base = append(current.Base, line)

		case stateTheirs:
			current.Raw = append(current.Raw, line)

			if label, ok := matchCloseMarker(line.Text, current.MarkerLen); ok {
				current.EndLine = lineNum
				current.TheirsLabel = label
				doc.Conflicts = append(doc.Conflicts, current)
				doc.Segments = append(doc.Segments, Segment{Conflict: current})
				current = nil
				state = stateNormal
				continue
			}
			if matchSepMarker(line.Text, current.MarkerLen) {
				return nil, &ParseError{
					Line:    lineNum,
					Message: fmt.Sprintf("duplicate separator marker inside conflict started at line %d", current.StartLine),
				}
			}
			if mLen, _, ok := matchOpenMarker(line.Text, minLen); ok && mLen == current.MarkerLen {
				return nil, &ParseError{
					Line:    lineNum,
					Message: fmt.Sprintf("unexpected nested opening marker inside conflict started at line %d", current.StartLine),
				}
			}
			current.Theirs = append(current.Theirs, line)
		}
	}

	if state != stateNormal && current != nil {
		return nil, &ParseError{
			Line:    current.StartLine,
			Message: "unclosed conflict block (reached end of file without matching closing marker)",
		}
	}

	flushPlain()
	return doc, nil
}

// ContextBefore returns up to maxLines lines immediately preceding the given conflict.
func (d *Document) ContextBefore(c *Conflict, maxLines int) []ContextLine {
	if c == nil || maxLines <= 0 || c.StartLine <= 1 {
		return nil
	}
	endIdx := c.StartLine - 1 // exclusive 0-based index (c.StartLine is 1-based)
	startIdx := endIdx - maxLines
	if startIdx < 0 {
		startIdx = 0
	}
	out := make([]ContextLine, 0, endIdx-startIdx)
	for i := startIdx; i < endIdx && i < len(d.Lines); i++ {
		out = append(out, ContextLine{
			LineNum: i + 1,
			Text:    d.Lines[i].Text,
		})
	}
	return out
}

// ContextAfter returns up to maxLines lines immediately following the given conflict.
func (d *Document) ContextAfter(c *Conflict, maxLines int) []ContextLine {
	if c == nil || maxLines <= 0 || c.EndLine >= len(d.Lines) {
		return nil
	}
	startIdx := c.EndLine // 0-based index of the line after EndLine
	endIdx := startIdx + maxLines
	if endIdx > len(d.Lines) {
		endIdx = len(d.Lines)
	}
	out := make([]ContextLine, 0, endIdx-startIdx)
	for i := startIdx; i < endIdx; i++ {
		out = append(out, ContextLine{
			LineNum: i + 1,
			Text:    d.Lines[i].Text,
		})
	}
	return out
}

// splitLines splits input into Lines preserving exact line endings ("\r\n", "\n", or "").
func splitLines(input string) []Line {
	if input == "" {
		return nil
	}
	var lines []Line
	start := 0
	for i := 0; i < len(input); i++ {
		if input[i] == '\n' {
			if i > start && input[i-1] == '\r' {
				lines = append(lines, Line{
					Text:   input[start : i-1],
					Ending: "\r\n",
				})
			} else {
				lines = append(lines, Line{
					Text:   input[start:i],
					Ending: "\n",
				})
			}
			start = i + 1
		}
	}
	if start < len(input) {
		lines = append(lines, Line{
			Text:   input[start:],
			Ending: "",
		})
	}
	return lines
}

// countLeading returns the number of consecutive occurrences of ch at the start of s.
func countLeading(s string, ch byte) int {
	n := 0
	for n < len(s) && s[n] == ch {
		n++
	}
	return n
}

// matchOpenMarker matches a line starting with at least minLen '<' characters,
// followed by end-of-line or whitespace + optional label.
func matchOpenMarker(text string, minLen int) (int, string, bool) {
	n := countLeading(text, '<')
	if n < minLen {
		return 0, "", false
	}
	rest := text[n:]
	if rest == "" {
		return n, "", true
	}
	if rest[0] == ' ' || rest[0] == '\t' {
		return n, strings.TrimSpace(rest), true
	}
	return 0, "", false
}

// matchBaseMarker matches a line starting with exactly markerLen '|' characters,
// followed by end-of-line or whitespace + optional label.
func matchBaseMarker(text string, markerLen int) (string, bool) {
	n := countLeading(text, '|')
	if n != markerLen {
		return "", false
	}
	rest := text[n:]
	if rest == "" {
		return "", true
	}
	if rest[0] == ' ' || rest[0] == '\t' {
		return strings.TrimSpace(rest), true
	}
	return "", false
}

// matchSepMarker matches a line containing exactly markerLen '=' characters
// and optional trailing horizontal whitespace.
func matchSepMarker(text string, markerLen int) bool {
	n := countLeading(text, '=')
	if n != markerLen {
		return false
	}
	rest := text[n:]
	return strings.Trim(rest, " \t") == ""
}

// matchCloseMarker matches a line starting with exactly markerLen '>' characters,
// followed by end-of-line or whitespace + optional label.
func matchCloseMarker(text string, markerLen int) (string, bool) {
	n := countLeading(text, '>')
	if n != markerLen {
		return "", false
	}
	rest := text[n:]
	if rest == "" {
		return "", true
	}
	if rest[0] == ' ' || rest[0] == '\t' {
		return strings.TrimSpace(rest), true
	}
	return "", false
}
