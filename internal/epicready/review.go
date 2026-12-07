package epicready

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/dsifry/metareview/internal/contextprofile"
	"github.com/dsifry/metareview/internal/epicsource"
	"github.com/dsifry/metareview/internal/findings"
	"github.com/dsifry/metareview/internal/gitcontext"
	"github.com/dsifry/metareview/internal/knowledge"
	"github.com/dsifry/metareview/internal/markdown"
	"github.com/dsifry/metareview/internal/repo"
	"github.com/dsifry/metareview/internal/reviewers"
	"github.com/dsifry/metareview/internal/reviewlog"
	"github.com/dsifry/metareview/internal/reviewmanifest"
	"github.com/dsifry/metareview/internal/reviewstate"
	"github.com/dsifry/metareview/internal/rollback"
	"github.com/dsifry/metareview/internal/runchain"
	"github.com/dsifry/metareview/internal/shardpack"
	"github.com/dsifry/metareview/internal/shardreview"
	"github.com/dsifry/metareview/internal/state"
	"github.com/dsifry/metareview/internal/tasksource"
)

type Options struct {
	// Incremental marks a review whose Base is a last-reviewed checkpoint (#176); the run records the token.
	Incremental   bool
	Base          string
	PreviousRunID string
	EvidencePath  string
	MaxAttempts   int
	Now           time.Time
	// MutationReportPaths are --mutation-report files: a mutation-testing engine's output,
	// either mutation-testing-report-schema or gremlins JSON. Empty is the ordinary case.
	MutationReportPaths []string
	// MutationViews are --mutation-view names (spec §11.3): the evidence is judged per view.
	MutationViews []string
	// ShardResultPaths and CrossShardResultPaths are explicit --shard-result and --cross-shard-result files,
	// added to whatever the results directory holds — the same mechanism task-done and pr-ready use.
	ShardResultPaths      []string
	CrossShardResultPaths []string
	// ShardWriter is the pack-writing seam; nil uses the real filesystem.
	ShardWriter shardpack.Writer
}

// epicRubric is what an epic-ready shard is reviewed against: the epic-review-loop's lenses, not task-done's.
const epicRubric = "rubrics/epic-ready-review-rubric.md"

type Result struct {
	RunID      string
	ReviewRel  string
	ContextRel string
	Verdict    string
	Blocking   bool
}

type runRecord struct {
	SchemaVersion        int                 `json:"schemaVersion"`
	ID                   string              `json:"id"`
	Scope                string              `json:"scope"`
	Target               map[string]string   `json:"target"`
	Status               string              `json:"status"`
	Verdict              string              `json:"verdict"`
	ExecutionMode        string              `json:"executionMode"`
	PreviousRunID        string              `json:"previousRunId,omitempty"`
	AttemptNumber        int                 `json:"attemptNumber"`
	MaxAttempts          int                 `json:"maxAttempts"`
	BaseSHA              string              `json:"baseSha"`
	RequestedBase        string              `json:"requestedBase,omitempty"`
	HeadSHA              string              `json:"headSha"`
	ContextPath          string              `json:"contextPackPath"`
	ReviewPath           string              `json:"reviewLogPath"`
	Reviewers            []string            `json:"reviewers"`
	FindingIDs           []string            `json:"findingIds"`
	SourceRefs           []map[string]string `json:"sourceRefs"`
	GateEffect           string              `json:"gateEffect"`
	BlockingFindingCount int                 `json:"blockingFindingCount"`
	AdvisoryFindingCount int                 `json:"advisoryFindingCount"`
	FollowUpFindingCount int                 `json:"followUpFindingCount"`
	WarningFindingCount  int                 `json:"warningFindingCount"`
	EscalationReason     string              `json:"escalationReason"`
	CreatedAt            string              `json:"createdAt"`
	UpdatedAt            string              `json:"updatedAt"`
	RepoRoot             string              `json:"repoRoot"`
	GitHead              string              `json:"gitHead"`
}

var reviewerNames = []string{"epic-integration-reviewer", "acceptance-reviewer", "intent-preservation-reviewer", "architecture-reviewer"}

// Seams over the collaborator and stdlib calls whose error branches in Create are otherwise
// unreachable through realistic inputs. Each defaults to the real function and is overridden — then
// restored via t.Cleanup — in tests, so production behavior is identical to calling the wrapped call.
var (
	planShards         = contextprofile.PlanShards
	collectKnowledge   = knowledge.Collect
	discoverLogs       = reviewlog.Discover
	unresolvedBlocking = findings.UnresolvedBlockingAllBranches // child tasks are named explicitly: across branches (#178)
	resolveChain       = runchain.Resolve
	reconcileFindings  = findings.Reconcile
	appendJSONL        = state.AppendJSONL
	mkdirAll           = os.MkdirAll
	writeFile          = os.WriteFile
)

func Create(root, target string, options Options) (Result, error) {
	now := options.Now
	if now.IsZero() {
		now = time.Now()
	}
	report := repo.Detect(root)
	epic, err := epicsource.Resolve(root, target)
	if err != nil {
		return Result{}, err
	}
	exceptions := generatedTargetExceptions(epic.Path)
	git, err := gitcontext.CollectWithExcludesExcept(root, options.Base, generatedMetareviewPathExcludes(), exceptions)
	if err != nil {
		return Result{}, err
	}
	if options.Incremental {
		git.RequestedBase = reviewstate.LastReviewedBase
	}
	reviewGit := git
	if len(exceptions) == 0 {
		reviewGit = filterGeneratedGitContext(git)
	}
	profile := contextprofile.FromGit(reviewGit, contextprofile.Options{})
	// An integration diff over the context limit is cut into shards exactly as task-done and pr-ready cut theirs:
	// the shard results a host agent writes back are what clear the context risk.
	shardPlan, err := planShards(profile, reviewGit.BranchFiles, contextprofile.ShardOptions{
		MaxBytesPerShard: contextprofile.DefaultMaxBytesPerShard,
		Scope:            "epic-ready",
		TargetID:         epic.ID,
	})
	if err != nil {
		return Result{}, err
	}
	targetRecord := map[string]string{"type": epicTargetType(epic), "id": epic.ID}
	knowledgeContext, err := collectKnowledge(root)
	if err != nil {
		return Result{}, err
	}
	logs, err := discoverLogs(root)
	if err != nil {
		return Result{}, err
	}
	openChildBlockers, err := childOpenBlockerLogs(root, epic.ChildIDs)
	if err != nil {
		return Result{}, err
	}
	evidenceText, err := readEvidence(options.EvidencePath)
	if err != nil {
		return Result{}, err
	}
	children := resolveChildren(root, epic.ChildIDs)
	childLogs := append(latestChildLogs(logs, epic.ChildIDs), openChildBlockers...)

	runID, contextRel, reviewRel := uniquePaths(root, target, now)
	contextPath := filepath.Join(root, filepath.FromSlash(contextRel))
	reviewPath := filepath.Join(root, filepath.FromSlash(reviewRel))
	runsPath := filepath.Join(root, ".metareview", "runs.jsonl")
	findingsPath := filepath.Join(root, ".metareview", "findings.jsonl")
	findingsIndexPath := filepath.Join(root, "docs", "metareview", "FINDINGS.md")
	snapshots := rollback.GateOutputs(contextPath, reviewPath, runsPath, findingsPath, findingsIndexPath)

	gateEffect := "advisory"
	if report.Capabilities.Beads || report.Capabilities.Metaswarm {
		gateEffect = "gate"
	}
	packWriter := shardreview.WriterOr(options.ShardWriter)
	shardTarget := shardreview.Target{Scope: "epic-ready", ID: epic.ID, Record: targetRecord, Arg: target, Rubric: epicRubric}
	manifest, aggregate, err := shardreview.Ingest(root, packWriter, shardTarget, shardPlan, profile, options.ShardResultPaths, options.CrossShardResultPaths)
	if err != nil {
		return Result{}, err
	}
	mutationContext, err := mutationContextFor(root, options.MutationReportPaths, options.MutationViews)
	if err != nil {
		return Result{}, err
	}
	reviewerCtx := reviewerContext(epic, children, reviewGit, profile, knowledgeContext, childLogs, evidenceText)
	reviewerCtx.Manifest = shardreview.Context(manifest, aggregate)
	reviewerCtx.Mutation = mutationContext
	// Build B fast-follow: require an adjudicated adversarial review over the epic's integration diff at this
	// head. The marker attests the committed base..head; roll-up freshness (child logs/evidence/intent) is
	// guarded separately by the deterministic pre-checks above, which re-read current state every run. A
	// corrupt runs.jsonl never reaches here silently — the runchain resolve below reads the same file and
	// fails the run loudly first — so a read miss here means "no marker", treated as absent.
	reviewerCtx.RequireLenses = reviewstate.RequireAdjudicatedReview()
	reviewerCtx.Adversarial = adversarialStatus(root, git, reviewGit)
	rawFindings := reviewers.RunEpicReady(reviewerCtx)
	run := findings.Run{ID: runID, Scope: "epic-ready", Target: targetRecord, RepoRoot: root, GitHead: git.HeadSHA}

	// Packs are written before the context pack so it can name them, and are undone by packRollback if anything
	// later in the run fails.
	packDir, packRollback, err := shardreview.WritePacks(root, packWriter, shardTarget, shardPlan, reviewGit.BaseSHA, reviewGit.HeadSHA, reviewGit.BranchFiles)
	if err != nil {
		return Result{}, err
	}

	result := Result{RunID: runID, ReviewRel: reviewRel, ContextRel: contextRel}
	err = func() error {
		if err := mkdirAll(filepath.Dir(contextPath), 0o755); err != nil {
			return err
		}
		if err := mkdirAll(filepath.Dir(reviewPath), 0o755); err != nil {
			return err
		}
		if err := writeFile(contextPath, []byte(contextMarkdown(runID, epic, children, reviewGit, profile, shardPlan, packDir, manifest, aggregate, knowledgeContext, childLogs, evidenceText, gateEffect)), 0o644); err != nil {
			return err
		}
		chain, err := resolveChain(root, runchain.Options{
			Scope:         "epic-ready",
			Target:        targetRecord,
			PreviousRunID: options.PreviousRunID,
			MaxAttempts:   options.MaxAttempts,
			HeadSHA:       git.HeadSHA,
		})
		if err != nil {
			return err
		}
		previousRunIDs := make([]string, 0, len(chain.Chain))
		for _, link := range chain.Chain {
			previousRunIDs = append(previousRunIDs, link.ID)
		}
		reconciled, err := reconcileFindings(root, run, rawFindings, findings.Options{
			PreviousRunID:    options.PreviousRunID,
			PreviousRunIDs:   previousRunIDs,
			ResetRunIDs:      chain.ResetRunIDs,
			MutationEngines:  mutationContext.Engines(),
			MutationViews:    mutationContext.Views,
			MutationViewMaps: mutationContext.ViewMaps(),
		})
		if err != nil {
			return err
		}
		counts := findings.CountByClass(reconciled.OpenFindings)
		verdict, status, blocking, escalationReason := verdictForCounts(counts, gateEffect, chain.AttemptNumber, chain.MaxAttempts, findings.OnlyStaleBlockers(reconciled.OpenFindings))
		result.Verdict = verdict
		result.Blocking = blocking
		record := runRecord{
			SchemaVersion:        1,
			ID:                   runID,
			Scope:                "epic-ready",
			Target:               targetRecord,
			Status:               status,
			Verdict:              verdict,
			ExecutionMode:        "deterministic-local",
			PreviousRunID:        options.PreviousRunID,
			AttemptNumber:        chain.AttemptNumber,
			MaxAttempts:          chain.MaxAttempts,
			BaseSHA:              git.BaseSHA,
			RequestedBase:        git.RequestedBase,
			HeadSHA:              git.HeadSHA,
			ContextPath:          contextRel,
			ReviewPath:           reviewRel,
			Reviewers:            reviewerNames,
			FindingIDs:           findingIDs(reconciled.OpenFindings),
			SourceRefs:           sourceRefs(epic),
			GateEffect:           gateEffect,
			BlockingFindingCount: counts.Blocking,
			AdvisoryFindingCount: counts.Advisory,
			FollowUpFindingCount: counts.FollowUp,
			WarningFindingCount:  counts.Warnings,
			EscalationReason:     escalationReason,
			CreatedAt:            now.UTC().Format(time.RFC3339Nano),
			UpdatedAt:            now.UTC().Format(time.RFC3339Nano),
			RepoRoot:             root,
			GitHead:              git.HeadSHA,
		}
		if err := appendJSONL(runsPath, record); err != nil {
			return err
		}
		meta := reviewMetadata{
			AttemptNumber:        chain.AttemptNumber,
			MaxAttempts:          chain.MaxAttempts,
			RunChain:             chain.Chain,
			BlockingFindingCount: counts.Blocking,
			AdvisoryFindingCount: counts.Advisory,
			FollowUpFindingCount: counts.FollowUp,
			WarningFindingCount:  counts.Warnings,
		}
		return writeFile(reviewPath, []byte(reviewMarkdown(runID, target, contextRel, options.PreviousRunID, gateEffect, verdict, git.ChangedFiles, reconciled.OpenFindings, joinSections(reviewmanifest.ShardedReviewMarkdown(manifest, aggregate), mutationContext.FreshnessSection), meta)), 0o644)
	}()
	if err != nil {
		snapshots.Restore()
		removeEmptyDirs(root)
		// The rollback error must not replace the error that caused the rollback.
		if rollbackErr := packRollback(); rollbackErr != nil {
			return Result{}, errors.Join(err, rollbackErr)
		}
		return Result{}, err
	}
	// The run is already recorded on disk: pruning obsolete packs and collecting superseded results are
	// housekeeping, whose failure must not discard the run identifiers the caller needs.
	shardreview.Housekeep(root, packWriter, shardTarget, shardPlan, result.Blocking)
	return result, nil
}

// adversarialStatus resolves the review-evidence marker for the epic-ready gate over the exact
// git.BaseSHA..git.HeadSHA integration span (last-recorded-wins; a stale head or different base does not
// count), and flags an unattested working tree. epic-ready folds staged/working/untracked content into the
// reviewed surface unconditionally (unlike pr-ready, which gates it behind --include-working-tree), so any
// uncommitted content in the reviewed (generated-filtered) surface means the committed-only marker cannot
// vouch for what was reviewed.
func adversarialStatus(root string, git, reviewGit gitcontext.Context) reviewers.AdversarialReviewStatus {
	status := reviewers.AdversarialReviewStatus{
		HeadSHA:               git.HeadSHA,
		WorkingTreeUnattested: hasUncommittedContent(reviewGit),
		// A blocked epic-ready must be steered to epic-review-loop (its lenses apply the epic rubric), not the
		// default review-loop (task-done rubric) that would then be credited for epic-ready.
		WorkflowHint: "epic-review-loop",
	}
	if ev, ok, err := reviewstate.CurrentReviewEvidence(root, "epic-ready", git.BaseSHA, git.HeadSHA, gitcontext.ChangedSince(root)); err == nil && ok {
		status.Present = true
		status.Verdict = ev.AdjudicatedVerdict
		status.Emulated = ev.IsEmulated()
	}
	return status
}

// hasUncommittedContent reports whether the reviewed surface carries staged, working-tree, or untracked
// content — what epicready folds in alongside the committed diff. reviewGit is already generated-path-filtered,
// so metareview's own uncommitted artifacts do not count. It keys on BOTH the uncommitted diff strings AND the
// uncommitted file LISTS: a diff string alone misses content that produces no excerpt (an untracked symlink or
// directory, a staged empty/mode-only change), and for a gate the fail-closed direction — block a dirty tree
// the committed-only marker cannot attest — is the safe one.
func hasUncommittedContent(git gitcontext.Context) bool {
	return len(git.StagedFiles) > 0 || len(git.UnstagedFiles) > 0 ||
		len(git.WorkingTreeFiles) > 0 || len(git.UntrackedFiles) > 0 ||
		strings.TrimSpace(git.StagedDiff) != "" ||
		strings.TrimSpace(git.WorkingTreeDiff) != "" ||
		strings.TrimSpace(git.UntrackedExcerpts) != ""
}

func reviewerContext(epic epicsource.Source, children []tasksource.Source, git gitcontext.Context, profile contextprofile.Profile, knowledgeContext knowledge.Context, logs []reviewlog.Summary, evidenceText string) reviewers.EpicReadyContext {
	return reviewers.EpicReadyContext{
		Epic:     reviewers.EpicContext{ID: epic.ID, Title: epic.Title, Body: epic.Body},
		Children: reviewerChildren(children),
		Git: reviewers.EpicGitContext{
			ChangedFiles: git.ChangedFiles,
			// The deterministic checks scan the whole committed branch diff, not the copy cut at the review context
			// limit: once shard results cover an oversized integration diff, they run on exactly those diffs.
			Diff:        strings.Join([]string{firstNonEmpty(git.BranchDiffFull, git.Diff), git.StagedDiff, git.WorkingTreeDiff, git.UntrackedExcerpts}, "\n"),
			RiskLevel:   profile.RiskLevel,
			RiskReasons: profile.RiskReasons,
		},
		ReviewLogs:   reviewerLogs(logs),
		Knowledge:    reviewers.EpicKnowledgeContext{ServiceInventory: knowledgeContext.ServiceInventory},
		EvidenceText: evidenceText,
	}
}

func resolveChildren(root string, childIDs []string) []tasksource.Source {
	children := make([]tasksource.Source, 0, len(childIDs))
	for _, id := range childIDs {
		child, err := tasksource.Resolve(root, id)
		if err != nil {
			children = append(children, tasksource.Source{Kind: "advisory", ID: id, Title: id, Body: "Unresolved child target: " + id})
			continue
		}
		children = append(children, child)
	}
	return children
}

func latestChildLogs(logs []reviewlog.Summary, childIDs []string) []reviewlog.Summary {
	childSet := map[string]bool{}
	for _, id := range childIDs {
		childSet[id] = true
	}
	if len(childSet) == 0 {
		return nil
	}
	latest := map[string]reviewlog.Summary{}
	for _, log := range logs {
		if !childSet[log.Target] {
			continue
		}
		current, ok := latest[log.Target]
		if !ok || logSortKey(log) > logSortKey(current) {
			latest[log.Target] = log
		}
	}
	filtered := make([]reviewlog.Summary, 0, len(latest))
	for _, id := range childIDs {
		if log, ok := latest[id]; ok {
			filtered = append(filtered, log)
		}
	}
	return filtered
}

func childOpenBlockerLogs(root string, childIDs []string) ([]reviewlog.Summary, error) {
	childSet := map[string]bool{}
	for _, id := range childIDs {
		childSet[id] = true
	}
	if len(childSet) == 0 {
		return nil, nil
	}
	blockers, err := unresolvedBlocking(root)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var logs []reviewlog.Summary
	for _, blocker := range blockers {
		id := findingTargetID(blocker.Target)
		if !childSet[id] || seen[id] {
			continue
		}
		seen[id] = true
		logs = append(logs, reviewlog.Summary{
			Target:                id,
			Verdict:               "NEEDS_REVISION",
			FindingIDs:            []string{blocker.ID},
			HasUnresolvedBlockers: true,
		})
	}
	return logs, nil
}

func findingTargetID(target any) string {
	switch typed := target.(type) {
	case map[string]any:
		if id, ok := typed["id"].(string); ok && id != "" {
			return id
		}
		if path, ok := typed["path"].(string); ok {
			return path
		}
	case map[string]string:
		if typed["id"] != "" {
			return typed["id"]
		}
		return typed["path"]
	}
	return ""
}

func logSortKey(log reviewlog.Summary) string {
	if log.RunID != "" {
		return log.RunID
	}
	return log.Path
}

func reviewerChildren(children []tasksource.Source) []reviewers.EpicChild {
	result := make([]reviewers.EpicChild, 0, len(children))
	for _, child := range children {
		result = append(result, reviewers.EpicChild{ID: child.ID, Title: child.Title, Body: child.Body})
	}
	return result
}

func reviewerLogs(logs []reviewlog.Summary) []reviewers.EpicReviewLog {
	result := make([]reviewers.EpicReviewLog, 0, len(logs))
	for _, log := range logs {
		result = append(result, reviewers.EpicReviewLog{
			Target:                log.Target,
			Verdict:               log.Verdict,
			FindingIDs:            log.FindingIDs,
			HasUnresolvedBlockers: log.HasUnresolvedBlockers,
		})
	}
	return result
}

func filterGeneratedGitContext(git gitcontext.Context) gitcontext.Context {
	git.ChangedFiles = filterGeneratedFiles(git.ChangedFiles)
	git.StagedFiles = filterGeneratedFiles(git.StagedFiles)
	git.UnstagedFiles = filterGeneratedFiles(git.UnstagedFiles)
	git.WorkingTreeFiles = filterGeneratedFiles(git.WorkingTreeFiles)
	git.UntrackedFiles = filterGeneratedFiles(git.UntrackedFiles)
	git.Diff = filterGeneratedDiff(git.Diff)
	git.StagedDiff = filterGeneratedDiff(git.StagedDiff)
	git.WorkingTreeDiff = filterGeneratedDiff(git.WorkingTreeDiff)
	git.UntrackedExcerpts = filterGeneratedUntrackedExcerpts(git.UntrackedExcerpts)
	return git
}

func filterGeneratedFiles(files []string) []string {
	filtered := make([]string, 0, len(files))
	for _, file := range files {
		if isGeneratedMetareviewPath(file) {
			continue
		}
		filtered = append(filtered, file)
	}
	return filtered
}

func filterGeneratedUntrackedExcerpts(text string) string {
	var sections []string
	var current []string
	flush := func() {
		if len(current) == 0 {
			return
		}
		header := strings.TrimPrefix(current[0], "--- ")
		if !isGeneratedMetareviewPath(header) {
			sections = append(sections, strings.Join(current, "\n"))
		}
		current = nil
	}
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "--- ") {
			flush()
		}
		if line != "" || len(current) > 0 {
			current = append(current, line)
		}
	}
	flush()
	return strings.Join(sections, "\n")
}

func filterGeneratedDiff(text string) string {
	var sections []string
	var current []string
	flush := func() {
		if len(current) == 0 {
			return
		}
		if !isGeneratedDiffSection(current[0]) {
			sections = append(sections, strings.Join(current, "\n"))
		}
		current = nil
	}
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "diff --git ") {
			flush()
		}
		if line != "" || len(current) > 0 {
			current = append(current, line)
		}
	}
	flush()
	return strings.Join(sections, "\n")
}

func isGeneratedDiffSection(header string) bool {
	fields := strings.Fields(header)
	if len(fields) < 4 {
		return false
	}
	path := strings.TrimPrefix(fields[2], "a/")
	return isGeneratedMetareviewPath(path)
}

func isGeneratedMetareviewPath(path string) bool {
	return strings.HasPrefix(path, ".metareview/") ||
		path == ".metareview" ||
		strings.HasPrefix(path, "docs/metareview/")
}

func generatedMetareviewPathExcludes() []string {
	return []string{".metareview", ".metareview/**", "docs/metareview", "docs/metareview/**"}
}

func generatedTargetExceptions(path string) []string {
	if isGeneratedMetareviewPath(path) {
		return []string{path}
	}
	return nil
}

func readEvidence(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	bytes, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	text := string(bytes)
	if len(text) > 12000 {
		return text[:12000], nil
	}
	return text, nil
}

// uniquePaths returns the first run ID (and derived context/review paths) whose review log does not
// already exist, advancing by a nanosecond on each collision. It cannot fail: a non-IsNotExist Stat
// error simply keeps searching, so there is no error to return.
func uniquePaths(root, target string, at time.Time) (string, string, string) {
	runAt := at
	for {
		runID := state.RunID("epic-ready", target, runAt)
		contextRel := filepath.ToSlash(filepath.Join("docs", "metareview", "context", runID+"-context.md"))
		reviewRel := filepath.ToSlash(filepath.Join("docs", "metareview", "reviews", runID+".md"))
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(reviewRel))); os.IsNotExist(err) {
			return runID, contextRel, reviewRel
		}
		runAt = runAt.Add(time.Nanosecond)
	}
}

func contextMarkdown(runID string, epic epicsource.Source, children []tasksource.Source, git gitcontext.Context, profile contextprofile.Profile, plan contextprofile.ShardPlan, packDir string, manifest reviewmanifest.Manifest, aggregate reviewmanifest.AggregateResult, knowledgeContext knowledge.Context, logs []reviewlog.Summary, evidenceText, gateEffect string) string {
	changed := append([]string{}, git.ChangedFiles...)
	changed = append(changed, git.StagedFiles...)
	changed = append(changed, git.WorkingTreeFiles...)
	changed = append(changed, git.UntrackedFiles...)
	return "# metareview epic-ready context\n\n" +
		"Run ID: " + markdown.InlineCode(runID) + "\n\n" +
		"## Epic\n\n" + epic.Body + "\n\n" +
		"## Children\n\n" + childrenMarkdown(children) + "\n\n" +
		"## Git\n\n" +
		"- Base: " + markdown.InlineCode(git.BaseSHA) + "\n" +
		markdown.OptionalListItem("Requested base", git.RequestedBase) +
		"- Head: " + markdown.InlineCode(git.HeadSHA) + "\n" +
		"- Branch: " + markdown.InlineCode(git.Branch) + "\n" +
		"- Gate effect: " + markdown.InlineCode(gateEffect) + "\n\n" +
		contextprofile.Markdown(profile) + "\n\n" +
		contextprofile.ShardPlanMarkdown(plan, shardpack.Rel(packDir)) + "\n\n" +
		reviewmanifest.Markdown(manifest, aggregate) + "\n\n" +
		"## Changed Files\n\n" + markdownList(changed, "No changed files.") + "\n\n" +
		"## Diff\n\n" + markdown.FencedCodeBlock("diff", strings.Join([]string{git.Diff, git.StagedDiff, git.WorkingTreeDiff, git.UntrackedExcerpts}, "\n")) + "\n\n" +
		"## Child Review Logs\n\n" + reviewLogsMarkdown(logs) + "\n\n" +
		"## Knowledge And Registries\n\n" + knowledgeMarkdown(knowledgeContext) + "\n\n" +
		"## Evidence\n\n" + firstNonEmpty(evidenceText, "No external validation evidence supplied.") + "\n"
}

func childrenMarkdown(children []tasksource.Source) string {
	if len(children) == 0 {
		return "No child tasks discovered."
	}
	sections := make([]string, 0, len(children))
	for _, child := range children {
		sections = append(sections, "### "+firstNonEmpty(child.ID, child.Title)+"\n\n"+child.Body)
	}
	return strings.Join(sections, "\n\n")
}

func reviewLogsMarkdown(logs []reviewlog.Summary) string {
	if len(logs) == 0 {
		return "No child review logs discovered."
	}
	lines := make([]string, 0, len(logs))
	for _, log := range logs {
		lines = append(lines, fmt.Sprintf("- %s: %s (%s)", log.Target, log.Verdict, log.Path))
	}
	return strings.Join(lines, "\n")
}

func knowledgeMarkdown(context knowledge.Context) string {
	service := "Service inventory: none\n\nNo service inventory found."
	if context.ServiceInventoryPath != "" {
		service = "Service inventory: " + markdown.InlineCode(context.ServiceInventoryPath) + "\n\n" + context.ServiceInventory
	}
	facts := "No Beads knowledge facts found."
	if len(context.Facts) > 0 {
		lines := make([]string, 0, len(context.Facts))
		for _, fact := range context.Facts {
			lines = append(lines, "- "+fact.Source+": "+fact.Text)
		}
		facts = strings.Join(lines, "\n")
	}
	return service + "\n\nKnowledge facts:\n\n" + facts
}

type reviewMetadata struct {
	AttemptNumber        int
	MaxAttempts          int
	RunChain             []runchain.Record
	BlockingFindingCount int
	AdvisoryFindingCount int
	FollowUpFindingCount int
	WarningFindingCount  int
}

func verdictForCounts(counts findings.ClassCounts, gateEffect string, attemptNumber, maxAttempts int, staleOnly bool) (string, string, bool, string) {
	blocking := counts.Blocking > 0
	nonBlocking := counts.Advisory > 0 || counts.FollowUp > 0 || counts.Warnings > 0
	if blocking && attemptNumber >= maxAttempts {
		// Spec §6.8: a chain blocked only by stale mutation evidence waits for a refresh, up to
		// 2 × maxAttempts, before it escalates.
		if staleOnly && attemptNumber < 2*maxAttempts {
			return "NEEDS_REVISION", "needs-revision", true, ""
		}
		reason := fmt.Sprintf("blocking findings remain after attempt %d of %d", attemptNumber, maxAttempts)
		if staleOnly {
			reason = fmt.Sprintf("stale mutation evidence not refreshed after %d attempts", attemptNumber)
		}
		return "ESCALATED", "escalated", true, reason
	}
	if blocking {
		return "NEEDS_REVISION", "needs-revision", true, ""
	}
	if gateEffect == "advisory" || nonBlocking {
		return "PASS_ADVISORY", "passed", false, ""
	}
	return "PASS", "passed", false, ""
}

// reviewMarkdown renders the review log. sections (the sharded-review coverage, then mutation freshness) sit after
// the verdict value line, so reviewlog still reads the verdict.
func reviewMarkdown(runID, target, contextRel, previousRun, gateEffect, verdict string, coveredPaths []string, records []findings.Record, sections string, meta reviewMetadata) string {
	if sections != "" {
		sections += "\n\n"
	}
	// Covered paths: the exclude-filtered source files this review examined, so `status` can credit a
	// clean review for the files it read (see reviewlog.DecodeCoveredPaths / status coverage accounting).
	return "# metareview: epic-ready review\n\n" +
		"Run ID: " + markdown.InlineCode(runID) + "\n\n" +
		"Target: " + markdown.InlineCode(target) + "\n\n" +
		"Context pack: " + markdown.InlineCode(contextRel) + "\n\n" +
		"Execution mode: " + markdown.InlineCode("deterministic-local") + "\n\n" +
		"Gate effect: " + markdown.InlineCode(gateEffect) + "\n\n" +
		"Previous run: " + markdown.InlineCode(firstNonEmpty(previousRun, "none")) + "\n\n" +
		reviewlog.CoveredPathsLabel + " " + markdown.InlineCode(reviewlog.EncodeCoveredPaths(coveredPaths)) + "\n\n" +
		"## Verdict\n\n" + verdict + "\n\n" + sections +
		"## Reviewer Results\n\n| Reviewer | Verdict | Blocking | Notes |\n| --- | --- | ---: | --- |\n" +
		findings.ReviewerTable(reviewerNames, records) + "\n\n" +
		findings.ClassifiedMarkdown(records, runID) + "\n" +
		runChainMarkdown(runID, verdict, meta)
}

func runChainMarkdown(runID, verdict string, meta reviewMetadata) string {
	if verdict != "ESCALATED" {
		return ""
	}
	var builder strings.Builder
	builder.WriteString("\n## Run Chain\n\n")
	for _, link := range meta.RunChain {
		fmt.Fprintf(&builder, "- %s: %s attempt %d/%d\n", link.ID, link.Verdict, link.AttemptNumber, link.MaxAttempts)
	}
	fmt.Fprintf(&builder, "- %s: %s attempt %d/%d\n", runID, verdict, meta.AttemptNumber, meta.MaxAttempts)
	builder.WriteString("\n## Unresolved Blocker Summary\n\n")
	fmt.Fprintf(&builder, "- Blocking: %d\n- Advisory: %d\n- Follow-up: %d\n- Warnings: %d\n", meta.BlockingFindingCount, meta.AdvisoryFindingCount, meta.FollowUpFindingCount, meta.WarningFindingCount)
	return builder.String()
}

func removeEmptyDirs(root string) {
	for _, rel := range []string{
		filepath.Join("docs", "metareview", "context"),
		filepath.Join("docs", "metareview", "reviews"),
		filepath.Join("docs", "metareview"),
		filepath.Join("docs"),
	} {
		_ = os.Remove(filepath.Join(root, rel))
	}
}

func markdownList(values []string, empty string) string {
	if len(values) == 0 {
		return empty
	}
	lines := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		lines = append(lines, "- "+value)
	}
	if len(lines) == 0 {
		return empty
	}
	return strings.Join(lines, "\n")
}

func sourceRefs(epic epicsource.Source) []map[string]string {
	refs := []map[string]string{{"type": epic.Kind, "id": epic.ID}}
	if epic.Path != "" {
		refs[0]["path"] = epic.Path
	}
	for _, child := range epic.ChildIDs {
		refs = append(refs, map[string]string{"type": "child", "id": child})
	}
	return refs
}

func epicTargetType(epic epicsource.Source) string {
	switch epic.Kind {
	case "beads":
		return "beads-epic"
	case "markdown":
		return "path"
	default:
		return "advisory"
	}
}

func findingIDs(records []findings.Record) []string {
	ids := make([]string, 0, len(records))
	for _, record := range records {
		ids = append(ids, record.ID)
	}
	return ids
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

// mutationContextFor loads the declared mutation reports. An unreadable or unrecognised report is
// an error that stops the review, never a skipped file: a mutation gate that quietly drops a
// report is a gate that passes because it looked at less.
func mutationContextFor(root string, paths, views []string) (reviewers.MutationContext, error) {
	return reviewers.LoadMutationContext(root, paths, views, "epic-ready", false)
}

// joinSections joins the non-empty sections that follow the verdict line.
func joinSections(sections ...string) string {
	var kept []string
	for _, s := range sections {
		if s != "" {
			kept = append(kept, s)
		}
	}
	return strings.Join(kept, "\n\n")
}
