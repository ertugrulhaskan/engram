package memory

import (
	"strings"
	"testing"
)

func TestWriteEngramPreservesClaudeFrontmatter(t *testing.T) {
	raw := "---\nname: my-memory\ndescription: a hook\nmetadata:\n  type: project\n---\n# My memory\n\nbody line\n"
	meta := EngramMeta{ID: "abc", Scope: "team", Project: "github.com/acme/app", Owner: "me@x.com"}

	out, err := WriteEngram(raw, meta)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"name: my-memory", "description: a hook", "type: project"} {
		if !strings.Contains(out, want) {
			t.Errorf("lost Claude frontmatter %q in:\n%s", want, out)
		}
	}
	if !strings.Contains(out, "# My memory\n\nbody line") {
		t.Errorf("body not preserved:\n%s", out)
	}
	got, ok, err := ReadEngram(out)
	if err != nil || !ok {
		t.Fatalf("ReadEngram: ok=%v err=%v", ok, err)
	}
	if got != meta {
		t.Errorf("engram round trip: got %+v want %+v", got, meta)
	}
}

func TestWriteEngramOnPlainMarkdown(t *testing.T) {
	raw := "# Plain memory\n\njust markdown, no frontmatter\n"
	meta := EngramMeta{ID: "id1", Scope: "team", Project: "global"}

	out, err := WriteEngram(raw, meta)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out, "---\n") {
		t.Errorf("expected a frontmatter block, got:\n%s", out)
	}
	if !strings.Contains(out, "# Plain memory\n\njust markdown") {
		t.Errorf("body not preserved:\n%s", out)
	}
	if strings.Contains(out, "name:") || strings.Contains(out, "metadata:") {
		t.Errorf("invented Claude frontmatter:\n%s", out)
	}
	got, ok, _ := ReadEngram(out)
	if !ok || got != meta {
		t.Errorf("round trip: ok=%v got %+v want %+v", ok, got, meta)
	}
}

func TestWriteEngramUpdatesInPlace(t *testing.T) {
	raw := "---\nname: m\nengram:\n  id: keep-me\n  scope: personal\n---\nbody\n"

	pre, ok, _ := ReadEngram(raw)
	if !ok || pre.ID != "keep-me" {
		t.Fatalf("precondition: %+v ok=%v", pre, ok)
	}

	out, err := WriteEngram(raw, EngramMeta{ID: "keep-me", Scope: "team", Project: "global"})
	if err != nil {
		t.Fatal(err)
	}
	got, _, _ := ReadEngram(out)
	if got.Scope != "team" || got.ID != "keep-me" {
		t.Errorf("update: got %+v", got)
	}
	if n := strings.Count(out, "engram:"); n != 1 {
		t.Errorf("expected exactly one engram block, found %d:\n%s", n, out)
	}
	if !strings.Contains(out, "name: m") {
		t.Errorf("lost Claude key 'name':\n%s", out)
	}
}

func TestWriteEngramRejectsNonMapping(t *testing.T) {
	// Frontmatter that is a YAML list (not a mapping) must error rather than be
	// silently dropped — engram never discards Claude's content.
	if _, err := WriteEngram("---\n- a\n- b\n---\nbody\n", EngramMeta{ID: "x"}); err == nil {
		t.Error("expected an error for non-mapping frontmatter")
	}
}

func TestReadEngramAbsent(t *testing.T) {
	if _, ok, err := ReadEngram("---\nname: m\n---\nbody\n"); ok || err != nil {
		t.Errorf("expected no engram block: ok=%v err=%v", ok, err)
	}
	if _, ok, err := ReadEngram("# plain\n\nbody\n"); ok || err != nil {
		t.Errorf("plain markdown: ok=%v err=%v", ok, err)
	}
}

func TestNewID(t *testing.T) {
	id, err := NewID()
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(id, "-")
	if len(parts) != 5 || len(parts[0]) != 8 || len(parts[1]) != 4 ||
		len(parts[2]) != 4 || len(parts[3]) != 4 || len(parts[4]) != 12 {
		t.Errorf("malformed uuid %q", id)
	}
	if parts[2][0] != '4' {
		t.Errorf("expected version-4 uuid, got %q", id)
	}
	if id2, _ := NewID(); id2 == id {
		t.Error("ids are not unique")
	}
}

func TestWriteEngramRefusesAmbiguousDelimiter(t *testing.T) {
	// A block scalar whose content contains a line reading "---" would fool a
	// line-based frontmatter split into truncating the file. WriteEngram must refuse
	// rather than corrupt it (fail closed — no partial write, no data loss).
	raw := "---\nname: deploy\ndescription: |-\n  Steps:\n  ---\n  done\nmetadata:\n  type: user\n---\n# Body\n\nkeep me\n"
	if _, err := WriteEngram(raw, EngramMeta{ID: "x", Scope: "team"}); err == nil {
		t.Fatal("expected WriteEngram to refuse a frontmatter whose value contains a '---' line")
	}
}

func TestWriteEngramAllowsBlockScalarWithoutDelimiter(t *testing.T) {
	// A multi-line block scalar with no "---" line inside is legitimate and must
	// round-trip, not trip the ambiguity guard (no false refusal).
	raw := "---\nname: m\ndescription: |-\n  line one\n  line two\n---\n# M\n\nbody\n"
	out, err := WriteEngram(raw, EngramMeta{ID: "id", Scope: "team", Project: "global"})
	if err != nil {
		t.Fatalf("WriteEngram refused a legit block scalar: %v", err)
	}
	if !strings.Contains(out, "line one") || !strings.Contains(out, "line two") {
		t.Errorf("block scalar content lost:\n%s", out)
	}
	if got, ok, _ := ReadEngram(out); !ok || got.ID != "id" {
		t.Errorf("engram block not written: %+v ok=%v", got, ok)
	}
}

func TestWriteEngramKeepsTwoSpaceIndent(t *testing.T) {
	// Claude writes nested keys at 2-space indent; stamping engram's block must not
	// reindent them (that would rewrite Claude's fields on every promote).
	raw := "---\nname: m\nmetadata:\n  type: project\n  origin: sess-1\n---\n# M\n\nbody\n"
	out, err := WriteEngram(raw, EngramMeta{ID: "id", Scope: "team", Project: "global"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "metadata:\n  type: project") {
		t.Errorf("Claude's 2-space indent was rewritten:\n%s", out)
	}
	if strings.Contains(out, "    type: project") {
		t.Errorf("nested key reindented to 4 spaces:\n%s", out)
	}
}

// The conflict editor's text must be the document WriteEngram would write.
// With a "---" line inside a block scalar the line-based split ends the
// frontmatter early, and what was left parsed as a valid, shorter mapping: the
// text handed to the editor had the scalar's tail as body, and a resolution
// saved from it wrote that back. ShareContent now refuses, as WriteEngram does.
//
// The digest does not refuse. It covers every byte of such a file either way,
// and an error there reads as "differs" on every sync check and a conflict on
// every pull, for a memory that syncs today.
func TestShareContentRefusesAmbiguousDelimiter(t *testing.T) {
	raw := "---\nname: deploy\ndescription: |-\n  Steps:\n  ---\n  done\nmetadata:\n  type: user\n---\n# Body\n\nkeep me\n"
	if got, err := ShareContent(raw); err == nil {
		t.Errorf("ShareContent returned a truncated document:\n%s", got)
	}
	whole, err := ContentDigest(raw)
	if err != nil {
		t.Fatalf("ContentDigest refused a file it has always hashed: %v", err)
	}
	for _, edit := range [][2]string{{"  done\n", "  finished\n"}, {"type: user", "type: project"}, {"keep me", "changed"}} {
		edited := strings.Replace(raw, edit[0], edit[1], 1)
		if got, err := ContentDigest(edited); err != nil || got == whole {
			t.Errorf("digest after changing %q = %q, %v; want a different digest", edit[0], got, err)
		}
	}

	// A block scalar with no such line still digests, with or without engram's
	// block, and the block does not change the digest.
	plain := "---\nname: m\ndescription: |-\n  line one\n  line two\n---\n# M\n\nbody\n"
	want, err := ContentDigest(plain)
	if err != nil {
		t.Fatalf("ContentDigest refused a legit block scalar: %v", err)
	}
	stamped, err := WriteEngram(plain, EngramMeta{ID: "id", Scope: "team", Project: "global"})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := ContentDigest(stamped); err != nil || got != want {
		t.Errorf("digest of the stamped copy = %q, %v; want %q", got, err, want)
	}
}
