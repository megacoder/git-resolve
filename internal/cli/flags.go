package cli

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/megacoder/git-resolve/internal/conflict"
)

// Version is the application version reported by --version.
const Version = "1.0.0"

// Mode represents the conflict resolution operating mode.
type Mode int

const (
	ModeInteractive Mode = iota
	ModeMine
	ModeTheirs
)

// String returns the display name for Mode.
func (m Mode) String() string {
	switch m {
	case ModeInteractive:
		return "interactive"
	case ModeMine:
		return "mine"
	case ModeTheirs:
		return "theirs"
	default:
		return "unknown"
	}
}

// Options holds the parsed command-line configuration.
type Options struct {
	Mode         Mode
	ModeExplicit bool
	InputPath    string
	OutputPath   string
	InPlace      bool
	Backup       bool
	MinMarkerLen int
	NoColor      bool
	ShowHelp     bool
	ShowVersion  bool
}

// ParseArgs parses POSIX/GNU-style command-line arguments (excluding argv[0]).
// Flags may appear before or after the input filename.
func ParseArgs(args []string) (Options, error) {
	opts := Options{
		Mode:         ModeInteractive,
		MinMarkerLen: conflict.DefaultMinMarkerLen,
	}

	var modeFlags []string
	var positional []string

	setMode := func(m Mode, flagName string) error {
		if len(modeFlags) > 0 && opts.Mode != m {
			return fmt.Errorf("conflicting mode flags: %s cannot be combined with %s", flagName, modeFlags[0])
		}
		opts.Mode = m
		opts.ModeExplicit = true
		modeFlags = append(modeFlags, flagName)
		return nil
	}

	endOfFlags := false

	for i := 0; i < len(args); i++ {
		arg := args[i]

		if endOfFlags {
			positional = append(positional, arg)
			continue
		}

		if arg == "--" {
			endOfFlags = true
			continue
		}

		// Bare "-" represents stdin as a positional file argument.
		if arg == "-" || !strings.HasPrefix(arg, "-") {
			positional = append(positional, arg)
			continue
		}

		// Long flags (--flag or --flag=value)
		if strings.HasPrefix(arg, "--") {
			name, val, hasVal := strings.Cut(arg, "=")
			switch name {
			case "--mine", "--ours":
				if hasVal {
					return opts, fmt.Errorf("flag %s does not accept a value", name)
				}
				if err := setMode(ModeMine, name); err != nil {
					return opts, err
				}
			case "--their", "--theirs", "--eithers":
				if hasVal {
					return opts, fmt.Errorf("flag %s does not accept a value", name)
				}
				if err := setMode(ModeTheirs, name); err != nil {
					return opts, err
				}
			case "--interactive":
				if hasVal {
					return opts, fmt.Errorf("flag %s does not accept a value", name)
				}
				if err := setMode(ModeInteractive, name); err != nil {
					return opts, err
				}
			case "--in-place", "--write":
				if hasVal {
					return opts, fmt.Errorf("flag %s does not accept a value", name)
				}
				opts.InPlace = true
			case "--backup":
				if hasVal {
					return opts, fmt.Errorf("flag %s does not accept a value", name)
				}
				opts.Backup = true
			case "--no-color":
				if hasVal {
					return opts, fmt.Errorf("flag %s does not accept a value", name)
				}
				opts.NoColor = true
			case "--help":
				opts.ShowHelp = true
				return opts, nil
			case "--version":
				opts.ShowVersion = true
				return opts, nil
			case "--output":
				if !hasVal {
					if i+1 >= len(args) {
						return opts, fmt.Errorf("flag %s requires a file path argument", name)
					}
					i++
					val = args[i]
				}
				if val == "" {
					return opts, fmt.Errorf("flag %s requires a non-empty file path", name)
				}
				opts.OutputPath = val
			case "--marker-len":
				if !hasVal {
					if i+1 >= len(args) {
						return opts, fmt.Errorf("flag %s requires an integer argument", name)
					}
					i++
					val = args[i]
				}
				n, err := strconv.Atoi(val)
				if err != nil || n < 3 {
					return opts, fmt.Errorf("invalid value %q for %s: must be an integer >= 3", val, name)
				}
				opts.MinMarkerLen = n
			default:
				return opts, fmt.Errorf("unknown flag: %s", name)
			}
			continue
		}

		// Short flags (-m, -t, -o path, -o=path, or clustered booleans like -mw)
		shorts := arg[1:]
		for j := 0; j < len(shorts); j++ {
			ch := shorts[j]
			switch ch {
			case 'm':
				if err := setMode(ModeMine, "-m"); err != nil {
					return opts, err
				}
			case 't':
				if err := setMode(ModeTheirs, "-t"); err != nil {
					return opts, err
				}
			case 'i':
				if err := setMode(ModeInteractive, "-i"); err != nil {
					return opts, err
				}
			case 'w':
				opts.InPlace = true
			case 'b':
				opts.Backup = true
			case 'h':
				opts.ShowHelp = true
				return opts, nil
			case 'v':
				opts.ShowVersion = true
				return opts, nil
			case 'o':
				rest := shorts[j+1:]
				var val string
				if strings.HasPrefix(rest, "=") {
					val = rest[1:]
				} else if rest != "" {
					val = rest
				} else {
					if i+1 >= len(args) {
						return opts, errors.New("flag -o requires a file path argument")
					}
					i++
					val = args[i]
				}
				if val == "" {
					return opts, errors.New("flag -o requires a non-empty file path")
				}
				opts.OutputPath = val
				j = len(shorts) // consumed rest of cluster
			default:
				return opts, fmt.Errorf("unknown flag: -%c", ch)
			}
		}
	}

	if len(positional) == 0 {
		return opts, errors.New("missing input file (use '-' to read from stdin in non-interactive mode)")
	}
	if len(positional) > 1 {
		return opts, fmt.Errorf("expected a single input file, got %d arguments: %v", len(positional), positional)
	}
	opts.InputPath = positional[0]

	if opts.InPlace && opts.OutputPath != "" {
		return opts, errors.New("cannot combine -w/--in-place with -o/--output")
	}
	if opts.Backup && !opts.InPlace {
		return opts, errors.New("-b/--backup requires -w/--in-place")
	}
	if opts.InputPath == "-" && opts.InPlace {
		return opts, errors.New("cannot use -w/--in-place when reading from stdin ('-')")
	}
	if opts.InputPath == "-" && opts.Mode == ModeInteractive {
		return opts, errors.New("cannot use interactive mode when reading file content from stdin ('-'); pass a file path or use -m / -t")
	}

	return opts, nil
}

// WriteUsage writes command-line usage documentation to w.
func WriteUsage(w io.Writer, progName string) {
	if progName == "" {
		progName = "git-resolve"
	}
	fmt.Fprintf(w, `Usage: %s [OPTIONS] <file>

Resolve internal diff(1) / git(1) merge conflict markers (<<<<<, =====, >>>>>,
and diff3 ||||| sections) automatically or interactively.

Modes (mutually exclusive; default is interactive):
  -m, --mine                      Automatically apply all my edits (ours)
  -t, --their, --theirs,          Automatically apply all their updates
      --eithers
  -i, --interactive               Resolve each conflict interactively (default)

Output options:
  -w, --in-place                  Write resolved content back to <file> atomically
  -b, --backup                    Save original file to <file>.orig (requires -w)
  -o, --output <path>             Write resolved content to <path>
                                  (If neither -w nor -o is set: non-interactive modes
                                  write to stdout; interactive mode prompts on a TTY
                                  or writes to stdout when piped.)

Other options:
      --marker-len <n>            Minimum conflict marker length (default: %d)
      --no-color                  Disable ANSI colors in interactive output
  -v, --version                   Print version and exit
  -h, --help                      Show this help message and exit

Examples:
  %s conflicted.go                         # Interactive resolution
  %s -m -w conflicted.go                   # Keep all my edits in place
  %s --their -o resolved.go conflicted.go  # Keep all their edits into new file
  %s --eithers -w -b conflicted.go         # Keep their edits in place with .orig backup
  cat conflicted.go | %s -m -              # Filter stdin to stdout keeping my edits
`, progName, conflict.DefaultMinMarkerLen, progName, progName, progName, progName, progName)
}
