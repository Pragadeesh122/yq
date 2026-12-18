package yqlib

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/mikefarah/yq/v4/test"
)

// These tests cover https://github.com/mikefarah/yq/issues/2581 :
// parsing a TOML document that nests array-tables several levels deep (with the
// middle array-table repeated) used to fail with
//   Error: bad file 'data1.toml': cannot index array with 'subarray'
//   (strconv.ParseInt: parsing "subarray": invalid syntax)
//
// Each test drives the real decoding path a user hits with `yq file.toml`:
// NewStreamEvaluator().EvaluateFiles(...) -> StreamEvaluator.Evaluate ->
// tomlDecoder.Decode -> treeNavigator.GetMatchingNodes -> printer/encoder,
// reading the document from a real file on disk. Nothing is hand-wired.

func decodeTomlFile(t *testing.T, filename string, encoder Encoder) (string, error) {
	t.Helper()
	InitExpressionParser()

	var output bytes.Buffer
	printer := NewPrinter(encoder, NewSinglePrinterWriter(&output))
	evaluator := NewStreamEvaluator()

	if err := evaluator.EvaluateFiles(".", []string{filename}, printer, NewTomlDecoder()); err != nil {
		return "", err
	}
	return output.String(), nil
}

const issue2581TripleNested = `array:
  - subarray:
      - subsubarray:
          - {}
      - subsubarray:
          - {}
`

func TestIssue2581_DecodeTripleNestedArrayTables(t *testing.T) {
	result, err := decodeTomlFile(t, "testdata/issue2581/data1.toml", NewYamlEncoder(ConfiguredYamlPreferences))
	if err != nil {
		t.Fatalf("unexpected decode error: %v", err)
	}
	test.AssertResultWithContext(t, issue2581TripleNested, result, "issue 2581: triple nested array tables")
}

func TestIssue2581_DecodeTripleNestedArrayTablesJSON(t *testing.T) {
	result, err := decodeTomlFile(t, "testdata/issue2581/data1.toml", NewJSONEncoder(ConfiguredJSONPreferences))
	if err != nil {
		t.Fatalf("unexpected decode error: %v", err)
	}

	const expectedJSON = `{
  "array": [
    {
      "subarray": [
        {
          "subsubarray": [{}]
        },
        {
          "subsubarray": [{}]
        }
      ]
    }
  ]
}`

	var expected interface{}
	if err := json.Unmarshal([]byte(expectedJSON), &expected); err != nil {
		t.Fatalf("bad expected json: %v", err)
	}
	var actual interface{}
	if err := json.Unmarshal([]byte(result), &actual); err != nil {
		t.Fatalf("decoder produced invalid json %q: %v", result, err)
	}

	expectedBytes, _ := json.MarshalIndent(expected, "", "  ")
	actualBytes, _ := json.MarshalIndent(actual, "", "  ")
	test.AssertResultWithContext(t, string(expectedBytes), string(actualBytes), "issue 2581: triple nested array tables (json)")
}

const issue2581TablesUnderArrayTable = `package:
  - name: foo
    metadata:
      bar: baz
      requires-dev:
        ohno: 1
`

func TestIssue2581_DecodeTablesUnderArrayTable(t *testing.T) {
	result, err := decodeTomlFile(t, "testdata/issue2581/data2.toml", NewYamlEncoder(ConfiguredYamlPreferences))
	if err != nil {
		t.Fatalf("unexpected decode error: %v", err)
	}
	test.AssertResultWithContext(t, issue2581TablesUnderArrayTable, result, "issue 2581: nested tables under array table (rouge8)")
}

const issue2581TwoLevelNested = `subarray:
  - subsubarray:
      - {}
  - subsubarray:
      - {}
`

func TestIssue2581_TwoLevelNestedArrayTables(t *testing.T) {
	result, err := decodeTomlFile(t, "testdata/issue2581/data3.toml", NewYamlEncoder(ConfiguredYamlPreferences))
	if err != nil {
		t.Fatalf("unexpected decode error: %v", err)
	}
	test.AssertResultWithContext(t, issue2581TwoLevelNested, result, "issue 2581: two level nested array tables still work")
}

const issue2581InnermostScalarArray = `array:
  - subarray:
      - subsubarray:
          - a
      - subsubarray:
          - b
`

func TestIssue2581_InnermostScalarArray(t *testing.T) {
	result, err := decodeTomlFile(t, "testdata/issue2581/data4.toml", NewYamlEncoder(ConfiguredYamlPreferences))
	if err != nil {
		t.Fatalf("unexpected decode error: %v", err)
	}
	test.AssertResultWithContext(t, issue2581InnermostScalarArray, result, "issue 2581: innermost scalar array still works")
}

// The reporter's literal command `yq data1.toml` round-trips through TOML. The
// decoded structure must survive a TOML encode/decode round-trip unchanged.
func TestIssue2581_TripleNestedArrayTablesRoundTrip(t *testing.T) {
	tomlText, err := decodeTomlFile(t, "testdata/issue2581/data1.toml", NewTomlEncoder())
	if err != nil {
		t.Fatalf("unexpected toml encode error: %v", err)
	}

	scenario := formatScenario{input: tomlText}
	roundTripped := mustProcessFormatScenario(scenario, NewTomlDecoder(), NewYamlEncoder(ConfiguredYamlPreferences))
	test.AssertResultWithContext(t, issue2581TripleNested, roundTripped, "issue 2581: toml round-trip preserves structure")
}
