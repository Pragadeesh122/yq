package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const issue2067InputFile = "testdata/issue-2067/foo.yml"

const issue2067FromYamlExpression = `.data."test.yaml" = (.data."test.yaml" | from_yaml | select(.type == "juicy").c = "DD" | to_yaml)`

const issue2067EnvExpression = `.data."test.yaml" = env(manifests)`

const issue2067StrenvExpression = `.data."test.yaml" = strenv(manifests)`

const issue2067Manifests = "a: b\ntype: plain\n---\nc: DD\ntype: juicy\n---\ne: f\ntype: greenish\n"

const issue2067ExpectedFile = `build: no
data:
  test.yaml: |
    a: b
    type: plain
    ---
    c: DD
    type: juicy
    ---
    e: f
    type: greenish
`

func runIssue2067Yq(t *testing.T, stdin string, args ...string) (string, error) {
	t.Helper()

	originalStdin := os.Stdin
	originalColorsEnabled := colorsEnabled
	originalCompletedSuccessfully := completedSuccessfully
	t.Cleanup(func() {
		os.Stdin = originalStdin
		colorsEnabled = originalColorsEnabled
		completedSuccessfully = originalCompletedSuccessfully
	})
	colorsEnabled = false

	if stdin != "" {
		stdinFilename := filepath.Join(t.TempDir(), "stdin.yml")
		if err := os.WriteFile(stdinFilename, []byte(stdin), 0600); err != nil {
			t.Fatal(err)
		}
		stdinFile, err := os.Open(stdinFilename) // #nosec G304
		if err != nil {
			t.Fatal(err)
		}
		os.Stdin = stdinFile
		t.Cleanup(func() { _ = stdinFile.Close() })
	}

	var stdout bytes.Buffer
	root := New()
	root.SetOut(&stdout)
	root.SetErr(&stdout)
	root.SetArgs(append([]string{"eval", "-M"}, args...))

	err := root.Execute()
	return stdout.String(), err
}

func TestIssue2067FromYamlToYamlAssignmentKeepsAllDocuments(t *testing.T) {
	output, err := runIssue2067Yq(t, "", issue2067FromYamlExpression, issue2067InputFile)
	if err != nil {
		t.Fatalf("unexpected error: %v (output: %v)", err, output)
	}
	if output != issue2067ExpectedFile {
		t.Errorf("expected output:\n%v\ngot:\n%v", issue2067ExpectedFile, output)
	}
}

func TestIssue2067EnvAssignmentKeepsAllDocuments(t *testing.T) {
	t.Setenv("manifests", issue2067Manifests)

	output, err := runIssue2067Yq(t, "", issue2067EnvExpression, issue2067InputFile)
	if err != nil {
		t.Fatalf("unexpected error: %v (output: %v)", err, output)
	}
	for _, want := range []string{"a: b", "type: plain", "c: DD", "type: juicy", "e: f", "type: greenish"} {
		if !strings.Contains(output, want) {
			t.Errorf("output is missing document content %q, got:\n%v", want, output)
		}
	}
}

func TestIssue2067PipedInvocationsKeepAllDocuments(t *testing.T) {
	first, err := runIssue2067Yq(t, "", `.data."test.yaml"`, issue2067InputFile)
	if err != nil {
		t.Fatalf("unexpected error extracting the embedded yaml: %v (output: %v)", err, first)
	}

	second, err := runIssue2067Yq(t, first, `select(.type == "juicy").c = "DD" | to_yaml`)
	if err != nil {
		t.Fatalf("unexpected error updating the embedded yaml: %v (output: %v)", err, second)
	}

	const expected = "a: b\ntype: plain\n\nc: DD\ntype: juicy\n\ne: f\ntype: greenish\n\n"
	if second != expected {
		t.Errorf("expected output:\n%v\ngot:\n%v", expected, second)
	}
}

func TestIssue2067StrenvAssignmentKeepsAllDocuments(t *testing.T) {
	t.Setenv("manifests", issue2067Manifests)

	output, err := runIssue2067Yq(t, "", issue2067StrenvExpression, issue2067InputFile)
	if err != nil {
		t.Fatalf("unexpected error: %v (output: %v)", err, output)
	}
	if output != issue2067ExpectedFile {
		t.Errorf("expected output:\n%v\ngot:\n%v", issue2067ExpectedFile, output)
	}
}

func TestIssue2067MultiDocumentFileIsStillStreamed(t *testing.T) {
	output, err := runIssue2067Yq(t, "", ".", "testdata/issue-2067/multi.yml")
	if err != nil {
		t.Fatalf("unexpected error: %v (output: %v)", err, output)
	}
	const expected = "a: b\n---\nc: d\n---\ne: f\n"
	if output != expected {
		t.Errorf("expected output:\n%v\ngot:\n%v", expected, output)
	}
}
