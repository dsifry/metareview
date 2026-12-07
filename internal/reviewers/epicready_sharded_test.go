package reviewers

import (
	"strings"
	"testing"
)

// shardedEpicContext is an epic whose integration diff is over the context limit, with the given manifest.
func shardedEpicContext(manifest ManifestContext, reasons ...string) EpicReadyContext {
	return EpicReadyContext{
		Epic:     EpicContext{ID: "epic-1", Body: "Ship the parser."},
		Children: []EpicChild{{ID: "task-1", Body: "Parser."}},
		Git: EpicGitContext{
			ChangedFiles: []string{"internal/parser/parser.go"},
			RiskLevel:    "context-risk",
			RiskReasons:  reasons,
		},
		Manifest:      manifest,
		ReviewLogs:    []EpicReviewLog{{Target: "task-1", Verdict: "PASS"}},
		Knowledge:     EpicKnowledgeContext{ServiceInventory: "Parser: `internal/parser/parser.go`"},
		RequireLenses: true,
		Adversarial:   AdversarialReviewStatus{HeadSHA: "deadbee"},
	}
}

// Every shard plus the cross-shard result covered and passing: the context risk becomes an advisory, and the
// rest of the epic gate runs — the adversarial requirement included, so shard results never stand in for the
// adjudicated integration review.
func TestEpicReadyContextRiskCoveredByShardResults(t *testing.T) {
	findings := RunEpicReady(shardedEpicContext(satisfiedManifest(), "DIFF_TRUNCATED", "LARGE_DIFF"))

	if _, ok := byFingerprint(findings, "epic:context-risk"); ok {
		t.Fatalf("a covered context risk must not also block: %+v", fingerprints(findings))
	}
	covered, ok := byFingerprint(findings, "epic:context-risk-covered")
	if !ok {
		t.Fatalf("no covered finding: %+v", fingerprints(findings))
	}
	if covered.Classification != "advisory" || covered.Reviewer != "architecture-reviewer" {
		t.Fatalf("covered finding = %s/%s, want an advisory from architecture-reviewer", covered.Classification, covered.Reviewer)
	}
	for _, want := range []string{"0f0f0f0f0f0f0f0f", "2 of 2", "cross-shard review: yes"} {
		if !strings.Contains(covered.Found, want) {
			t.Fatalf("covered finding must state %q: %q", want, covered.Found)
		}
	}
	assertEpicFinding(t, findings, "adversarial-review-reviewer", "No adjudicated lens review recorded")
}

// A partial set of shard results leaves the blocker in place, and the blocker says what is missing.
func TestEpicReadyContextRiskPartialShardsStillBlock(t *testing.T) {
	partial := satisfiedManifest()
	partial.ShardsCovered = 1
	partial.Verdict = "NEEDS_REVISION"
	partial.Blockers = []string{"missing shard result for shard-1"}
	findings := RunEpicReady(shardedEpicContext(partial, "LARGE_DIFF"))

	blocking, ok := byFingerprint(findings, "epic:context-risk")
	if !ok || blocking.Classification != "blocking" {
		t.Fatalf("partial coverage must still block: %+v", fingerprints(findings))
	}
	for _, want := range []string{"LARGE_DIFF", "shards covered: 1 of 2", "missing shard result for shard-1"} {
		if !strings.Contains(blocking.Found, want) {
			t.Fatalf("blocker must state %q: %q", want, blocking.Found)
		}
	}
	if !strings.Contains(blocking.Recommendation, "shard") {
		t.Fatalf("blocker must point at the shard plan: %q", blocking.Recommendation)
	}
	if len(findings) != 1 {
		t.Fatalf("an uncovered context risk still pre-empts the rest of the gate, got %+v", fingerprints(findings))
	}
}

// Shard packs carry only the committed branch diff, so a reason they cannot answer keeps the blocker even with
// every shard covered.
func TestEpicReadyContextRiskUnshardableReasonStillBlocks(t *testing.T) {
	findings := RunEpicReady(shardedEpicContext(satisfiedManifest(), "LARGE_DIFF", "UNTRACKED_OMITTED"))
	if _, ok := byFingerprint(findings, "epic:context-risk"); !ok {
		t.Fatalf("UNTRACKED_OMITTED is not satisfiable by shard results: %+v", fingerprints(findings))
	}
	if _, ok := byFingerprint(findings, "epic:context-risk-covered"); ok {
		t.Fatal("an unsatisfied context risk must not report itself covered")
	}
}
