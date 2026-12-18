package yamlpos

import (
	"regexp"
	"testing"
)

const testDocument = `name: test
on: push
jobs:
  build:
    runs-on: ubuntu-24.04
    steps:
      - name: checkout
        uses: actions/checkout@v4
      - id: run
        run: |
          echo one
          echo two
  defaults: &defaults
    runs-on: ubuntu-24.04
  other: *defaults
`

func TestLine(t *testing.T) {
	t.Parallel()

	index := Parse([]byte(testDocument))

	tests := []struct {
		name string
		path []any
		want int
	}{
		{"empty path", nil, 1},
		{"top level key", []any{"on"}, 2},
		{"job", []any{"jobs", "build"}, 4},
		{"job field", []any{"jobs", "build", "runs-on"}, 5},
		{"step", []any{"jobs", "build", "steps", 1}, 9},
		{"step field", []any{"jobs", "build", "steps", 1, "run"}, 10},
		{"missing field returns deepest node", []any{"jobs", "build", "steps", 0, "run"}, 7},
		{"missing index returns deepest node", []any{"jobs", "build", "steps", 5}, 6},
		{"alias", []any{"jobs", "other", "runs-on"}, 14},
		{"missing first element", []any{"permissions"}, 0},
		{"index on mapping", []any{"jobs", 0}, 3},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := index.Line(test.path...)
			if got != test.want {
				t.Errorf("Line(%v) = %d, want %d", test.path, got, test.want)
			}
		})
	}
}

func TestParseInvalid(t *testing.T) {
	t.Parallel()

	for _, raw := range []string{"", "a: [", "\t- x"} {
		index := Parse([]byte(raw))
		if index != nil {
			t.Errorf("Parse(%q) should return nil", raw)
		}

		if got := index.Line("a"); got != 0 {
			t.Errorf("Line on nil index should return 0, got %d", got)
		}
	}
}

func TestLineAtOffset(t *testing.T) {
	t.Parallel()

	raw := []byte("a\nbc\nd")

	for offset, want := range map[int]int{0: 1, 1: 1, 2: 2, 4: 2, 5: 3, 6: 3, 7: 0, -1: 0} {
		if got := LineAtOffset(raw, offset); got != want {
			t.Errorf("LineAtOffset(%d) = %d, want %d", offset, got, want)
		}
	}
}

func TestFindAll(t *testing.T) {
	t.Parallel()

	raw := []byte("a: ${{ vars.ONE }}\nb: |\n  echo ${{ vars.TWO }} ${{ secrets.X }}\n")

	matches := FindAll(regexp.MustCompile(`\${{ (vars|secrets)\.([A-Z]+) }}`), raw)
	if len(matches) != 3 {
		t.Fatalf("got %d matches, want 3", len(matches))
	}

	want := []struct {
		name string
		line int
	}{{"ONE", 1}, {"TWO", 3}, {"X", 3}}

	for i, match := range matches {
		if string(match.Groups[2]) != want[i].name || match.Line != want[i].line {
			t.Errorf("match %d = %s on line %d, want %s on line %d",
				i, match.Groups[2], match.Line, want[i].name, want[i].line)
		}
	}

	optional := FindAll(regexp.MustCompile(`a(b)?`), []byte("a"))
	if len(optional) != 1 || optional[0].Groups[1] != nil {
		t.Errorf("unmatched optional group should be nil: %v", optional)
	}
}

func TestLineInValue(t *testing.T) {
	t.Parallel()

	index := Parse([]byte(`steps:
  - run: |
      echo one

      echo "${{ inputs.x }}"
  - run: echo "${{ inputs.y }}"
  - run: >
      folded
      text
`))

	tests := []struct {
		name   string
		offset int
		path   []any
		want   int
	}{
		{"first line of literal", 0, []any{"steps", 0, "run"}, 3},
		{"after empty line", len("echo one\n\n"), []any{"steps", 0, "run"}, 5},
		{"offset past value", 1000, []any{"steps", 0, "run"}, 5},
		{"plain value", 6, []any{"steps", 1, "run"}, 6},
		{"folded value", 8, []any{"steps", 2, "run"}, 7},
		{"missing field", 0, []any{"steps", 0, "uses"}, 2},
		{"not a scalar", 0, []any{"steps", 0}, 2},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			if got := index.LineInValue(test.offset, test.path...); got != test.want {
				t.Errorf(
					"LineInValue(%d, %v) = %d, want %d",
					test.offset,
					test.path,
					got,
					test.want,
				)
			}
		})
	}
}
