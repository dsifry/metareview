package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// `override --help` (and --help/-h anywhere after `override`) prints the requester/granter guidance and records
// nothing: before, `override grant --help` took "--help" as the finding ID and `override list --help` was an unknown
// option, so the separation of roles was documented nowhere a user of the command would look.
func TestOverrideHelpExplainsRequesterAndGranter(t *testing.T) {
	root := gitRepo(t)
	for _, args := range [][]string{
		{"override", "--help"},
		{"override", "-h"},
		{"override", "request", "--help"},
		{"override", "grant", "mrvf-x", "--reason", "a reason long enough to record", "-h"},
		{"override", "list", "--help"},
	} {
		code, out, e := runCLI(t, root, nil, args...)
		if code != 0 {
			t.Fatalf("%v: code=%d e=%q", args, code, e)
		}
		for _, want := range []string{
			"metareview override request <finding-id|run-id>",
			"under its OWN name",
			"git config user.email",
			"a human, under THEIR own name",
			"can then never grant it",
			"cannot be re-filed",
			"self-served",
			"§4.1", "§9.7",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("%v: help lacks %q:\n%s", args, want, out)
			}
		}
	}
	if _, err := os.Stat(filepath.Join(root, ".metareview", "findings.jsonl")); !os.IsNotExist(err) {
		t.Fatalf("help must record nothing: %v", err)
	}
	if _, out, _ := runCLI(t, root, nil, "--help"); !strings.Contains(out, "metareview override --help") {
		t.Fatalf("the top-level help points at override --help:\n%s", out)
	}
}

// A request whose --by was left to default is filed under the checkout's git user.email — a human's, when an agent
// runs in a human's checkout — and that person can then never grant it. The request says so; an explicit --by does not.
func TestOverrideRequestNotesADefaultedActor(t *testing.T) {
	root := gitRepo(t)
	if code, _, _ := runCLI(t, root, nil, "review", "task-done", "docs/tasks/t.md", "--base", "main"); code != 1 {
		t.Fatalf("seed review: code=%d", code)
	}
	id := firstFindingID(t, root)
	code, out, e := runCLI(t, root, nil, "override", "request", id, "--reason", "stepped outside the workflow deliberately")
	if code != 0 || !strings.Contains(e, "--by defaulted to git user.email") || !strings.Contains(e, "cannot grant it") {
		t.Fatalf("defaulted --by: code=%d out=%q e=%q", code, out, e)
	}
	root = gitRepo(t)
	if code, _, _ := runCLI(t, root, nil, "review", "task-done", "docs/tasks/t.md", "--base", "main"); code != 1 {
		t.Fatalf("seed review: code=%d", code)
	}
	id = firstFindingID(t, root)
	if code, _, e := runCLI(t, root, nil, "override", "request", id, "--by", "claude-agent", "--reason", "stepped outside the workflow deliberately"); code != 0 || strings.Contains(e, "defaulted") {
		t.Fatalf("explicit --by: code=%d e=%q", code, e)
	}
}

// A grant with no request is accepted (a human may override directly), but the §9.7 trajectory monitor flags it as
// self-served; the grant says so at the moment it is made. A grant of another actor's request does not.
func TestOverrideGrantNotesAMissingRequest(t *testing.T) {
	root := gitRepo(t)
	if code, _, _ := runCLI(t, root, nil, "review", "task-done", "docs/tasks/t.md", "--base", "main"); code != 1 {
		t.Fatalf("seed review: code=%d", code)
	}
	id := firstFindingID(t, root)
	code, out, e := runCLI(t, root, nil, "override", "grant", id, "--by", "maintainer", "--reason", "accepted directly by the maintainer")
	if code != 0 || !strings.Contains(out, "override granted by maintainer") ||
		!strings.Contains(e, "no request preceded this grant") || !strings.Contains(e, "self-served") {
		t.Fatalf("direct grant: code=%d out=%q e=%q", code, out, e)
	}
	root = gitRepo(t)
	if code, _, _ := runCLI(t, root, nil, "review", "task-done", "docs/tasks/t.md", "--base", "main"); code != 1 {
		t.Fatalf("seed review: code=%d", code)
	}
	id = firstFindingID(t, root)
	if code, _, e := runCLI(t, root, nil, "override", "request", id, "--by", "claude-agent", "--reason", "stepped outside the workflow deliberately"); code != 0 {
		t.Fatalf("request: code=%d e=%q", code, e)
	}
	if code, _, e := runCLI(t, root, nil, "override", "grant", id, "--by", "maintainer", "--reason", "exception accepted by maintainer"); code != 0 || strings.Contains(e, "no request preceded") {
		t.Fatalf("requested grant: code=%d e=%q", code, e)
	}
}
