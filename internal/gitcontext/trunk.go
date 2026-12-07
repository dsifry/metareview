package gitcontext

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// TrunkConfigKey is the git config key naming the branch a repository's work forks from, when that is not main or
// master: `git config metareview.trunk sprint1/integration`. Git config carries it so every command sees the same
// trunk, the git hooks and the Stop gate included, which have no command line to pass it on.
const TrunkConfigKey = "metareview.trunk"

// TrunkEnv overrides TrunkConfigKey for one process tree. An empty value is no override.
const TrunkEnv = "METAREVIEW_TRUNK"

// ErrTrunk marks a configured trunk that cannot be used: not a branch name, or no local branch of that name. It is
// an error rather than a fallback to main, because the fork point measured from the wrong trunk scopes the branch
// wrong — too wide a range blocks on commits the branch never made, and `--base last-reviewed` finds no review that
// reaches back that far.
var ErrTrunk = errors.New("unusable trunk")

// configuredTrunk reads the trunk setting without checking that the branch exists: the name ("" when unset) and
// where it came from. A config read that fails (a stall, an unreadable config) is an error, never "unset".
func configuredTrunk(root string) (name, source string, err error) {
	if env := strings.TrimSpace(os.Getenv(TrunkEnv)); env != "" {
		return env, TrunkEnv, nil
	}
	source = "git config " + TrunkConfigKey
	name, err = git(root, "config", "--get", TrunkConfigKey)
	var exit *gitExitError
	if errors.As(err, &exit) && exit.code == 1 { // git's "no": the key is not set
		return "", source, nil
	}
	if err != nil {
		return "", source, fmt.Errorf("reading %s: %w", source, err)
	}
	return strings.TrimSpace(name), source, nil
}

// Trunk returns the configured trunk — TrunkEnv, else TrunkConfigKey — or "" when neither is set. A name that is set
// must name an existing local branch, spelled exactly: anything else is ErrTrunk, and a git failure while checking
// aborts. The check lists refs rather than resolving one: on a case-insensitive filesystem a loose ref resolves under
// any spelling, so a mis-cased name would pass while the ref is loose and break every later `refs/heads/<name>`
// lookup once it is packed — the answer would change with a gc.
func Trunk(root string) (string, error) {
	name, _, err := trunkTip(root)
	return name, err
}

// trunkTip is Trunk with the commit the listed branch points at. The fork point is measured from that commit, not
// the name: on a case-insensitive filesystem `refs/heads/<name>` can resolve to a loose sibling spelled in another
// case before the packed branch that was listed.
func trunkTip(root string) (name, tip string, err error) {
	name, source, err := configuredTrunk(root)
	if err != nil || name == "" {
		return "", "", err
	}
	// No pattern check on the name: any branch git can create counts (release+1 included), and the exact listing below
	// is what proves one exists. The name only ever reaches git after refs/heads/, so it is never read as an option.
	refs, err := git(root, "for-each-ref", "--format=%(refname) %(objectname)", "refs/heads/"+name)
	if err != nil {
		return "", "", fmt.Errorf("checking %s's branch %s: %w", source, name, err)
	}
	for _, line := range strings.Split(refs, "\n") {
		if ref, sha, _ := strings.Cut(line, " "); ref == "refs/heads/"+name {
			return name, sha, nil
		}
	}
	return "", "", fmt.Errorf("%s names %s, but there is no local branch refs/heads/%s; create or fetch it, or fix or unset the setting: %w",
		source, name, name, ErrTrunk)
}

// trunkFor is the configured trunk HEAD may be measured from (trunkForHead), or "" when there is none — unset, or HEAD
// on the trunk itself, main or master, or HEAD unborn.
func trunkFor(root string) (string, error) {
	head, err := git(root, "rev-parse", "HEAD")
	if errors.Is(err, ErrTimeout) {
		return "", err // a stall aborts; any other failure is an unborn HEAD
	}
	trunk, _, err := trunkForHead(root, head)
	return trunk, err
}

// TrunkLabel names the branches HEAD's fork point is looked for on, for error text: "main or master", with the
// configured trunk named first when it applies to HEAD (trunkFor). A trunk that cannot be used is still named — that
// is the setting to fix.
func TrunkLabel(root string) string {
	name, source, err := configuredTrunk(root)
	if err != nil || name == "" {
		return "main or master"
	}
	if applies, err := trunkFor(root); err == nil && applies == "" {
		return "main or master"
	}
	if source != TrunkEnv {
		source = TrunkConfigKey
	}
	names := []string{name + " (" + source + ")"}
	for _, branch := range []string{"main", "master"} {
		if branch != name {
			names = append(names, branch)
		}
	}
	return strings.Join(names[:len(names)-1], ", ") + " or " + names[len(names)-1]
}

// trunkForHead is the configured trunk to measure HEAD from, or "" when there is none: unset, HEAD unborn (head ""),
// or HEAD on the trunk itself, main or master. A trunk measures the branches cut from it, not the trunks: there,
// resolution stays exactly what it is unconfigured (the trunk keeps its own fork point from main; main keeps its
// HEAD~1 guard). Which branch HEAD is on is read by its full ref — `rev-parse --abbrev-ref` can be made to print
// heads/<name> or refs/heads/<name> by tags, and a misread there is an empty range — through an in-progress rebase
// (HEAD is detached then, but the branch being rebased is still the one in hand), and without regard to case: on a
// case-insensitive filesystem `git checkout Trunk` stands on trunk, and a false match only means "as unset".
//
// The setting is checked (Trunk) only where it would apply: a stale trunk — its branch deleted at the end of a sprint
// — is an error on the branches it would measure, not on main, master or an unborn HEAD, which it never affects.
func trunkForHead(root, head string) (trunk, tip string, err error) {
	name, _, err := configuredTrunk(root)
	if err != nil || name == "" || head == "" {
		return "", "", err
	}
	current, err := git(root, "symbolic-ref", "-q", "HEAD")
	var exit *gitExitError
	if errors.As(err, &exit) && exit.code == 1 { // detached — or mid-rebase
		current, err = rebasingBranch(root)
	}
	if err != nil {
		return "", "", fmt.Errorf("reading the branch HEAD is on, to measure it from the trunk %s: %w", name, err)
	}
	for _, branch := range []string{name, "main", "master"} {
		if strings.EqualFold(current, "refs/heads/"+branch) {
			return "", "", nil
		}
	}
	return trunkTip(root)
}

// rebasingBranch is the full ref of the branch an in-progress rebase is rewriting, or "" when none is: a plain
// detached HEAD, or a rebase begun detached (git writes "detached HEAD" to head-name then).
func rebasingBranch(root string) (string, error) {
	out, err := git(root, "rev-parse", "--git-path", "rebase-merge/head-name", "--git-path", "rebase-apply/head-name")
	if err != nil {
		return "", err
	}
	for _, p := range strings.Split(out, "\n") {
		if p = strings.TrimSpace(p); !filepath.IsAbs(p) { // relative to the worktree; "" reads the root, a directory
			p = filepath.Join(root, p)
		}
		if b, err := os.ReadFile(p); err == nil { // #nosec G304 -- a path git itself names inside its own directory
			if ref := strings.TrimSpace(string(b)); strings.HasPrefix(ref, "refs/heads/") {
				return ref, nil
			}
			return "", nil
		}
	}
	return "", nil
}

// trunkForkPoint is merge-base(HEAD, tip), tip being the commit the trunk's listed branch points at — never a name a
// tag, a remote-tracking ref or a case-variant sibling could stand in for — and false when they share no history
// (git's exit 1). In a shallow clone that
// "no" means the history is cut off, not unrelated, so it is an error, as it is for an explicit --base (baseref).
// Any other failure (a stall, an unreadable commit) aborts.
func trunkForkPoint(root, trunk, tip string) (string, bool, error) {
	base, err := git(root, "merge-base", "HEAD", tip)
	var exit *gitExitError
	if errors.As(err, &exit) && exit.code == 1 {
		shallow, err := git(root, "rev-parse", "--is-shallow-repository")
		if err != nil {
			return "", false, fmt.Errorf("checking for a shallow clone, to measure HEAD from the trunk %s: %w", trunk, err)
		}
		if shallow == "true" {
			return "", false, fmt.Errorf("the trunk %s has no merge base with HEAD in this shallow clone; fetch full history (e.g. actions/checkout fetch-depth: 0)", trunk)
		}
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("merge-base with the trunk %s: %w", trunk, err)
	}
	return base, base != "", nil
}
