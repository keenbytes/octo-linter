package yamlpos

import "testing"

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
