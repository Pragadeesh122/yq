package yqlib

import (
	"strings"
)

// normalizeTomlHeader removes TOML key-quoting characters and whitespace from a
// header line so that a bare, single-quoted or double-quoted key segment all
// compare equal. This keeps ordering assertions focused on ordering: a key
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
