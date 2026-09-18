package core_test

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
	"gotest.tools/v3/assert"
)

func TestSoundForcesStrictFamily(t *testing.T) {
	t.Parallel()
	plain := &core.CompilerOptions{}
	assert.Equal(t, plain.GetStrictOptionValue(core.TSFalse), false)
	assert.Equal(t, plain.GetStrictOptionValue(core.TSUnknown), true)

	strictOff := &core.CompilerOptions{Strict: core.TSFalse}
	assert.Equal(t, strictOff.GetStrictOptionValue(core.TSUnknown), false)

	sound := &core.CompilerOptions{Sound: core.TSTrue, Strict: core.TSFalse}
	assert.Equal(t, sound.GetStrictOptionValue(core.TSFalse), true)
	assert.Equal(t, sound.GetStrictOptionValue(core.TSUnknown), true)
}
