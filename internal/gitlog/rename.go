package gitlog

import "strings"

// SplitRename reads the rename notation git uses in numstat output:
//
//	old/name.go => new/name.go
//	src/{old => new}/name.go
//	src/{ => sub}/name.go
//
// It returns the old and new paths and whether p was a rename at all.
func SplitRename(p string) (oldPath, newPath string, ok bool) {
	open := strings.Index(p, "{")
	closeIdx := strings.LastIndex(p, "}")
	if open >= 0 && closeIdx > open {
		inner := p[open+1 : closeIdx]
		l, r, found := strings.Cut(inner, " => ")
		if !found {
			return "", "", false
		}
		prefix, suffix := p[:open], p[closeIdx+1:]
		return cleanJoin(prefix, l, suffix), cleanJoin(prefix, r, suffix), true
	}
	l, r, found := strings.Cut(p, " => ")
	if !found {
		return "", "", false
	}
	return l, r, true
}

// cleanJoin glues the pieces of a brace rename and removes the doubled or
// leading slash an empty side leaves behind.
func cleanJoin(prefix, mid, suffix string) string {
	s := prefix + mid + suffix
	for strings.Contains(s, "//") {
		s = strings.ReplaceAll(s, "//", "/")
	}
	return strings.TrimPrefix(s, "/")
}

// FollowRenames rewrites paths in older commits to the name the file has
// in the newest commit, so a file keeps one history across renames.
// commits must be ordered newest first, as git log prints them. It
// changes the slice in place and returns it.
func FollowRenames(commits []Commit) []Commit {
	alias := map[string]string{} // old name -> current name
	resolve := func(p string) string {
		if cur, ok := alias[p]; ok {
			return cur
		}
		return p
	}
	for i := range commits {
		for j := range commits[i].Files {
			f := &commits[i].Files[j]
			f.Path = resolve(f.Path)
			if f.OldPath != "" && f.OldPath != f.Path {
				alias[f.OldPath] = f.Path
			}
		}
	}
	return commits
}
