package tui

import (
	"testing"

	"github.com/ertugrulhaskan/engram/internal/config"
	"github.com/ertugrulhaskan/engram/internal/memory"
)

// Two projects with the same folder name are two groups, each labelled with its
// parent folder; a project whose name is unique keeps its plain name.
func TestMemoryItemsKeepSameNamedProjectsApart(t *testing.T) {
	work := memory.Project{Name: "app", Dir: "/home/u/work/app", MemoryDir: "/c/work-app/memory"}
	personal := memory.Project{Name: "app", Dir: "/home/u/personal/app", MemoryDir: "/c/personal-app/memory"}
	solo := memory.Project{Name: "site", Dir: "/home/u/site", MemoryDir: "/c/site/memory"}
	mems := []memory.Memory{
		{Title: "Testing notes", Path: "/c/work-app/memory/t.md", Project: work, Type: memory.TypeProject},
		{Title: "Testing notes", Path: "/c/personal-app/memory/t.md", Project: personal, Type: memory.TypeProject},
		{Title: "Deploy", Path: "/c/site/memory/d.md", Project: solo, Type: memory.TypeProject},
	}
	m := New(mems, nil, nil, config.Config{})
	items := m.memoryItems()
	if len(items) != 3 {
		t.Fatalf("got %d items, want 3", len(items))
	}
	labels := map[string]string{}
	keys := map[string]bool{}
	for _, it := range items {
		labels[it.MemDir] = it.GroupLabel
		keys[it.GroupKey] = true
	}
	if len(keys) != 3 {
		t.Errorf("got %d groups, want 3 (same-named projects must not merge)", len(keys))
	}
	want := map[string]string{
		work.MemoryDir:     "work/app",
		personal.MemoryDir: "personal/app",
		solo.MemoryDir:     "site",
	}
	for dir, w := range want {
		if labels[dir] != w {
			t.Errorf("label for %s = %q, want %q", dir, labels[dir], w)
		}
	}
}

// When parent/name still collides, the label falls back to the whole path.
func TestProjectLabelsFallBackToThePath(t *testing.T) {
	a := memory.Project{Name: "app", Dir: "/a/work/app", MemoryDir: "/c/a/memory"}
	b := memory.Project{Name: "app", Dir: "/b/work/app", MemoryDir: "/c/b/memory"}
	labels := projectLabels([]memory.Memory{{Project: a}, {Project: b}})
	if labels[a.MemoryDir] != a.Dir || labels[b.MemoryDir] != b.Dir {
		t.Errorf("labels = %v, want each project's full path", labels)
	}
}

// Two memory dirs that decode to one project dir still get distinct labels.
func TestProjectLabelsSeparateOneDirTwoMemoryDirs(t *testing.T) {
	a := memory.Project{Name: "app", Dir: "/x/a-b/app", MemoryDir: "/c/-x-a-b-app/memory"}
	b := memory.Project{Name: "app", Dir: "/x/a-b/app", MemoryDir: "/c/-x-a--b-app/memory"}
	labels := projectLabels([]memory.Memory{{Project: a}, {Project: b}})
	if labels[a.MemoryDir] == labels[b.MemoryDir] {
		t.Errorf("both memory dirs got the label %q", labels[a.MemoryDir])
	}
}
