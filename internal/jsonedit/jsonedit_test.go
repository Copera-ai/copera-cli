package jsonedit_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/copera/copera-cli/internal/jsonedit"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type hook struct {
	Command string `json:"command"`
}

type group struct {
	Hooks []hook `json:"hooks"`
}

func isOurs(raw json.RawMessage) bool {
	var h hook
	return json.Unmarshal(raw, &h) == nil && h.Command == "ours"
}

var hookPath = []string{"hooks", "Stop", jsonedit.Each, "hooks"}

func TestAppendKeepsEveryOtherByteAndRemoveUndoesIt(t *testing.T) {
	for name, before := range map[string]string{
		"two spaces":       "{\n  \"b\": 1,\n  \"a\": {\"x\": [1, 2]}\n}\n",
		"tabs":             "{\n\t\"b\": 1,\n\n\t\"a\": 2\n}",
		"windows":          "{\r\n    \"b\": 1\r\n}\r\n",
		"one line":         `{"b":1,"a":[]}`,
		"other events":     "{\n  \"hooks\": {\n    \"Start\": [{\"hooks\": []}]\n  },\n  \"z\": null\n}\n",
		"other stop hooks": "{\n  \"hooks\": {\n    \"Stop\": [\n      {\"hooks\": [{\"command\": \"theirs ]}\"}]}\n    ]\n  }\n}\n",
		"inline stop":      `{"hooks": {"Stop": [{"hooks": [{"command": "say \"done\""}]}]}, "n": -1.5e3}`,
	} {
		t.Run(name, func(t *testing.T) {
			require.False(t, jsonedit.Has([]byte(before), isOurs, hookPath...))
			after, err := jsonedit.Append([]byte(before), group{[]hook{{"ours"}}}, "hooks", "Stop")
			require.NoError(t, err)
			require.True(t, json.Valid(after), string(after))
			assert.True(t, jsonedit.Has(after, isOurs, hookPath...))
			if strings.Contains(before, "\r\n") {
				assert.NotContains(t, strings.ReplaceAll(string(after), "\r\n", ""), "\n")
			}
			back, err := jsonedit.Remove(after, isOurs, hookPath...)
			require.NoError(t, err)
			assert.Equal(t, before, string(back))
		})
	}
}

func TestAppendFormatsLikeTheFile(t *testing.T) {
	after, err := jsonedit.Append([]byte("{\n\t\"a\": 1\n}\n"), group{[]hook{{"ours"}}}, "hooks", "Stop")
	require.NoError(t, err)
	assert.Equal(t, "{\n\t\"a\": 1,\n\t\"hooks\": {\n\t\t\"Stop\": [\n\t\t\t{\n\t\t\t\t\"hooks\": [\n\t\t\t\t\t{\n\t\t\t\t\t\t\"command\": \"ours\"\n\t\t\t\t\t}\n\t\t\t\t]\n\t\t\t}\n\t\t]\n\t}\n}\n", string(after))

	after, err = jsonedit.Append(nil, "x", "permissions", "allow")
	require.NoError(t, err)
	assert.JSONEq(t, `{"permissions":{"allow":["x"]}}`, string(after))
}

func TestRemoveLeavesTheHooksOfOthers(t *testing.T) {
	for name, test := range map[string][2]string{
		"in the same group":    {`{"hooks":{"Stop":[{"hooks":[{"command":"ours"},{"command":"a"}]}]}}`, `{"hooks":{"Stop":[{"hooks":[{"command":"a"}]}]}}`},
		"first group":          {`{"hooks":{"Stop":[{"hooks":[{"command":"ours"}]}, {"hooks":[{"command":"a"}]}]}}`, `{"hooks":{"Stop":[{"hooks":[{"command":"a"}]}]}}`},
		"twice":                {`{"hooks":{"Stop":[{"hooks":[{"command":"ours"}]},{"hooks":[{"command":"ours"}]}]},"a":1}`, `{"a":1}`},
		"group with a matcher": {`{"hooks":{"Stop":[{"matcher":"","hooks":[{"command":"ours"}]}],"Start":[]}}`, `{"hooks":{"Start":[]}}`},
		"nothing else":         {`{"hooks":{"Stop":[{"hooks":[{"command":"ours"}]}]}}`, `{}`},
	} {
		t.Run(name, func(t *testing.T) {
			after, err := jsonedit.Remove([]byte(test[0]), isOurs, hookPath...)
			require.NoError(t, err)
			assert.Equal(t, test[1], string(after))
		})
	}
}

func TestRefusesWhatItDoesNotUnderstand(t *testing.T) {
	for _, text := range []string{"{ // comment\n}", "{\"a\": 1,}", "\ufeff{}"} {
		_, err := jsonedit.Append([]byte(text), 1, "a")
		assert.ErrorIs(t, err, jsonedit.ErrNotPlain, text)
		_, err = jsonedit.Remove([]byte(text), isOurs, "a")
		assert.ErrorIs(t, err, jsonedit.ErrNotPlain, text)
	}
	for _, text := range []string{"[]", "3", `{"hooks": []}`, `{"hooks": {"Stop": {}}}`, `{"hooks": null}`} {
		_, err := jsonedit.Append([]byte(text), 1, "hooks", "Stop")
		assert.Error(t, err, text)
		after, err := jsonedit.Remove([]byte(text), isOurs, hookPath...)
		assert.NoError(t, err, text)
		assert.Equal(t, text, string(after))
	}
}
