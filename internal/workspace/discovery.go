package workspace

import (
	"path/filepath"
	"strings"
)

// Worktree is a Git-discovered checkout of a known project. Failed rows
// describe repository discovery failures and do not represent checkouts.
type Worktree struct {
	Project     string
	Path        string
	Branch      string
	Main        bool
	Unavailable bool
	Failed      bool

	snapshot *checkout
}

// Valid checks that the recorded path still points to the same checkout
// with the same branch or detached HEAD.
func (w Worktree) Valid() bool {
	if w.Unavailable || w.Failed || w.snapshot == nil {
		return false
	}
	current, err := inspectWorktree(w.Path)
	return err == nil && current != nil &&
		current.root == w.snapshot.root && current.admin == w.snapshot.admin &&
		current.common == w.snapshot.common && current.location == w.snapshot.location &&
		current.branch == w.snapshot.branch &&
		(current.branch != "" || current.head == w.snapshot.head)
}

func inspectWorktree(path string) (*checkout, error) {
	return attempt(func() *checkout {
		root := physical(path)
		c := discoverCheckout(root, false)
		if c == nil || c.root != root {
			return nil
		}
		return c
	})
}

// snapshotWorktree records filesystem identity around Git's inventory. The
// full Git checks in Valid run only when the picker needs to use a row.
func snapshotWorktree(record registration, common string, repository inode, main bool) *checkout {
	root := physical(record.path)
	markerPath := filepath.Join(root, ".git")
	marker := entry(markerPath)
	if marker == nil {
		return nil
	}
	admin := markerPath
	if marker.Mode().IsRegular() {
		content := safeRead(markerPath, marker, "Git worktree pointer", "failed")
		pointer, ok := strings.CutPrefix(strings.TrimRight(string(content), "\r\n"), "gitdir: ")
		if !ok || pointer == "" {
			return nil
		}
		admin = pointer
		if !filepath.IsAbs(admin) {
			admin = root + string(filepath.Separator) + admin
		}
	}
	admin = physical(admin)
	if (admin == common) != main {
		return nil
	}
	validateCheckoutPointers(root, admin, common)
	location := [3]inode{statIdentity(root), statIdentity(admin), statIdentity(common)}
	if location[2] != repository {
		return nil
	}
	return &checkout{root, common, admin, record.branch, record.head, location}
}

// DiscoverWorktrees reads Git's worktree registrations for known project roots.
func DiscoverWorktrees(roots []string) []Worktree {
	var result []Worktree
	repositories := make(map[inode]bool)
	checkouts := make(map[inode]bool)
	for _, project := range roots {
		common, err := attempt(func() string {
			return physical(gitValue(project, "rev-parse", "--path-format=absolute", "--git-common-dir"))
		})
		if err != nil {
			result = append(result, Worktree{Project: project, Path: project, Failed: true})
			continue
		}
		repository, err := attempt(func() inode { return statIdentity(common) })
		if err != nil {
			result = append(result, Worktree{Project: project, Path: project, Failed: true})
			continue
		}
		if repositories[repository] {
			continue
		}
		repositories[repository] = true
		records, err := attempt(func() []registration { return listRegistrations(project) })
		if err != nil {
			result = append(result, Worktree{Project: project, Path: project, Failed: true})
			continue
		}
		for i, record := range records {
			if record.bare {
				continue
			}
			row := Worktree{Project: project, Path: record.path, Branch: record.branch, Main: i == 0}
			if !record.prunable {
				c, err := attempt(func() *checkout { return snapshotWorktree(record, common, repository, row.Main) })
				if err == nil && c != nil {
					if checkouts[c.location[0]] {
						continue
					}
					checkouts[c.location[0]] = true
					row.Path = c.root
					row.snapshot = c
				}
			}
			row.Unavailable = row.snapshot == nil
			result = append(result, row)
		}
	}
	return result
}
