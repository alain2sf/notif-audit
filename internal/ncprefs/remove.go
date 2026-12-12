package ncprefs

import (
	"errors"
	"fmt"
)

// Selection names what to remove, by position in the verified document.
type Selection struct {
	Entries []int       // whole entries
	Sources []SourceRef // single "src" items, whose entry is kept
}

// SourceRef is the position of one "src" item.
type SourceRef struct {
	Entry  int
	Source int
}

// Remove returns a copy of the document without the selected entries and
// sources; the original is unchanged. It refuses a selection that is empty,
// out of range, repeated, or that names a source of an entry it also removes.
//
// An entry left without sources loses its "src" key: real entries without
// sources have no such key, and an empty array has never been seen.
func (v *Verified) Remove(sel Selection) (*Document, error) {
	if len(sel.Entries) == 0 && len(sel.Sources) == 0 {
		return nil, errors.New("remove from ncprefs: nothing selected")
	}
	copied, err := clone(v.doc.root)
	if err != nil {
		return nil, fmt.Errorf("remove from ncprefs: %w", err)
	}
	// Verify has established these types, here and below.
	root := copied.(map[string]any)
	apps := root["apps"].([]any)

	entries := make(map[int]bool, len(sel.Entries))
	for _, i := range sel.Entries {
		if i < 0 || i >= len(apps) {
			return nil, fmt.Errorf("remove from ncprefs: no entry %d, there are %d", i, len(apps))
		}
		if entries[i] {
			return nil, fmt.Errorf("remove from ncprefs: entry %d selected twice", i)
		}
		entries[i] = true
	}

	sources := make(map[int]map[int]bool)
	for _, ref := range sel.Sources {
		if ref.Entry < 0 || ref.Entry >= len(apps) {
			return nil, fmt.Errorf("remove from ncprefs: no entry %d, there are %d", ref.Entry, len(apps))
		}
		if entries[ref.Entry] {
			return nil, fmt.Errorf("remove from ncprefs: entry %d selected both whole and by source", ref.Entry)
		}
		src, _ := apps[ref.Entry].(map[string]any)["src"].([]any)
		if ref.Source < 0 || ref.Source >= len(src) {
			return nil, fmt.Errorf("remove from ncprefs: no source %d in entry %d, there are %d",
				ref.Source, ref.Entry, len(src))
		}
		if sources[ref.Entry][ref.Source] {
			return nil, fmt.Errorf("remove from ncprefs: source %d of entry %d selected twice", ref.Source, ref.Entry)
		}
		if sources[ref.Entry] == nil {
			sources[ref.Entry] = make(map[int]bool)
		}
		sources[ref.Entry][ref.Source] = true
	}

	for i, drop := range sources {
		app := apps[i].(map[string]any)
		left := without(app["src"].([]any), drop)
		if len(left) == 0 {
			delete(app, "src")
		} else {
			app["src"] = left
		}
	}
	root["apps"] = without(apps, entries)
	return &Document{root: root}, nil
}

func without(items []any, drop map[int]bool) []any {
	left := make([]any, 0, len(items))
	for i, item := range items {
		if !drop[i] {
			left = append(left, item)
		}
	}
	return left
}
