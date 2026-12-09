package tui

import (
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ertugrulhaskan/engram/internal/memory"
	"github.com/ertugrulhaskan/engram/internal/plan"
	"github.com/ertugrulhaskan/engram/internal/team"
)

// rowKind distinguishes the three kinds of display rows in the list.
type rowKind int

const (
	rowMemory rowKind = iota
	rowHeader
	rowSpacer
)

type row struct {
	kind  rowKind
	item  Item
	label string // header label
	color string // header color (hex)
	count int    // header group size
}

// Item is the source-agnostic unit the list and preview render. Each source
// (memories, plans) maps its records into Items; presentation (badge text,
// colors, group labels) is resolved by the mapper so the renderers stay generic.
type Item struct {
	Title    string
	Body     string // markdown for the preview
	Raw      string // fallback when Body is empty
	Path     string // identity: selection, edit, delete
	Modified time.Time

	Badge      string         // bracket label, e.g. "user"/"project"; "" = no badge column
	BadgeColor string         // hex
	Sync       team.SyncState // raw team-sync state (StateNone when not shared) — drives status bar / sync strip
	SyncID     string         // engram id of a shared memory; keys the store-timestamp lookup
	SyncBadge  string         // team-sync state word (e.g. "behind"), drawn as an outlined "[behind]" pill; "" = none
	SyncColor  string         // hex state color for the pill text
	Scope      string         // shared-scope chip: "global" / "project"; "" = not shared
	ScopeColor string         // hex chip color (teal global / blue project); "" = not shared
	GroupKey   string         // "" = flat (no group headers)
	GroupLabel string         // header text for the first row of a group
	GroupColor string         // header color (hex)
	Right      string         // right-aligned column text (project when grouped by type, or date)
	Context    string         // preview meta context (project name, scope, or a plan's parent dir)
	Detail     string         // extra preview-meta note (a rule file's scoping, e.g. "applies to src/**"); "" = none
	MemDir     string         // memory dir for new/index/drift; "" for plans
	ProjectDir string         // decoded project dir, for launching an assistant in context; "" for plans
	Kind       string         // "memory" | "plan" | a memory.DocKind ("rules"/"index") for files rows — palette tag + delete routing
}

// fuzzyScore reports whether all runes of query appear in order in s (case-
// insensitive), scoring by match span so tighter matches rank higher.
func fuzzyScore(query, s string) (int, bool) {
	q := []rune(strings.ToLower(query))
	if len(q) == 0 {
		return 0, true
	}
	text := []rune(strings.ToLower(s))
	qi, first, last := 0, -1, -1
	for ti := 0; ti < len(text) && qi < len(q); ti++ {
		if text[ti] == q[qi] {
			if first < 0 {
				first = ti
			}
			last = ti
			qi++
		}
	}
	if qi < len(q) {
		return 0, false
	}
	return last - first, true
}

// --- list model ---

// rebuildRows recomputes display rows from the active source: it maps records to
// Items (the source applies its own grouping/ordering), applies the generic
// search filter, then builds header/spacer/item rows by GroupKey.
func (m *Model) rebuildRows() {
	items := m.activeItems()

	if q := strings.ToLower(strings.TrimSpace(m.search.Value())); q != "" {
		var f []Item
		for _, it := range items {
			if strings.Contains(strings.ToLower(it.Title+" "+it.Context+" "+it.Body), q) {
				f = append(f, it)
			}
		}
		items = f
	}

	counts := map[string]int{}
	for _, it := range items {
		counts[it.GroupKey]++
	}

	var rows []row
	prevKey := "\x00sentinel"
	for _, it := range items {
		if it.GroupKey != "" && it.GroupKey != prevKey {
			if len(rows) > 0 {
				rows = append(rows, row{kind: rowSpacer})
			}
			rows = append(rows, row{kind: rowHeader, label: it.GroupLabel, color: it.GroupColor, count: counts[it.GroupKey]})
		}
		prevKey = it.GroupKey
		rows = append(rows, row{kind: rowMemory, item: it})
	}

	m.rows = rows
	if m.cursor >= len(rows) || m.cursor < 0 || rows[clampIdx(m.cursor, len(rows))].kind != rowMemory {
		m.cursor = m.firstMemRow()
	}
	m.ensureVisible()
	m.syncPreview()
}

// activeItems returns the Items for the source currently being browsed.
func (m Model) activeItems() []Item {
	switch m.srcKind {
	case srcPlans:
		return m.planItems()
	case srcFiles:
		return m.docItems()
	default:
		return m.memoryItems()
	}
}

// docItems maps the read-only instruction docs (CLAUDE.md / AGENTS.md /
// GEMINI.md / copilot-instructions.md / MEMORY.md) into Items,
// grouped by scope (global first, then per project) — the source is already
// sorted that way so the groups stay contiguous. These rows are view-only:
// source.Caps grants the files source nothing, so `e`, `n` and `d` are all
// refused, and readOnlyHint[srcFiles] points the user at the @ handoff — an
// assistant, not Claude Code specifically.
func (m Model) docItems() []Item {
	t := m.theme()
	items := make([]Item, 0, len(m.docs))
	colorFor := t.groupColorer()
	for _, d := range m.docs {
		// Badge names the provider for non-Claude rules, so the instruction
		// files in one project group don't all read "rules". They share a single
		// colour — the colour says "someone else's rules", the label says whose,
		// so adding a vendor costs a word and not another hue.
		badge, bcolor := "rules", t.TFeedback
		switch {
		case d.Kind == memory.DocIndex:
			badge, bcolor = "index", t.TReference
		case d.Provider != memory.ProviderClaude:
			badge, bcolor = string(d.Provider), t.TProject
		}
		items = append(items, Item{
			Title: d.Title, Body: d.Body, Raw: d.Body, Path: d.Path, Modified: d.Modified,
			Badge: badge, BadgeColor: bcolor, Detail: d.Detail,
			GroupKey: d.Scope, GroupLabel: d.Scope, GroupColor: colorFor(d.Scope),
			Right: humanizeSince(d.Modified), Context: d.Scope,
			MemDir: d.MemoryDir, ProjectDir: d.ProjectDir, Kind: string(d.Kind),
		})
	}
	return items
}

// memoryItems maps memories into Items, applying the active type filter and
// grouping (project or type) and resolving badge/group colors from the theme.
// scopeLabel names a shared memory's scope for the list chip: "global" for the
// team-wide bucket, "project" for a repo-scoped memory, "" when it isn't shared.
func scopeLabel(e memory.EngramMeta) string {
	if e.Scope != "team" {
		return ""
	}
	if e.Project == "global" {
		return "global"
	}
	return "project"
}

func (m Model) memoryItems() []Item {
	t := m.theme()
	tf := typeCycle[m.typeIdx]
	byType := m.groupBy == groupType

	var sub []memory.Memory
	for _, mm := range m.memories {
		if tf == "" || mm.Type == tf {
			sub = append(sub, mm)
		}
	}
	sortForGroup(sub, m.groupBy)

	items := make([]Item, 0, len(sub))
	colorFor := t.groupColorer()
	labels := projectLabels(m.memories)
	for _, mm := range sub {
		key := groupKeyOf(mm, m.groupBy)
		project := labels[mm.Project.MemoryDir]
		label, color := project, colorFor(key)
		right := ""
		if byType {
			label, color = typeLabel(mm.Type), t.typeColor(mm.Type)
			right = "· " + project
		}
		state := m.syncStates[mm.Path]
		word, syncColor := t.syncBadge(state) // "" for personal/unshared rows
		// Tie the scope chip to the sync pill: only show it when the memory has a
		// sync state (team-scoped AND the store is initialized), so it never appears
		// as an orphan chip with no pill beside it.
		scope := ""
		if word != "" {
			scope = scopeLabel(mm.Shared)
		}
		items = append(items, Item{
			Title: mm.Title, Body: mm.Body, Raw: mm.Raw, Path: mm.Path, Modified: mm.Modified,
			Badge: typeName(mm.Type), BadgeColor: t.typeColor(mm.Type),
			Sync: state, SyncID: mm.Shared.ID, SyncBadge: word, SyncColor: syncColor, Scope: scope, ScopeColor: t.scopeColor(scope),
			GroupKey: key, GroupLabel: label, GroupColor: color,
			Right: right, Context: mm.Project.Name, MemDir: mm.Project.MemoryDir, ProjectDir: mm.Project.Dir, Kind: "memory",
		})
	}
	return items
}

// planItems maps plans into Items grouped by recency (Today / This week /
// Older), mirroring how memories group by project: colored group headers with
// counts and the modified date in the right column. Plans have no
// badge/type/project. Sorting newest-first here makes the buckets contiguous
// regardless of the order plans arrive in (the same guarantee memoryItems gets
// from sortForGroup).
func (m Model) planItems() []Item {
	t := m.theme()
	plans := append([]plan.Plan(nil), m.plans...)
	sort.SliceStable(plans, func(i, j int) bool { return plans[i].Modified.After(plans[j].Modified) })

	items := make([]Item, 0, len(plans))
	colorFor := t.groupColorer()
	for _, p := range plans {
		key, label := recencyBucket(p.Modified)
		items = append(items, Item{
			Title: p.Title, Body: p.Body, Raw: p.Body, Path: p.Path, Modified: p.Modified,
			GroupKey: key, GroupLabel: label, GroupColor: colorFor(key),
			// Context is the segment before the first slash in the preview meta, and
			// shortPath drops a file's parent dir only when it repeats Context. Taken
			// from the plan's own parent dir rather than written out, so it cannot
			// drift from plan.Discover's directory: the literal "plan" against a
			// plans/ dir is what made the meta read "plan/plans/x.md". Discovery is
			// flat (os.ReadDir, dirs skipped), so this is always the plans dir base.
			Right: humanizeSince(p.Modified), Kind: "plan",
			Context: filepath.Base(filepath.Dir(p.Path)),
		})
	}
	return items
}

// recencyBucket buckets a plan by how recently it was modified into three
// coarse spans: Today (<24h), This week (<7d), and Older. The right-column date
// (humanizeSince) is finer-grained, so a row can read e.g. "3w ago" under the
// "Older" header — consistent, just more precise than the bucket.
func recencyBucket(mod time.Time) (key, label string) {
	if mod.IsZero() {
		return "older", "Older"
	}
	switch d := time.Since(mod); {
	case d < 24*time.Hour:
		return "today", "Today"
	case d < 7*24*time.Hour:
		return "week", "This week"
	default:
		return "older", "Older"
	}
}

// --- grouping helpers ---

func groupKeyOf(mm memory.Memory, by groupMode) string {
	if by == groupType {
		return string(mm.Type)
	}
	// The name sorts the groups; the memory dir keeps two projects that share a
	// folder name (~/work/app and ~/personal/app) apart.
	return mm.Project.Name + "\x00" + mm.Project.MemoryDir
}

// projectLabels gives each project's memory dir its group label: the folder
// name, or parent/name when another project shares that name, so two
// same-named groups never read as one.
func projectLabels(mems []memory.Memory) map[string]string {
	dirs := map[string]map[string]bool{} // name -> memory dirs
	for _, mm := range mems {
		if dirs[mm.Project.Name] == nil {
			dirs[mm.Project.Name] = map[string]bool{}
		}
		dirs[mm.Project.Name][mm.Project.MemoryDir] = true
	}
	labels := map[string]string{}
	for _, mm := range mems {
		label := mm.Project.Name
		if len(dirs[mm.Project.Name]) > 1 {
			if parent := filepath.Base(filepath.Dir(mm.Project.Dir)); parent != "." && parent != string(filepath.Separator) {
				label = parent + "/" + mm.Project.Name
			}
		}
		labels[mm.Project.MemoryDir] = label
	}
	// parent/name can still collide (~/a/work/app and ~/b/work/app): those
	// fall back to the whole project path, which is unique.
	seen := map[string]int{}
	for _, l := range labels {
		seen[l]++
	}
	for _, mm := range mems {
		if l := labels[mm.Project.MemoryDir]; seen[l] > 1 && mm.Project.Dir != "" {
			labels[mm.Project.MemoryDir] = mm.Project.Dir
		}
	}
	// Two memory dirs can decode to one best-effort project dir; then only the
	// memory dir's own folder name tells them apart.
	seen = map[string]int{}
	for _, l := range labels {
		seen[l]++
	}
	for _, mm := range mems {
		if l := labels[mm.Project.MemoryDir]; seen[l] > 1 {
			labels[mm.Project.MemoryDir] = l + " (" + filepath.Base(filepath.Dir(mm.Project.MemoryDir)) + ")"
		}
	}
	return labels
}

func sortForGroup(mems []memory.Memory, by groupMode) {
	sort.SliceStable(mems, func(i, j int) bool {
		ki, kj := groupKeyOf(mems[i], by), groupKeyOf(mems[j], by)
		if ki != kj {
			return ki < kj
		}
		// Within a project group, cluster by type before falling back to title.
		if by == groupProject {
			if ri, rj := typeRank(mems[i].Type), typeRank(mems[j].Type); ri != rj {
				return ri < rj
			}
		}
		return mems[i].Title < mems[j].Title
	})
}

// typeRank is the within-group ordering of memory types: project, feedback,
// user, reference, then everything else.
func typeRank(t memory.Type) int {
	switch t {
	case memory.TypeProject:
		return 0
	case memory.TypeFeedback:
		return 1
	case memory.TypeUser:
		return 2
	case memory.TypeReference:
		return 3
	default:
		return 4
	}
}
