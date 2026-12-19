package workflow

import "testing"

func TestWorkflowLine(t *testing.T) {
	t.Parallel()

	//nolint:exhaustruct_v5
	wf := &Workflow{
		Path: "test.yml",
		Raw: []byte(`name: test
on: push
jobs:
  build:
    runs-on: ubuntu-latest
    steps:
      - run: echo
`),
	}

	err := wf.Unmarshal(true)
	if err != nil {
		t.Fatal(err)
	}

	if got := wf.Line("jobs", "build", "steps", 0, "run"); got != 7 {
		t.Errorf("Line of run = %d, want 7", got)
	}

	empty := &Workflow{} //nolint:exhaustruct_v5
	if got := empty.Line("jobs"); got != 0 {
		t.Errorf("Line without positions = %d, want 0", got)
	}
}
