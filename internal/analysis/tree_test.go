package analysis

import "testing"

func TestTree(t *testing.T) {
	fs := []FileStat{
		{Path: "api/v1/handler.go", Churn: 100, Commits: 6, Heat: 1, Owner: "a", Authors: []Share{{Email: "a", Share: 0.5}}},
		{Path: "api/router.go", Churn: 40, Commits: 2, Heat: 0.4, Owner: "b", Authors: []Share{{Email: "b", Share: 1}}},
		{Path: "README.md", Churn: 0, Commits: 1, Heat: 0.1, Owner: "a", Authors: []Share{{Email: "a", Share: 1}}},
		{Path: "old/gone.go", Churn: 8, Commits: 2, Gone: true},
	}
	root := Tree(fs)
	if root.Files != 3 || root.Size != 141 || root.Changes != 9 || root.Heat != 1 {
		t.Errorf("root: %+v", root)
	}
	if len(root.Children) != 2 || root.Children[0].Name != "api" || root.Children[1].Name != "README.md" {
		t.Fatalf("root children: %+v", root.Children)
	}
	api := root.Children[0]
	if api.Path != "api" || api.Files != 2 || api.Size != 140 || api.Heat != 1 {
		t.Errorf("api: %+v", api)
	}
	if api.Children[0].Name != "v1" || api.Children[0].Children[0].Path != "api/v1/handler.go" {
		t.Errorf("nesting: %+v", api.Children[0])
	}
	readme := root.Children[1]
	if readme.Size != 1 || readme.Owner != "a" || readme.OwnerShare != 1 || len(readme.Children) != 0 {
		t.Errorf("leaf: %+v", readme)
	}
}

func TestTreeEmpty(t *testing.T) {
	root := Tree(nil)
	if root.Files != 0 || len(root.Children) != 0 {
		t.Errorf("got %+v", root)
	}
}
