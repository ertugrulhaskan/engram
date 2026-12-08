package team

import (
	"errors"
	"path/filepath"
	"strconv"
	"time"
)

// StoreLastChange returns the commit time of the last change to the store copy
// of the memory with the given engram id — the honest timestamp behind the sync
// strip's "store advanced Xh ago". It locates the store files carrying the id,
// then asks git for the last commit that touched any of them. Any failure (no
// store, unknown id, git error) is returned as an error so the caller omits the
// stamp — a time is never fabricated. Store file mtimes are useless here: they
// are checkout artifacts of the local clone, not when a teammate changed the
// memory.
//
// An id can have more than one store copy (global/ and projects/<key>/). The
// time covers all of them, because that is the rule the badge it sits next to
// follows: relationOf reads the store as moved when any copy moved. It uses
// storePathsByID, the same walk withdraw and the badges share, so the stamp
// cannot count a file they would not.
func StoreLastChange(id string) (time.Time, error) {
	if id == "" {
		return time.Time{}, errors.New("no engram id")
	}
	if !IsInitialized() {
		return time.Time{}, errors.New("no team store")
	}
	dir, err := Dir()
	if err != nil {
		return time.Time{}, err
	}
	args := []string{"log", "-1", "--format=%ct", "--"}
	for _, path := range storePathsByID(dir, id) {
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			continue
		}
		// "./" prefix: even after "--", git reads a leading ":" as pathspec magic;
		// anchoring the path keeps a strangely-named store file a literal pathspec.
		args = append(args, "./"+rel)
	}
	if len(args) == 4 {
		return time.Time{}, errors.New("id not in store")
	}
	out, err := runGitCapture(dir, args...)
	if err != nil || out == "" {
		return time.Time{}, errors.New("git log gave no time for " + id)
	}
	sec, err := strconv.ParseInt(out, 10, 64)
	if err != nil {
		return time.Time{}, err
	}
	return time.Unix(sec, 0), nil
}
