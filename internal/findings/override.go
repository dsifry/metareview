package findings

import (
	"fmt"
	"sort"
	"strings"
)

// Override statuses. A finding is either open, fixed, or has left the normal
// workflow: override-pending records that an out-of-workflow escalation happened
// and still blocks; overridden records that an authority outside the workflow
// acknowledged it and stops blocking.
const (
	StatusOverridePending = "override-pending"
	StatusOverridden      = "overridden"
)

// minOverrideReason is the shortest reason worth recording. An override that
// cannot be explained in a sentence is not an override, it is a shrug.
const minOverrideReason = 12

// Storage seam. The override commands read and write findings through these so
// their failure paths are testable without depending on filesystem permissions
// (which do not fail for a root test runner).
var (
	loadRecords = readJSONL
	saveRecords = writeJSONL
)

// OverrideRequest is filed by whoever stepped outside the workflow — typically
// the orchestrating agent, which may request but never grant.
//
// By is audit metadata: it records who claims to have acted, and nothing here
// authenticates it. The enforceable half of the boundary is that the actor who
// requested an exception cannot also acknowledge it (see GrantOverride).
type OverrideRequest struct {
	By         string
	Reason     string
	Escalation string
	Now        string
	// Subject is the row to add when neither the ledger nor a committed review log knows the ID: an abandoned FSM run's
	// closure (#179, AbandonedRunRecord). Nil for a finding.
	Subject *Record
}

// OverrideGrant is the acknowledgement from outside the workflow.
type OverrideGrant struct {
	By     string
	Reason string
	Now    string
	// Subject is as OverrideRequest's.
	Subject *Record
}

// Blocks reports whether a status still holds a gate closed. A pending override
// blocks by design: the workflow was stepped outside of and nobody has
// acknowledged it yet.
func Blocks(status string) bool {
	return status == "open" || status == StatusOverridePending
}

// RequestOverride marks a finding as a recorded, unacknowledged process exception.
func RequestOverride(root, findingID string, request OverrideRequest) error {
	if strings.TrimSpace(request.By) == "" {
		return fmt.Errorf("override request needs an actor (--by)")
	}
	if len(strings.TrimSpace(request.Reason)) < minOverrideReason {
		return fmt.Errorf("override request needs a reason of at least %d characters", minOverrideReason)
	}
	now := strings.TrimSpace(request.Now)
	if now == "" {
		return fmt.Errorf("override request needs a timestamp")
	}
	return mutateFinding(root, findingID, now, request.Subject, func(record *Record) error {
		// A FIXED finding enters the two-phase flow only when the request references the
		// escalation whose hard stop it asks to lift (request.Escalation — issue #147):
		// the run-level stop can outlive the finding-level fix, and the recorded request
		// is what makes the later grant two-phase (requester ≠ grantor).
		fixedWithEscalation := (record.Status == "fixed" || supersededFreshness(*record)) && strings.TrimSpace(request.Escalation) != ""
		reclose := staleClosure(*record, request.Subject)
		if record.Status == StatusOverridePending && !reclose {
			return fmt.Errorf("finding %s is %s, not open: %s requested its override at %s, and a pending request "+
				"cannot be re-filed under any name. Next: %s", findingID, record.Status, singleLine(record.OverrideRequestedBy),
				singleLine(record.OverrideRequestedAt), pendingWayOut(*record))
		}
		if record.Status != "open" && !fixedWithEscalation && !reclose {
			return fmt.Errorf("finding %s is %s, not open", findingID, record.Status)
		}
		if reclose || IsRunClosure(*record) && request.Subject != nil {
			record.RunUpdated = request.Subject.RunUpdated
			record.OverrideGrantedBy, record.OverrideGrantedAt, record.OverrideGrantReason = "", "", ""
		}
		record.Status = StatusOverridePending
		record.OverrideRequestedBy = strings.TrimSpace(request.By)
		record.OverrideRequestReason = strings.TrimSpace(request.Reason)
		record.OverrideRequestedAt = now
		record.OverrideEscalation = strings.TrimSpace(request.Escalation)
		record.UpdatedAt = now
		return nil
	})
}

// GrantOverride acknowledges the exception. It accepts an open finding directly
// (a human overriding without a prior agent escalation), a pending request
// filed by someone else, or a FIXED finding whose run-level escalation persists —
// lifting that escalation is a human decision the grant records (issue #147: the
// run's hard stop outlives the finding-level fix). It refuses a grant from the
// actor that requested it: requesting and acknowledging are separate roles by
// design.
//
// By is audit metadata, not authentication — a local CLI has no authority to
// verify an identity — so this enforces the boundary against the accidental
// case, not against an actor that deliberately misreports itself.
func GrantOverride(root, findingID string, grant OverrideGrant) error {
	_, err := GrantOverrideDetail(root, findingID, grant)
	return err
}

// GrantDetail is what a successful grant reports about the row it granted.
type GrantDetail struct {
	// Unrequested: no request is on record for the granted row — none was filed, or a stale run closure's old request
	// was dropped (staleClosure). The §9.7 trajectory monitor (learning.selfServed) flags exactly such a grant as
	// self-served, so the CLI says so when it is made.
	Unrequested bool
}

// GrantOverrideDetail is GrantOverride, reporting on the very row it granted.
func GrantOverrideDetail(root, findingID string, grant OverrideGrant) (GrantDetail, error) {
	var detail GrantDetail
	if strings.TrimSpace(grant.By) == "" {
		return detail, fmt.Errorf("override grant needs an actor (--by)")
	}
	if len(strings.TrimSpace(grant.Reason)) < minOverrideReason {
		return detail, fmt.Errorf("override grant needs a reason of at least %d characters", minOverrideReason)
	}
	by := strings.TrimSpace(grant.By)
	now := strings.TrimSpace(grant.Now)
	if now == "" {
		return detail, fmt.Errorf("override grant needs a timestamp")
	}
	err := mutateFinding(root, findingID, now, grant.Subject, func(record *Record) error {
		// A FIXED finding enters the two-phase flow only when a REQUEST referencing the
		// escalation was already filed (record.OverrideEscalation — issue #147): the
		// run-level stop can outlive the finding-level fix, and lifting it is the human
		// decision the grant records — with requester ≠ grantor enforced below.
		fixedWithEscalation := (record.Status == "fixed" || supersededFreshness(*record)) && strings.TrimSpace(record.OverrideEscalation) != ""
		reclose := staleClosure(*record, grant.Subject)
		if record.Status != "open" && !fixedWithEscalation && record.Status != StatusOverridePending && !reclose {
			return fmt.Errorf("finding %s is %s and cannot be overridden", findingID, record.Status)
		}
		if reclose {
			// The run moved on since its last closure: this grant is a new decision, not a second acknowledgement.
			record.OverrideRequestedBy, record.OverrideRequestedAt, record.OverrideRequestReason = "", "", ""
		}
		if strings.EqualFold(by, record.OverrideRequestedBy) {
			next := "Next: " + grantByAnother(*record)
			if strings.TrimSpace(record.OverrideEscalation) != "" {
				// A closed row that kept its lift request (#147) takes the lift afresh (fixedWithEscalation).
				// Conditional, so the agent refused on a request it filed itself is never told it may grant.
				next += " If an agent filed this request under your name, it can re-file the lift under its own --by (a " +
					"fixed finding or a superseded mutation-freshness row takes it afresh), and you can then grant it."
			}
			if record.Status == StatusOverridePending {
				next = "A pending request cannot be re-filed under any name. Next: " + pendingWayOut(*record)
			}
			return fmt.Errorf("%s requested the override of %s and cannot also grant it: requester and granter are separate "+
				"roles, and a grant by its requester is a self-served override (§9.7 of %s). The acknowledgement comes from "+
				"outside the workflow. %s", singleLine(by), findingID, overrideSpec, next)
		}
		if IsRunClosure(*record) && grant.Subject != nil {
			record.RunUpdated = grant.Subject.RunUpdated // the grant closes the run as it stands now
		}
		record.Status = StatusOverridden
		record.OverrideGrantedBy = by
		record.OverrideGrantReason = strings.TrimSpace(grant.Reason)
		record.OverrideGrantedAt = now
		record.UpdatedAt = now
		detail.Unrequested = record.OverrideRequestedBy == ""
		return nil
	})
	return detail, err
}

// overrideSpec is the spec whose §9.7 trajectory monitor flags a self-served override (internal/learning/trajectory.go).
const overrideSpec = "docs/specs/2026-08-31-pins-and-bug-class.md"

// pendingWayOut names the exits from a pending request, for the refusals that meet one: the request cannot be
// re-filed (RequestOverride) and its requester cannot grant it (GrantOverride), so an agent that filed it under a
// human's name, or a human who filed it themselves, would otherwise be left at a dead end. The rule is unchanged; the
// message only says what it allows: a grant by someone else, or the row's own way of closing, which differs by kind.
// Each case mirrors the code that owns it, and must change with it:
//   - a run closure: it stays pending, and a fresh request is taken once its run moves on (staleClosure);
//   - a fixed finding re-requested to lift its run's hard stop (#147): only a grant lifts the stop, and a fresh run at a
//     commit later than its recorded head closes the row as fixed again when its run's chain escalated (resetFinding,
//     runchain.escalatedResetRunIDs), else a --previous-run chain naming its run does; the old request stays on the
//     row, and the lift can be re-filed — an imported row only by that chain;
//   - a row imported from a committed log (#188): only a --previous-run chain naming its run (Reconcile), which needs
//     that run in this clone's run records and not escalated (runchain.Resolve, ChainTo);
//   - a mutation-freshness row: superseded by fresh evidence (supersedesFreshness);
//   - pr-ready's summary row: superseded by a run that no longer raises it (supersedesUnreproducedSummary);
//   - any other finding: fixed by a --previous-run chain or, once its run escalated and runchain.Resolve refuses that
//     chain, by a fresh run at a new head (the escalation reset, resetFinding).
//
// An escalated run's log still blocks after its rows close, until every blocker it lists carries a granted override
// whose request names that run (reviewstate.EscalationLiftedByOverrides). A fixed finding or a superseded
// mutation-freshness row takes that request afresh (RequestOverride's fixedWithEscalation); no other closed row does.
// --escalation itself is free text, so a request carrying one keeps its row's own way out.
func pendingWayOut(record Record) string {
	out := grantByAnother(record) + " "
	switch {
	case IsRunClosure(record):
		return out + "The row stays pending; once the run moves on (an event other than an `fsm record` note), a fresh request is taken."
	case record.FixedInRunID != "":
		out += "The finding is already fixed: this request asks to lift the hard stop named by " +
			singleLine(record.OverrideEscalation) + " (only if that text is the run's ID), and only a grant does that. "
		if strings.HasPrefix(record.Fingerprint, ImportedFingerprintPrefix) {
			return out + "Only a --previous-run chain naming " + record.RunID + " closes this request as fixed again, where " +
				"this clone holds that run and it did not escalate; then the lift can be re-filed under the right name."
		}
		return out + "A fresh gate run at a commit later than the one that fixed it closes the row as fixed again if " +
			record.RunID + " or a later attempt in its chain escalated (the escalation reset); otherwise a --previous-run " +
			"chain naming " + record.RunID + " does. The old request stays on record (grantable by anyone but its " +
			"requester), and the lift can then be re-filed under the right name."
	case strings.HasPrefix(record.Fingerprint, ImportedFingerprintPrefix):
		out += "Or fix it and re-run its gate with --previous-run naming " + record.RunID + ", which works only where this " +
			"clone holds that run and it did not escalate: a fresh run never closes a row imported from a committed review log."
	case IsFreshnessFingerprint(record.Fingerprint):
		out += "Or re-run its gate with fresh mutation evidence (--mutation-report): a run that no longer raises it supersedes it."
	case strings.HasPrefix(record.Fingerprint, UnresolvedReviewBlockersPrefix):
		out += "Or clear the blockers it summarises: a pr-ready run that no longer raises it supersedes it " +
			"(a superseded summary row takes none of the escalation requests below)."
	default:
		out += "Or fix the finding and re-run its gate with --previous-run <run-id>: a run that no longer raises it closes " +
			"it as fixed. If that run ESCALATED, --previous-run is refused: commit the fix and run the gate fresh at a new " +
			"commit (a new head), which closes it as fixed."
	}
	if escalation := singleLine(record.OverrideEscalation); escalation != "" {
		out += " This request names the escalation " + escalation + "; it lifts a run's hard stop only if that text is the run's ID."
	}
	return out + " An ESCALATED run keeps blocking until every blocker its log lists carries a granted override requested " +
		"with --escalation <that run's ID>; a fixed finding or a superseded mutation-freshness row takes that request " +
		"afresh, filed by the agent under its own --by."
}

// grantByAnother names who may grant a requested override. It deliberately carries no ready-to-paste grant command:
// the agent driving the run reads these refusals too, and --by cannot tell it from a human.
func grantByAnother(record Record) string {
	return fmt.Sprintf("hand it to someone other than %s, who grants it under their own name: a human, or an authority "+
		"explicitly designated as one (metareview override --help). The agent driving the run never grants it, under any name.",
		singleLine(record.OverrideRequestedBy))
}

// ListOverrides returns every requested or granted override, newest first.
func ListOverrides(root string) ([]Record, error) {
	records, err := loadRecords(findingsPath(root))
	if err != nil {
		return nil, err
	}
	out := make([]Record, 0)
	for _, record := range records {
		if record.Status == StatusOverridePending || record.Status == StatusOverridden {
			out = append(out, record)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].UpdatedAt > out[j].UpdatedAt })
	return out, nil
}

// PendingOverrides returns the exceptions nobody has acknowledged yet. CI should
// refuse to pass while this is non-empty.
func PendingOverrides(root string) ([]Record, error) {
	all, err := ListOverrides(root)
	if err != nil {
		return nil, err
	}
	pending := make([]Record, 0, len(all))
	for _, record := range all {
		if record.Status == StatusOverridePending {
			pending = append(pending, record)
		}
	}
	return pending, nil
}

// mutateFinding applies an override transition to one ledger row. The blockers of the committed review logs that list the
// finding and are missing from the ledger — the finding itself, when it exists only in those logs — are imported first
// (#188), so the escalation path reaches every blocker the gates read and no grant retires a blocker nobody saw; nothing
// is written unless the transition applies. An ID nothing knows takes subject, when it names that ID.
func mutateFinding(root, findingID, now string, subject *Record, apply func(*Record) error) error {
	path := findingsPath(root)
	records, err := loadRecords(path)
	if err != nil {
		return err
	}
	index := -1
	for i, record := range records {
		if record.ID == findingID {
			index = i
			break
		}
	}
	known := make(map[string]bool, len(records))
	for _, record := range records {
		known[record.ID] = true
	}
	imported, err := committedFindings(root, findingID, now, known)
	if err != nil {
		return err
	}
	if index < 0 && (len(imported) == 0 || imported[0].ID != findingID) {
		if subject == nil || subject.ID != findingID {
			return fmt.Errorf("finding %s not found", findingID)
		}
		imported = []Record{*subject}
	}
	if index < 0 {
		index = len(records)
	}
	records = append(records, imported...)
	if err := apply(&records[index]); err != nil {
		return err
	}
	if err := saveRecords(path, records); err != nil {
		return err
	}
	return RenderIndexWithRecords(root, records)
}

// supersededFreshness: a freshness row that fresh evidence replaced. Like a fixed row, it takes an
// override only with an escalation, so a stale-only escalation (spec §6.8) can still be lifted.
func supersededFreshness(record Record) bool {
	return record.Status == StatusSuperseded && IsFreshnessFingerprint(record.Fingerprint)
}

// overrideLines renders the process-exception section of the findings index.
func overrideLines(records []Record) []string {
	var lines []string
	for _, record := range records {
		// Free-text fields are flattened to the canonical single physical line every emitted
		// index entry uses: the committed index is re-read line-by-line by carryOverLines, so
		// an embedded newline in a title or reason would make one entry span lines and only
		// its first line carry back (see the findings.go blocker-bullet comment).
		title, reqReason := singleLine(record.Title), singleLine(record.OverrideRequestReason)
		reqBy, grantedBy := singleLine(record.OverrideRequestedBy), singleLine(record.OverrideGrantedBy)
		reqAt, grantedAt := singleLine(record.OverrideRequestedAt), singleLine(record.OverrideGrantedAt)
		switch record.Status {
		case StatusOverridePending:
			lines = append(lines, withEscalation(fmt.Sprintf("- %s [pending] %s — requested by %s at %s: %s",
				record.ID, title, reqBy, reqAt, reqReason), record))
		case StatusSuperseded:
			if record.OverrideRequestedBy != "" {
				lines = append(lines, withEscalation(fmt.Sprintf("- %s [superseded] %s — requested by %s at %s: %s",
					record.ID, title, reqBy, reqAt, reqReason), record))
			}
		case StatusOverridden:
			detail := fmt.Sprintf("- %s [granted] %s — granted by %s at %s: %s",
				record.ID, title, grantedBy, grantedAt, singleLine(record.OverrideGrantReason))
			if record.OverrideRequestedBy != "" {
				detail += fmt.Sprintf(" (requested by %s at %s: %s)",
					reqBy, reqAt, reqReason)
			}
			lines = append(lines, withEscalation(detail, record))
		}
	}
	return lines
}

// withEscalation appends the escalation context when the record carries one, so
// the index shows why the workflow was stepped outside of and not just that it was. The
// escalation is free text (a CLI --escalation value) and is flattened to the canonical
// single physical line every emitted entry uses — see the findings.go blocker-bullet comment.
func withEscalation(detail string, record Record) string {
	if record.OverrideEscalation == "" {
		return detail
	}
	return detail + fmt.Sprintf(" [escalation: %s]", singleLine(record.OverrideEscalation))
}

// AbandonedRunFingerprintPrefix marks the ledger row that closes an abandoned FSM run (#179).
const AbandonedRunFingerprintPrefix = "fsm:abandoned-run:"

// AbandonedRunRecord is the ledger row through which an abandoned FSM run is closed (#179): the run's ID, taken through
// the ordinary override flow — a request does not close it, the requester cannot grant it, a grant needs a reason — and
// rendered under Process Overrides. It is bookkeeping, not a finding: advisory, so no review gate counts it, while the
// run itself keeps blocking `status` until the grant. Branch and head are the run's own (its init), so the row is
// scoped with the run. updated is the run's last event: a grant closes the run only while it is still there.
func AbandonedRunRecord(runID, description, branch, head, updated, now string) Record {
	return Record{
		SchemaVersion:  1,
		ID:             runID,
		RunID:          runID,
		Scope:          "fsm-run",
		Reviewer:       "fsm",
		Severity:       "low",
		Classification: "advisory",
		Status:         "open",
		Title:          "Abandoned FSM run " + description,
		Fingerprint:    AbandonedRunFingerprintPrefix + runID,
		Target:         map[string]string{"type": "fsm-run", "id": runID},
		CreatedAt:      now,
		UpdatedAt:      now,
		GitHead:        head,
		Branch:         branch,
		RunUpdated:     updated,
	}
}

// IsRunClosure reports whether a ledger row is an abandoned FSM run's closure row.
func IsRunClosure(record Record) bool {
	return strings.HasPrefix(record.Fingerprint, AbandonedRunFingerprintPrefix) && record.ID == strings.TrimPrefix(record.Fingerprint, AbandonedRunFingerprintPrefix)
}

// staleClosure reports whether record is a run closure (#179), granted or requested, whose run has moved on since —
// resumed, and left again — so it may be requested or granted afresh: the old grant no longer closes the run (without
// this the row could never be reopened), and an old request no longer describes it, so a grant is taken as a fresh,
// direct decision on the run as it now stands rather than as the acknowledgement of a request about another state.
func staleClosure(record Record, subject *Record) bool {
	return IsRunClosure(record) && (record.Status == StatusOverridden || record.Status == StatusOverridePending) &&
		subject != nil && subject.ID == record.ID && subject.RunUpdated != record.RunUpdated
}
