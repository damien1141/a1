package tooldef

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// FlexibleBool accepts the spellings weaker models emit for booleans and
// errors on everything else — the tool then reports bad arguments instead
// of silently guessing. (ZCode's semanticBoolean.)

func TestFlexibleBoolUnmarshal(t *testing.T) {
	cases := []struct {
		in      string
		want    bool
		wantErr bool
	}{
		// real booleans
		{"true", true, false},
		{"false", false, false},
		{"null", false, false},
		// the string spellings
		{`"true"`, true, false},
		{`"TRUE"`, true, false},
		{`"True"`, true, false},
		{`"1"`, true, false},
		{`"yes"`, true, false},
		{`"YES"`, true, false},
		{`"on"`, true, false},
		{`"false"`, false, false},
		{`"0"`, false, false},
		{`"no"`, false, false},
		{`"off"`, false, false},
		// numerics
		{"1", true, false},
		{"0", false, false},
		// everything else is an error, never a silent guess
		{`"maybe"`, false, true},
		{`"2"`, false, true},
		{`""`, false, true},
		{"yes", false, true}, // bare word: not valid JSON at all
		{"2", false, true},
		{`[1]`, false, true},
	}
	for _, c := range cases {
		t.Run(c.in, func(t *testing.T) {
			var b FlexibleBool
			err := json.Unmarshal([]byte(c.in), &b)
			if c.wantErr {
				require.Error(t, err, "must reject %s", c.in)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, c.want, b.Value())
		})
	}
}

func TestFlexibleBoolInStruct(t *testing.T) {
	// The real integration shape: a tool input struct with a FlexibleBool
	// field, parsed from model-emitted JSON.
	type input struct {
		Regex FlexibleBool `json:"regex,omitempty"`
	}
	var in input
	require.NoError(t, json.Unmarshal([]byte(`{"regex":"yes"}`), &in))
	assert.True(t, in.Regex.Value())

	in = input{}
	require.NoError(t, json.Unmarshal([]byte(`{"regex":true}`), &in))
	assert.True(t, in.Regex.Value())

	in = input{}
	require.NoError(t, json.Unmarshal([]byte(`{}`), &in))
	assert.False(t, in.Regex.Value(), "absent field stays false")

	in = input{}
	err := json.Unmarshal([]byte(`{"regex":"sure"}`), &in)
	require.Error(t, err, "an unparseable spelling must surface as a bad-args error")
}
