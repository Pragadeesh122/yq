package yqlib

import (
	"strings"
	"testing"
)

// data1.toml from https://github.com/mikefarah/yq/issues/2853.
//
// The tables are declared in document order: [dependencies], then the three
// [target.*] tables, and finally [dependencies.clap] - a sub-table of
// [dependencies] that is defined last, after intervening sibling tables.
const issue2853Data1 = `[dependencies]
crossterm = { version = "0.29.0", features = ["serde"] }
dirs = "6"
libc = "0.2.*"

[target."cfg(not(all(windows, target_arch = \"x86\", target_env = \"gnu\")))".dependencies]
# if ssl feature is enabled compilation will fail on arm-unknown-linux-gnueabihf and i686-pc-windows-gnu
git2 = { version = "0.20", optional = true, default-features = false }

[target.'cfg(unix)'.dependencies]
users = { version = "0.12", package = "uzers" }
xattr = "1"

[target.'cfg(windows)'.dependencies]
windows = { version = "0.61.3", features = ["Win32_Foundation", "Win32_Security_Authorization", "Win32_Storage_FileSystem", "Win32_System_Memory"] }

[dependencies.clap]
features = ["derive", "wrap_help"]
version = "4.5.*"
`

// data2.toml from https://github.com/mikefarah/yq/issues/2853.
//
// This is the same data already laid out in the order the encoder produces
// (every sub-table immediately follows its parent). It is used as a control:
// when the input already matches the tree order, the header order is preserved.
const issue2853Data2 = `[dependencies]
crossterm = { version = "0.29.0", features = ["serde"] }
dirs = "6"
libc = "0.2.*"

[dependencies.clap]
features = ["derive", "wrap_help"]
version = "4.5.*"

[target."cfg(not(all(windows, target_arch = \"x86\", target_env = \"gnu\")))".dependencies]
git2 = { version = "0.20", optional = true, default-features = false }

[target."cfg(unix)".dependencies]
users = { version = "0.12", package = "uzers" }
xattr = "1"

[target."cfg(windows)".dependencies]
windows = { version = "0.61.3", features = ["Win32_Foundation", "Win32_Security_Authorization", "Win32_Storage_FileSystem", "Win32_System_Memory"] }
`

// Minimal root-level interleave: [a.c] is a sub-table of [a] but is declared
// after the intervening sibling [b].
const issue2853MinimalRoot = `[a]
x = 1

[b]
y = 2

[a.c]
z = 3
`

// Minimal nested interleave: [a.b.d] is a sub-table of [a.b] but is declared
// after the intervening sibling [c].
const issue2853MinimalNested = `[a.b]
x = 1

[c]
y = 2

[a.b.d]
z = 3
`

// normalizeTomlHeader removes TOML key-quoting characters and whitespace from a
// header line so that a bare, single-quoted or double-quoted key segment all
// compare equal. This keeps the ordering assertions focused on ordering: a key
// that yq re-quotes (for example 'cfg(unix)' -> "cfg(unix)") must not be
// mistaken for a re-ordering.
func normalizeTomlHeader(line string) string {
	trimmed := strings.TrimSpace(line)
	var builder strings.Builder
	for _, r := range trimmed {
		switch r {
		case '"', '\'', '\\', ' ', '\t':
			continue
		default:
			builder.WriteRune(r)
		}
	}
	return builder.String()
}

// tomlTableHeaders returns the ordered, normalised table / array-of-table
// headers of a TOML document.
func tomlTableHeaders(doc string) []string {
	headers := make([]string, 0)
	for _, line := range strings.Split(doc, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "[") {
			headers = append(headers, normalizeTomlHeader(trimmed))
		}
	}
	return headers
}

// roundTripToml runs the real TOML read -> write path (the same decoder and
// encoder selected by `yq -ptoml -otoml`).
func roundTripToml(t *testing.T, input string) string {
	t.Helper()
	result, err := processFormatScenario(formatScenario{input: input, expression: "."}, NewTomlDecoder(), NewTomlEncoder())
	if err != nil {
		t.Fatalf("unexpected error round-tripping TOML: %v", err)
	}
	return result
}

func equalStringSlices(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Reproductions: the reported command reorders table headers.

func TestTomlIssue2853PreservesTableOrderFromReport(t *testing.T) {
	output := roundTripToml(t, issue2853Data1)
	got := tomlTableHeaders(output)
	want := []string{
		"[dependencies]",
		"[target.cfg(not(all(windows,target_arch=x86,target_env=gnu))).dependencies]",
		"[target.cfg(unix).dependencies]",
		"[target.cfg(windows).dependencies]",
		"[dependencies.clap]",
	}
	if !equalStringSlices(got, want) {
		t.Errorf("table header order was not preserved for issue 2853 data1.toml\n got: %v\nwant: %v\n\nfull output:\n%s", got, want, output)
	}
}

func TestTomlIssue2853PreservesTableOrderMinimalRoot(t *testing.T) {
	output := roundTripToml(t, issue2853MinimalRoot)
	got := tomlTableHeaders(output)
	want := []string{"[a]", "[b]", "[a.c]"}
	if !equalStringSlices(got, want) {
		t.Errorf("sub-table [a.c] must stay after sibling [b]\n got: %v\nwant: %v\n\nfull output:\n%s", got, want, output)
	}
}

func TestTomlIssue2853PreservesTableOrderMinimalNested(t *testing.T) {
	output := roundTripToml(t, issue2853MinimalNested)
	got := tomlTableHeaders(output)
	want := []string{"[a.b]", "[c]", "[a.b.d]"}
	if !equalStringSlices(got, want) {
		t.Errorf("sub-table [a.b.d] must stay after sibling [c]\n got: %v\nwant: %v\n\nfull output:\n%s", got, want, output)
	}
}

// Must-not-change checks: behaviours that currently work and must survive any fix.

// A file already laid out in tree order must round-trip with its header order
// untouched (proves the encoder is order-preserving when nothing is interleaved).
func TestTomlIssue2853ControlCanonicalOrderPreserved(t *testing.T) {
	output := roundTripToml(t, issue2853Data2)
	got := tomlTableHeaders(output)
	want := []string{
		"[dependencies]",
		"[dependencies.clap]",
		"[target.cfg(not(all(windows,target_arch=x86,target_env=gnu))).dependencies]",
		"[target.cfg(unix).dependencies]",
		"[target.cfg(windows).dependencies]",
	}
	if !equalStringSlices(got, want) {
		t.Errorf("canonical-order data2.toml should not be reordered\n got: %v\nwant: %v\n\nfull output:\n%s", got, want, output)
	}
}

// The head comment before an inline-table value is kept (fixed by #2879).
func TestTomlIssue2853KeepsInlineTableHeadComment(t *testing.T) {
	output := roundTripToml(t, issue2853Data1)
	if !strings.Contains(output, "if ssl feature is enabled") {
		t.Errorf("head comment before inline table value was dropped\nfull output:\n%s", output)
	}
}

// Every table header (except the first) is preceded by a blank line.
func TestTomlIssue2853BlankLineBeforeTables(t *testing.T) {
	output := roundTripToml(t, issue2853Data1)
	lines := strings.Split(output, "\n")
	firstHeader := -1
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "[") {
			firstHeader = i
			break
		}
	}
	if firstHeader == -1 {
		t.Fatalf("no table headers found in output:\n%s", output)
	}
	for i := firstHeader + 1; i < len(lines); i++ {
		if strings.HasPrefix(strings.TrimSpace(lines[i]), "[") {
			if strings.TrimSpace(lines[i-1]) != "" {
				t.Errorf("expected a blank line before table header on line %d: %q (previous line %q)\nfull output:\n%s", i, lines[i], lines[i-1], output)
			}
		}
	}
}

// The round-trip must not lose any data: every distinctive value survives.
func TestTomlIssue2853KeepsAllValues(t *testing.T) {
	output := roundTripToml(t, issue2853Data1)
	for _, want := range []string{
		`crossterm = { version = "0.29.0", features = ["serde"] }`,
		`dirs = "6"`,
		`libc = "0.2.*"`,
		`git2 = { version = "0.20", optional = true, default-features = false }`,
		`users = { version = "0.12", package = "uzers" }`,
		`xattr = "1"`,
		`Win32_System_Memory`,
		`version = "4.5.*"`,
	} {
		if !strings.Contains(output, want) {
			t.Errorf("value missing from round-trip: %q\nfull output:\n%s", want, output)
		}
	}
}
