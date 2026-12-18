package yqlib

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mikefarah/yq/v4/test"
)

// runStreamEvaluatorOnFile mirrors what cmd.evaluateSequence does for the default
// (evaluate-in-sequence) path: it builds a real StreamEvaluator, opens the given
// file from disk and drives Decoder.Init / Decoder.Decode through it, printing the
// result with the supplied encoder. See cmd/evaluate_sequence_command.go:153 and
// pkg/yqlib/stream_evaluator.go:44.
func runStreamEvaluatorOnFile(filename string, decoder Decoder, encoder Encoder) (string, error) {
	// cmd/root.go:86 (PersistentPreRun) initialises the parser before any command runs.
	InitExpressionParser()

	var output bytes.Buffer
	printer := NewPrinter(encoder, NewSinglePrinterWriter(&output))
	evaluator := NewStreamEvaluator()
	err := evaluator.EvaluateFiles(".", []string{filename}, printer, decoder)
	return output.String(), err
}

// TestIssue2156TsvBareQuoteNoAutoParse reproduces the exact command from issue 2156:
//
//	yq -ptsv --tsv-auto-parse=f -ojson test.tsv
//
// where test.tsv contains a tab-separated value with a bare double quote:
//
//	Code	Name
//	1010	Caramel "Tradition"
//
// The CsvPreferences{Separator: '\t', AutoParse: false} below is precisely what the
// --tsv-auto-parse=false flag wires onto ConfiguredTsvPreferences (cmd/root.go:146),
// and NewCSVObjectDecoder is the decoder the tsv format factory hands to the CLI
// (pkg/yqlib/format.go:48). The decoder is started the way the CLI starts it (Init
// then Decode via the stream evaluator) and reads a real file from disk.
func TestIssue2156TsvBareQuoteNoAutoParse(t *testing.T) {
	decoder := NewCSVObjectDecoder(CsvPreferences{Separator: '\t', AutoParse: false})

	output, err := runStreamEvaluatorOnFile(filepath.Join("testdata", "bare_quote.tsv"), decoder, JSONFormat.EncoderFactory())

	if err != nil {
		t.Fatalf("issue 2156 still reproduces (bare \" in non-quoted-field): %v", err)
	}
	if !strings.Contains(output, "Caramel") || !strings.Contains(output, "Tradition") {
		t.Fatalf("expected the quoted text to survive decoding, got: %q", output)
	}
}

// TestIssue2156TsvBareQuoteDefaultAutoParse covers the same reported file via the
// default TSV wiring (`yq -ptsv -ojson test.tsv`, auto-parse left on). It proves the
// failure is in the csv reader configuration and not tied to the --tsv-auto-parse flag.
func TestIssue2156TsvBareQuoteDefaultAutoParse(t *testing.T) {
	decoder := TSVFormat.DecoderFactory()

	output, err := runStreamEvaluatorOnFile(filepath.Join("testdata", "bare_quote.tsv"), decoder, JSONFormat.EncoderFactory())

	if err != nil {
		t.Fatalf("issue 2156 still reproduces with default auto-parse (bare \" in non-quoted-field): %v", err)
	}
	if !strings.Contains(output, "Caramel") || !strings.Contains(output, "Tradition") {
		t.Fatalf("expected the quoted text to survive decoding, got: %q", output)
	}
}

// TestIssue2156CsvBareQuoteInNonQuotedField exercises the same shared encoding/csv
// decoder through the csv format. The reporter worked around the issue by switching
// between tsv and csv downloads; because both formats are decoded by the very same
// csvObjectDecoder, a bare quote in a comma-separated field fails identically.
func TestIssue2156CsvBareQuoteInNonQuotedField(t *testing.T) {
	decoder := CSVFormat.DecoderFactory()

	output, err := runStreamEvaluatorOnFile(filepath.Join("testdata", "bare_quote.csv"), decoder, JSONFormat.EncoderFactory())

	if err != nil {
		t.Fatalf("issue 2156 still reproduces for csv (bare \" in non-quoted-field): %v", err)
	}
	if !strings.Contains(output, "Caramel") || !strings.Contains(output, "Tradition") {
		t.Fatalf("expected the quoted text to survive decoding, got: %q", output)
	}
}

// TestIssue2156ProperlyQuotedFieldStillWorks pins the owner-suggested workaround from
// the thread: a correctly quoted / escaped field must decode to its unescaped value.
// Any fix (e.g. enabling LazyQuotes) must keep this behaviour intact.
func TestIssue2156ProperlyQuotedFieldStillWorks(t *testing.T) {
	decoder := TSVFormat.DecoderFactory()

	output, err := runStreamEvaluatorOnFile(filepath.Join("testdata", "quoted_ok.tsv"), decoder, JSONFormat.EncoderFactory())
	if err != nil {
		t.Fatalf("unexpected error decoding properly quoted field: %v", err)
	}

	want := `[
  {
    "Code": 1010,
    "Name": "a \"quoted-field\""
  }
]
`
	test.AssertResult(t, want, output)
}

// TestIssue2156PlainFieldsUnaffected pins that ordinary tsv without any quotes keeps
// decoding exactly as before.
func TestIssue2156PlainFieldsUnaffected(t *testing.T) {
	decoder := TSVFormat.DecoderFactory()

	output, err := runStreamEvaluatorOnFile(filepath.Join("testdata", "plain.tsv"), decoder, JSONFormat.EncoderFactory())
	if err != nil {
		t.Fatalf("unexpected error decoding plain tsv: %v", err)
	}

	want := `[
  {
    "Code": 1010,
    "Name": "Caramel"
  }
]
`
	test.AssertResult(t, want, output)
}

// TestIssue2156QuotedValueStillUnwrapped pins that a fully quoted field is still
// unwrapped (quotes stripped), which LazyQuotes must not change for well-formed input.
func TestIssue2156QuotedValueStillUnwrapped(t *testing.T) {
	decoder := TSVFormat.DecoderFactory()

	output, err := runStreamEvaluatorOnFile(filepath.Join("testdata", "quoted_value.tsv"), decoder, JSONFormat.EncoderFactory())
	if err != nil {
		t.Fatalf("unexpected error decoding quoted value: %v", err)
	}

	want := `[
  {
    "Code": 1010,
    "Name": "hello"
  }
]
`
	test.AssertResult(t, want, output)
}

// TestIssue2156QuotedCsvFieldWithSeparators pins that quoted csv fields containing the
// separator are still parsed as single fields.
func TestIssue2156QuotedCsvFieldWithSeparators(t *testing.T) {
	decoder := CSVFormat.DecoderFactory()

	output, err := runStreamEvaluatorOnFile(filepath.Join("testdata", "quoted_csv.csv"), decoder, JSONFormat.EncoderFactory())
	if err != nil {
		t.Fatalf("unexpected error decoding quoted csv fields: %v", err)
	}

	want := `[
  {
    "name": "Smith, John",
    "note": "a,b,c"
  }
]
`
	test.AssertResult(t, want, output)
}
