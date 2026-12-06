// Package rollback puts back the files a gate run touched when the run fails (#152). The four gates
// (task-done, pr-ready, epic-ready, post-merge learning) each kept their own copy of this, restoring with
// a truncating os.WriteFile at mode 0644 and removing every path the run had created.
package rollback

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// snapshot is one path's state before the run wrote it. For a symlinked path, link is the link's own text
// and target the file it resolves to: the restore puts the target's content back and the link itself.
type snapshot struct {
	existed  bool
	unknown  bool   // Take could not read the path: Restore leaves it alone
	dangling bool   // a symlink to nothing: os.Stat calls it absent, but removing it would lose the link
	dest     string // for a dangling link, where a file written through it would land ("" when unnameable)
	isDir    bool
	content  []byte
	mode     os.FileMode
	target   string
	link     string
}

// Set is the pre-run state of a gate run's output paths.
type Set struct {
	files map[string]snapshot
}

// Take records each path's state before the run writes it. A path whose state cannot be read (a permission or
// I/O error, not its absence) is recorded as unknown and left alone by Restore: removing it would delete a file
// that may well have existed — the gates' old copies did exactly that.
func Take(paths ...string) *Set {
	s := &Set{files: map[string]snapshot{}}
	for _, path := range paths {
		s.files[path] = take(path)
	}
	return s
}

func take(path string) snapshot {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		if link, err := os.Readlink(path); err == nil {
			return snapshot{dangling: true, link: link, dest: danglingDest(path)}
		}
		return snapshot{}
	}
	if err != nil {
		return snapshot{unknown: true}
	}
	if info.IsDir() {
		return snapshot{existed: true, isDir: true}
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return snapshot{unknown: true}
	}
	snap := snapshot{existed: true, content: content, mode: info.Mode().Perm(), target: path}
	if link, err := os.Readlink(path); err == nil {
		if target, err := evalSymlinks(path); err == nil {
			snap.target, snap.link = target, link
		}
	}
	return snap
}

// GateOutputs is the rollback set of a review gate (task-done, pr-ready, epic-ready): its context pack and
// review log, the run and findings ledgers, and the FINDINGS.md render. All five are removed if the run created
// them — the render included, although a concurrent render may have replaced it in that window: a removed render
// is re-derived from its writer's ledger at that writer's next render, while one left behind would outlive the
// restored ledger, and its lines, unknown to every ledger, would be carried forward by every later render.
func GateOutputs(contextPack, reviewLog, runs, ledger, findingsIndex string) *Set {
	return Take(contextPack, reviewLog, runs, ledger, findingsIndex)
}

// Restore puts every path back as Take found it. A file that existed is replaced write-temp-then-rename
// with its own mode, never truncated in place, so a crash mid-restore leaves the old or the new content,
// never half of either. A symlinked path the run wrote through gets its target's content back; one the run
// replaced with a regular file (the gates' write-temp-then-rename writers do) gets the link back. Where the
// directory refuses the temp file (read-only, full), the old in-place write is the fallback, so a restore the
// truncating writer could make still happens. A path the run created is removed; a dangling symlink is not one
// (only a file the run created through it is); one whose state Take could not read is left alone. Restore is best
// effort: it runs on a path that is already failing, and each path is restored independently.
func (s *Set) Restore() {
	for path, snap := range s.files {
		switch {
		case snap.unknown:
		case snap.isDir:
			_ = os.MkdirAll(path, 0o755)
		case snap.link != "" && !stillLinked(path, snap.link):
			// The run replaced the link with a file of its own: put the link back, and leave its target —
			// which the run never wrote, and another writer may have — alone.
			_ = relink(path, snap.link)
		case snap.dangling:
			// Still the link, which pointed at nothing: a file the run created through it is removed, and the
			// link kept. Removing the path, as for one the run created, would unlink the link itself. Only a
			// regular file at the destination pinned at Take goes: a chain retargeted since (another process
			// relinking an intermediate link) may now reach a file that predates the run.
			if target, err := evalSymlinks(path); err == nil && snap.dest != "" && target == snap.dest && isRegular(target) {
				_ = os.Remove(target)
			}
		case snap.existed:
			_ = os.MkdirAll(filepath.Dir(snap.target), 0o755)
			if replace(snap.target, snap.content, snap.mode) != nil {
				_ = writeInPlace(snap.target, snap.content, snap.mode)
			}
		default:
			_ = os.Remove(path)
		}
	}
}

// Seams over the fallible calls in replace, so each error branch — unreachable on a healthy filesystem —
// is exercised by fault injection.
var (
	createTemp   = os.CreateTemp
	writeTemp    = func(f *os.File, b []byte) (int, error) { return f.Write(b) }
	syncTemp     = func(f *os.File) error { return f.Sync() }
	closeTemp    = func(f *os.File) error { return f.Close() }
	chmod        = os.Chmod
	rename       = os.Rename
	writeInPlace = os.WriteFile
	evalSymlinks = filepath.EvalSymlinks
	symlink      = os.Symlink
	mkdirTemp    = os.MkdirTemp
)

// maxLinkHops bounds the chain danglingDest follows (Linux's own limit is 40); a var so a test can reach it.
var maxLinkHops = 40

// danglingDest is where a file written through the dangling link at path would land: the link chain followed,
// each hop's directory resolved, to its first missing name. "" when it cannot be named — a missing directory on
// the way (nothing can be written through it), a path that is not a link, or a chain past maxLinkHops.
func danglingDest(path string) string {
	p := path
	for range maxLinkHops {
		dir, err := evalSymlinks(filepath.Dir(p))
		if err != nil {
			return ""
		}
		p = filepath.Join(dir, filepath.Base(p))
		link, err := os.Readlink(p)
		if errors.Is(err, fs.ErrNotExist) {
			return p
		}
		if err != nil {
			return ""
		}
		if !filepath.IsAbs(link) {
			link = filepath.Join(dir, link)
		}
		p = link
	}
	return ""
}

func isRegular(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular()
}

// stillLinked reports whether path is still the symlink to link.
func stillLinked(path, link string) bool {
	current, err := os.Readlink(path)
	return err == nil && current == link
}

// relink makes path the symlink to link again: a temp link beside it, renamed over it. The temp link is made in
// a staging directory created exclusively for this call, so it never removes a file of the same name, and two
// restores never share one; the staging directory is removed on every path.
func relink(path, link string) error {
	stage, err := mkdirTemp(filepath.Dir(path), "."+filepath.Base(path)+".link-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(stage) }()
	tmp := filepath.Join(stage, "link")
	if err := symlink(link, tmp); err != nil {
		return err
	}
	return rename(tmp, path)
}

// replace writes content to a uniquely named temp file beside path (one filesystem, so the rename is
// atomic), syncs it, gives it mode, and renames it over path. The temp file is removed on every path that
// does not rename it.
func replace(path string, content []byte, mode os.FileMode) error {
	tmp, err := createTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	fail := func(err error) error {
		_ = tmp.Close()
		_ = os.Remove(name)
		return err
	}
	if _, err := writeTemp(tmp, content); err != nil {
		return fail(err)
	}
	if err := syncTemp(tmp); err != nil {
		return fail(err)
	}
	if err := closeTemp(tmp); err != nil {
		return fail(err)
	}
	if err := chmod(name, mode); err != nil {
		return fail(err)
	}
	if err := rename(name, path); err != nil {
		return fail(err)
	}
	return nil
}
