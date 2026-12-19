package yqlib

import (
	"os"
	"testing"

	"github.com/mikefarah/yq/v4/test"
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
		// upstream issue 2454: object construction after select() filtered
		// every node away must produce nothing, not resurrect a map from the
		// context-independent value expressions.
		skipDoc:     true,
		description: "no matching nodes: variable value must not conjure a map entry",
		document:    "a: 1\nb: 2\n",
		expression:  `. as $x | select(false) | {"k": $x.a}`,
		expected:    []string{},
	},
	{
		skipDoc:     true,
		description: "no matching nodes: literal pair must not conjure a map entry",
		document:    "a: 1\n",
		expression:  `select(false) | {"k": "jumps"}`,
		expected:    []string{},
	},
	{
		skipDoc:     true,
		description: "no matching nodes across documents: nothing is created",
		document:    "a: 1\n---\nb: 2\n",
		expression:  `.[] | select(false) | {"k": "jumps"}`,
		expected:    []string{},
	},
	{
		skipDoc:     true,
		description: "matching node: object construction still uses variables and literals",
		document:    "a: 1\nb: 2\n",
		expression:  `. as $x | {"k": $x.a, "l": $x.b}`,
		expected: []string{
			"D0, P[], (!!map)::k: 1\nl: 2\n",
		},
	},
	{
		skipDoc:     true,
		description: "matching nodes: map/select with object construction keeps correct entries",
		document:    "[1, 2, 3]\n",
		expression:  `map(select(. > 1) | {"v": .})`,
		expected: []string{
			"D0, P[], (!!seq)::[{v: 2}, {v: 3}]\n",
		},
	},
	{
		// upstream issue 2454: the reporter's shape is
		// `map(select(...) | {"k": <self-based>})`. When the select filters
		// everything away, the object after the pipe runs on an empty
		// context and must not conjure a map from `.a` alone.
		skipDoc:     true,
		description: "no matching nodes: self-based value must not conjure a map entry",
		document:    "a: 1\nb: 2\n",
		expression:  `select(false) | {"k": .a}`,
		expected:    []string{},
	},
	{
		skipDoc:     true,
		description: "no matching nodes: map/select with object construction produces an empty array",
		document:    "[1, 2, 3]\n",
		expression:  `map(select(false) | {"v": .}) | length`,
		expected: []string{
			"D0, P[], (!!int)::0\n",
		},
	},
	{
		skipDoc:     true,
		description: "no matching nodes: map/select without object construction produces an empty array",
		document:    "[1, 2, 3]\n",
		expression:  `map(select(false)) | length`,
		expected: []string{
			"D0, P[], (!!int)::0\n",
		},
	},
}

func TestCreateMapOperatorScenarios(t *testing.T) {
	for _, tt := range createMapOperatorScenarios {
		testScenario(t, &tt)
	}
}

// upstream issue 2454: the reporter's exact command, run over the scaled
// four-lab fixture (which keeps one lab whose only device is filtered out by
// the second `and` operand), must terminate and produce exactly the five
// surviving entries — not the cross-multiplied nonsense the empty-context
// bug used to emit.
const issue2454ScaledExpression = `. as $root | $root.labs as $labs | $root.devices as $devices | $labs | to_entries | map(.key as $lab | .value.devices | map(select($devices[.] != null and $devices[.].snapshots_only != true) | {"device": ., "proxy": $labs[$lab].proxy, "target": $devices[.].target, "firmware": $devices[.].firmware, "maintainers": $labs[$lab].maintainers, "snapshots_only": ($devices[.].snapshots_only // false)})) | flatten`

const issue2454ScaledExpectedYaml = `- device: device_a
  proxy: proxy-alpha
  target: target-one
  firmware: initramfs-kernel.bin
  maintainers: "@alpha"
  snapshots_only: false
- device: device_b
  proxy: proxy-alpha
  target: target-two
  firmware: initramfs.itb
  maintainers: "@alpha"
  snapshots_only: false
- device: device_d
  proxy: proxy-beta
  target: target-three
  firmware: initramfs-kernel.bin
  maintainers: "@beta"
  snapshots_only: false
- device: device_f
  proxy: proxy-delta
  target: target-four
  firmware: initramfs-kernel.bin
  maintainers: "@delta"
  snapshots_only: false
- device: device_b
  proxy: proxy-delta
  target: target-two
  firmware: initramfs.itb
  maintainers: "@delta"
  snapshots_only: false
`

func TestCreateMapTwoParamSelectOnScaledLabnetProducesFiveEntries(t *testing.T) {
	raw, err := os.ReadFile("testdata/issue2454_labnet_small.yml")
	if err != nil {
		t.Fatal(err)
	}
	encoder := NewYamlEncoder(ConfiguredYamlPreferences)
	decoder := NewYamlDecoder(ConfiguredYamlPreferences)
	result, err := NewStringEvaluator().Evaluate(issue2454ScaledExpression, string(raw), encoder, decoder)
	if err != nil {
		t.Fatal(err)
	}
	test.AssertResultComplex(t, issue2454ScaledExpectedYaml, result)

	// belt-and-braces: the fully filtered lab must contribute nothing, and
	// its only device must not appear anywhere in the output.
	countEnc := NewYamlEncoder(ConfiguredYamlPreferences)
	countDec := NewYamlDecoder(ConfiguredYamlPreferences)
	countResult, err := NewStringEvaluator().Evaluate(`[.[] | select(.proxy == "proxy-gamma")] | length`, result, countEnc, countDec)
	if err != nil {
		t.Fatal(err)
	}
	test.AssertResultComplex(t, "0\n", countResult)

	countResult2, err := NewStringEvaluator().Evaluate(`[.[] | select(.device == "device_e")] | length`, result, NewYamlEncoder(ConfiguredYamlPreferences), NewYamlDecoder(ConfiguredYamlPreferences))
	if err != nil {
		t.Fatal(err)
	}
	test.AssertResultComplex(t, "0\n", countResult2)
}
