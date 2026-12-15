package main

import (
	"os"
	"path/filepath"

	"github.com/megacoder/git-resolve/internal/cli"
)

func main() {
	progName := "git-resolve"
	if len(os.Args) > 0 && os.Args[0] != "" {
		progName = filepath.Base(os.Args[0])
	}

	exitCode := cli.Run(os.Args[1:], cli.IO{
		Stdin:       os.Stdin,
		Stdout:      os.Stdout,
		Stderr:      os.Stderr,
		StdoutIsTTY: cli.IsTerminal(os.Stdout),
		StderrIsTTY: cli.IsTerminal(os.Stderr),
		ProgName:    progName,
	})
	os.Exit(exitCode)
}
