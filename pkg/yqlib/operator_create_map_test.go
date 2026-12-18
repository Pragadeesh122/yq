package yqlib

import (
	"testing"
)

var createMapOperatorScenarios = []expressionScenario{
	{
		document:   ``,
		expression: `"frog": "jumps"`,
		expected: []string{
			"D0, P[], (!!seq)::- [{frog: jumps}]\n",
		},
	},
	{
		skipDoc:     true,
		description: "sets key properly",
		expression:  `("frog": "jumps") | .[0][0] | .frog`,
		expected: []string{
			"D0, P[0 0 frog], (!!str)::jumps\n",
		},
	},
	{
		skipDoc:     true,
		description: "sets key properly on map",
		expression:  `{"frog": "jumps"} | .frog`,
		expected: []string{
			"D0, P[frog], (!!str)::jumps\n",
		},
	},
	{
		document:   `{name: Mike, pets: [cat, dog]}`,
		expression: `(.name: .pets.[]) | .[0][0] | ..`,
		expected: []string{
			"D0, P[0 0], (!!map)::Mike: cat\n",
			"D0, P[0 0 Mike], (!!str)::cat\n",
		},
	},
	{
		description: "check path of nested child",
		document:    "pets:\n  cows: value",
		expression:  `("b":.pets) | .[0][0] | .b.cows`,
		expected: []string{
			"D0, P[0 0 b cows], (!!str)::value\n",
		},
	},
	{
		document:   `{name: Mike, age: 32}`,
		expression: `.name: .age`,
		expected: []string{
			"D0, P[], (!!seq)::- [{Mike: 32}]\n",
		},
	},
	{
		document:   `{name: Mike, pets: [cat, dog]}`,
		expression: `.name: .pets.[]`,
		expected: []string{
			"D0, P[], (!!seq)::- [{Mike: cat}, {Mike: dog}]\n",
		},
	},
	{
		document:   `{name: Mike, pets: [cat, dog], food: [hotdog, burger]}`,
		expression: `.name: .pets.[], "f":.food.[]`,
		expected: []string{
			"D0, P[], (!!seq)::- [{Mike: cat}, {Mike: dog}]\n",
			"D0, P[], (!!seq)::- [{f: hotdog}, {f: burger}]\n",
		},
	},
	{
		document:   "{name: Mike, pets: [cat, dog], food: [hotdog, burger]}\n---\n{name: Fred, pets: [mouse], food: [pizza, onion, apple]}",
		expression: `.name: .pets.[], "f":.food.[]`,
		expected: []string{
			"D0, P[], (!!seq)::- [{Mike: cat}, {Mike: dog}]\n- [{Fred: mouse}]\n",
			"D0, P[], (!!seq)::- [{f: hotdog}, {f: burger}]\n- [{f: pizza}, {f: onion}, {f: apple}]\n",
		},
	},
	{
		document:   `{name: Mike, pets: {cows: [apl, bba]}}`,
		expression: `"a":.name, "b":.pets`,
		expected: []string{
			"D0, P[], (!!seq)::- [{a: Mike}]\n",
			"D0, P[], (!!seq)::- [{b: {cows: [apl, bba]}}]\n",
		},
	},
	{
		document:   `{name: Mike}`,
		expression: `"wrap": .`,
		expected: []string{
			"D0, P[], (!!seq)::- [{wrap: {name: Mike}}]\n",
		},
	},
	{
		document:   "{name: Mike}\n---\n{name: Bob}",
		expression: `"wrap": .`,
		expected: []string{
			"D0, P[], (!!seq)::- [{wrap: {name: Mike}}]\n- [{wrap: {name: Bob}}]\n",
		},
	},
	{
		document:   "{name: Mike}\n---\n{name: Bob}",
		expression: `"wrap": ., .name: "great"`,
		expected: []string{
			"D0, P[], (!!seq)::- [{wrap: {name: Mike}}]\n- [{wrap: {name: Bob}}]\n",
			"D0, P[], (!!seq)::- [{Mike: great}]\n- [{Bob: great}]\n",
		},
	},
	{
		// #2454: object construction after select() has filtered every node away
		// must produce nothing. The literal value used to be cross-multiplied into a
		// bogus entry from the empty context.
		skipDoc:     true,
		description: "object literal with a literal value after selecting everything is empty",
		document:    "a: 1\n",
		expression:  `. as $x | select(false) | {"k": 1}`,
		expected:    []string{},
	},
	{
		skipDoc:     true,
		description: "object literal with a variable value after selecting everything is empty",
		document:    "a: 1\n",
		expression:  `. as $x | select(false) | {"k": $x}`,
		expected:    []string{},
	},
	{
		skipDoc:     true,
		description: "object literal with literal, variable and dynamic index values after selecting everything is empty",
		document:    "a: 1\n",
		expression:  `. as $x | select(false) | {"k": 1, "j": $x.a, "m": $x[0]}`,
		expected:    []string{},
	},
	{
		skipDoc:     true,
		description: "self-based object literal after selecting everything is empty",
		document:    "a: 1\n",
		expression:  `select(false) | {"k": .a}`,
		expected:    []string{},
	},
	{
		skipDoc:     true,
		description: "object literal after selecting everything stays empty for every document",
		document:    "a: 1\n---\nb: 2\n",
		expression:  `.[] | select(false) | {"k": 1}`,
		expected:    []string{},
	},
	{
		skipDoc:     true,
		description: "map of object literals after selecting everything is an empty array",
		document:    "[1, 2, 3]\n",
		expression:  `map(select(false) | {"k": .})`,
		expected: []string{
			"D0, P[], (!!seq)::[]\n",
		},
	},
	{
		skipDoc:     true,
		description: "object construction with matches still resolves variables and literals",
		document:    "a: 1\nb: 2\n",
		expression:  `. as $x | {"k": $x.a, "l": $x.b}`,
		expected: []string{
			"D0, P[], (!!map)::k: 1\nl: 2\n",
		},
	},
	{
		skipDoc:     true,
		description: "map of object literals after a partial select keeps the matches",
		document:    "[1, 2, 3]\n",
		expression:  `map(select(. > 1) | {"v": .})`,
		expected: []string{
			"D0, P[], (!!seq)::[{v: 2}, {v: 3}]\n",
		},
	},
}

func TestCreateMapOperatorScenarios(t *testing.T) {
	for _, tt := range createMapOperatorScenarios {
		testScenario(t, &tt)
	}
}
