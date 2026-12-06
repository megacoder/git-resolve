package conflict

import (
	"fmt"
	"strings"
)

// Choice represents how a single conflict block should be resolved.
type Choice int

const (
	ChoiceOurs Choice = iota
	ChoiceTheirs
	ChoiceBoth        // Ours followed by Theirs
	ChoiceBothReverse // Theirs followed by Ours
	ChoiceBase        // Common ancestor (diff3 only)
	ChoiceKeep        // Preserve original conflict markers unchanged
)

// String returns a human-readable label for a Choice.
func (c Choice) String() string {
	switch c {
	case ChoiceOurs:
		return "mine"
	case ChoiceTheirs:
		return "theirs"
	case ChoiceBoth:
		return "both"
	case ChoiceBothReverse:
		return "reverse"
	case ChoiceBase:
		return "base"
	case ChoiceKeep:
		return "keep"
	default:
		return "unknown"
	}
}

// Stats summarizes how conflicts in a document were resolved.
type Stats struct {
	Total       int
	Mine        int
	Theirs      int
	Both        int
	BothReverse int
	Base        int
	Kept        int
}

// ResolvedCount returns the number of conflicts that were actually resolved
// (i.e., not left with conflict markers via ChoiceKeep).
func (s Stats) ResolvedCount() int {
	return s.Total - s.Kept
}

// Result holds the resolved document text and summary statistics.
type Result struct {
	Content string
	Stats   Stats
}

// Selector is called for each conflict in a Document to decide its resolution Choice.
type Selector func(c *Conflict) (Choice, error)

// Resolve builds the resolved output for doc using selector for each conflict.
func Resolve(doc *Document, selector Selector) (Result, error) {
	if doc == nil {
		return Result{}, nil
	}

	var b strings.Builder
	var stats Stats

	for _, seg := range doc.Segments {
		if !seg.IsConflict() {
			writeLines(&b, seg.Plain)
			continue
		}

		c := seg.Conflict
		stats.Total++

		choice, err := selector(c)
		if err != nil {
			return Result{}, err
		}

		switch choice {
		case ChoiceOurs:
			writeLines(&b, c.Ours)
			stats.Mine++
		case ChoiceTheirs:
			writeLines(&b, c.Theirs)
			stats.Theirs++
		case ChoiceBoth:
			writeLines(&b, c.Ours)
			writeLines(&b, c.Theirs)
			stats.Both++
		case ChoiceBothReverse:
			writeLines(&b, c.Theirs)
			writeLines(&b, c.Ours)
			stats.BothReverse++
		case ChoiceBase:
			if !c.HasBase {
				return Result{}, fmt.Errorf("conflict #%d (line %d) has no diff3 base section", c.Index, c.StartLine)
			}
			writeLines(&b, c.Base)
			stats.Base++
		case ChoiceKeep:
			writeLines(&b, c.Raw)
			stats.Kept++
		default:
			return Result{}, fmt.Errorf("invalid resolution choice %d for conflict #%d", choice, c.Index)
		}
	}

	return Result{
		Content: b.String(),
		Stats:   stats,
	}, nil
}

// ResolveAll applies a single Choice to every conflict in doc.
func ResolveAll(doc *Document, choice Choice) (Result, error) {
	return Resolve(doc, func(_ *Conflict) (Choice, error) {
		return choice, nil
	})
}

func writeLines(b *strings.Builder, lines []Line) {
	for _, l := range lines {
		b.WriteString(l.Text)
		b.WriteString(l.Ending)
	}
}

// DiffOp identifies the operation of a line in a line-by-line diff.
type DiffOp int

const (
	DiffEqual DiffOp = iota
	DiffDelete
	DiffInsert
)

// DiffLine represents one line in a unified-style diff between Ours and Theirs.
type DiffLine struct {
	Op   DiffOp
	Text string
}

// DiffLines computes an LCS-based line diff transforming a (ours) into b (theirs).
func DiffLines(a, b []Line) []DiffLine {
	m, n := len(a), len(b)

	// DP table for Longest Common Subsequence lengths.
	dp := make([][]int, m+1)
	for i := range dp {
		dp[i] = make([]int, n+1)
	}
	for i := m - 1; i >= 0; i-- {
		for j := n - 1; j >= 0; j-- {
			if a[i].Text == b[j].Text {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}

	out := make([]DiffLine, 0, m+n)
	i, j := 0, 0
	for i < m && j < n {
		if a[i].Text == b[j].Text {
			out = append(out, DiffLine{Op: DiffEqual, Text: a[i].Text})
			i++
			j++
		} else if dp[i+1][j] >= dp[i][j+1] {
			out = append(out, DiffLine{Op: DiffDelete, Text: a[i].Text})
			i++
		} else {
			out = append(out, DiffLine{Op: DiffInsert, Text: b[j].Text})
			j++
		}
	}
	for ; i < m; i++ {
		out = append(out, DiffLine{Op: DiffDelete, Text: a[i].Text})
	}
	for ; j < n; j++ {
		out = append(out, DiffLine{Op: DiffInsert, Text: b[j].Text})
	}
	return out
}
