package conflict

import (
	"strings"
	"testing"
)

func TestResolve_AllChoices(t *testing.T) {
	input := strings.Join([]string{
		"start",
		"<<<<<<< HEAD",
		"mine1",
		"||||||| base",
		"base1",
		"=======",
		"theirs1",
		">>>>>>> branch",
		"mid",
		"<<<<<<< HEAD",
		"mine2",
		"=======",
		"theirs2",
		">>>>>>> branch",
		"end",
		"",
	}, "\n")

	doc, err := Parse(input, ParseOptions{})
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	cases := []struct {
		name    string
		choices []Choice
		want    string
	}{
		{
			name:    "mine and theirs",
			choices: []Choice{ChoiceOurs, ChoiceTheirs},
			want:    "start\nmine1\nmid\ntheirs2\nend\n",
		},
		{
			name:    "both and reverse",
			choices: []Choice{ChoiceBoth, ChoiceBothReverse},
			want:    "start\nmine1\ntheirs1\nmid\ntheirs2\nmine2\nend\n",
		},
		{
			name:    "base and keep",
			choices: []Choice{ChoiceBase, ChoiceKeep},
			want:    "start\nbase1\nmid\n<<<<<<< HEAD\nmine2\n=======\ntheirs2\n>>>>>>> branch\nend\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			i := 0
			res, err := Resolve(doc, func(_ *Conflict) (Choice, error) {
				ch := tc.choices[i]
				i++
				return ch, nil
			})
			if err != nil {
				t.Fatalf("Resolve error: %v", err)
			}
			if res.Content != tc.want {
				t.Errorf("got:\n%s\nwant:\n%s", res.Content, tc.want)
			}
			if res.Stats.Total != 2 {
				t.Errorf("expected Total=2, got %d", res.Stats.Total)
			}
		})
	}
}

func TestResolve_BaseOnNonDiff3ReturnsError(t *testing.T) {
	doc, err := Parse("<<<<<<< HEAD\na\n=======\nb\n>>>>>>> x\n", ParseOptions{})
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	_, err = ResolveAll(doc, ChoiceBase)
	if err == nil {
		t.Fatalf("expected error when selecting ChoiceBase on 2-way conflict")
	}
}

func TestDiffLines(t *testing.T) {
	a := []Line{{Text: "keep"}, {Text: "old"}, {Text: "end"}}
	b := []Line{{Text: "keep"}, {Text: "new"}, {Text: "extra"}, {Text: "end"}}

	diff := DiffLines(a, b)
	want := []DiffLine{
		{Op: DiffEqual, Text: "keep"},
		{Op: DiffDelete, Text: "old"},
		{Op: DiffInsert, Text: "new"},
		{Op: DiffInsert, Text: "extra"},
		{Op: DiffEqual, Text: "end"},
	}

	if len(diff) != len(want) {
		t.Fatalf("len(diff)=%d, want %d: %+v", len(diff), len(want), diff)
	}
	for i := range want {
		if diff[i] != want[i] {
			t.Errorf("diff[%d] = %+v, want %+v", i, diff[i], want[i])
		}
	}
}
