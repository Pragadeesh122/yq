package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
)

func readIssue2275Fixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name)) // #nosec G304 - fixed test fixture path
	if err != nil {
		t.Fatalf("failed to read fixture %v: %v", name, err)
	}
	return data
}

func issue2275FixturePath(t *testing.T, name string) string {
	t.Helper()
	path, err := filepath.Abs(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("failed to resolve fixture %v: %v", name, err)
	}
	return path
}

// pipeIssue2275Stdin replaces os.Stdin with a pipe holding the given content,
// mimicking `echo 'a\nb' | yq ...` the way a shell wires it up.
func pipeIssue2275Stdin(t *testing.T, content []byte) {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatalf("failed to create pipe: %v", err)
	}
	if _, err := writer.Write(content); err != nil {
		writer.Close()
		reader.Close()
		t.Fatalf("failed to write to pipe: %v", err)
	}
	if err := writer.Close(); err != nil {
		reader.Close()
		t.Fatalf("failed to close pipe writer: %v", err)
	}
	original := os.Stdin
	os.Stdin = reader
	t.Cleanup(func() {
		os.Stdin = original
		reader.Close()
	})
}

func resetIssue2275Globals(t *testing.T) {
	t.Helper()

	originals := struct {
		inputFormat           string
		outputFormat          string
		unwrapScalar          bool
		unwrapScalarFlag      boolFlag
		colorsEnabled         bool
		forceColor            bool
		forceNoColor          bool
		verbose               bool
		printNodeInfo         bool
		version               bool
		writeInplace          bool
		nullInput             bool
		noDocSeparators       bool
		indent                int
		prettyPrint           bool
		exitStatus            bool
		nulSepOutput          bool
		frontMatter           string
		forceExpression       string
		splitFileExp          string
		splitFileExpFile      string
		expressionFile        string
		outputToJSON          bool
		completedSuccessfully bool
	}{
		inputFormat,
		outputFormat,
		unwrapScalar,
		unwrapScalarFlag,
		colorsEnabled,
		forceColor,
		forceNoColor,
		verbose,
		printNodeInfo,
		version,
		writeInplace,
		nullInput,
		noDocSeparators,
		indent,
		prettyPrint,
		exitStatus,
		nulSepOutput,
		frontMatter,
		forceExpression,
		splitFileExp,
		splitFileExpFile,
		expressionFile,
		outputToJSON,
		completedSuccessfully,
	}

	t.Cleanup(func() {
		inputFormat = originals.inputFormat
		outputFormat = originals.outputFormat
		unwrapScalar = originals.unwrapScalar
		unwrapScalarFlag = originals.unwrapScalarFlag
		colorsEnabled = originals.colorsEnabled
		forceColor = originals.forceColor
		forceNoColor = originals.forceNoColor
		verbose = originals.verbose
		printNodeInfo = originals.printNodeInfo
		version = originals.version
		writeInplace = originals.writeInplace
		nullInput = originals.nullInput
		noDocSeparators = originals.noDocSeparators
		indent = originals.indent
		prettyPrint = originals.prettyPrint
		exitStatus = originals.exitStatus
		nulSepOutput = originals.nulSepOutput
		frontMatter = originals.frontMatter
		forceExpression = originals.forceExpression
		splitFileExp = originals.splitFileExp
		splitFileExpFile = originals.splitFileExpFile
		expressionFile = originals.expressionFile
		outputToJSON = originals.outputToJSON
		completedSuccessfully = originals.completedSuccessfully
	})

	unwrapScalarFlag = newUnwrapFlag()
}

// runIssue2275Yq drives the real cobra command tree exactly the way main()
// does, returning the error and captured stdout/stderr. A panic (e.g. the
// nil pointer dereference from issue 2275) fails the test.
func runIssue2275Yq(t *testing.T, args []string) (stdout string, runErr error) {
	t.Helper()

	rootCmd := New()
	var outBuf, errBuf bytes.Buffer
	rootCmd.SetOut(&outBuf)
	rootCmd.SetErr(&errBuf)

	if _, _, err := rootCmd.Find(args); err != nil {
		// main() defaults to the eval subcommand when nothing matches
		args = append([]string{"eval"}, args...)
	}
	rootCmd.SetArgs(args)

	func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				t.Fatalf("yq crashed for args %v: %v\n%s", args, recovered, debug.Stack())
			}
		}()
		runErr = rootCmd.Execute()
	}()

	return outBuf.String(), runErr
}

func assertIssue2275NoSupportError(t *testing.T, args []string, expectedError string) {
	t.Helper()

	stdout, runErr := runIssue2275Yq(t, args)
	if runErr == nil {
		t.Fatalf("expected error %q for args %v, got none (stdout: %q)", expectedError, args, stdout)
	}
	if runErr.Error() != expectedError {
		t.Errorf("expected error %q for args %v, got %q", expectedError, args, runErr.Error())
	}
	if stdout != "" {
		t.Errorf("expected no stdout for args %v, got %q", args, stdout)
	}
}

// TestIssue2275ShellInputFormatFromStdin reproduces upstream issue 2275:
// `echo 'a\nb' | yq -p shell` used to SIGSEGV in cmd.configureDecoder
// because the shell format has no decoder factory.
func TestIssue2275ShellInputFormatFromStdin(t *testing.T) {
	for _, format := range []string{"shell", "sh", "s"} {
		t.Run("input format "+format, func(t *testing.T) {
			resetIssue2275Globals(t)
			pipeIssue2275Stdin(t, readIssue2275Fixture(t, "issue2275_shell_input.txt"))

			assertIssue2275NoSupportError(t, []string{"-p", format}, "no support for "+format+" input format")
		})
	}
}

// TestIssue2275ShellInputFormatEvalAllFromStdin covers the same crash site via
// the eval-all subcommand wiring (evaluateAll also builds its decoder through
// configureDecoder).
func TestIssue2275ShellInputFormatEvalAllFromStdin(t *testing.T) {
	t.Run("eval-all -p shell", func(t *testing.T) {
		resetIssue2275Globals(t)
		pipeIssue2275Stdin(t, readIssue2275Fixture(t, "issue2275_shell_input.txt"))

		assertIssue2275NoSupportError(t, []string{"eval-all", "-p", "shell"}, "no support for shell input format")
	})
}

// TestIssue2275ShellInputFormatFromFileArgument covers reaching the same
// decoder configuration through file arguments instead of stdin: an explicit
// -p shell on a file, and auto-detection of the shell format from a .sh
// filename extension.
func TestIssue2275ShellInputFormatFromFileArgument(t *testing.T) {
	t.Run("explicit -p shell on a file", func(t *testing.T) {
		resetIssue2275Globals(t)
		file := issue2275FixturePath(t, "issue2275_input.yaml")

		assertIssue2275NoSupportError(t, []string{"-p", "shell", ".", file}, "no support for shell input format")
	})

	t.Run("auto-detected .sh file", func(t *testing.T) {
		resetIssue2275Globals(t)
		file := issue2275FixturePath(t, "issue2275_script.sh")

		assertIssue2275NoSupportError(t, []string{".", file}, "no support for sh input format")
	})
}

func TestIssue2275ShellOutputFormatStillWorks(t *testing.T) {
	t.Run("encode shell variables from stdin", func(t *testing.T) {
		resetIssue2275Globals(t)
		pipeIssue2275Stdin(t, readIssue2275Fixture(t, "issue2275_input.yaml"))

		stdout, runErr := runIssue2275Yq(t, []string{"-o", "shell"})
		if runErr != nil {
			t.Fatalf("unexpected error: %v", runErr)
		}
		if stdout != "a=1\nb=hello\n" {
			t.Errorf("expected shell variable output, got %q", stdout)
		}
	})
}

func TestIssue2275InputFormatsStillDecode(t *testing.T) {
	tests := []struct {
		format   string
		fixture  string
		expected string
	}{
		{format: "json", fixture: "issue2275_input.json", expected: "a: 1\n"},
		{format: "xml", fixture: "issue2275_input.xml", expected: "a: \"1\"\n"},
	}

	for _, tt := range tests {
		t.Run("input format "+tt.format, func(t *testing.T) {
			resetIssue2275Globals(t)
			pipeIssue2275Stdin(t, readIssue2275Fixture(t, tt.fixture))

			stdout, runErr := runIssue2275Yq(t, []string{"-p", tt.format})
			if runErr != nil {
				t.Fatalf("unexpected error: %v", runErr)
			}
			if stdout != tt.expected {
				t.Errorf("expected %q, got %q", tt.expected, stdout)
			}
		})
	}
}

func TestIssue2275UnknownInputFormatStillReportsError(t *testing.T) {
	t.Run("unknown input format", func(t *testing.T) {
		resetIssue2275Globals(t)
		pipeIssue2275Stdin(t, []byte("a\n"))

		stdout, runErr := runIssue2275Yq(t, []string{"-p", "bogus"})
		if runErr == nil || !strings.Contains(runErr.Error(), "unknown format 'bogus'") {
			t.Fatalf("expected unknown format error, got %v", runErr)
		}
		if stdout != "" {
			t.Errorf("expected no stdout, got %q", stdout)
		}
	})
}

func TestIssue2275AutoYamlFileStillWorks(t *testing.T) {
	t.Run("auto-detected yaml file", func(t *testing.T) {
		resetIssue2275Globals(t)
		file := issue2275FixturePath(t, "issue2275_input.yaml")

		stdout, runErr := runIssue2275Yq(t, []string{".", file})
		if runErr != nil {
			t.Fatalf("unexpected error: %v", runErr)
		}
		if stdout != "a: 1\nb: hello\n" {
			t.Errorf("expected yaml passthrough, got %q", stdout)
		}
	})
}
