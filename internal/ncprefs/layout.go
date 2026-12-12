package ncprefs

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// ErrUnverifiedBuild means that no layout has been verified for a macOS build.
var ErrUnverifiedBuild = errors.New("ncprefs layout not verified for this macOS build")

// LayoutError lists every difference between a document and the layout
// verified for its macOS build.
type LayoutError struct {
	Build    string
	Problems []string
}

func (e *LayoutError) Error() string {
	const shown = 3
	list := strings.Join(e.Problems[:min(shown, len(e.Problems))], "; ")
	if more := len(e.Problems) - shown; more > 0 {
		list += fmt.Sprintf("; and %d more", more)
	}
	return fmt.Sprintf("ncprefs does not have the layout verified for macOS build %s: %s", e.Build, list)
}

// Verified is a document whose layout matched completely. Only Verify makes one.
type Verified struct {
	doc *Document
}

// Verify checks every key and type of the document against the layout verified
// for the macOS build (as printed by sw_vers -buildVersion). An unknown key, a
// missing required key or a wrong type is a *LayoutError. An unknown build is
// ErrUnverifiedBuild.
func Verify(build string, d *Document) (*Verified, error) {
	layout, ok := layouts[build]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnverifiedBuild, build)
	}
	if problems := layout.check("", d.root); len(problems) > 0 {
		return nil, &LayoutError{Build: build, Problems: problems}
	}
	return &Verified{doc: d}, nil
}

// layouts maps a macOS build to its verified layout. Add a build only after
// comparing a real export from it with the layout, and keep the evidence in
// testdata/<macos-build>/.
var layouts = map[string]shape{
	"25G342": layoutV1, // macOS 26.7.3
}

// layoutV1 was read from a real domain: 124 entries, 131 sources. A key is
// optional only if it was absent from at least one real element.
var layoutV1 = dict{
	"apps":                                required(array{of: entryV1}),
	"content_visibility":                  required(integer),
	"dnd_prefs":                           required(data), // an embedded property list, left alone
	"play_forwarded_notifications_sounds": required(boolean),
	"sort_order":                          required(integer),
	"summarize_previews":                  required(boolean),
	"version":                             required(exactly(1)),
}

var entryV1 = dict{
	"bundle-id":          required(text),
	"content_visibility": required(integer),
	"flags":              required(integer),
	"grouping":           required(integer),
	"auth":               optional(integer),
	"path":               optional(text),
	"src":                optional(array{of: sourceV1}),
	"universal-app-id":   optional(text),
	"push": optional(dict{
		"env":   required(text),
		"token": required(data),
		"topic": required(text),
		"types": required(integer),
	}),
}

var sourceV1 = dict{
	"flags": required(integer),
	"uuid":  required(text),
	"path":  optional(text),
	"req":   optional(data), // code-signing requirement
}

// shape describes the values allowed at one place. check returns one line per
// difference, and never includes the value itself: it may be personal.
type shape interface {
	check(path string, v any) []string
}

// scalar is a shape that only fixes the type, named as kindOf names it.
type scalar string

const (
	text    scalar = "string"
	integer scalar = "integer"
	boolean scalar = "boolean"
	data    scalar = "data"
)

func (s scalar) check(path string, v any) []string {
	if k := kindOf(v); k != string(s) {
		return []string{fmt.Sprintf("%s is %s, want %s", path, k, string(s))}
	}
	return nil
}

// exactly is a shape that allows one integer value.
type exactly uint64

func (n exactly) check(path string, v any) []string {
	if v != uint64(n) {
		return []string{fmt.Sprintf("%s is not the integer %d", path, uint64(n))}
	}
	return nil
}

type array struct{ of shape }

func (a array) check(path string, v any) []string {
	items, ok := v.([]any)
	if !ok {
		return []string{fmt.Sprintf("%s is %s, want array", path, kindOf(v))}
	}
	var problems []string
	for i, item := range items {
		problems = append(problems, a.of.check(fmt.Sprintf("%s[%d]", path, i), item)...)
	}
	return problems
}

type field struct {
	shape    shape
	optional bool
}

func required(s shape) field { return field{shape: s} }
func optional(s shape) field { return field{shape: s, optional: true} }

// dict is a closed set of keys: any other key is a problem.
type dict map[string]field

func (d dict) check(path string, v any) []string {
	m, ok := v.(map[string]any)
	if !ok {
		return []string{fmt.Sprintf("%s is %s, want dictionary", path, kindOf(v))}
	}
	prefix := path
	if prefix != "" {
		prefix += "."
	}
	var problems []string
	for _, key := range slices.Sorted(maps.Keys(m)) {
		f, known := d[key]
		if !known {
			problems = append(problems, fmt.Sprintf("unknown key %s%q", prefix, key))
			continue
		}
		problems = append(problems, f.shape.check(prefix+key, m[key])...)
	}
	for _, key := range slices.Sorted(maps.Keys(d)) {
		if _, present := m[key]; !present && !d[key].optional {
			problems = append(problems, fmt.Sprintf("missing key %s%s", prefix, key))
		}
	}
	return problems
}

// kindOf names the property list type of a decoded value.
func kindOf(v any) string {
	switch v.(type) {
	case nil:
		return "missing"
	case string:
		return "string"
	case uint64, int64:
		return "integer"
	case bool:
		return "boolean"
	case []byte:
		return "data"
	case []any:
		return "array"
	case map[string]any:
		return "dictionary"
	default:
		return fmt.Sprintf("%T", v)
	}
}
