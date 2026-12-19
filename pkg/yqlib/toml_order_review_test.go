package yqlib

import (
	"strings"
	"testing"

	"github.com/mikefarah/yq/v4/test"
)

// Review evidence for issue 2853 change: independent checks through the real
// -ptoml / -otoml pipeline (NewTomlDecoder + NewTomlEncoder via
// processFormatScenario), covering reported setups and regressions measured
// against the master binary.

func reviewRoundTripToml(t *testing.T, input string) string {
	t.Helper()
	result, err := processFormatScenario(formatScenario{input: input}, NewTomlDecoder(), NewTomlEncoder())
	if err != nil {
		t.Fatalf("unexpected error round-tripping TOML: %v", err)
	}
	return result
}

// A sub-table created by a dotted key inside a table body is defined in the
// document before the following sibling header table; it must not be pushed
// after it. Master emits [t1], [t1.a.b], [t2]; the branch emits [t1], [t2],
// [t1.a.b].
func TestTomlReviewDottedKeySubTableStaysBeforeLaterHeader(t *testing.T) {
	scenario := formatScenario{
		description: "dotted-key table inside [t1] stays before later sibling [t2]",
		input:       "[t1]\nx = 1\na.b.c = 1\n\n[t2]\ny = 2\n",
		expected:    "[t1]\nx = 1\n\n[t1.a.b]\nc = 1\n\n[t2]\ny = 2\n",
	}
	test.AssertResultWithContext(t, scenario.expected, mustProcessFormatScenario(scenario, NewTomlDecoder(), NewTomlEncoder()), scenario.description)
}

// Same complaint for a root-level dotted key: master emits [owner] before
// [database]; the branch hoists [owner] to the end of the file.
func TestTomlReviewRootDottedKeyTableBeforeHeaderTables(t *testing.T) {
	scenario := formatScenario{
		description: "root dotted-key table keeps its place before header tables",
		input:       "owner.dob = \"1979\"\n\n[database]\nserver = \"x\"\ncreds.user = \"sally\"\n\n[servers.alpha]\nip = \"1\"\n",
		expected:    "[owner]\ndob = \"1979\"\n\n[database]\nserver = \"x\"\n\n[database.creds]\nuser = \"sally\"\n\n[servers.alpha]\nip = \"1\"\n",
	}
	test.AssertResultWithContext(t, scenario.expected, mustProcessFormatScenario(scenario, NewTomlDecoder(), NewTomlEncoder()), scenario.description)
}

// Table added by an expression must survive the collection rewrite (master
// prints it; the first cut of the change dropped untagged !!map-less tables).
func TestTomlReviewExpressionCreatedTableNotLost(t *testing.T) {
	scenario := formatScenario{
		description: "expression-created table is still emitted",
		input:       "[b]\nx = 1\n\n[c]\ny = 2\n",
		expression:  ".newtbl.z = 9",
	}
	output := mustProcessFormatScenario(scenario, NewTomlDecoder(), NewTomlEncoder())
	if !strings.Contains(output, "[newtbl]") || !strings.Contains(output, "z = 9") {
		t.Errorf("expression-created table was dropped\nfull output:\n%s", output)
	}
}

// The decoder still marks table value nodes EncodeHintSeparateBlock, so the
// HCL encoder (which matches on the value node) keeps labelled blocks.
func TestTomlReviewTomlToHclKeepsBlockLabels(t *testing.T) {
	scenario := formatScenario{
		description: "TOML tables still encode as labelled HCL blocks",
		input:       "[a]\n[a.b]\nx = 1\n[a.c]\ny = 2\n",
		expected:    "a \"b\" {\n  x = 1\n}\na \"c\" {\n  y = 2\n}\n",
	}
	test.AssertResultWithContext(t, scenario.expected, mustProcessFormatScenario(scenario, NewTomlDecoder(), NewHclEncoder(ConfiguredHclPreferences)), scenario.description)
}

// A table introduced by an expression sorts after every decoded table.
func TestTomlReviewExpressionAddedTableLast(t *testing.T) {
	output := reviewEvalToml(t, "[b]\nx = 1\n\n[c]\ny = 2\n\n[d]\nw = 3\n", `. * {"extra": {"k": 1}}`)
	got := tomlTableHeaders(output)
	want := []string{"[b]", "[c]", "[d]", "[extra]"}
	if !equalStringSlices(got, want) {
		t.Errorf("expression-added table must be emitted last\n got: %v\nwant: %v\nfull output:\n%s", got, want, output)
	}
}

func reviewEvalToml(t *testing.T, input, expression string) string {
	t.Helper()
	result, err := processFormatScenario(formatScenario{input: input, expression: expression}, NewTomlDecoder(), NewTomlEncoder())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	return result
}

// YAML input: children of an attribute-less implicit parent keep content order
// (sub-table before array-of-tables), matching master.
func TestTomlReviewYamlImplicitParentChildOrder(t *testing.T) {
	result, err := processFormatScenario(formatScenario{input: "a:\n  y:\n    z: 2\n  x:\n    - k: 1\n"}, NewYamlDecoder(ConfiguredYamlPreferences), NewTomlEncoder())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got := tomlTableHeaders(result)
	want := []string{"[a.y]", "[[a.x]]"}
	if !equalStringSlices(got, want) {
		t.Errorf("implicit parent must emit children in content order\n got: %v\nwant: %v\nfull output:\n%s", got, want, result)
	}
}

// Out-of-order header definition (legal TOML): [a.b] declared before [a].
// Under the accepted document-order rule the headers come out as defined.
func TestTomlReviewOutOfOrderHeaderDefinitionDocumentOrder(t *testing.T) {
	output := reviewRoundTripToml(t, "[a.b]\nfirst = 1\n\n[a]\nsecond = 2\n\n[a.c]\nthird = 3\n")
	got := tomlTableHeaders(output)
	want := []string{"[a.b]", "[a]", "[a.c]"}
	if !equalStringSlices(got, want) {
		t.Errorf("headers must follow document order\n got: %v\nwant: %v\nfull output:\n%s", got, want, output)
	}
}

// Array-of-tables sub-sections stay inside their element region when
// definition order re-sorts them (data binds to the right element).
func TestTomlReviewAotElementRegionsKeepData(t *testing.T) {
	input := "[[a]]\nx = 1\n\n[a.b]\ny = 2\n\n[[a.c]]\nk = 1\n\n[[a]]\nx = 2\n\n[a.b]\ny = 3\n\n[[a.c]]\nk = 2\n"
	output := reviewRoundTripToml(t, input)
	got := tomlTableHeaders(output)
	want := []string{"[[a]]", "[a.b]", "[[a.c]]", "[[a]]", "[a.b]", "[[a.c]]"}
	if !equalStringSlices(got, want) {
		t.Errorf("array element regions must keep their sub-sections\n got: %v\nwant: %v\nfull output:\n%s", got, want, output)
	}
	for _, want2 := range []string{"x = 1", "x = 2", "y = 2", "y = 3", "k = 1", "k = 2"} {
		if !strings.Contains(output, want2) {
			t.Errorf("value lost: %q\nfull output:\n%s", want2, output)
		}
	}
}
