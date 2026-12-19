package yqlib

import (
	"bytes"
	"encoding/csv"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func reviewWriteFile(t *testing.T, name string, contents string) string {
	t.Helper()
	filename := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(filename, []byte(contents), 0600); err != nil {
		t.Fatalf("could not write %v: %v", name, err)
	}
	return filename
}

func reviewEvaluateFiles(t *testing.T, decoder Decoder, filename string) (string, error) {
	t.Helper()
	InitExpressionParser()
	var output bytes.Buffer
	printer := NewPrinter(NewJSONEncoder(ConfiguredJSONPreferences), NewSinglePrinterWriter(&output))
	err := NewStreamEvaluator().EvaluateFiles(".", []string{filename}, printer, decoder)
	return output.String(), err
}

func reviewEvaluateAll(t *testing.T, decoder Decoder, filename string) (string, error) {
	t.Helper()
	InitExpressionParser()
	var output bytes.Buffer
	printer := NewPrinter(NewJSONEncoder(ConfiguredJSONPreferences), NewSinglePrinterWriter(&output))
	err := NewAllAtOnceEvaluator().EvaluateFiles(".", []string{filename}, printer, decoder)
	return output.String(), err
}

const reviewBareQuoteTsv = "Code\tName\n1010\tCaramel \"Tradition\"\n"

func TestReviewEvalAllTsvBareQuote(t *testing.T) {
	filename := reviewWriteFile(t, "bare_quote.tsv", reviewBareQuoteTsv)

	output, err := reviewEvaluateAll(t, TSVFormat.DecoderFactory(), filename)

	if err != nil {
		t.Fatalf("eval-all should accept a bare quote, got: %v", err)
	}
	if !strings.Contains(output, `Caramel \"Tradition\"`) {
		t.Fatalf("expected the bare quote to survive decoding, got: %q", output)
	}
}

func TestReviewCustomSeparatorBareQuote(t *testing.T) {
	filename := reviewWriteFile(t, "bare_quote.psv", "Code|Name\n1010|Caramel \"Tradition\"\n")

	decoder := NewCSVObjectDecoder(CsvPreferences{Separator: '|', AutoParse: true})
	output, err := reviewEvaluateFiles(t, decoder, filename)

	if err != nil {
		t.Fatalf("custom separator should accept a bare quote, got: %v", err)
	}
	if !strings.Contains(output, `Caramel \"Tradition\"`) {
		t.Fatalf("expected the bare quote to survive decoding, got: %q", output)
	}
}

func TestReviewStrictQuotesRestoresOldTsvBehaviour(t *testing.T) {
	filename := reviewWriteFile(t, "bare_quote.tsv", reviewBareQuoteTsv)

	decoder := NewCSVObjectDecoder(CsvPreferences{Separator: '\t', AutoParse: true, StrictQuotes: true})
	_, err := reviewEvaluateFiles(t, decoder, filename)

	if !errors.Is(err, csv.ErrBareQuote) {
		t.Fatalf("strict tsv quotes should still reject a bare quote, got: %v", err)
	}
}

func TestReviewStrictQuotesRestoresOldCsvBehaviour(t *testing.T) {
	filename := reviewWriteFile(t, "bare_quote.csv", "Code,Name\n1010,Caramel \"Tradition\"\n")

	decoder := NewCSVObjectDecoder(CsvPreferences{Separator: ',', AutoParse: true, StrictQuotes: true})
	_, err := reviewEvaluateFiles(t, decoder, filename)

	if !errors.Is(err, csv.ErrBareQuote) {
		t.Fatalf("strict csv quotes should still reject a bare quote, got: %v", err)
	}
}

func TestReviewDefaultPreferencesAreNotStrict(t *testing.T) {
	if NewDefaultCsvPreferences().StrictQuotes {
		t.Fatalf("csv default should be lenient")
	}
	if NewDefaultTsvPreferences().StrictQuotes {
		t.Fatalf("tsv default should be lenient")
	}
}
