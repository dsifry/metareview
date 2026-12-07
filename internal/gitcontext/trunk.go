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
	names := []string{name + " (" + source + ")"}
	for _, branch := range []string{"main", "master"} {
		if branch != name {
			names = append(names, branch)
		}
	}
	return strings.Join(names[:len(names)-1], ", ") + " or " + names[len(names)-1]
}

// trunkForHead is the configured trunk to measure HEAD from, or "" when there is none — or when HEAD stands on the
// trunk itself, main or master. A trunk measures the branches cut from it, not the trunks: on the trunk, resolution
// stays exactly what it is unconfigured (its own fork point from main, so blockers raised on its history stay in
// scope), and on main or master it keeps their HEAD~1 empty-range guard. Which branch HEAD is on is read by its full
// ref: a tag can make `rev-parse --abbrev-ref` spell a branch heads/<name> or refs/heads/<name>, and a misread
// there is an empty range — a bypassed gate. Detached, HEAD is on no branch and the trunk applies.
func trunkForHead(root string) (string, error) {
	trunk, err := Trunk(root)
	if err != nil || trunk == "" {
		return "", err
	}
	current, err := git(root, "symbolic-ref", "-q", "HEAD")
	var exit *gitExitError
	if errors.As(err, &exit) && exit.code == 1 { // detached
		return trunk, nil
	}
	if err != nil {
		return "", fmt.Errorf("reading the branch HEAD is on, to measure it from the trunk %s: %w", trunk, err)
	}
	for _, branch := range []string{trunk, "main", "master"} {
		if current == "refs/heads/"+branch {
			return "", nil
		}
	}
	return trunk, nil
}

// trunkForkPoint is merge-base(HEAD, refs/heads/<trunk>) — by its full ref, so a tag or remote-tracking ref sharing the
// trunk's name never stands in for it — and false when they share no history (git's exit 1), in which case the
// trunk does not apply and main and master are tried. Any other failure (a stall, an unreadable commit) aborts.
func trunkForkPoint(root, trunk string) (string, bool, error) {
	base, err := git(root, "merge-base", "HEAD", "refs/heads/"+trunk)
	var exit *gitExitError
	if errors.As(err, &exit) && exit.code == 1 {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("merge-base with the trunk %s: %w", trunk, err)
	}
	return base, base != "", nil
}
