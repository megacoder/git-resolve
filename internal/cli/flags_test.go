package cli

import "testing"

func TestParseArgs_Modes(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		wantMode Mode
		wantFile string
		wantInPl bool
		wantOut  string
		wantBak  bool
	}{
		{
			name:     "default interactive mode",
			args:     []string{"file.go"},
			wantMode: ModeInteractive,
			wantFile: "file.go",
		},
		{
			name:     "short mine flag before file",
			args:     []string{"-m", "file.go"},
			wantMode: ModeMine,
			wantFile: "file.go",
		},
		{
			name:     "long mine flag after file",
			args:     []string{"file.go", "--mine"},
			wantMode: ModeMine,
			wantFile: "file.go",
		},
		{
			name:     "short their flag",
			args:     []string{"-t", "file.go"},
			wantMode: ModeTheirs,
			wantFile: "file.go",
		},
		{
			name:     "long --their flag",
			args:     []string{"--their", "file.go"},
			wantMode: ModeTheirs,
			wantFile: "file.go",
		},
		{
			name:     "long --theirs flag",
			args:     []string{"--theirs", "file.go"},
			wantMode: ModeTheirs,
			wantFile: "file.go",
		},
		{
			name:     "long --eithers flag",
			args:     []string{"--eithers", "file.go"},
			wantMode: ModeTheirs,
			wantFile: "file.go",
		},
		{
			name:     "explicit interactive flag",
			args:     []string{"-i", "file.go"},
			wantMode: ModeInteractive,
			wantFile: "file.go",
		},
		{
			name:     "clustered short flags -mwb",
			args:     []string{"-mwb", "file.go"},
			wantMode: ModeMine,
			wantFile: "file.go",
			wantInPl: true,
			wantBak:  true,
		},
		{
			name:     "output flag long form",
			args:     []string{"--their", "--output=out.go", "in.go"},
			wantMode: ModeTheirs,
			wantFile: "in.go",
			wantOut:  "out.go",
		},
		{
			name:     "double dash allows leading dash filename",
			args:     []string{"-m", "--", "-weird.txt"},
			wantMode: ModeMine,
			wantFile: "-weird.txt",
		},
		{
			name:     "stdin with mine mode",
			args:     []string{"-m", "-"},
			wantMode: ModeMine,
			wantFile: "-",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			opts, err := ParseArgs(tc.args)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if opts.Mode != tc.wantMode {
				t.Errorf("Mode = %v, want %v", opts.Mode, tc.wantMode)
			}
			if opts.InputPath != tc.wantFile {
				t.Errorf("InputPath = %q, want %q", opts.InputPath, tc.wantFile)
			}
			if opts.InPlace != tc.wantInPl {
				t.Errorf("InPlace = %v, want %v", opts.InPlace, tc.wantInPl)
			}
			if opts.OutputPath != tc.wantOut {
				t.Errorf("OutputPath = %q, want %q", opts.OutputPath, tc.wantOut)
			}
			if opts.Backup != tc.wantBak {
				t.Errorf("Backup = %v, want %v", opts.Backup, tc.wantBak)
			}
		})
	}
}

func TestParseArgs_Errors(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"missing file", []string{"-m"}},
		{"too many files", []string{"-m", "a.go", "b.go"}},
		{"conflicting modes -m -t", []string{"-m", "-t", "a.go"}},
		{"conflicting modes --mine --eithers", []string{"--mine", "--eithers", "a.go"}},
		{"conflicting modes -t -i", []string{"-t", "-i", "a.go"}},
		{"in-place and output together", []string{"-m", "-w", "-o", "out.go", "a.go"}},
		{"backup without in-place", []string{"-m", "-b", "a.go"}},
		{"stdin in interactive mode", []string{"-"}},
		{"stdin with in-place", []string{"-m", "-w", "-"}},
		{"unknown short flag", []string{"-z", "a.go"}},
		{"unknown long flag", []string{"--bogus", "a.go"}},
		{"invalid marker len", []string{"--marker-len", "2", "a.go"}},
		{"missing output value", []string{"-m", "-o"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseArgs(tc.args); err == nil {
				t.Fatalf("expected error for %v, got nil", tc.args)
			}
		})
	}
}
