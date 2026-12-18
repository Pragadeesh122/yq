package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

const (
	// issue 2203: a scalar read from JSON that starts with a line break used to
	// be emitted as the broken, unparsable header `a:2-` and, worse, re-reading
	// that output with yq produced something different again.
	leadingNewlineYAML = "a: |-\n\n  b\n  c\n"
	leadingNewlineJSON = "{\n  \"a\": \"\\nb\\nc\"\n}\n"
)

// runYq2203 drives the real yq command the way the shell does: it wires up the
// cobra root command (New -> RunE -> evaluateSequence), feeds input on a real
// pipe through os.Stdin and captures everything written to the command's
// output writer. It exercises the decoder/encoder factories exactly as a user's
// invocation does, rather than poking at internal state.
func runYq2203(t *testing.T, stdin string, args ...string) string {
	t.Helper()

	readEnd, writeEnd, err := os.Pipe()
	if err != nil {
		t.Fatalf("creating stdin pipe: %v", err)
	}

	originalStdin := os.Stdin
	os.Stdin = readEnd
	t.Cleanup(func() { os.Stdin = originalStdin })

	go func() {
		_, _ = writeEnd.WriteString(stdin)
		_ = writeEnd.Close()
	}()
	t.Cleanup(func() { _ = writeEnd.Close() })

	root := New()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)

	// Mirror main() in yq.go: when the args do not name a subcommand, cobra is
	// fed the default "eval" command, which is how `yq -p json '.'` runs.
	if _, _, findErr := root.Find(args); findErr != nil {
		args = append([]string{"eval"}, args...)
	}

	root.SetArgs(args)

	if err := root.Execute(); err != nil {
		t.Fatalf("yq %v returned error: %v\noutput:\n%q", args, err, out.String())
	}

	return out.String()
}

func TestIssue2203ScalarWithLeadingNewlineFromJSON(t *testing.T) {
	fixture := filepath.Join("testdata", "issue2203", "leading-newline.yaml")

	// Setup 1: echo '{"a": "\nb\nc"}' | yq -p json '.'
	t.Run("json input to yaml preserves the leading newline", func(t *testing.T) {
		got := runYq2203(t, `{"a": "\nb\nc"}`, "-p", "json", ".")
		if got != leadingNewlineYAML {
			t.Errorf("unexpected output\n got: %q\nwant: %q", got, leadingNewlineYAML)
		}
	})

	// Setup 2: the first output piped straight back through yq '.' must be a
	// faithful echo: same content, and still the fixed representation.
	t.Run("piping the output back through yq is an echo", func(t *testing.T) {
		first := runYq2203(t, `{"a": "\nb\nc"}`, "-p", "json", ".")
		second := runYq2203(t, first, ".")
		if second != leadingNewlineYAML {
			t.Errorf("echo changed output\n got: %q\nwant: %q", second, leadingNewlineYAML)
		}
		if second != first {
			t.Errorf("yq | yq was not a faithful echo\nfirst:  %q\nsecond: %q", first, second)
		}
	})

	// Setup 3: cat test.yaml | yq -o json '.'
	t.Run("yaml file with leading newline to json", func(t *testing.T) {
		got := runYq2203(t, "", "-o", "json", ".", fixture)
		if got != leadingNewlineJSON {
			t.Errorf("unexpected json\n got: %q\nwant: %q", got, leadingNewlineJSON)
		}
	})

	// Setup 4: cat test.yaml | yq -o json '.' | yq -p json '.'
	t.Run("yaml to json back to yaml is stable", func(t *testing.T) {
		jsonOut := runYq2203(t, "", "-o", "json", ".", fixture)
		yamlOut := runYq2203(t, jsonOut, "-p", "json", ".")
		if yamlOut != leadingNewlineYAML {
			t.Errorf("unexpected yaml\n got: %q\nwant: %q", yamlOut, leadingNewlineYAML)
		}
	})

	// Setup 5: cat test.yaml | yq -o json '.' | yq -p json '.' | yq '.'
	t.Run("full yaml -> json -> yaml -> yaml chain is stable", func(t *testing.T) {
		jsonOut := runYq2203(t, "", "-o", "json", ".", fixture)
		yamlOut := runYq2203(t, jsonOut, "-p", "json", ".")
		finalOut := runYq2203(t, yamlOut, ".")
		if finalOut != leadingNewlineYAML {
			t.Errorf("unexpected yaml\n got: %q\nwant: %q", finalOut, leadingNewlineYAML)
		}
	})
}

// These pin behaviour that must not regress while the leading-newline case is
// handled: ordinary scalars, block scalars that do not start with a blank line,
// trailing-newline chomping, and plain round-trips.
func TestIssue2203MustNotChange(t *testing.T) {
	t.Run("plain scalar", func(t *testing.T) {
		if got := runYq2203(t, `{"a":"b"}`, "-p", "json", "."); got != "a: b\n" {
			t.Errorf("got %q want %q", got, "a: b\n")
		}
	})

	t.Run("multi-line scalar without leading blank line", func(t *testing.T) {
		if got := runYq2203(t, `{"a":"b\nc"}`, "-p", "json", "."); got != "a: |-\n  b\n  c\n" {
			t.Errorf("got %q want %q", got, "a: |-\n  b\n  c\n")
		}
	})

	t.Run("trailing newline keeps clip chomping", func(t *testing.T) {
		if got := runYq2203(t, `{"a":"b\n"}`, "-p", "json", "."); got != "a: |\n  b\n" {
			t.Errorf("got %q want %q", got, "a: |\n  b\n")
		}
	})

	t.Run("yaml passthrough", func(t *testing.T) {
		if got := runYq2203(t, "a: hello\n", "."); got != "a: hello\n" {
			t.Errorf("got %q want %q", got, "a: hello\n")
		}
	})
}
