// Package shardreview is the sharded-review wiring the task-done, pr-ready and epic-ready gates share: write the
// prompt packs for a plan, read back the shard results a host agent wrote, aggregate them into the review
// manifest, and tidy up once the run is recorded. Each gate supplies its scope and target; the mechanism is one.
package shardreview

import (
	"github.com/dsifry/metareview/internal/contextprofile"
	"github.com/dsifry/metareview/internal/gitcontext"
	"github.com/dsifry/metareview/internal/reviewers"
	"github.com/dsifry/metareview/internal/reviewmanifest"
	"github.com/dsifry/metareview/internal/shardpack"
)

// Target is the review a shard plan belongs to.
type Target struct {
	// Scope is the gate: task-done, pr-ready or epic-ready.
	Scope string
	// ID is the resolved target id: it names the pack and result directories.
	ID string
	// Record is the manifest's target record.
	Record map[string]string
	// Arg is the target argument the review was run with, which a pack's Re-run command repeats; "" for pr-ready.
	Arg string
	// Rubric is the rubric the packs name; "" is shardpack.DefaultRubric.
	Rubric string
}

// WriterOr returns w, or the filesystem writer when w is nil.
func WriterOr(w shardpack.Writer) shardpack.Writer {
	if w == nil {
		return shardpack.New(shardpack.OSDeps())
	}
	return w
}

// Ingest discovers the result files for this target, with the explicit --shard-result and --cross-shard-result
// files added, and aggregates them into the review manifest the gate and the context pack both read.
func Ingest(root string, w shardpack.Writer, t Target, plan contextprofile.ShardPlan, profile contextprofile.Profile, shardResults, crossShardResults []string) (reviewmanifest.Manifest, reviewmanifest.AggregateResult, error) {
	explicit := append(append([]string{}, shardResults...), crossShardResults...)
	found := shardpack.Found{}
	if len(plan.Shards) > 0 || len(explicit) > 0 {
		discovered, err := w.Discover(root, t.Scope, t.ID, plan, explicit)
		if err != nil {
			return reviewmanifest.Manifest{}, reviewmanifest.AggregateResult{}, err
		}
		found = discovered
	}
	manifest := reviewmanifest.Build(reviewmanifest.Input{
		Scope:             t.Scope,
		Target:            t.Record,
		Profile:           profile,
		ShardPlan:         plan,
		PathDispositions:  reviewmanifest.GeneratedPathDispositions(profile.GeneratedExcludedFiles),
		ShardResults:      found.Shards,
		CrossShardResult:  found.CrossShard,
		IgnoredResults:    found.Ignored,
		UnreadableResults: found.Unreadable,
	})
	return manifest, reviewmanifest.Aggregate(manifest), nil
}

// Context is what the reviewers need of the manifest: whether the shard results cover the context risk.
func Context(manifest reviewmanifest.Manifest, aggregate reviewmanifest.AggregateResult) reviewers.ManifestContext {
	return reviewers.ManifestContext{
		Present:       len(manifest.ShardResults) > 0 || manifest.CrossShardResult != nil,
		Verdict:       aggregate.Verdict,
		Blockers:      aggregate.Blockers,
		ShardCount:    aggregate.ShardCount,
		ShardsCovered: aggregate.ShardsCovered,
		CrossShard:    aggregate.CrossShard,
		PlanHash:      aggregate.PlanHash,
	}
}

// WritePacks writes the prompt packs for a sharded plan. It returns the pack directory ("" when the plan has no
// shards) and a rollback, never nil, that restores the previous pack set if the run later fails. Write can fail
// after the new pack set is already in place, so on failure the rollback it returned has already been run.
func WritePacks(root string, w shardpack.Writer, t Target, plan contextprofile.ShardPlan, base, head string, files []gitcontext.BranchFile) (string, func() error, error) {
	noop := func() error { return nil }
	if len(plan.Shards) == 0 {
		return "", noop, nil
	}
	rollback, err := w.Write(root, plan, shardpack.Header{
		Scope:    t.Scope,
		TargetID: t.ID,
		Target:   t.Arg,
		Base:     base,
		Head:     head,
		Budget:   contextprofile.DefaultMaxBytesPerShard,
		Rubric:   t.Rubric,
	}, files)
	if err != nil {
		if rollback != nil {
			_ = rollback()
		}
		return "", noop, err
	}
	return shardpack.Dir(root, t.Scope, t.ID, plan.PlanHash), rollback, nil
}

// Housekeep prunes superseded pack directories and, once the gate has passed, collects superseded result files.
// The run is already recorded on disk, so a failure here must not discard it: errors are dropped. A failing run
// keeps its results, because they are the record it was judged on.
func Housekeep(root string, w shardpack.Writer, t Target, plan contextprofile.ShardPlan, blocking bool) {
	if len(plan.Shards) == 0 {
		return
	}
	_ = w.Prune(root, t.Scope, t.ID, plan.PlanHash)
	if !blocking {
		_ = w.GC(root, t.Scope, t.ID, plan)
	}
}
