package yqlib

import (
	"testing"
)

const issue2067Document = `build: no
data:
  test.yaml: |
    a: b
    type: plain
    ---
    c: d
    type: juicy
    ---
    e: f
    type: greenish
`

const issue2067Manifests = "a: b\ntype: plain\n---\nc: DD\ntype: juicy\n---\ne: f\ntype: greenish\n"

const issue2067AllDocuments = "D0, P[], (!!map)::build: no\ndata:\n    test.yaml: |\n        a: b\n        type: plain\n        ---\n        c: DD\n        type: juicy\n        ---\n        e: f\n        type: greenish\n"

var issue2067BugScenarios = []expressionScenario{
	{
		skipDoc:     true,
		description: "from_yaml decodes every document of a multi document string",
		document:    issue2067Document,
		expression:  `.data."test.yaml" | from_yaml`,
		expected: []string{
			"D0, P[data test.yaml], (!!map)::a: b\ntype: plain\n",
			"D0, P[data test.yaml], (!!map)::c: d\ntype: juicy\n",
			"D0, P[data test.yaml], (!!map)::e: f\ntype: greenish\n",
		},
	},
	{
		skipDoc:     true,
		description: "round trip a multi document yaml string through from_yaml and to_yaml",
		document:    issue2067Document,
		expression:  `.data."test.yaml" = (.data."test.yaml" | from_yaml | select(.type == "juicy").c = "DD" | to_yaml)`,
		expected: []string{
			issue2067AllDocuments,
		},
	},
	{
		skipDoc:     true,
		description: "env keeps every document of a multi document value",
		document:    issue2067Document,
		expression:  `.data."test.yaml" = env(issue2067Manifests)`,
		expected: []string{
			issue2067AllDocuments,
		},
	},
}

var issue2067StableScenarios = []expressionScenario{
	{
		skipDoc:     true,
		description: "a single document string still decodes to a single document",
		document:    `a: "b: c\nd: e"`,
		expression:  `.a | from_yaml`,
		expected: []string{
			"D0, P[a], (!!map)::b: c\nd: e\n",
		},
	},
	{
		skipDoc:     true,
		description: "strenv keeps the raw multi document string as is",
		document:    issue2067Document,
		expression:  `.data."test.yaml" = strenv(issue2067Manifests)`,
		expected: []string{
			issue2067AllDocuments,
		},
	},
	{
		skipDoc:     true,
		description: "a multi document file is still streamed document by document",
		document:    "a: b\n---\nc: d\n---\ne: f\n",
		expression:  `.`,
		expected: []string{
			"D0, P[], (!!map)::a: b\n",
			"D1, P[], (!!map)::c: d\n",
			"D2, P[], (!!map)::e: f\n",
		},
	},
}

func TestIssue2067MultiDocumentStringBugScenarios(t *testing.T) {
	t.Setenv("issue2067Manifests", issue2067Manifests)
	runIssue2067Scenarios(t, issue2067BugScenarios)
}

func TestIssue2067MultiDocumentStringStableScenarios(t *testing.T) {
	t.Setenv("issue2067Manifests", issue2067Manifests)
	runIssue2067Scenarios(t, issue2067StableScenarios)
}

func runIssue2067Scenarios(t *testing.T, scenarios []expressionScenario) {
	t.Helper()
	for i := range scenarios {
		scenario := scenarios[i]
		t.Run(scenario.description, func(t *testing.T) {
			testScenario(t, &scenario)
		})
	}
}
