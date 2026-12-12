package ncprefs

import "fmt"

// Entry is the part of one "apps" element that an audit needs.
type Entry struct {
	Index    int    // position in the "apps" array
	BundleID string // empty in broken entries
	Path     string // empty when none is recorded
	Sources  []Source
}

// Source is one "src" item: a program that registered under the entry.
type Source struct {
	Index int    // position in the entry's "src" array
	Path  string // empty when none is recorded
}

// Entries lists the entries for reporting. It does not need a verified layout:
// it ignores unknown keys, but fails rather than guess when a value it reads
// is missing or has the wrong type.
func (d *Document) Entries() ([]Entry, error) {
	apps, ok := d.root["apps"].([]any)
	if !ok {
		return nil, fmt.Errorf("read ncprefs: apps is %s, want array", kindOf(d.root["apps"]))
	}
	entries := make([]Entry, 0, len(apps))
	for i, v := range apps {
		e, err := readEntry(i, v)
		if err != nil {
			return nil, fmt.Errorf("read ncprefs: apps[%d]: %w", i, err)
		}
		entries = append(entries, e)
	}
	return entries, nil
}

func readEntry(index int, v any) (Entry, error) {
	app, ok := v.(map[string]any)
	if !ok {
		return Entry{}, fmt.Errorf("is %s, want dictionary", kindOf(v))
	}
	id, ok := app["bundle-id"].(string)
	if !ok {
		return Entry{}, fmt.Errorf("bundle-id is %s, want string", kindOf(app["bundle-id"]))
	}
	path, err := optionalString(app, "path")
	if err != nil {
		return Entry{}, err
	}
	e := Entry{Index: index, BundleID: id, Path: path}

	raw, present := app["src"]
	if !present {
		return e, nil
	}
	src, ok := raw.([]any)
	if !ok {
		return Entry{}, fmt.Errorf("src is %s, want array", kindOf(raw))
	}
	for j, v := range src {
		item, ok := v.(map[string]any)
		if !ok {
			return Entry{}, fmt.Errorf("src[%d] is %s, want dictionary", j, kindOf(v))
		}
		path, err := optionalString(item, "path")
		if err != nil {
			return Entry{}, fmt.Errorf("src[%d]: %w", j, err)
		}
		e.Sources = append(e.Sources, Source{Index: j, Path: path})
	}
	return e, nil
}

func optionalString(m map[string]any, key string) (string, error) {
	v, present := m[key]
	if !present {
		return "", nil
	}
	s, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("%s is %s, want string", key, kindOf(v))
	}
	return s, nil
}
