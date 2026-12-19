package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const reviewIssue2067File = "testdata/issue-2067/foo.yml"

const reviewIssue2067ThreeDocs = "a: b\ntype: plain\n---\nc: d\ntype: juicy\n---\ne: f\ntype: greenish"

const reviewIssue2067UpdatedDocs = "a: b\ntype: plain\n---\nc: DD\ntype: juicy\n---\ne: f\ntype: greenish"

const reviewIssue2067ExpectedFile = `build: no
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

func runReviewYq(t *testing.T, stdin string, args ...string) (string, error) {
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
	root.SetArgs(append([]string{"eval"}, args...))

	err := root.Execute()
	return stdout.String(), err
}

func writeReviewFile(t *testing.T, name string, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

// mirrors the reporter's setup 2 verbatim: three shell steps, with the second
// one's stdout (command-substituted, so right-trimmed) exported as the env var.
func TestIssue2067ReviewReporterEnvPipelineEndToEnd(t *testing.T) {
	extracted, err := runReviewYq(t, "", `.data."test.yaml"`, reviewIssue2067File)
	if err != nil {
		t.Fatalf("unexpected error extracting the embedded yaml: %v (output: %v)", err, extracted)
	}
	if got := strings.TrimRight(extracted, "\n"); got != reviewIssue2067ThreeDocs {
		t.Fatalf("extraction changed the embedded yaml, got:\n%v", got)
	}

	updated, err := runReviewYq(t, extracted, `select(.type == "juicy").c = "DD"`)
	if err != nil {
		t.Fatalf("unexpected error updating the embedded yaml: %v (output: %v)", err, updated)
	}
	manifests := strings.TrimRight(updated, "\n")
	if manifests != reviewIssue2067UpdatedDocs {
		t.Fatalf("update did not produce the expected manifests, got:\n%v", manifests)
	}

	t.Setenv("manifests", manifests)

	final, err := runReviewYq(t, "", `.data."test.yaml" = env(manifests)`, reviewIssue2067File)
	if err != nil {
		t.Fatalf("unexpected error assigning env(manifests): %v (output: %v)", err, final)
	}
	if final != reviewIssue2067ExpectedFile {
		t.Errorf("expected output:\n%v\ngot:\n%v", reviewIssue2067ExpectedFile, final)
	}
}

// mirrors the reporter's setup 1 command line as typed, without -M.
func TestIssue2067ReviewReporterCommandWithoutMultiFlag(t *testing.T) {
	output, err := runReviewYq(t, "", `.data."test.yaml" = (.data."test.yaml" | from_yaml | select(.type == "juicy").c = "DD" | to_yaml)`, reviewIssue2067File)
	if err != nil {
		t.Fatalf("unexpected error: %v (output: %v)", err, output)
	}
	if output != reviewIssue2067ExpectedFile {
		t.Errorf("expected output:\n%v\ngot:\n%v", reviewIssue2067ExpectedFile, output)
	}
}

// the output of a standalone `... | to_yaml` must not depend on unrelated
// operators in front of the pipe: a decoded group either always joins or never
// does, per the contract that to_yaml joins the documents with ---.
func TestIssue2067ReviewStandaloneToYamlJoinsConsistently(t *testing.T) {
	t.Setenv("reviewM", reviewIssue2067UpdatedDocs+"\n")

	envAlone, err := runReviewYq(t, "", `env(reviewM) | to_yaml`, reviewIssue2067File)
	if err != nil {
		t.Fatalf("unexpected error: %v (output: %v)", err, envAlone)
	}
	envAfterAssign, err := runReviewYq(t, "", `.build = 1 | env(reviewM) | to_yaml`, reviewIssue2067File)
	if err != nil {
		t.Fatalf("unexpected error: %v (output: %v)", err, envAfterAssign)
	}
	if envAlone != envAfterAssign {
		t.Errorf("`env(m) | to_yaml` depends on an unrelated leading operator.\ngot without prefix:\n%v\ngot with prefix:\n%v", envAlone, envAfterAssign)
	}

	strRoot := writeReviewFile(t, "str-root.yml", "\"p: 1\\n---\\nq: 2\"\n")
	strWrap := writeReviewFile(t, "str-wrap.yml", "a: \"p: 1\\n---\\nq: 2\"\n")

	fromRoot, err := runReviewYq(t, "", `from_yaml | to_yaml`, strRoot)
	if err != nil {
		t.Fatalf("unexpected error: %v (output: %v)", err, fromRoot)
	}
	fromWrapped, err := runReviewYq(t, "", `.a | from_yaml | to_yaml`, strWrap)
	if err != nil {
		t.Fatalf("unexpected error: %v (output: %v)", err, fromWrapped)
	}
	if fromRoot != fromWrapped {
		t.Errorf("`from_yaml | to_yaml` depends on where the string sits in the document.\ngot from document root:\n%v\ngot from a key:\n%v", fromRoot, fromWrapped)
	}
}

// a string whose second document does not parse must not be silently truncated
// to the first document any more.
func TestIssue2067ReviewBrokenSecondDocumentErrors(t *testing.T) {
	bad := writeReviewFile(t, "bad.yml", "src: |\n  x: 1\n  ---\n  [unclosed\n")

	output, err := runReviewYq(t, "", `.src | from_yaml`, bad)
	if err == nil {
		t.Fatalf("expected an error for the unparsable second document, got output:\n%v", output)
	}
	if !strings.Contains(output, "did not find expected") {
		t.Errorf("expected a parse error on stderr, got:\n%v (err: %v)", output, err)
	}
}
