package shardreview

import (
	"errors"
	"reflect"
	"testing"

	"github.com/dsifry/metareview/internal/contextprofile"
	"github.com/dsifry/metareview/internal/gitcontext"
	"github.com/dsifry/metareview/internal/reviewmanifest"
	"github.com/dsifry/metareview/internal/shardpack"
)

// fakeWriter records what the helper asked of the pack writer.
type fakeWriter struct {
	writes, prunes, discovers, collections, rollbacks int
	hdr                                               shardpack.Header
	discoverScope, discoverID                         string
	explicit                                          []string
	found                                             shardpack.Found
	writeErr, discoverErr, pruneErr, gcErr            error
	nilRollback                                       bool
}

func (f *fakeWriter) Write(root string, plan contextprofile.ShardPlan, header shardpack.Header, files []gitcontext.BranchFile) (func() error, error) {
	f.writes++
	f.hdr = header
	if f.nilRollback {
		return nil, f.writeErr
	}
	return func() error { f.rollbacks++; return nil }, f.writeErr
}

func (f *fakeWriter) Prune(root, scope, targetID, keepPlanHash string) error {
	f.prunes++
	return f.pruneErr
}

func (f *fakeWriter) Discover(root, scope, targetID string, plan contextprofile.ShardPlan, explicit []string) (shardpack.Found, error) {
	f.discovers++
	f.discoverScope, f.discoverID, f.explicit = scope, targetID, explicit
	return f.found, f.discoverErr
}

func (f *fakeWriter) GC(root, scope, targetID string, plan contextprofile.ShardPlan) error {
	f.collections++
	return f.gcErr
}

func target() Target {
	return Target{
		Scope:  "epic-ready",
		ID:     "epic-1",
		Record: map[string]string{"type": "beads-epic", "id": "epic-1"},
		Arg:    "epic-1",
		Rubric: "rubrics/epic-ready-review-rubric.md",
	}
}

func sharded() contextprofile.ShardPlan {
	return contextprofile.ShardPlan{PlanHash: "0f0f0f0f0f0f0f0f", Shards: []contextprofile.Shard{{ID: "0", Hash: "aaaa"}, {ID: "1", Hash: "bbbb"}}}
}

func passing(plan contextprofile.ShardPlan) shardpack.Found {
	found := shardpack.Found{}
	for _, s := range plan.Shards {
		found.Shards = append(found.Shards, reviewmanifest.ReviewResult{
			SchemaVersion: 1, ID: "r-" + s.ID, Kind: "shard", ShardID: "shard-" + s.ID, ShardHash: s.Hash,
			PlanHash: plan.PlanHash, Verdict: "PASS", Reviewer: "fake", ReviewedAt: "2026-12-06T00:00:00Z",
			Evidence: []reviewmanifest.EvidenceRef{{Note: "synthesised for the helper test"}},
		})
	}
	found.CrossShard = &reviewmanifest.ReviewResult{
		SchemaVersion: 1, ID: "r-cross", Kind: "cross-shard", PlanHash: plan.PlanHash, Verdict: "PASS",
		Reviewer: "fake", ReviewedAt: "2026-12-06T00:00:00Z",
		Evidence: []reviewmanifest.EvidenceRef{{Note: "synthesised for the helper test"}},
	}
	return found
}

func TestWriterOrDefaultsToTheFilesystem(t *testing.T) {
	if WriterOr(nil) == nil {
		t.Fatal("a nil writer must default to the filesystem writer")
	}
	w := &fakeWriter{}
	if WriterOr(w) != shardpack.Writer(w) {
		t.Fatal("a supplied writer must be used as is")
	}
}

// An unsharded plan with no explicit results reads nothing: there is nothing to cover.
func TestIngestUnshardedReadsNothing(t *testing.T) {
	w := &fakeWriter{}
	manifest, aggregate, err := Ingest("/repo", w, target(), contextprofile.ShardPlan{}, contextprofile.Profile{}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if w.discovers != 0 {
		t.Fatalf("discovers = %d, want 0 for an unsharded plan", w.discovers)
	}
	if ctx := Context(manifest, aggregate); ctx.Present || ctx.ShardCount != 0 {
		t.Fatalf("an unsharded run must report no shard coverage: %+v", ctx)
	}
}

// A sharded plan looks for results under the target's scope and id, with the explicit files added.
func TestIngestShardedCoversEveryShard(t *testing.T) {
	plan := sharded()
	w := &fakeWriter{found: passing(plan)}
	manifest, aggregate, err := Ingest("/repo", w, target(), plan, contextprofile.Profile{}, []string{"a.json"}, []string{"cross.json"})
	if err != nil {
		t.Fatal(err)
	}
	if w.discoverScope != "epic-ready" || w.discoverID != "epic-1" {
		t.Fatalf("discovered under %s/%s, want epic-ready/epic-1", w.discoverScope, w.discoverID)
	}
	if !reflect.DeepEqual(w.explicit, []string{"a.json", "cross.json"}) {
		t.Fatalf("explicit = %v, want the shard result then the cross-shard result", w.explicit)
	}
	if manifest.Scope != "epic-ready" || manifest.Target["id"] != "epic-1" {
		t.Fatalf("manifest names %s/%v, want the epic", manifest.Scope, manifest.Target)
	}
	ctx := Context(manifest, aggregate)
	if !ctx.Present || ctx.ShardCount != 2 || ctx.ShardsCovered != 2 || !ctx.CrossShard || ctx.PlanHash != plan.PlanHash {
		t.Fatalf("manifest context = %+v, want both shards and the seams covered", ctx)
	}
	if !ctx.Satisfies([]string{"LARGE_DIFF"}) {
		t.Fatalf("full coverage must satisfy a LARGE_DIFF context risk: %+v", ctx)
	}
}

// Explicit results are read even without a plan, so a stray --shard-result is reported, never dropped.
func TestIngestExplicitWithoutPlanStillDiscovers(t *testing.T) {
	w := &fakeWriter{}
	if _, _, err := Ingest("/repo", w, target(), contextprofile.ShardPlan{}, contextprofile.Profile{}, []string{"a.json"}, nil); err != nil {
		t.Fatal(err)
	}
	if w.discovers != 1 {
		t.Fatalf("discovers = %d, want 1", w.discovers)
	}
}

func TestIngestDiscoverError(t *testing.T) {
	w := &fakeWriter{discoverErr: errors.New("discover boom")}
	if _, _, err := Ingest("/repo", w, target(), sharded(), contextprofile.Profile{}, nil, nil); err == nil || err.Error() != "discover boom" {
		t.Fatalf("err = %v, want the discover failure", err)
	}
}

func TestWritePacksUnshardedWritesNothing(t *testing.T) {
	w := &fakeWriter{}
	dir, rollback, err := WritePacks("/repo", w, target(), contextprofile.ShardPlan{}, "base", "head", nil)
	if err != nil || dir != "" || w.writes != 0 {
		t.Fatalf("dir=%q writes=%d err=%v, want nothing written", dir, w.writes, err)
	}
	if rollback == nil || rollback() != nil {
		t.Fatal("the rollback must be a usable no-op")
	}
}

func TestWritePacksStatesTheTarget(t *testing.T) {
	w := &fakeWriter{}
	plan := sharded()
	dir, rollback, err := WritePacks("/repo", w, target(), plan, "base", "head", nil)
	if err != nil {
		t.Fatal(err)
	}
	if dir != shardpack.Dir("/repo", "epic-ready", "epic-1", plan.PlanHash) {
		t.Fatalf("dir = %q", dir)
	}
	want := shardpack.Header{Scope: "epic-ready", TargetID: "epic-1", Target: "epic-1", Base: "base", Head: "head",
		Budget: contextprofile.DefaultMaxBytesPerShard, Rubric: "rubrics/epic-ready-review-rubric.md"}
	if w.hdr != want {
		t.Fatalf("header = %+v, want %+v", w.hdr, want)
	}
	if err := rollback(); err != nil || w.rollbacks != 1 {
		t.Fatalf("rollback err=%v count=%d, want the writer's rollback", err, w.rollbacks)
	}
}

// Write can fail after the new pack set is in place; its rollback restores the previous set and must run.
func TestWritePacksFailureRunsTheRollback(t *testing.T) {
	w := &fakeWriter{writeErr: errors.New("pack boom")}
	if _, _, err := WritePacks("/repo", w, target(), sharded(), "base", "head", nil); err == nil || err.Error() != "pack boom" {
		t.Fatalf("err = %v, want the pack failure", err)
	}
	if w.rollbacks != 1 {
		t.Fatalf("rollbacks = %d, want 1", w.rollbacks)
	}
	w = &fakeWriter{writeErr: errors.New("pack boom"), nilRollback: true}
	if _, _, err := WritePacks("/repo", w, target(), sharded(), "base", "head", nil); err == nil {
		t.Fatal("a failure with no rollback must still fail")
	}
}

func TestHousekeep(t *testing.T) {
	for _, tc := range []struct {
		name              string
		plan              contextprofile.ShardPlan
		blocking          bool
		prunes, collected int
	}{
		{"unsharded", contextprofile.ShardPlan{}, false, 0, 0},
		// A failing run never destroys the record it was judged on.
		{"blocking", sharded(), true, 1, 0},
		{"passing", sharded(), false, 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Housekeeping errors are swallowed: the run is already recorded.
			w := &fakeWriter{pruneErr: errors.New("prune boom"), gcErr: errors.New("gc boom")}
			Housekeep("/repo", w, target(), tc.plan, tc.blocking)
			if w.prunes != tc.prunes || w.collections != tc.collected {
				t.Fatalf("prunes=%d gc=%d, want %d and %d", w.prunes, w.collections, tc.prunes, tc.collected)
			}
		})
	}
}
