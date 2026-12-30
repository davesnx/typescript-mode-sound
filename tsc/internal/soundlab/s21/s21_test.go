package s21

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/soundlab/labtest"
)

func TestNumericMembership(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, "enum State { Idle = 0, Done = 1 }\nfunction unchecked(n: number): State {\n  return n;\n}", "bug:3")
	labtest.Check(t, Analyze, "enum State { Idle = 0, Done = 1 }\nfunction checked(n: number): State | undefined {\n  if (n === State.Idle || n === State.Done) return n;\n  return undefined;\n}")
	labtest.Check(t, Analyze, "enum State { Idle = 0, Done = 1 }\nfunction unchecked(n: number): State | undefined {\n  return n;\n}", "bug:3")
	labtest.Check(t, Analyze, "enum State { Idle = 0, Done = 1 }\nlet state: State = State.Idle;\nstate = State.Done;\nconst valid: State = 0;\n")
	labtest.Check(t, Analyze, "enum State { Idle = 0, Done = 1 }\nconst n: number = 99;\nlet state: State = n;\n", "bug:3")
	labtest.Check(t, Analyze, "enum State { Idle = 0, Done = 1 }\nconst n: number = 99;\nlet state: State = n as State;\n", "review:3")
}
