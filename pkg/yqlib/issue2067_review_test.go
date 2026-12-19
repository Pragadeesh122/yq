package yqlib

import (
	"testing"
)

const reviewMultiSrc = `src: |
  a: b
  type: plain
  ---
  c: d
  type: juicy
`

const reviewMultiEnv = "a: b\ntype: plain\n---\nc: DD\ntype: juicy\n"

var issue2067ReviewPartialGroupScenarios = []expressionScenario{
	{
		skipDoc:     true,
		description: "to_yaml after select should join only the documents that survived the filter",
		document:    reviewMultiSrc,
		expression:  `.out = (.src | from_yaml | select(.type == "juicy") | to_yaml)`,
		expected: []string{
			"D0, P[], (!!map)::out: |\n    c: d\n    type: juicy\n",
		},
	},
	{
		skipDoc:     true,
		description: "env assignment after select should assign only the document that survived the filter",
		document:    `out: null`,
		expression:  `.out = (env(reviewMultiEnv) | select(.type == "juicy"))`,
		expected: []string{
			"D0, P[], (!!map)::out: |\n    c: DD\n    type: juicy\n",
		},
	},
}

var issue2067ReviewStableScenarios = []expressionScenario{
	{
		skipDoc:     true,
		description: "assigning a single document string still assigns a map, not a string",
		document:    `a: "foo: bar"`,
		expression:  `.b = (.a | from_yaml)`,
		expected: []string{
			"D0, P[], (!!map)::a: \"foo: bar\"\nb:\n    foo: bar\n",
		},
	},
	{
		skipDoc:     true,
		description: "env of a plain scalar still returns a scalar",
		document:    `out: null`,
		expression:  `.out = env(reviewScalar)`,
		expected: []string{
			"D0, P[], (!!map)::out: hello\n",
		},
	},
	{
		skipDoc:     true,
		description: "assignment of several unrelated matches still keeps the last one",
		document:    `a: 1`,
		expression:  `.out = ("one","two","three")`,
		expected: []string{
			"D0, P[], (!!map)::a: 1\nout: three\n",
		},
	},
}

func TestIssue2067ReviewPartialGroupScenarios(t *testing.T) {
	t.Setenv("reviewMultiEnv", reviewMultiEnv)
	for i := range issue2067ReviewPartialGroupScenarios {
		scenario := issue2067ReviewPartialGroupScenarios[i]
		t.Run(scenario.description, func(t *testing.T) {
			testScenario(t, &scenario)
		})
	}
}

func TestIssue2067ReviewStableScenarios(t *testing.T) {
	t.Setenv("reviewScalar", "hello")
	for i := range issue2067ReviewStableScenarios {
		scenario := issue2067ReviewStableScenarios[i]
		t.Run(scenario.description, func(t *testing.T) {
			testScenario(t, &scenario)
		})
	}
}
