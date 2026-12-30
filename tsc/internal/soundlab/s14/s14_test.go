package s14

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/soundlab/labtest"
)

func TestGenericIndexedReturn(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `type Answers = { yes: "yes"; [key: string]: string };
function answer<K extends string>(key: K): Answers[K] {
  return "no";
}
const result: "yes" = answer("yes");`, "bug:3")
}

func TestIndexedReturnFromSameKey(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `type Answers = { yes: "yes"; [key: string]: string };
function answer<K extends string>(answers: Answers, key: K): Answers[K] {
  return answers[key];
}`)
}

func TestWidenedKeyWrite(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `type Answers = { yes: "yes"; [key: string]: string };
const answers: Answers = { yes: "yes" };
const key: string = "yes";
answers[key] = "no";`, "bug:4")
}

func TestNamedWritePreservesProperty(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `type Answers = { yes: "yes"; [key: string]: string };
const answers: Answers = { yes: "yes" };
answers["yes"] = "yes";`)
}

func TestWidenedKeyWriteWithUncertainValue(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `type Answers = { yes: "yes"; [key: string]: string };
declare const answers: Answers;
declare const key: string;
declare const value: string;
answers[key] = value;`, "review:5")
}

func TestReadonlyNamedPropertyStillNeedsProtection(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `type Answers = { readonly yes: "yes"; [key: string]: string };
declare const answers: Answers;
declare const key: string;
answers[key] = "no";`, "bug:4")
}
