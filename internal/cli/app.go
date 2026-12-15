package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/megacoder/git-resolve/internal/conflict"
)

// IO holds the streams and terminal flags used by App.Run.
type IO struct {
	Stdin       io.Reader
	Stdout      io.Writer
	Stderr      io.Writer
	StdoutIsTTY bool
	StderrIsTTY bool
	ProgName    string
}

// Run executes the CLI application with the given args and I/O streams.
// It returns a process exit code (0 on success, non-zero on error/abort).
func Run(args []string, ioCfg IO) int {
	if ioCfg.ProgName == "" {
		ioCfg.ProgName = "git-resolve"
	}

	opts, err := ParseArgs(args)
	if err != nil {
		fmt.Fprintf(ioCfg.Stderr, "error: %v\n\n", err)
		WriteUsage(ioCfg.Stderr, ioCfg.ProgName)
		return 2
	}

	if opts.ShowHelp {
		WriteUsage(ioCfg.Stdout, ioCfg.ProgName)
		return 0
	}

	if opts.ShowVersion {
		fmt.Fprintf(ioCfg.Stdout, "%s %s\n", ioCfg.ProgName, Version)
		return 0
	}

	rawBytes, origMode, err := readInput(opts.InputPath, ioCfg.Stdin)
	if err != nil {
		fmt.Fprintf(ioCfg.Stderr, "error: %v\n", err)
		return 1
	}

	doc, err := conflict.Parse(string(rawBytes), conflict.ParseOptions{
		MinMarkerLen: opts.MinMarkerLen,
	})
	if err != nil {
		fmt.Fprintf(ioCfg.Stderr, "parse error in %s: %v\n", opts.InputPath, err)
		return 1
	}

	if len(doc.Conflicts) == 0 {
		fmt.Fprintf(ioCfg.Stderr, "No conflict markers found in %s.\n", opts.InputPath)
		if opts.InPlace {
			return 0
		}
		if opts.OutputPath != "" {
			if err := writeFileAtomic(opts.OutputPath, rawBytes, origMode, false); err != nil {
				fmt.Fprintf(ioCfg.Stderr, "error writing output: %v\n", err)
				return 1
			}
			return 0
		}
		if opts.Mode != ModeInteractive || !ioCfg.StdoutIsTTY {
			if _, err := ioCfg.Stdout.Write(rawBytes); err != nil {
				fmt.Fprintf(ioCfg.Stderr, "error writing stdout: %v\n", err)
				return 1
			}
		}
		return 0
	}

	var res conflict.Result
	var session *InteractiveSession
	useColor := !opts.NoColor && ioCfg.StderrIsTTY && os.Getenv("NO_COLOR") == ""

	switch opts.Mode {
	case ModeMine:
		res, err = conflict.ResolveAll(doc, conflict.ChoiceOurs)
	case ModeTheirs:
		res, err = conflict.ResolveAll(doc, conflict.ChoiceTheirs)
	case ModeInteractive:
		session = &InteractiveSession{
			In:      ioCfg.Stdin,
			Out:     ioCfg.Stderr,
			Color:   useColor,
			Context: 3,
		}
		res, err = session.Resolve(doc, opts.InputPath)
	default:
		err = fmt.Errorf("unsupported mode: %v", opts.Mode)
	}

	if err != nil {
		if errors.Is(err, ErrAborted) {
			fmt.Fprintf(ioCfg.Stderr, "Aborted; no changes were written.\n")
			return 130
		}
		fmt.Fprintf(ioCfg.Stderr, "error: %v\n", err)
		return 1
	}

	resolvedBytes := []byte(res.Content)

	switch {
	case opts.InPlace:
		if err := writeFileAtomic(opts.InputPath, resolvedBytes, origMode, opts.Backup); err != nil {
			fmt.Fprintf(ioCfg.Stderr, "error updating %s: %v\n", opts.InputPath, err)
			return 1
		}
		fmt.Fprintf(ioCfg.Stderr, "Updated %s: %s\n", opts.InputPath, FormatStats(res.Stats))

	case opts.OutputPath != "":
		if err := writeFileAtomic(opts.OutputPath, resolvedBytes, origMode, false); err != nil {
			fmt.Fprintf(ioCfg.Stderr, "error writing %s: %v\n", opts.OutputPath, err)
			return 1
		}
		fmt.Fprintf(ioCfg.Stderr, "Wrote %s: %s\n", opts.OutputPath, FormatStats(res.Stats))

	case opts.Mode == ModeInteractive && ioCfg.StdoutIsTTY:
		action, dest, perr := session.PromptSaveDestination(opts.InputPath, res.Stats)
		if perr != nil {
			if errors.Is(perr, ErrAborted) {
				fmt.Fprintf(ioCfg.Stderr, "Aborted; no changes were written.\n")
				return 130
			}
			fmt.Fprintf(ioCfg.Stderr, "error: %v\n", perr)
			return 1
		}
		switch action {
		case SaveInPlace:
			if err := writeFileAtomic(opts.InputPath, resolvedBytes, origMode, opts.Backup); err != nil {
				fmt.Fprintf(ioCfg.Stderr, "error updating %s: %v\n", opts.InputPath, err)
				return 1
			}
			fmt.Fprintf(ioCfg.Stderr, "Updated %s.\n", opts.InputPath)
		case SaveToPath:
			if err := writeFileAtomic(dest, resolvedBytes, origMode, false); err != nil {
				fmt.Fprintf(ioCfg.Stderr, "error writing %s: %v\n", dest, err)
				return 1
			}
			fmt.Fprintf(ioCfg.Stderr, "Wrote %s.\n", dest)
		case SaveStdout:
			if _, err := ioCfg.Stdout.Write(resolvedBytes); err != nil {
				fmt.Fprintf(ioCfg.Stderr, "error writing stdout: %v\n", err)
				return 1
			}
		case SaveAbort:
			fmt.Fprintf(ioCfg.Stderr, "Aborted; no changes were written.\n")
			return 130
		}

	default:
		if _, err := ioCfg.Stdout.Write(resolvedBytes); err != nil {
			fmt.Fprintf(ioCfg.Stderr, "error writing stdout: %v\n", err)
			return 1
		}
		if opts.Mode == ModeInteractive {
			fmt.Fprintf(ioCfg.Stderr, "%s\n", FormatStats(res.Stats))
		}
	}

	return 0
}

func readInput(path string, stdin io.Reader) ([]byte, os.FileMode, error) {
	if path == "-" {
		data, err := io.ReadAll(stdin)
		if err != nil {
			return nil, 0, fmt.Errorf("reading stdin: %w", err)
		}
		return data, 0o644, nil
	}

	info, err := os.Stat(path)
	if err != nil {
		return nil, 0, fmt.Errorf("cannot access %q: %w", path, err)
	}
	if info.IsDir() {
		return nil, 0, fmt.Errorf("%q is a directory, expected a file", path)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, 0, fmt.Errorf("reading %q: %w", path, err)
	}
	return data, info.Mode().Perm(), nil
}

func writeFileAtomic(path string, data []byte, perm os.FileMode, createBackup bool) error {
	if perm == 0 {
		perm = 0o644
	}

	if createBackup {
		origData, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("reading original file for backup: %w", err)
		}
		backupPath := path + ".orig"
		if err := os.WriteFile(backupPath, origData, perm); err != nil {
			return fmt.Errorf("writing backup %q: %w", backupPath, err)
		}
	}

	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".conflict-resolve-*")
	if err != nil {
		return fmt.Errorf("creating temp file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("writing temp file: %w", err)
	}
	if err := tmp.Chmod(perm); err != nil {
		// Ignore chmod failure on filesystems that don't support POSIX modes.
		_ = err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("syncing temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("closing temp file: %w", err)
	}

	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("replacing %q: %w", path, err)
	}
	cleanup = false
	return nil
}

// IsTerminal reports whether f is connected to a character device (TTY).
func IsTerminal(f *os.File) bool {
	if f == nil {
		return false
	}
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return (info.Mode() & os.ModeCharDevice) != 0
}
