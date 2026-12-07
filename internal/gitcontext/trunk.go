package gitcontext

import (
	"errors"
	"fmt"
	"os"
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
// must be an existing local branch: anything else is ErrTrunk, and a git failure while checking aborts.
func Trunk(root string) (string, error) {
	name, source, err := configuredTrunk(root)
	if err != nil || name == "" {
		return "", err
	}
	if validateRef(name) != nil {
		return "", fmt.Errorf("%s is %q, which is not a branch name: %w", source, name, ErrTrunk)
	}
	_, err = git(root, "show-ref", "--verify", "--quiet", "refs/heads/"+name)
	var exit *gitExitError
	if errors.As(err, &exit) && exit.code == 1 {
		return "", fmt.Errorf("%s names %s, but there is no local branch refs/heads/%s; create or fetch it, or fix or unset the setting: %w",
			source, name, name, ErrTrunk)
	}
	if err != nil {
		return "", fmt.Errorf("checking %s's branch %s: %w", source, name, err)
	}
	return name, nil
}

// TrunkLabel names the branches the fork point is looked for on, for error text: "main or master", with a configured
// trunk named first. It reads the setting without checking the branch, and an unreadable setting reads as unset —
// the error that matters has already come from resolution.
func TrunkLabel(root string) string {
	name, source, err := configuredTrunk(root)
	if err != nil || name == "" {
		return "main or master"
	}
	if source != TrunkEnv {
		source = TrunkConfigKey
	}
	return name + " (" + source + "), main or master"
}

// baseCandidate is one branch the default base is measured from.
type baseCandidate struct {
	name string // the branch name, as `rev-parse --abbrev-ref HEAD` spells it when standing on it
	rev  string // what merge-base is given
	// exact marks the configured trunk, which is always named by its full ref: a tag or a remote-tracking ref
	// sharing its name must not stand in for it. main and master keep the short names they have always used.
	exact bool
}

// isCurrent reports whether branch (the abbrev-ref of HEAD) is this candidate. With a tag of the same name git spells
// the branch heads/<name>; that is recognised for the configured trunk.
func (c baseCandidate) isCurrent(branch string) bool {
	return branch == c.name || (c.exact && branch == "heads/"+c.name)
}

// baseCandidates is the ordered list the default base tries: the configured trunk, if any, then main and master.
func baseCandidates(trunk string) []baseCandidate {
	var out []baseCandidate
	if trunk != "" {
		out = append(out, baseCandidate{name: trunk, rev: "refs/heads/" + trunk, exact: true})
	}
	for _, name := range []string{"main", "master"} {
		if name != trunk {
			out = append(out, baseCandidate{name: name, rev: name})
		}
	}
	return out
}
