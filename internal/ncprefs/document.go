package ncprefs

import (
	"errors"
	"fmt"
	"reflect"
	"time"

	"howett.net/plist"
)

// maxSize caps the input of Parse. A real domain with 124 entries is about
// 100 KB; the cap also bounds the nesting depth the decoder can be led into.
const maxSize = 4 << 20

// Document is one decoded copy of the domain. It is immutable, and keeps
// every value, including those this package knows nothing about.
type Document struct {
	root map[string]any
}

// Parse decodes a binary or XML property list whose top level is a dictionary.
func Parse(data []byte) (*Document, error) {
	if len(data) > maxSize {
		return nil, fmt.Errorf("parse ncprefs: %d bytes, limit is %d", len(data), maxSize)
	}
	root, err := decode(data)
	if err != nil {
		return nil, fmt.Errorf("parse ncprefs: %w", err)
	}
	return &Document{root: root}, nil
}

func decode(data []byte) (root map[string]any, err error) {
	// The plist package re-panics on runtime errors, which malformed binary
	// input can trigger (index out of range, for example).
	defer func() {
		if r := recover(); r != nil {
			root, err = nil, fmt.Errorf("malformed property list: %v", r)
		}
	}()

	var v any
	format, err := plist.Unmarshal(data, &v)
	if err != nil {
		return nil, err
	}
	// The package also reads the old text formats, in which almost any text is
	// a valid string. macOS never uses them here.
	if format != plist.BinaryFormat && format != plist.XMLFormat {
		return nil, fmt.Errorf("unexpected property list format %q", plist.FormatNames[format])
	}
	v, err = clone(v)
	if err != nil {
		return nil, err
	}
	root, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("top level is %s, want dictionary", kindOf(v))
	}
	return root, nil
}

// clone deep-copies a decoded value. It also makes empty data and arrays
// non-nil, so that reflect.DeepEqual does not depend on the source format.
func clone(v any) (any, error) {
	switch v := v.(type) {
	case map[string]any:
		m := make(map[string]any, len(v))
		for k, e := range v {
			c, err := clone(e)
			if err != nil {
				return nil, err
			}
			m[k] = c
		}
		return m, nil
	case []any:
		l := make([]any, len(v))
		for i, e := range v {
			c, err := clone(e)
			if err != nil {
				return nil, err
			}
			l[i] = c
		}
		return l, nil
	case []byte:
		return append([]byte{}, v...), nil
	case string, bool, int64, uint64, float32, float64, time.Time, plist.UID:
		return v, nil
	default:
		return nil, fmt.Errorf("unexpected decoded type %T", v)
	}
}

// Equal reports whether both documents hold the same values, whatever format
// they were decoded from. The order of array elements counts.
func (d *Document) Equal(other *Document) bool {
	return reflect.DeepEqual(d.root, other.root)
}

// Binary encodes the document as a binary property list. It decodes its own
// output and fails if any value changed on the way.
func (d *Document) Binary() ([]byte, error) {
	data, err := plist.Marshal(d.root, plist.BinaryFormat)
	if err != nil {
		return nil, fmt.Errorf("encode ncprefs: %w", err)
	}
	back, err := Parse(data)
	if err != nil {
		return nil, fmt.Errorf("encode ncprefs: check output: %w", err)
	}
	if !d.Equal(back) {
		return nil, errors.New("encode ncprefs: output does not decode to the same values")
	}
	return data, nil
}
