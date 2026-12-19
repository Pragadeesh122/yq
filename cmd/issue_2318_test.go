package cmd

import (
	"bytes"
	"testing"
)

// runYq drives the real yq command the way a user would invoke it: cobra parses
// the flags (including -n/--null-input), PersistentPreRunE initialises the
// expression parser, and the evaluate pipeline runs end to end.
func runYq(t *testing.T, args ...string) string {
	t.Helper()
	root := New()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)

	// Mirror yq.go: when the args do not resolve to a known subcommand, yq
	// falls back to the default "eval" command, which is exactly what a user
	// typing `yq -n '<expr>'` gets.
	finalArgs := args
	if _, _, err := root.Find(args); err != nil {
		finalArgs = append([]string{"eval"}, args...)
	}

	root.SetArgs(finalArgs)
	if err := root.Execute(); err != nil {
		t.Fatalf("yq %v returned error: %v", args, err)
	}
	return out.String()
}

// TestIssue2318_OverwriteWithUndefinedField reproduces mikefarah/yq#2318.
//
//	yq -n '.foo = "abc" | .foo = .bar'
//
// Assigning a field that does not exist should overwrite the previous value
// with null (matching jq), but on this branch the old value "abc" is left
// intact because the RHS produces no matches and the assignment is silently
// skipped.
func TestIssue2318_OverwriteWithUndefinedField(t *testing.T) {
	got := runYq(t, "-n", `.foo = "abc" | .foo = .bar`)

	const want = "foo: null\n"
	if got != want {
		t.Errorf("yq -n '.foo = \"abc\" | .foo = .bar'\n  got:  %q\n  want: %q", got, want)
	}
}

// TestIssue2318MustNotChange pins assignment behaviours that already work and
// must keep working (they exercise the same assign path). If any of these
// change, a fix to #2318 has gone too far.
func TestIssue2318MustNotChange(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "explicit null overwrites value",
			args: []string{"-n", `.foo = "abc" | .foo = null`},
			want: "foo: null\n",
		},
		{
			name: "literal overwrites existing value",
			args: []string{"-n", `.foo = "abc" | .foo = "xyz"`},
			want: "foo: xyz\n",
		},
		{
			name: "assign missing field into fresh key yields null",
			args: []string{"-n", `.a = .b`},
			want: "a: null\n",
		},
		{
			name: "assign from existing sibling field",
			args: []string{"-n", `.a = "cat" | .d = "dog" | .a = .d`},
			want: "a: dog\nd: dog\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := runYq(t, tc.args...); got != tc.want {
				t.Errorf("yq %v\n  got:  %q\n  want: %q", tc.args, got, tc.want)
			}
		})
	}
}
