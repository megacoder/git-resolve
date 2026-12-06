package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sampleConflictedFile = `package main

import "fmt"

func greet() {
<<<<<<< HEAD
	fmt.Println("Hello from mine")
=======
	fmt.Println("Hello from theirs")
>>>>>>> feature/greeting
}

func version() string {
<<<<< local
	return "v2-local"
||||| ancestor
	return "v1-base"
=====
	return "v2-remote"
>>>>> upstream
}
`

func writeTempFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("failed to write temp file: %v", err)
	}
	return p
}

func TestRun_AutoMineAndTheirs(t *testing.T) {
	dir := t.TempDir()
	inPath := writeTempFile(t, dir, "main.go", sampleConflictedFile)

	// 1. -m to stdout
	var stdout, stderr bytes.Buffer
	code := Run([]string{"-m", inPath}, IO{
		Stdin:  strings.NewReader(""),
		Stdout: &stdout,
		Stderr: &stderr,
	})
	if code != 0 {
		t.Fatalf("expected exit 0, got %d; stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), `"Hello from mine"`) || !strings.Contains(stdout.String(), `"v2-local"`) {
		t.Errorf("mine output missing expected lines:\n%s", stdout.String())
	}
	if strings.Contains(stdout.String(), "<<<<<<<") || strings.Contains(stdout.String(), "Hello from theirs") {
		t.Errorf("mine output still contains conflict or theirs:\n%s", stdout.String())
	}

	// 2. --eithers to output file
	outPath := filepath.Join(dir, "theirs.go")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"--eithers", "-o", outPath, inPath}, IO{
		Stdin:  strings.NewReader(""),
		Stdout: &stdout,
		Stderr: &stderr,
	})
	if code != 0 {
		t.Fatalf("expected exit 0, got %d; stderr=%s", code, stderr.String())
	}
	gotBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("failed reading output file: %v", err)
	}
	got := string(gotBytes)
	if !strings.Contains(got, `"Hello from theirs"`) || !strings.Contains(got, `"v2-remote"`) {
		t.Errorf("theirs output missing expected lines:\n%s", got)
	}
}

func TestRun_InPlaceWithBackup(t *testing.T) {
	dir := t.TempDir()
	inPath := writeTempFile(t, dir, "app.go", sampleConflictedFile)

	var stdout, stderr bytes.Buffer
	code := Run([]string{"--mine", "-w", "-b", inPath}, IO{
		Stdin:  strings.NewReader(""),
		Stdout: &stdout,
		Stderr: &stderr,
	})
	if code != 0 {
		t.Fatalf("expected exit 0, got %d; stderr=%s", code, stderr.String())
	}

	updated, err := os.ReadFile(inPath)
	if err != nil {
		t.Fatalf("reading updated file: %v", err)
	}
	if !strings.Contains(string(updated), `"Hello from mine"`) || strings.Contains(string(updated), "<<<<<") {
		t.Errorf("unexpected updated content:\n%s", string(updated))
	}

	backup, err := os.ReadFile(inPath + ".orig")
	if err != nil {
		t.Fatalf("reading backup file: %v", err)
	}
	if string(backup) != sampleConflictedFile {
		t.Errorf("backup does not match original content")
	}
}

func TestRun_InteractiveDefaultMode(t *testing.T) {
	dir := t.TempDir()
	inPath := writeTempFile(t, dir, "sample.go", sampleConflictedFile)

	// Commands for 2 conflicts:
	// Conflict 1: '?' (help), 'd' (diff), 'c' (more context), 't' (choose theirs)
	// Conflict 2: 'a' (choose diff3 base)
	cmds := "?\nd\nc\nt\na\n"
	var stdout, stderr bytes.Buffer
	code := Run([]string{"--no-color", inPath}, IO{
		Stdin:       strings.NewReader(cmds),
		Stdout:      &stdout,
		Stderr:      &stderr,
		StdoutIsTTY: false, // piped stdout writes directly
	})
	if code != 0 {
		t.Fatalf("expected exit 0, got %d; stderr=%s", code, stderr.String())
	}

	got := stdout.String()
	if !strings.Contains(got, `"Hello from theirs"`) {
		t.Errorf("expected theirs for conflict 1, got:\n%s", got)
	}
	if !strings.Contains(got, `"v1-base"`) {
		t.Errorf("expected base for conflict 2, got:\n%s", got)
	}
	if !strings.Contains(stderr.String(), "Interactive Commands:") {
		t.Errorf("expected help output on stderr")
	}
	if !strings.Contains(stderr.String(), "--- mine") {
		t.Errorf("expected diff output on stderr")
	}
}

func TestRun_InteractiveTTYSaveInPlace(t *testing.T) {
	dir := t.TempDir()
	inPath := writeTempFile(t, dir, "tty.go", sampleConflictedFile)

	// Conflict 1: 'M' (mine for this and all remaining)
	// Save prompt: 'w' (write in-place)
	cmds := "M\nw\n"
	var stdout, stderr bytes.Buffer
	code := Run([]string{"--no-color", inPath}, IO{
		Stdin:       strings.NewReader(cmds),
		Stdout:      &stdout,
		Stderr:      &stderr,
		StdoutIsTTY: true,
	})
	if code != 0 {
		t.Fatalf("expected exit 0, got %d; stderr=%s", code, stderr.String())
	}

	updated, err := os.ReadFile(inPath)
	if err != nil {
		t.Fatalf("reading updated file: %v", err)
	}
	if !strings.Contains(string(updated), `"Hello from mine"`) || !strings.Contains(string(updated), `"v2-local"`) {
		t.Errorf("expected all mine saved in place, got:\n%s", string(updated))
	}
}

func TestRun_InteractiveAbortDoesNotModifyFile(t *testing.T) {
	dir := t.TempDir()
	inPath := writeTempFile(t, dir, "abort.go", sampleConflictedFile)

	var stdout, stderr bytes.Buffer
	code := Run([]string{"-w", inPath}, IO{
		Stdin:  strings.NewReader("q\n"),
		Stdout: &stdout,
		Stderr: &stderr,
	})
	if code != 130 {
		t.Fatalf("expected exit 130 on abort, got %d", code)
	}

	after, err := os.ReadFile(inPath)
	if err != nil {
		t.Fatalf("reading file after abort: %v", err)
	}
	if string(after) != sampleConflictedFile {
		t.Errorf("file should remain unchanged after abort")
	}
}

func TestRun_StdinPipe(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run([]string{"--their", "-"}, IO{
		Stdin:  strings.NewReader(sampleConflictedFile),
		Stdout: &stdout,
		Stderr: &stderr,
	})
	if code != 0 {
		t.Fatalf("expected exit 0, got %d; stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), `"Hello from theirs"`) || !strings.Contains(stdout.String(), `"v2-remote"`) {
		t.Errorf("unexpected stdin pipe result:\n%s", stdout.String())
	}
}

func TestRun_NoConflictsFile(t *testing.T) {
	dir := t.TempDir()
	clean := "hello world\nno conflicts here\n"
	inPath := writeTempFile(t, dir, "clean.txt", clean)

	var stdout, stderr bytes.Buffer
	code := Run([]string{"-m", inPath}, IO{
		Stdin:  strings.NewReader(""),
		Stdout: &stdout,
		Stderr: &stderr,
	})
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}
	if stdout.String() != clean {
		t.Errorf("got %q, want %q", stdout.String(), clean)
	}
	if !strings.Contains(stderr.String(), "No conflict markers found") {
		t.Errorf("expected notice on stderr, got %q", stderr.String())
	}
}
