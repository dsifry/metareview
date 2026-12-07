package epicready

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/dsifry/metareview/internal/contextprofile"
	"github.com/dsifry/metareview/internal/gitcontext"
	"github.com/dsifry/metareview/internal/reviewmanifest"
	"github.com/dsifry/metareview/internal/shardpack"
)

// fakeWriter records what the review asked of the pack writer.
type fakeWriter struct {
	writes, prunes, rollbacks, discovers, collections int
	lastPlan                                          contextprofile.ShardPlan
	lastHdr                                           shardpack.Header
	lastFiles                                         []gitcontext.BranchFile
	explicit                                          []string
	writeErr, discoverErr                             error
	// satisfy makes Discover return a passing result for every shard plus the cross-shard result.
	satisfy bool
}

func (f *fakeWriter) Write(root string, plan contextprofile.ShardPlan, header shardpack.Header, files []gitcontext.BranchFile) (func() error, error) {
	f.writes++
	f.lastPlan, f.lastHdr, f.lastFiles = plan, header, files
	return func() error { f.rollbacks++; return nil }, f.writeErr
}

func (f *fakeWriter) Prune(root, scope, targetID, keepPlanHash string) error {
	f.prunes++
	return nil
}

func (f *fakeWriter) Discover(root, scope, targetID string, plan contextprofile.ShardPlan, explicit []string) (shardpack.Found, error) {
	f.discovers++
	f.explicit = explicit
	if !f.satisfy {
		return shardpack.Found{}, f.discoverErr
	}
	found := shardpack.Found{}
	for _, shard := range plan.Shards {
		found.Shards = append(found.Shards, reviewmanifest.ReviewResult{
			SchemaVersion: 1, ID: "shard-" + shard.ID + "." + shard.Hash, Kind: "shard",
			ShardID: "shard-" + shard.ID, ShardHash: shard.Hash, PlanHash: plan.PlanHash, Verdict: "PASS",
			Reviewer: "fake", ReviewedAt: "2026-12-06T00:00:00Z",
			Evidence: []reviewmanifest.EvidenceRef{{Note: "synthesised for the wiring test"}},
		})
	}
	found.CrossShard = &reviewmanifest.ReviewResult{
		SchemaVersion: 1, ID: "cross-shard." + plan.PlanHash, Kind: "cross-shard", PlanHash: plan.PlanHash,
		Verdict: "PASS", Reviewer: "fake", ReviewedAt: "2026-12-06T00:00:00Z",
		Evidence: []reviewmanifest.EvidenceRef{{Note: "synthesised for the wiring test"}},
	}
	return found, f.discoverErr
}

func (f *fakeWriter) GC(root, scope, targetID string, plan contextprofile.ShardPlan) error {
	f.collections++
	return nil
}

// shardedEpicRepo builds a repo with a childless Beads epic whose integration diff is over the context limit.
func shardedEpicRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	env := append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null", "GIT_OPTIONAL_LOCKS=0", "GIT_CONFIG_COUNT=2", "GIT_CONFIG_KEY_0=gc.auto", "GIT_CONFIG_VALUE_0=0", "GIT_CONFIG_KEY_1=maintenance.auto", "GIT_CONFIG_VALUE_1=false")
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		cmd.Env = env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	write := func(rel, content string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run("init", "-b", "main")
	run("config", "user.email", "test@example.com")
	run("config", "user.name", "Test User")
	write(".beads/issues.jsonl", `{"id":"epic-1","title":"Epic One","body":"An integration diff too large for one review context."}`+"\n")
	write("seed.txt", "seed\n")
	run("add", ".")
	run("commit", "-m", "initial")
	run("checkout", "-q", "-b", "feature")
	for i := 0; i < 8; i++ {
		var b strings.Builder
		for j := 0; b.Len() < 25_000; j++ {
			fmt.Fprintf(&b, "f%02d line %04d 0123456789abcdef\n", i, j)
		}
		write(fmt.Sprintf("src/file%02d.txt", i), b.String())
	}
	run("add", "-A")
	run("commit", "-m", "big integration change")
	return root
}

func readRel(t *testing.T, root, rel string) string {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

// An oversized integration diff gets a shard plan and packs that name the epic rubric, and the context pack
// lists them; with no results yet the context risk still blocks.
func TestEpicReadyWritesAShardPlan(t *testing.T) {
	root := shardedEpicRepo(t)
	writer := &fakeWriter{}
	result, err := Create(root, "epic-1", Options{Base: "main", ShardWriter: writer})
	if err != nil {
		t.Fatal(err)
	}
	if writer.writes != 1 || writer.prunes != 1 || writer.discovers != 1 {
		t.Fatalf("writes=%d prunes=%d discovers=%d, want 1 each", writer.writes, writer.prunes, writer.discovers)
	}
	if writer.collections != 0 {
		t.Fatal("a blocked run must keep the results it was judged on")
	}
	if len(writer.lastPlan.Shards) < 2 || writer.lastPlan.PlanHash == "" {
		t.Fatalf("want a multi-shard plan, got %+v", writer.lastPlan)
	}
	want := shardpack.Header{Scope: "epic-ready", TargetID: "epic-1", Target: "epic-1",
		Base: writer.lastHdr.Base, Head: writer.lastHdr.Head, Budget: contextprofile.DefaultMaxBytesPerShard, Rubric: epicRubric}
	if writer.lastHdr != want || writer.lastHdr.Base == "" || writer.lastHdr.Head == "" {
		t.Fatalf("header = %+v, want %+v", writer.lastHdr, want)
	}
	if len(writer.lastFiles) == 0 {
		t.Fatal("the measured branch files must reach the writer")
	}
	if !result.Blocking {
		t.Fatal("an uncovered context risk must block")
	}
	context := readRel(t, root, result.ContextRel)
	for _, want := range []string{"## Context Shard Plan", writer.lastPlan.PlanHash, ".metareview/shards/epic-ready/", "## Review Manifest"} {
		if !strings.Contains(context, want) {
			t.Fatalf("context pack does not contain %q:\n%s", want, context)
		}
	}
	if strings.Contains(context, "Sharding is not applied") {
		t.Fatal("the context pack still says epic-ready is not sharded")
	}
	review := readRel(t, root, result.ReviewRel)
	// No results are ingested yet, so the log has no Sharded Review section; the blocker states the coverage.
	for _, want := range []string{"Review context risk", "shards covered: 0 of", "no shard review results were ingested"} {
		if !strings.Contains(review, want) {
			t.Fatalf("review log does not contain %q:\n%s", want, review)
		}
	}
}

// Every shard and the seams covered and passing: the context risk becomes advisory, the gate passes (with the
// adversarial requirement opted out here; it is tested in adversarial_test.go), the log lists the coverage, and
// superseded results are collected.
func TestEpicReadyShardResultsClearTheContextRisk(t *testing.T) {
	t.Setenv("METAREVIEW_ALLOW_MECHANICAL_PASS", "1")
	root := shardedEpicRepo(t)
	writer := &fakeWriter{satisfy: true}
	result, err := Create(root, "epic-1", Options{Base: "main", ShardWriter: writer})
	if err != nil {
		t.Fatal(err)
	}
	review := readRel(t, root, result.ReviewRel)
	if result.Blocking {
		t.Fatalf("covered shards must clear the context risk:\n%s", review)
	}
	for _, want := range []string{"## Sharded Review", "Context risk covered by shard reviews", writer.lastPlan.PlanHash} {
		if !strings.Contains(review, want) {
			t.Fatalf("review log does not contain %q:\n%s", want, review)
		}
	}
	if writer.collections != 1 {
		t.Fatalf("collections = %d, want 1 once the gate passes", writer.collections)
	}
}

func TestEpicReadyPassesExplicitShardResults(t *testing.T) {
	root := shardedEpicRepo(t)
	writer := &fakeWriter{}
	_, err := Create(root, "epic-1", Options{Base: "main", ShardWriter: writer,
		ShardResultPaths: []string{"a.result.json"}, CrossShardResultPaths: []string{"cross.result.json"}})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(writer.explicit, []string{"a.result.json", "cross.result.json"}) {
		t.Fatalf("explicit = %v, want the --shard-result then the --cross-shard-result file", writer.explicit)
	}
}

func TestEpicReadyShardFailuresFailTheRun(t *testing.T) {
	for _, tc := range []struct {
		name   string
		writer *fakeWriter
		want   string
	}{
		{"write", &fakeWriter{writeErr: errors.New("pack boom")}, "pack boom"},
		{"discover", &fakeWriter{discoverErr: errors.New("discover boom")}, "discover boom"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := shardedEpicRepo(t)
			_, err := Create(root, "epic-1", Options{Base: "main", ShardWriter: tc.writer})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
			if _, statErr := os.Stat(filepath.Join(root, "docs", "metareview", "reviews")); !os.IsNotExist(statErr) {
				t.Fatal("a failed shard step must not leave review artifacts behind")
			}
		})
	}
}

func TestEpicReadyShardPlanError(t *testing.T) {
	orig := planShards
	t.Cleanup(func() { planShards = orig })
	planShards = func(contextprofile.Profile, []gitcontext.BranchFile, contextprofile.ShardOptions) (contextprofile.ShardPlan, error) {
		return contextprofile.ShardPlan{}, errors.New("plan boom")
	}
	if _, err := Create(shardedEpicRepo(t), "epic-1", Options{Base: "main"}); err == nil || err.Error() != "plan boom" {
		t.Fatalf("err = %v, want the plan failure", err)
	}
}

// When the review body fails after the packs are written, the new pack set is rolled back and no housekeeping
// runs; a rollback failure is reported alongside the error that caused it.
func TestEpicReadyPackRollbackRunsWhenTheReviewFails(t *testing.T) {
	origWrite := writeFile
	t.Cleanup(func() { writeFile = origWrite })
	writeFile = func(string, []byte, os.FileMode) error { return errors.New("write boom") }

	root := shardedEpicRepo(t)
	writer := &fakeWriter{}
	if _, err := Create(root, "epic-1", Options{Base: "main", ShardWriter: writer}); err == nil || !strings.Contains(err.Error(), "write boom") {
		t.Fatalf("err = %v, want the write failure", err)
	}
	if writer.rollbacks != 1 {
		t.Fatalf("rollbacks = %d, want exactly 1", writer.rollbacks)
	}
	if writer.prunes != 0 || writer.collections != 0 {
		t.Fatalf("housekeeping must not run for a failed review: prunes=%d gc=%d", writer.prunes, writer.collections)
	}
}

type failingRollbackWriter struct{ fakeWriter }

func (f *failingRollbackWriter) Write(root string, plan contextprofile.ShardPlan, header shardpack.Header, files []gitcontext.BranchFile) (func() error, error) {
	f.writes++
	return func() error { return errors.New("rollback boom") }, nil
}

func TestEpicReadyRollbackFailureIsJoined(t *testing.T) {
	origWrite := writeFile
	t.Cleanup(func() { writeFile = origWrite })
	writeFile = func(string, []byte, os.FileMode) error { return errors.New("write boom") }

	_, err := Create(shardedEpicRepo(t), "epic-1", Options{Base: "main", ShardWriter: &failingRollbackWriter{}})
	if err == nil || !strings.Contains(err.Error(), "write boom") || !strings.Contains(err.Error(), "rollback boom") {
		t.Fatalf("err = %v, want both the write and the rollback failure", err)
	}
}

// Shard coverage lets the rest of the epic gate run on an integration diff over the context limit, so its
// deterministic intent-drift check must scan the whole branch diff, not the copy cut at the context limit: an
// eval past the cut must still block an epic whose intent forbids executing input.
func TestEpicReadyIntentDriftScansPastTheContextCut(t *testing.T) {
	t.Setenv("METAREVIEW_ALLOW_MECHANICAL_PASS", "1")
	root := shardedEpicRepo(t)
	env := append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	for _, step := range []func() error{
		func() error {
			return os.WriteFile(filepath.Join(root, ".beads", "issues.jsonl"),
				[]byte(`{"id":"epic-1","title":"Epic One","body":"Parse expressions without executing input."}`+"\n"), 0o644)
		},
		// Sorted after every src/fileNN.txt, so it sits past the 120 KB cut of the visible diff.
		func() error {
			return os.WriteFile(filepath.Join(root, "src", "zz.go"), []byte("package src\n\nvar run = ev"+"al(input)\n"), 0o644)
		},
	} {
		if err := step(); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"add", "-A"}, {"commit", "-qm", "late change"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir, cmd.Env = root, env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	result, err := Create(root, "epic-1", Options{Base: "main", ShardWriter: &fakeWriter{satisfy: true}})
	if err != nil {
		t.Fatal(err)
	}
	review := readRel(t, root, result.ReviewRel)
	if !result.Blocking || !strings.Contains(review, "Epic intent drift") {
		t.Fatalf("an eval past the context cut must still block on intent drift:\n%s", review)
	}
}
