package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// `override --help`, and --help/-h where a verb's ID would go, print the requester/granter guidance and record nothing:
// before, `override grant --help` took "--help" as the finding ID, so the separation of roles was documented nowhere a
// user of the command would look.
func TestOverrideHelpExplainsRequesterAndGranter(t *testing.T) {
	root := gitRepo(t)
	for _, args := range [][]string{
		{"override", "--help"},
		{"override", "-h"},
		{"override", "request", "--help"},
		{"override", "grant", "-h"},
	} {
		code, out, e := runCLI(t, root, nil, args...)
		if code != 0 {
			t.Fatalf("%v: code=%d e=%q", args, code, e)
		}
		for _, want := range []string{
			"metareview override request <finding-id|run-id>",
			"under its OWN name",
			"git config user.email",
			"authority explicitly designated",
			"can then never grant it",
			"cannot be re-filed",
			"a new commit (a new head)",
			"--escalation <run-id>",
			"the refusal names",
			`--by "<agent name>" --escalation <run-id>`,
			"the agent then files, for a human to grant",
			"or a grant with no request at all",
			"For an ordinary finding",
			"only the escalated run's ID lifts",
			"never with a defaulted --by",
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

// Help is recognized only where a command or ID goes, never as an option's value or a later option: a literal -h passed
// as --escalation is still recorded, a stray -h after the ID is still an unknown option (exit 2, nothing recorded), and
// `override list --help` stays an unknown option, so a CI check on `list --pending` can never be turned green by it.
func TestOverrideHelpNeverSwallowsAnOptionValue(t *testing.T) {
	root := gitRepo(t)
	if code, _, _ := runCLI(t, root, nil, "review", "task-done", "docs/tasks/t.md", "--base", "main"); code != 1 {
		t.Fatalf("seed review: code=%d", code)
	}
	id := firstFindingID(t, root)
	if code, _, e := runCLI(t, root, nil, "override", "grant", id, "--by", "maintainer", "--reason", "a reason long enough to record", "-h"); code != 2 || !strings.Contains(e, "Unknown option: -h") {
		t.Fatalf("a stray -h after the ID: code=%d e=%q", code, e)
	}
	for _, args := range [][]string{{"override", "list", "--help"}, {"override", "list", "--pending", "-h"}} {
		if code, _, e := runCLI(t, root, nil, args...); code != 2 || !strings.Contains(e, "Unknown option: -") {
			t.Fatalf("%v: code=%d e=%q", args, code, e)
		}
	}
	if code, out, e := runCLI(t, root, nil, "override", "request", id, "--by", "claude-agent", "--reason", "a reason long enough to record", "--escalation", "-h"); code != 0 || !strings.Contains(out, "override requested by claude-agent") {
		t.Fatalf("--escalation -h is a value: code=%d out=%q e=%q", code, out, e)
	}
	if code, out, _ := runCLI(t, root, nil, "override", "list", "--pending"); code != 1 || !strings.Contains(out, "requested by claude-agent") {
		t.Fatalf("the request was recorded: code=%d out=%q", code, out)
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
	// A grant whose --by defaulted is recorded in that person's name too; it says so.
	code, _, e = runCLI(t, root, nil, "override", "grant", id, "--reason", "exception accepted by the maintainer")
	if code != 0 || !strings.Contains(e, "--by defaulted to git user.email") || !strings.Contains(e, "never the agent driving the run") {
		t.Fatalf("defaulted grant --by: code=%d e=%q", code, e)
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
		!strings.Contains(e, "no request is on record for this grant") || !strings.Contains(e, "self-served") {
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
	if code, _, e := runCLI(t, root, nil, "override", "grant", id, "--by", "maintainer", "--reason", "exception accepted by maintainer"); code != 0 || strings.Contains(e, "no request is on record") || strings.Contains(e, "defaulted") {
		t.Fatalf("requested grant with an explicit --by: no note: code=%d e=%q", code, e)
	}
}
