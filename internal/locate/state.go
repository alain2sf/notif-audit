package locate

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

// State is the answer to "does it still exist?".
type State int

const (
	Unknown State = iota // the zero value: never treat it as Missing
	Present
	Missing
)

func (s State) String() string {
	switch s {
	case Present:
		return "present"
	case Missing:
		return "missing"
	default:
		return "unknown"
	}
}

// volumes is where macOS mounts other disks.
const volumes = "/Volumes"

// CheckPath tells whether an absolute path exists. It is Unknown when the path
// cannot be examined, and when it could be on a disk that is not connected:
// below a missing directory of /Volumes, or behind a broken symbolic link.
func CheckPath(path string) State {
	if !filepath.IsAbs(path) {
		return Unknown
	}
	path = filepath.Clean(path)
	if _, err := os.Stat(path); err == nil {
		return Present
	} else if !notFound(err) {
		return Unknown
	}

	// Find the nearest parent that exists, or the path itself if it is a
	// broken link: Lstat sees the link, Stat does not see its target.
	for p := path; ; p = filepath.Dir(p) {
		if _, err := os.Lstat(p); notFound(err) && p != "/" {
			continue
		} else if err != nil {
			return Unknown
		}
		if _, err := os.Stat(p); err != nil || p == volumes {
			return Unknown
		}
		return Missing
	}
}

// notFound also accepts ENOTDIR: a parent of the path is now a plain file.
func notFound(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}
