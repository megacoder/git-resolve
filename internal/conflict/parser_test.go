package conflict

import (
	"errors"
	"strings"
	"testing"
)

func TestParse_StandardGitMarkers(t *testing.T) {
	input := strings.Join([]string{
		"line 1",
		"<<<<<<< HEAD",
		"my change",
		"=======",
		"their change",
		">>>>>>> feature/login",
		"line 2",
		"",
	}, "\n")

	doc, err := Parse(input, ParseOptions{})
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	if len(doc.Conflicts) != 1 {
		t.Fatalf("expected 1 conflict, got %d", len(doc.Conflicts))
	}

	c := doc.Conflicts[0]
	if c.Index != 1 || c.StartLine != 2 || c.EndLine != 6 || c.MarkerLen != 7 {
		t.Errorf("unexpected metadata: %+v", c)
	}
	if c.OursLabel != "HEAD" || c.TheirsLabel != "feature/login" || c.HasBase {
		t.Errorf("unexpected labels: ours=%q theirs=%q hasBase=%v", c.OursLabel, c.TheirsLabel, c.HasBase)
	}
	if len(c.Ours) != 1 || c.Ours[0].Text != "my change" {
		t.Errorf("unexpected ours: %+v", c.Ours)
	}
	if len(c.Theirs) != 1 || c.Theirs[0].Text != "their change" {
		t.Errorf("unexpected theirs: %+v", c.Theirs)
	}
}

func TestParse_FiveCharMarkersAndCustomLength(t *testing.T) {
	input := "before\n<<<<< mine\nA\n=====\nB\n>>>>> theirs\nafter\n"

	doc, err := Parse(input, ParseOptions{})
	if err != nil {
		t.Fatalf("unexpected error for 5-char markers: %v", err)
	}
	if len(doc.Conflicts) != 1 {
		t.Fatalf("expected 1 conflict, got %d", len(doc.Conflicts))
	}
	if doc.Conflicts[0].MarkerLen != 5 {
		t.Errorf("expected MarkerLen 5, got %d", doc.Conflicts[0].MarkerLen)
	}

	// Requiring 7-char markers should ignore 5-char markers.
	doc7, err := Parse(input, ParseOptions{MinMarkerLen: 7})
	if err != nil {
		t.Fatalf("unexpected error with MinMarkerLen=7: %v", err)
	}
	if len(doc7.Conflicts) != 0 {
		t.Errorf("expected 0 conflicts with MinMarkerLen=7, got %d", len(doc7.Conflicts))
	}
}

func TestParse_Diff3Markers(t *testing.T) {
	input := strings.Join([]string{
		"header",
		"<<<<<<< HEAD",
		"ours 1",
		"ours 2",
		"||||||| merged common ancestors",
		"base 1",
		"=======",
		"theirs 1",
		">>>>>>> origin/main",
		"footer",
		"",
	}, "\n")

	doc, err := Parse(input, ParseOptions{})
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	if len(doc.Conflicts) != 1 {
		t.Fatalf("expected 1 conflict, got %d", len(doc.Conflicts))
	}
	c := doc.Conflicts[0]
	if !c.HasBase {
		t.Fatalf("expected HasBase=true")
	}
	if c.BaseLabel != "merged common ancestors" {
		t.Errorf("unexpected BaseLabel: %q", c.BaseLabel)
	}
	if len(c.Ours) != 2 || len(c.Base) != 1 || len(c.Theirs) != 1 {
		t.Errorf("unexpected section counts: ours=%d base=%d theirs=%d", len(c.Ours), len(c.Base), len(c.Theirs))
	}
}

func TestParse_PreservesCRLFAndNoTrailingNewline(t *testing.T) {
	input := "top\r\n<<<<<<< HEAD\r\nmy line\r\n=======\r\ntheir line\r\n>>>>>>> branch\r\nbottom"

	doc, err := Parse(input, ParseOptions{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	resMine, err := ResolveAll(doc, ChoiceOurs)
	if err != nil {
		t.Fatalf("resolve error: %v", err)
	}
	wantMine := "top\r\nmy line\r\nbottom"
	if resMine.Content != wantMine {
		t.Errorf("got %q, want %q", resMine.Content, wantMine)
	}
}

func TestParse_EmptySides(t *testing.T) {
	input := "a\n<<<<<<< HEAD\n=======\nadded by them\n>>>>>>> theirs\nb\n"
	doc, err := Parse(input, ParseOptions{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	mineRes, _ := ResolveAll(doc, ChoiceOurs)
	if mineRes.Content != "a\nb\n" {
		t.Errorf("mine got %q, want %q", mineRes.Content, "a\nb\n")
	}
	theirRes, _ := ResolveAll(doc, ChoiceTheirs)
	if theirRes.Content != "a\nadded by them\nb\n" {
		t.Errorf("theirs got %q, want %q", theirRes.Content, "a\nadded by them\nb\n")
	}
}

func TestParse_IgnoresDecorativeEqualsOutsideConflict(t *testing.T) {
	input := "Title\n=======\nBody text\n<<<<<not-a-marker\n"
	doc, err := Parse(input, ParseOptions{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(doc.Conflicts) != 0 {
		t.Errorf("expected 0 conflicts, got %d", len(doc.Conflicts))
	}
}

func TestParse_MalformedConflictsReturnParseError(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{
			name:  "unclosed conflict",
			input: "<<<<<<< HEAD\nfoo\n=======\nbar\n",
		},
		{
			name:  "closing before separator",
			input: "<<<<<<< HEAD\nfoo\n>>>>>>> branch\n",
		},
		{
			name:  "duplicate separator",
			input: "<<<<<<< HEAD\nfoo\n=======\nbar\n=======\nbaz\n>>>>>>> branch\n",
		},
		{
			name:  "nested same-length opening marker",
			input: "<<<<<<< HEAD\n<<<<<<< inner\n=======\nbar\n>>>>>>> branch\n",
		},
		{
			name:  "duplicate base marker",
			input: "<<<<<<< HEAD\nfoo\n||||||| base1\na\n||||||| base2\nb\n=======\nbar\n>>>>>>> branch\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse(tc.input, ParseOptions{})
			if err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
			var perr *ParseError
			if !errors.As(err, &perr) {
				t.Errorf("expected *ParseError, got %T: %v", err, err)
			}
		})
	}
}

func TestDocument_ContextLines(t *testing.T) {
	input := "l1\nl2\nl3\nl4\n<<<<<<< HEAD\nmine\n=======\ntheirs\n>>>>>>> branch\nl10\nl11\nl12\n"
	doc, err := Parse(input, ParseOptions{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	c := doc.Conflicts[0]

	before := doc.ContextBefore(c, 2)
	if len(before) != 2 || before[0].LineNum != 3 || before[0].Text != "l3" || before[1].LineNum != 4 || before[1].Text != "l4" {
		t.Errorf("unexpected ContextBefore: %+v", before)
	}

	after := doc.ContextAfter(c, 2)
	if len(after) != 2 || after[0].LineNum != 10 || after[0].Text != "l10" || after[1].LineNum != 11 || after[1].Text != "l11" {
		t.Errorf("unexpected ContextAfter: %+v", after)
	}
}
