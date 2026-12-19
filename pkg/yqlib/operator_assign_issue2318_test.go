package yqlib

import "testing"

// TestIssue2318_AssignFromUndefinedField reproduces mikefarah/yq#2318 at the
// expression-engine level. The null document input (document == "") matches the
// `yq -n` invocation from the report.
//
//	yq -n '.foo = "abc" | .foo = .bar'
//
// Assigning a value from an undefined field (.bar) should overwrite the
// existing value with null, but the assignment is currently skipped when the
// RHS matches nothing, leaving foo as "abc".
func TestIssue2318_AssignFromUndefinedField(t *testing.T) {
	scenarios := []expressionScenario{
		{
			skipDoc:     true,
			description: "overwrite existing value with undefined field",
			expression:  `.foo = "abc" | .foo = .bar`,
			expected: []string{
				"D0, P[], ()::foo: null\n",
			},
		},
	}
	for i := range scenarios {
		testScenario(t, &scenarios[i])
	}
}
