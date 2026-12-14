package analysis

import (
	"sort"
	"strings"
)

// Node is a directory or file in the treemap. A directory sums its
// children; its heat is that of its hottest file.
type Node struct {
	Name       string  `json:"name"`
	Path       string  `json:"path"`
	Size       int     `json:"size"`    // area: lines changed, at least 1 per file
	Changes    int     `json:"changes"` // file-level changes (a commit touching two files counts twice)
	Files      int     `json:"files"`
	Heat       float64 `json:"heat"`
	Owner      string  `json:"owner,omitempty"`
	OwnerShare float64 `json:"ownerShare,omitempty"`
	Children   []*Node `json:"children,omitempty"`
}

// Tree builds the directory tree of the live files.
func Tree(files []FileStat) *Node {
	root := &Node{Name: "/", Path: ""}
	dirs := map[string]*Node{"": root}
	var dir func(path string) *Node
	dir = func(path string) *Node {
		if n, ok := dirs[path]; ok {
			return n
		}
		parent, name := "", path
		if i := strings.LastIndex(path, "/"); i >= 0 {
			parent, name = path[:i], path[i+1:]
		}
		n := &Node{Name: name, Path: path}
		p := dir(parent)
		p.Children = append(p.Children, n)
		dirs[path] = n
		return n
	}
	for _, f := range files {
		if f.Gone {
			continue
		}
		parent, name := "", f.Path
		if i := strings.LastIndex(f.Path, "/"); i >= 0 {
			parent, name = f.Path[:i], f.Path[i+1:]
		}
		leaf := &Node{
			Name: name, Path: f.Path, Size: max(f.Churn, 1), Changes: f.Commits, Files: 1,
			Heat: f.Heat, Owner: f.Owner, OwnerShare: round3(f.OwnerShare()),
		}
		p := dir(parent)
		p.Children = append(p.Children, leaf)
	}
	total(root)
	return root
}

func total(n *Node) {
	if len(n.Children) == 0 {
		return
	}
	n.Size, n.Changes, n.Files, n.Heat = 0, 0, 0, 0
	for _, c := range n.Children {
		total(c)
		n.Size += c.Size
		n.Changes += c.Changes
		n.Files += c.Files
		n.Heat = max(n.Heat, c.Heat)
	}
	sort.Slice(n.Children, func(i, j int) bool {
		if n.Children[i].Size != n.Children[j].Size {
			return n.Children[i].Size > n.Children[j].Size
		}
		return n.Children[i].Name < n.Children[j].Name
	})
}
