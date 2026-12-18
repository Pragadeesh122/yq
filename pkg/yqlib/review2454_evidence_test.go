package yqlib

import (
	"testing"

	"github.com/mikefarah/yq/v4/test"
)

// Review evidence for the #2454 fix: object construction and array-indexing
// expressions must not invent output when the incoming context has no
// matching nodes, while all normal (non-empty-context) behaviour is preserved.

func review2454Yaml(t *testing.T, expression string, input string) string {
	t.Helper()
	result, err := NewStringEvaluator().Evaluate(expression, input, NewYamlEncoder(ConfiguredYamlPreferences), NewYamlDecoder(ConfiguredYamlPreferences))
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func review2454Json(t *testing.T, expression string, input string) string {
	t.Helper()
	result, err := NewStringEvaluator().Evaluate(expression, input, NewJSONEncoder(ConfiguredJSONPreferences), NewYamlDecoder(ConfiguredYamlPreferences))
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestReview2454ObjectLiteralWithLiteralValuesFromEmptyContextIsEmpty(t *testing.T) {
	test.AssertResult(t, "", review2454Yaml(t, `. as $x | select(false) | {"k": 1}`, "a: 1\n"))
	test.AssertResult(t, "", review2454Yaml(t, `. as $x | select(false) | {"k": $x}`, "a: 1\n"))
	test.AssertResult(t, "", review2454Yaml(t, `. as $x | select(false) | {"k": 1, "j": $x.a, "m": $x[0]}`, "a: 1\n"))
}

func TestReview2454ObjectLiteralFromEmptyContextIsEmptyForEveryDocument(t *testing.T) {
	test.AssertResult(t, "", review2454Yaml(t, `.[] | select(false) | {"k": 1}`, "a: 1\n---\nb: 2\n"))
	test.AssertResult(t, "", review2454Yaml(t, `.[] | select(false) | {"k": $x}`, "a: 1\n---\nb: 2\n"))
}

func TestReview2454ArrayIndexingOfVariableFromEmptyContextIsEmpty(t *testing.T) {
	test.AssertResult(t, "", review2454Yaml(t, `. as $x | select(false) | $x[0]`, "a: 1\n"))
	test.AssertResult(t, "", review2454Yaml(t, `. as $x | select(false) | $x["a"]`, "a: 1\n"))
	test.AssertResult(t, "", review2454Yaml(t, `. as $x | select(false) | $x[.]`, "a: 1\n"))
	test.AssertResult(t, "", review2454Yaml(t, `. as $x | select(false) | $x[1:2]`, "- 5\n- 6\n"))
}

func TestReview2454ObjectConstructionWithMatchesStillUsesVariablesAndLiterals(t *testing.T) {
	test.AssertResult(t, "k: 1\nl: 2\n", review2454Yaml(t, `. as $x | {"k": $x.a, "l": $x.b}`, "a: 1\nb: 2\n"))
	test.AssertResult(t, "k: 5\n", review2454Yaml(t, `.[] | {"k": .}`, "[5]\n"))
	test.AssertResult(t, "[{v: 2}, {v: 3}]\n", review2454Yaml(t, `map(select(. > 1) | {"v": .})`, "[1, 2, 3]\n"))
}

func TestReview2454ArrayIndexingOfVariableWithMatchesIsUnaffected(t *testing.T) {
	test.AssertResult(t, "5\n", review2454Yaml(t, `. as $x | $x[0]`, "- 5\n- 6\n"))
	test.AssertResult(t, "hello\n", review2454Yaml(t, `. as $x | $x["a"]`, "a: hello\n"))
	test.AssertResult(t, "- 5\n- 6\n", review2454Yaml(t, `. as $x | [$x.[]]`, "- 5\n- 6\n"))
}

func TestReview2454ReporterShapePartiallyFilteredLabsJson(t *testing.T) {
	input := `devices:
  dev_one:
    target: t1
    firmware: f1
  dev_two:
    target: t2
    firmware: f2
    snapshots_only: true
labs:
  lab_all:
    proxy: p1
    devices:
      - dev_one
  lab_mixed:
    proxy: p2
    devices:
      - dev_one
      - dev_two
`
	expected := `[
  {
    "device": "dev_one",
    "target": "t1"
  },
  {
    "device": "dev_one",
    "target": "t1"
  }
]
`
	expression := `. as $r | $r.devices as $d | $r.labs | to_entries | map(.key as $l | .value.devices | map(select($d[.] != null and $d[.].snapshots_only != true) | {"device": ., "target": $d[.].target})) | flatten`
	test.AssertResult(t, expected, review2454Json(t, expression, input))
}
