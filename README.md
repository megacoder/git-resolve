# git-resolve

A standalone Go CLI application (zero external dependencies) for resolving files containing Git/diff merge conflict markers (`<<<<<<<`, `=======`, `>>>>>>>`, shorter `<<<<<`/`=====/>>>>>`, and diff3/zdiff3 `|||||||` common-ancestor blocks).

Because the executable is named `git-resolve`, installing it on your `PATH` automatically enables it as a native Git subcommand: `git resolve <file>`.

## Features

- **Automatic "Mine" mode** (`-m`, `--mine`): Automatically keeps all local edits (`ours`).
- **Automatic "Theirs" mode** (`-t`, `--their`, `--theirs`, `--eithers`): Automatically applies all incoming updates (`theirs`).
- **Interactive mode** (default when no mode flag is provided, or `-i`/`--interactive`):
  - Shows surrounding line-numbered context around each conflict.
  - Supports choosing **mine**, **theirs**, **both** (mine then theirs), **reverse** (theirs then mine), **base** (for diff3 conflicts), **keep** (leave markers untouched), **mine-all** (`M`), and **theirs-all** (`T`).
  - Built-in line-by-line diff preview (`d`) and expandable context (`c`).
  - Safe post-resolution save prompt when running in a terminal without `-w` or `-o`.
- **Safe file handling**:
  - Preserves original line endings (`\r\n` vs `\n` and trailing newline status).
  - Atomic in-place updates (`-w`/`--in-place`) with optional `.orig` backup (`-b`/`--backup`).
  - Supports writing to a separate file (`-o`/`--output`) or filtering `stdin` (`-`) to `stdout`.

## Install as `git resolve`

Install directly from GitHub into your Go bin directory (make sure `$(go env GOPATH)/bin` is on your `PATH`):

```sh
go install github.com/megacoder/git-resolve/cmd/git-resolve@latest
```

Or clone and install locally:

```sh
git clone https://github.com/megacoder/git-resolve.git
cd git-resolve
go install ./cmd/git-resolve
```

See [BUILD.md](BUILD.md) for detailed build, install, and uninstall instructions, and [LICENSE.md](LICENSE.md) for license terms.

## Usage

```text
git resolve [OPTIONS] <file>
```

### Examples

```powershell
# Interactive resolution (default mode)
git resolve testdata\sample_conflict.txt

# Keep all my edits and print to stdout
git resolve -m testdata\sample_conflict.txt
git resolve --mine testdata\sample_conflict.txt

# Keep all their updates and write to a new file
git resolve -t -o resolved.txt testdata\sample_conflict.txt
git resolve --their -o resolved.txt testdata\sample_conflict.txt
git resolve --eithers -o resolved.txt testdata\sample_conflict.txt

# Overwrite in place with a .orig backup
git resolve --mine -w -b conflicted.go
```

## Run Tests

```sh
go test -v ./...
```
