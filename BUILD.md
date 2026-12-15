# Building, Installing, and Removing `git-resolve`

`git-resolve` uses only the Go standard library (no external dependencies).

Repository: `https://github.com/megacoder/git-resolve.git`

## Prerequisites

- **Go** 1.24 or newer (`go version`)
- **Git** (optional, required to invoke the tool as `git resolve`)

---

## Clone & Build

```sh
git clone https://github.com/megacoder/git-resolve.git
cd git-resolve
```

### Windows (PowerShell)

```powershell
go build -o git-resolve.exe ./cmd/git-resolve
```

### Linux / macOS

```sh
go build -o git-resolve ./cmd/git-resolve
```

### Run Tests and Static Checks

```sh
go vet ./...
go test -v ./...
```

### Cross-Compile (Optional)

```powershell
# Linux amd64 from Windows PowerShell
$env:GOOS="linux"; $env:GOARCH="amd64"; go build -o git-resolve-linux-amd64 ./cmd/git-resolve
Remove-Item Env:GOOS, Env:GOARCH
```

```sh
# Windows amd64 from Linux/macOS
GOOS=windows GOARCH=amd64 go build -o git-resolve.exe ./cmd/git-resolve
```

---

## Install

Git automatically exposes any executable named `git-resolve` (or `git-resolve.exe` on Windows) located on your `PATH` as the subcommand `git resolve`.

### Option 1: Install Directly from GitHub (Recommended)

```sh
go install github.com/megacoder/git-resolve/cmd/git-resolve@latest
```

Or from a local clone:

```sh
go install ./cmd/git-resolve
```

This installs the binary into `$(go env GOBIN)` if set, or `$(go env GOPATH)/bin` otherwise.

Make sure that directory is on your `PATH`:

- **Windows (PowerShell)** - check and add to your user `PATH` if missing:
  ```powershell
  $goBin = if ($env:GOBIN) { $env:GOBIN } else { Join-Path (go env GOPATH) "bin" }
  $goBin
  # Add permanently for your user account if not already present:
  $userPath = [Environment]::GetEnvironmentVariable("Path", "User")
  if ($userPath -notlike "*$goBin*") {
      [Environment]::SetEnvironmentVariable("Path", "$userPath;$goBin", "User")
  }
  ```
  Restart your terminal after updating `PATH`.

- **Linux / macOS** - add to `~/.bashrc` or `~/.zshrc` if not already present:
  ```sh
  export PATH="$(go env GOPATH)/bin:$PATH"
  ```

### Option 2: Manual Install

Copy the built binary into any directory already on your `PATH`:

- **Linux / macOS:**
  ```sh
  sudo install -m 0755 git-resolve /usr/local/bin/git-resolve
  ```
- **Windows (PowerShell):**
  ```powershell
  Copy-Item .\git-resolve.exe "$HOME\bin\git-resolve.exe"
  ```

### Verify Installation

```sh
git resolve --version
git resolve --help
```

---

## Remove / Uninstall

### If Installed via `go install`

- **Windows (PowerShell):**
  ```powershell
  $goBin = if ($env:GOBIN) { $env:GOBIN } else { Join-Path (go env GOPATH) "bin" }
  Remove-Item (Join-Path $goBin "git-resolve.exe")
  ```

- **Linux / macOS:**
  ```sh
  GO_BIN="$(go env GOBIN)"
  [ -z "$GO_BIN" ] && GO_BIN="$(go env GOPATH)/bin"
  rm -f "$GO_BIN/git-resolve"
  ```

### If Installed Manually

- **Linux / macOS:**
  ```sh
  sudo rm -f /usr/local/bin/git-resolve
  ```
- **Windows (PowerShell):**
  ```powershell
  Remove-Item "$HOME\bin\git-resolve.exe"
  ```

### Clean Local Build Artifacts

From the repository root:

- **Windows (PowerShell):**
  ```powershell
  Remove-Item -ErrorAction SilentlyContinue .\git-resolve.exe
  ```
- **Linux / macOS:**
  ```sh
  rm -f ./git-resolve
  ```

To verify removal, check that `git resolve --version` no longer resolves to a binary (`git: 'resolve' is not a git command`).
