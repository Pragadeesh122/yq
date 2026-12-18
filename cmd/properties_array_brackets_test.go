package cmd

import (
	"bytes"
	"testing"

	"github.com/mikefarah/yq/v4/pkg/yqlib"
)

// runYqWithPropertiesPrefs drives the real yq CLI end to end: it builds the
// cobra command exactly as main() does, parses the user supplied flags (which
// is what populates yqlib.ConfiguredPropertiesPreferences) and returns the
// captured stdout. The properties preferences are reset to their documented
// defaults first so a fresh process is simulated, regardless of anything a
// previous test in the same binary may have left behind.
func runYqWithPropertiesPrefs(t *testing.T, args ...string) string {
	t.Helper()

	savedPreferences := yqlib.ConfiguredPropertiesPreferences.Copy()
	defer func() { yqlib.ConfiguredPropertiesPreferences = savedPreferences }()

	yqlib.ConfiguredPropertiesPreferences = yqlib.NewDefaultPropertiesPreferences()

	var output bytes.Buffer

	cmd := New()
	cmd.SetOut(&output)
	cmd.SetErr(&output)
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	cmd.SetArgs(append([]string{"eval"}, args...))

	if err := cmd.Execute(); err != nil {
		t.Fatalf("yq eval %v returned error: %v\noutput:\n%v", args, err, output.String())
	}

	return output.String()
}

func TestPropertiesDecodeArrayBracketsFlat(t *testing.T) {
	// Issue 2253: yq -p=props -o=y --properties-array-brackets input.properties
	actual := runYqWithPropertiesPrefs(t, "-p=props", "-o=y", "--properties-array-brackets", "testdata/brackets_flat.properties")

	expected := `arr:
  - name: test
    value: "5"
  - name: test2
    value: "10"
`

	if actual != expected {
		t.Errorf("unexpected output for bracket array decode\ngot:\n%v\nwant:\n%v", actual, expected)
	}
}

func TestPropertiesDecodeArrayBracketsPersonPets(t *testing.T) {
	// Issue 2253 (GrahamHannington): yq -p=props -o=yaml --properties-array-brackets test.properties
	actual := runYqWithPropertiesPrefs(t, "-p=props", "-o=yaml", "--properties-array-brackets", "testdata/brackets_person_pets.properties")

	expected := `person:
  name: Mike Wazowski
  pets:
    - name: Felix
      species: cat
    - name: Fido
      species: dog
`

	if actual != expected {
		t.Errorf("unexpected output for person/pets bracket decode\ngot:\n%v\nwant:\n%v", actual, expected)
	}
}

func TestPropertiesDecodeNestedArrayBrackets(t *testing.T) {
	// Issue 2253 (GrahamHannington): nested Spring Boot style array paths in brackets.
	actual := runYqWithPropertiesPrefs(t, "-p=props", "-o=y", "--properties-array-brackets", "testdata/brackets_nested.properties")

	expected := `people:
  - name: Mike Wazowski
    pets:
      - name: Felix
        species: cat
        legs: "4"
      - name: Lucky
        species: dog
        legs: "3"
  - name: Alpha
    pets:
      - name: Bravo
        species: ferret
        legs: "4"
      - name: Charlie
        species: ferret
        legs: "4"
`

	if actual != expected {
		t.Errorf("unexpected output for nested bracket decode\ngot:\n%v\nwant:\n%v", actual, expected)
	}
}

func TestPropertiesDecodeDotIndexedArraysWithoutFlag(t *testing.T) {
	// Must not change: the documented ".0" dot-index style has always produced
	// arrays on decode, without needing the --properties-array-brackets flag.
	actual := runYqWithPropertiesPrefs(t, "-p=props", "-o=y", "testdata/dot_indexed.properties")

	expected := `arr:
  - name: test
  - name: test2
`

	if actual != expected {
		t.Errorf("unexpected output for dot indexed decode\ngot:\n%v\nwant:\n%v", actual, expected)
	}
}

func TestPropertiesDecodeBracketsWithoutFlagStayLiteral(t *testing.T) {
	// Must not change: without --properties-array-brackets, "arr[0]" is a plain
	// map key. This is the default behaviour every existing user relies on and
	// also proves the bracket decoding is genuinely opt-in.
	actual := runYqWithPropertiesPrefs(t, "-p=props", "-o=y", "testdata/brackets_flat.properties")

	expected := `arr[0]:
  name: test
  value: "5"
arr[1]:
  name: test2
  value: "10"
`

	if actual != expected {
		t.Errorf("unexpected output for bracket decode without the flag\ngot:\n%v\nwant:\n%v", actual, expected)
	}
}

func TestPropertiesEncodeArrayBrackets(t *testing.T) {
	// Must not change: --properties-array-brackets continues to emit bracketed
	// array paths when encoding properties.
	actual := runYqWithPropertiesPrefs(t, "-o=props", "--properties-array-brackets", "testdata/encode_input.yaml")

	expected := `arr[0].name = test
arr[0].value = 5
arr[1].name = test2
arr[1].value = 10
`

	if actual != expected {
		t.Errorf("unexpected output for bracket encode\ngot:\n%v\nwant:\n%v", actual, expected)
	}
}
