package yqlib

import "testing"

// Review evidence for the fix to mikefarah/yq#2318 (assigning from a missing
// field writes null). These scenarios probe the blast radius of running the
// plain-assign path through resultsForRHS with CalcWhenEmpty: the null write
// must be confined to the user-facing `=` operator, and to assignments whose
// LHS actually matches a node.

func TestReview2318_CompoundAssignWithMissingRhsStaysNoOp(t *testing.T) {
	scenarios := []expressionScenario{
		{
			skipDoc:     true,
			description: "multiply-assign from a missing field leaves the value untouched",
			document:    `{a: {x: 1}}`,
			expression:  `.a *= .b`,
			expected: []string{
				"D0, P[], (!!map)::{a: {x: 1}}\n",
			},
		},
		{
			skipDoc:     true,
			description: "subtract-assign from a missing field leaves the value untouched",
			document:    `{a: 4}`,
			expression:  `.a -= .b`,
			expected: []string{
				"D0, P[], (!!map)::{a: 4}\n",
			},
		},
		{
			skipDoc:     true,
			description: "multiply-assign with the n flag from a missing field leaves the value untouched",
			document:    `{a: 1}`,
			expression:  `.a *=n .b`,
			expected: []string{
				"D0, P[], (!!map)::{a: 1}\n",
			},
		},
	}
	for i := range scenarios {
		testScenario(t, &scenarios[i])
	}
}

func TestReview2318_CompoundAssignWithExistingRhsStillWorks(t *testing.T) {
	scenarios := []expressionScenario{
		{
			skipDoc:     true,
			description: "multiply-assign with an existing field still merges",
			document:    `{a: {x: 1}, b: {y: 2}}`,
			expression:  `.a *= .b`,
			expected: []string{
				"D0, P[], (!!map)::{a: {x: 1, y: 2}, b: {y: 2}}\n",
			},
		},
		{
			skipDoc:     true,
			description: "subtract-assign with an existing field still subtracts",
			document:    `{a: 4, b: 1}`,
			expression:  `.a -= .b`,
			expected: []string{
				"D0, P[], (!!map)::{a: 3, b: 1}\n",
			},
		},
	}
	for i := range scenarios {
		testScenario(t, &scenarios[i])
	}
}

func TestReview2318_AssignmentWithEmptyLhsDoesNotEvaluateRhs(t *testing.T) {
	scenarios := []expressionScenario{
		{
			skipDoc:     true,
			description: "assigning into an empty sequence does not run an erroring RHS",
			document:    `{a: [], b: null}`,
			expression:  `.a[] = error("boom")`,
			expected: []string{
				"D0, P[], (!!map)::{a: [], b: null}\n",
			},
		},
		{
			skipDoc:     true,
			description: "assigning into an empty sequence does not run a side-effecting RHS",
			document:    `{a: [], b: null}`,
			expression:  `.a[] = (.b = "x")`,
			expected: []string{
				"D0, P[], (!!map)::{a: [], b: null}\n",
			},
		},
	}
	for i := range scenarios {
		testScenario(t, &scenarios[i])
	}
}

func TestReview2318_UpdateAssignWithMissingRhsStaysNoOp(t *testing.T) {
	scenarios := []expressionScenario{
		{
			skipDoc:     true,
			description: "update-assign from a missing field is still a no-op (unchanged from master)",
			document:    `{foo: abc}`,
			expression:  `.foo |= .bar`,
			expected: []string{
				"D0, P[], (!!map)::{foo: abc}\n",
			},
		},
	}
	for i := range scenarios {
		testScenario(t, &scenarios[i])
	}
}

func TestReview2318_PlainAssignWithEmptyFilterRhsWritesNull(t *testing.T) {
	scenarios := []expressionScenario{
		{
			skipDoc:     true,
			description: "plain assign from a filter that matches nothing now writes null (current branch behaviour)",
			document:    `{a: 1}`,
			expression:  `.a = select(false)`,
			expected: []string{
				"D0, P[], (!!map)::{a: null}\n",
			},
		},
	}
	for i := range scenarios {
		testScenario(t, &scenarios[i])
	}
}
