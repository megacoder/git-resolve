package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/megacoder/git-resolve/internal/conflict"
)

// ErrAborted is returned when the user aborts interactive resolution with 'q'.
var ErrAborted = errors.New("aborted by user")

// InteractiveSession manages interactive conflict resolution over arbitrary I/O streams.
type InteractiveSession struct {
	In      io.Reader
	Out     io.Writer
	Color   bool
	Context int // initial context lines shown before/after each conflict

	reader *bufio.Reader
}

func (s *InteractiveSession) getReader() *bufio.Reader {
	if s.reader == nil {
		s.reader = bufio.NewReader(s.In)
	}
	return s.reader
}

type ansiPalette struct {
	reset  string
	bold   string
	dim    string
	red    string
	green  string
	yellow string
	cyan   string
}

func makePalette(color bool) ansiPalette {
	if !color {
		return ansiPalette{}
	}
	return ansiPalette{
		reset:  "\x1b[0m",
		bold:   "\x1b[1m",
		dim:    "\x1b[2m",
		red:    "\x1b[31m",
		green:  "\x1b[32m",
		yellow: "\x1b[33m",
		cyan:   "\x1b[36m",
	}
}

// Resolve prompts the user for each conflict in doc and returns the resolved Result.
func (s *InteractiveSession) Resolve(doc *conflict.Document, filename string) (conflict.Result, error) {
	reader := s.getReader()
	pal := makePalette(s.Color)

	defaultCtx := s.Context
	if defaultCtx <= 0 {
		defaultCtx = 3
	}

	total := len(doc.Conflicts)
	fmt.Fprintf(s.Out, "%sResolving %d conflict(s) in %s%s\n", pal.bold, total, filename, pal.reset)

	var applyRemaining *conflict.Choice

	return conflict.Resolve(doc, func(c *conflict.Conflict) (conflict.Choice, error) {
		if applyRemaining != nil {
			return *applyRemaining, nil
		}

		ctxLines := defaultCtx
		showBlock := true

		for {
			if showBlock {
				s.renderConflict(doc, c, total, ctxLines, pal)
				showBlock = false
			}

			s.writePrompt(c, pal)

			line, err := reader.ReadString('\n')
			if err != nil && !errors.Is(err, io.EOF) {
				return 0, fmt.Errorf("reading interactive input: %w", err)
			}
			trimmed := strings.TrimSpace(line)
			if trimmed == "" && errors.Is(err, io.EOF) {
				return 0, ErrAborted
			}

			switch trimmed {
			case "m", "mine", "o", "ours":
				fmt.Fprintf(s.Out, "%s-> Selected: mine (ours)%s\n", pal.green, pal.reset)
				return conflict.ChoiceOurs, nil

			case "t", "their", "theirs", "eithers":
				fmt.Fprintf(s.Out, "%s-> Selected: theirs%s\n", pal.cyan, pal.reset)
				return conflict.ChoiceTheirs, nil

			case "b", "both":
				fmt.Fprintf(s.Out, "%s-> Selected: both (mine then theirs)%s\n", pal.yellow, pal.reset)
				return conflict.ChoiceBoth, nil

			case "r", "reverse":
				fmt.Fprintf(s.Out, "%s-> Selected: reverse (theirs then mine)%s\n", pal.yellow, pal.reset)
				return conflict.ChoiceBothReverse, nil

			case "a", "base":
				if !c.HasBase {
					fmt.Fprintf(s.Out, "%sThis conflict does not have a diff3 base section.%s\n", pal.red, pal.reset)
					continue
				}
				fmt.Fprintf(s.Out, "%s-> Selected: base (common ancestor)%s\n", pal.yellow, pal.reset)
				return conflict.ChoiceBase, nil

			case "k", "keep", "s", "skip":
				fmt.Fprintf(s.Out, "%s-> Kept original conflict markers%s\n", pal.dim, pal.reset)
				return conflict.ChoiceKeep, nil

			case "M", "mine-all", "ours-all":
				choice := conflict.ChoiceOurs
				applyRemaining = &choice
				fmt.Fprintf(s.Out, "%s-> Applying mine (ours) to this and all remaining conflicts%s\n", pal.green, pal.reset)
				return choice, nil

			case "T", "their-all", "theirs-all":
				choice := conflict.ChoiceTheirs
				applyRemaining = &choice
				fmt.Fprintf(s.Out, "%s-> Applying theirs to this and all remaining conflicts%s\n", pal.cyan, pal.reset)
				return choice, nil

			case "d", "diff":
				s.renderDiff(c, pal)

			case "c", "context":
				switch {
				case ctxLines < 8:
					ctxLines = 8
				case ctxLines < 20:
					ctxLines = 20
				default:
					ctxLines = defaultCtx
				}
				showBlock = true

			case "v", "view":
				showBlock = true

			case "q", "quit":
				return 0, ErrAborted

			case "?", "h", "help":
				s.renderHelp(c.HasBase, pal)

			default:
				fmt.Fprintf(s.Out, "%sUnrecognized command %q. Type '?' for help.%s\n", pal.red, trimmed, pal.reset)
			}

			if errors.Is(err, io.EOF) {
				return 0, ErrAborted
			}
		}
	})
}

func (s *InteractiveSession) renderConflict(doc *conflict.Document, c *conflict.Conflict, total, ctxLines int, pal ansiPalette) {
	divider := strings.Repeat("─", 68)
	fmt.Fprintf(s.Out, "\n%s%s%s\n", pal.dim, divider, pal.reset)
	fmt.Fprintf(s.Out, "%sConflict %d of %d%s (lines %d–%d)\n",
		pal.bold, c.Index, total, pal.reset, c.StartLine, c.EndLine)
	fmt.Fprintf(s.Out, "%s%s%s\n", pal.dim, divider, pal.reset)

	before := doc.ContextBefore(c, ctxLines)
	for _, cl := range before {
		fmt.Fprintf(s.Out, "%s%5d | %s%s\n", pal.dim, cl.LineNum, cl.Text, pal.reset)
	}

	oursHeader := "MINE (ours)"
	if c.OursLabel != "" {
		oursHeader = fmt.Sprintf("MINE (%s)", c.OursLabel)
	}
	fmt.Fprintf(s.Out, "%s%s<<<<<<< %s%s\n", pal.bold, pal.green, oursHeader, pal.reset)
	if len(c.Ours) == 0 {
		fmt.Fprintf(s.Out, "%s      | (empty)%s\n", pal.dim, pal.reset)
	} else {
		for i, l := range c.Ours {
			fmt.Fprintf(s.Out, "%s%5d | %s%s\n", pal.green, c.StartLine+1+i, l.Text, pal.reset)
		}
	}

	if c.HasBase {
		baseHeader := "BASE"
		if c.BaseLabel != "" {
			baseHeader = fmt.Sprintf("BASE (%s)", c.BaseLabel)
		}
		fmt.Fprintf(s.Out, "%s%s||||||| %s%s\n", pal.bold, pal.yellow, baseHeader, pal.reset)
		baseStart := c.StartLine + 1 + len(c.Ours) + 1
		if len(c.Base) == 0 {
			fmt.Fprintf(s.Out, "%s      | (empty)%s\n", pal.dim, pal.reset)
		} else {
			for i, l := range c.Base {
				fmt.Fprintf(s.Out, "%s%5d | %s%s\n", pal.yellow, baseStart+i, l.Text, pal.reset)
			}
		}
	}

	fmt.Fprintf(s.Out, "%s=======%s\n", pal.dim, pal.reset)

	theirsStart := c.EndLine - len(c.Theirs)
	if len(c.Theirs) == 0 {
		fmt.Fprintf(s.Out, "%s      | (empty)%s\n", pal.dim, pal.reset)
	} else {
		for i, l := range c.Theirs {
			fmt.Fprintf(s.Out, "%s%5d | %s%s\n", pal.cyan, theirsStart+i, l.Text, pal.reset)
		}
	}

	theirsHeader := "THEIRS"
	if c.TheirsLabel != "" {
		theirsHeader = fmt.Sprintf("THEIRS (%s)", c.TheirsLabel)
	}
	fmt.Fprintf(s.Out, "%s%s>>>>>>> %s%s\n", pal.bold, pal.cyan, theirsHeader, pal.reset)

	after := doc.ContextAfter(c, ctxLines)
	for _, cl := range after {
		fmt.Fprintf(s.Out, "%s%5d | %s%s\n", pal.dim, cl.LineNum, cl.Text, pal.reset)
	}
}

func (s *InteractiveSession) renderDiff(c *conflict.Conflict, pal ansiPalette) {
	fmt.Fprintf(s.Out, "\n%s--- mine   (%s)%s\n", pal.red, labelOrDefault(c.OursLabel, "ours"), pal.reset)
	fmt.Fprintf(s.Out, "%s+++ theirs (%s)%s\n", pal.green, labelOrDefault(c.TheirsLabel, "theirs"), pal.reset)
	diff := conflict.DiffLines(c.Ours, c.Theirs)
	if len(diff) == 0 {
		fmt.Fprintf(s.Out, "%s(both sides are empty)%s\n", pal.dim, pal.reset)
		return
	}
	for _, dl := range diff {
		switch dl.Op {
		case conflict.DiffEqual:
			fmt.Fprintf(s.Out, "  %s\n", dl.Text)
		case conflict.DiffDelete:
			fmt.Fprintf(s.Out, "%s- %s%s\n", pal.red, dl.Text, pal.reset)
		case conflict.DiffInsert:
			fmt.Fprintf(s.Out, "%s+ %s%s\n", pal.green, dl.Text, pal.reset)
		}
	}
}

func (s *InteractiveSession) writePrompt(c *conflict.Conflict, pal ansiPalette) {
	baseOpt := ""
	if c.HasBase {
		baseOpt = ", [a]base"
	}
	fmt.Fprintf(s.Out, "\n%sAction ([m]ine, [t]heirs, [b]oth, [r]everse%s, [k]eep, [M]ine-all, [T]heirs-all, [d]iff, [c]ontext, [q]uit, [?]help): %s",
		pal.bold, baseOpt, pal.reset)
}

func (s *InteractiveSession) renderHelp(hasBase bool, pal ansiPalette) {
	fmt.Fprintf(s.Out, `
%sInteractive Commands:%s
  m, mine, ours    Keep my edits (upper section)
  t, their, theirs Keep their updates (lower section)
  b, both          Keep both sections (mine followed by theirs)
  r, reverse       Keep both sections (theirs followed by mine)
`, pal.bold, pal.reset)
	if hasBase {
		fmt.Fprintf(s.Out, "  a, base          Keep common ancestor (diff3 base section)\n")
	}
	fmt.Fprintf(s.Out, `  k, keep, skip    Leave conflict markers untouched
  M, mine-all      Apply mine to this and all remaining conflicts
  T, theirs-all    Apply theirs to this and all remaining conflicts
  d, diff          Show line-by-line diff between mine and theirs
  c, context       Cycle surrounding context size (3 -> 8 -> 20 lines)
  v, view          Redisplay the current conflict block
  q, quit          Abort immediately without writing any changes
  ?, help          Show this help message
`)
}

// SaveAction represents what the user chose at the interactive post-resolution save prompt.
type SaveAction int

const (
	SaveInPlace SaveAction = iota
	SaveToPath
	SaveStdout
	SaveAbort
)

// PromptSaveDestination asks the user where to save resolved output when running
// interactively on a terminal without explicit -w or -o flags.
func (s *InteractiveSession) PromptSaveDestination(inputPath string, stats conflict.Stats) (SaveAction, string, error) {
	reader := s.getReader()
	pal := makePalette(s.Color)

	fmt.Fprintf(s.Out, "\n%sSummary:%s %s\n", pal.bold, pal.reset, FormatStats(stats))

	for {
		fmt.Fprintf(s.Out, "%sSave resolved output? [w]rite in-place (%s), [s]ave to path, [p]rint to stdout, [q]uit without saving: %s",
			pal.bold, inputPath, pal.reset)
		line, err := reader.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return SaveAbort, "", err
		}
		trimmed := strings.TrimSpace(strings.ToLower(line))
		if trimmed == "" && errors.Is(err, io.EOF) {
			return SaveAbort, "", ErrAborted
		}

		switch trimmed {
		case "w", "write", "y", "yes":
			return SaveInPlace, inputPath, nil
		case "p", "print", "stdout":
			return SaveStdout, "", nil
		case "s", "save":
			fmt.Fprintf(s.Out, "Output file path: ")
			pathLine, perr := reader.ReadString('\n')
			if perr != nil && !errors.Is(perr, io.EOF) {
				return SaveAbort, "", perr
			}
			dest := strings.TrimSpace(pathLine)
			if dest == "" {
				fmt.Fprintf(s.Out, "%sPath cannot be empty.%s\n", pal.red, pal.reset)
				continue
			}
			return SaveToPath, dest, nil
		case "q", "quit", "n", "no":
			return SaveAbort, "", ErrAborted
		default:
			fmt.Fprintf(s.Out, "%sPlease enter w, s, p, or q.%s\n", pal.red, pal.reset)
		}

		if errors.Is(err, io.EOF) {
			return SaveAbort, "", ErrAborted
		}
	}
}

// FormatStats formats resolution statistics into a compact human-readable summary.
func FormatStats(stats conflict.Stats) string {
	if stats.Total == 0 {
		return "0 conflicts"
	}
	var parts []string
	if stats.Mine > 0 {
		parts = append(parts, fmt.Sprintf("%d mine", stats.Mine))
	}
	if stats.Theirs > 0 {
		parts = append(parts, fmt.Sprintf("%d theirs", stats.Theirs))
	}
	if stats.Both > 0 {
		parts = append(parts, fmt.Sprintf("%d both", stats.Both))
	}
	if stats.BothReverse > 0 {
		parts = append(parts, fmt.Sprintf("%d reverse", stats.BothReverse))
	}
	if stats.Base > 0 {
		parts = append(parts, fmt.Sprintf("%d base", stats.Base))
	}
	if stats.Kept > 0 {
		parts = append(parts, fmt.Sprintf("%d kept", stats.Kept))
	}
	return fmt.Sprintf("%d conflict(s) processed (%s)", stats.Total, strings.Join(parts, ", "))
}

func labelOrDefault(label, fallback string) string {
	if label != "" {
		return label
	}
	return fallback
}
