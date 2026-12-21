package plugin

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestExpandDollarAndBraces(t *testing.T) {
	vars := map[string]string{"REPO": "libs", "ITEM_PATH": "a b.txt"}
	got, err := ExpandArg("alt-i", "p", "$REPO/${ITEM_PATH}", vars, nil)
	require.NoError(t, err)
	require.Equal(t, []string{"libs/a b.txt"}, got)

	got, err = ExpandArg("alt-i", "p", "$$HOME", vars, nil)
	require.NoError(t, err)
	require.Equal(t, []string{"$HOME"}, got)

	got, err = ExpandArg("alt-i", "p", "??literal", vars, nil)
	require.NoError(t, err)
	require.Equal(t, []string{"?literal"}, got)
}

func TestExpandEmptyRequiredAndOptional(t *testing.T) {
	vars := map[string]string{"BUILD": "web", "PROJECT": ""}
	_, err := ExpandArg("alt-x", "scan", "$PROJECT", vars, nil)
	require.EqualError(t, err, "Alt-x scan: $PROJECT is empty")

	got, err := ExpandArg("alt-x", "scan", "?--project=$PROJECT", vars, nil)
	require.NoError(t, err)
	require.Nil(t, got)
}

func TestExpandListWholeArg(t *testing.T) {
	got, err := ExpandArg("alt-x", "p", "$ITEM_REF_LIST", nil, map[string][]string{"ITEM_REF_LIST": {"a/b", "c/d"}})
	require.NoError(t, err)
	require.Equal(t, []string{"a/b", "c/d"}, got)
}

func TestLiteralSpecialCharsStayOneArg(t *testing.T) {
	vars := map[string]string{"NAME": "a b;$(x)\n'q'"}
	got, err := ExpandArg("alt-x", "p", "$NAME", vars, nil)
	require.NoError(t, err)
	require.Equal(t, []string{"a b;$(x)\n'q'"}, got)
}

func TestBadDollarIsError(t *testing.T) {
	_, err := ParseTemplate("$repo")
	require.Error(t, err)
	_, err = ParseTemplate("foo$")
	require.Error(t, err)
}

func TestCheckArgRules(t *testing.T) {
	provided := map[string]map[string]bool{
		"tree":  {"ITEM_REF": true, "WORKDIR": true, "TOOL": true},
		"repos": {"TOOL": true},
	}
	rowVars := map[string]bool{"ITEM_REF": true}
	err := CheckArg("p", "$MISSING", false, false, provided, []string{"tree"}, rowVars)
	require.Error(t, err)
	err = CheckArg("p", "$ITEM_REF", false, false, provided, []string{"tree", "repos"}, rowVars)
	require.Error(t, err)
	err = CheckArg("p", "?$ITEM_REF", false, false, provided, []string{"tree", "repos"}, rowVars)
	require.NoError(t, err)
	err = CheckArg("p", "$WORKDIR", false, false, provided, []string{"tree"}, rowVars)
	require.Error(t, err)
	err = CheckArg("p", "$ITEM_REF_LIST", false, false, provided, []string{"tree"}, rowVars)
	require.Error(t, err)
	err = CheckArg("p", "$ITEM_REF", false, true, provided, []string{"tree"}, rowVars)
	require.Error(t, err)
	err = CheckArg("p", "x$ITEM_REF_LIST", false, true, provided, []string{"tree"}, rowVars)
	require.Error(t, err)
	err = CheckEnv("p", "?FOO=1", false, false, provided, []string{"tree"}, rowVars)
	require.Error(t, err)
}
