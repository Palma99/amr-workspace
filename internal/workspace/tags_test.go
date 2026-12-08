package workspace

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeTagConfig(t *testing.T, root string) {
	t.Helper()
	config := `version = 1
name = "tags"

[[repositories]]
name = "api"
path = "repositories/api"
tags = ["Backend", "shared", "backend"]

[[repositories]]
name = "web"
path = "repositories/web"

[[repositories]]
name = "web"
path = "apps/web"
tags = ["frontend"]
`
	if err := os.WriteFile(filepath.Join(root, "config.toml"), []byte(config), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestTagsAreNormalizedAndRendered(t *testing.T) {
	root, err := Create(t.TempDir(), "tags")
	if err != nil {
		t.Fatal(err)
	}
	writeTagConfig(t, root)
	config, err := LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"backend", "shared"}; !reflect.DeepEqual(config.Repositories[0].Tags, want) {
		t.Fatalf("tags = %v, want %v", config.Repositories[0].Tags, want)
	}
	repo, err := TagRepository(root, "repositories/web", TagChange{Add: []string{"shared", "Frontend"}})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"frontend", "shared"}; !reflect.DeepEqual(repo.Tags, want) {
		t.Fatalf("tags = %v, want %v", repo.Tags, want)
	}
	index, err := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"- [api](repositories/api/) — Description not set. (not available locally; run amr-workspace sync) (tags: `backend`, `shared`)\n",
		"### Repositories by tag\n",
		"- `shared`: [api](repositories/api/), [web](repositories/web/)\n",
		"- `frontend`: [web](repositories/web/), [web](apps/web/)\n",
	} {
		if !strings.Contains(string(index), want) {
			t.Errorf("index missing %q:\n%s", want, index)
		}
	}
	data, err := os.ReadFile(filepath.Join(root, "config.toml"))
	if err != nil || !strings.Contains(string(data), "tags = ['frontend', 'shared']") {
		t.Fatalf("tags not saved: %s, %v", data, err)
	}
	if _, err := TagRepository(root, "api", TagChange{Remove: []string{"backend", "shared"}}); err != nil {
		t.Fatal(err)
	}
	groups, untagged, err := ListTags(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 2 || groups[0].Tag != "frontend" || len(groups[0].Repositories) != 2 || len(untagged) != 1 || untagged[0].Name != "api" {
		t.Fatalf("groups = %+v, untagged = %+v", groups, untagged)
	}
}

func TestTagErrors(t *testing.T) {
	root, err := Create(t.TempDir(), "tags")
	if err != nil {
		t.Fatal(err)
	}
	writeTagConfig(t, root)
	before, err := os.ReadFile(filepath.Join(root, "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		reference string
		tags      []string
		want      string
	}{
		{"web", []string{"x"}, "ambiguous"},
		{"missing", []string{"x"}, "not registered"},
		{"api", []string{"bad tag"}, "invalid tag"},
		{"api", []string{"-x"}, "invalid tag"},
	} {
		if _, err := TagRepository(root, test.reference, TagChange{Add: test.tags}); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("TagRepository(%q, %v) = %v, want %q", test.reference, test.tags, err, test.want)
		}
	}
	after, err := os.ReadFile(filepath.Join(root, "config.toml"))
	if err != nil || string(after) != string(before) {
		t.Fatalf("failed tag changes modified config: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "config.toml"), []byte("version = 1\nname = 'tags'\n[[repositories]]\nname = 'a'\npath = 'a'\ntags = ['a/b']\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConfig(root); err == nil {
		t.Fatal("invalid tag in config.toml must be rejected")
	}
}

func TestFilterByTags(t *testing.T) {
	repos := []Repository{{Name: "a", Tags: []string{"x"}}, {Name: "b", Tags: []string{"y"}}, {Name: "c"}}
	got, err := filterByTags(repos, []string{"X", "y"})
	if err != nil || len(got) != 2 || got[0].Name != "a" || got[1].Name != "b" {
		t.Fatalf("filter = %+v, %v", got, err)
	}
	if got, err := filterByTags(repos, nil); err != nil || len(got) != 3 {
		t.Fatalf("empty filter = %+v, %v", got, err)
	}
	if _, err := filterByTags(repos, []string{"x", "typo"}); err == nil || !strings.Contains(err.Error(), "typo") {
		t.Fatalf("unknown tag error = %v", err)
	}
}
