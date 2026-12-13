package locate

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"howett.net/plist"
)

// maxInfoSize caps the Info.plist of a placeholder. Real ones are below 20 KB.
const maxInfoSize = 1 << 20

// phoneApps lists the placeholder bundles that macOS (appplaceholdersyncd)
// keeps for the applications of the user's iPhone. Their notifications can be
// forwarded to the Mac, where the application itself is not installed, so
// neither Launch Services nor Spotlight returns it.
//
// The place is not documented:
//
//	~/Library/Daemon Containers/<uuid>/Data/Library/Caches/Placeholders-v6.noindex/<bundle id>-<version>/
//
// No such directory means that no iPhone is linked. A directory that cannot be
// read is an error.
func phoneApps(home string) ([]string, error) {
	containers := filepath.Join(home, "Library/Daemon Containers")
	uuids, err := readDir(containers)
	if err != nil {
		return nil, err
	}
	var apps []string
	for _, uuid := range uuids {
		caches := filepath.Join(containers, uuid, "Data/Library/Caches")
		names, err := readDir(caches)
		if err != nil {
			return nil, err
		}
		for _, name := range names {
			if !strings.HasPrefix(name, "Placeholders") {
				continue
			}
			dir := filepath.Join(caches, name)
			bundles, err := readDir(dir)
			if err != nil {
				return nil, err
			}
			for _, b := range bundles {
				apps = append(apps, filepath.Join(dir, b))
			}
		}
	}
	return apps, nil
}

// readDir returns the names in a directory, and none if it does not exist or
// is not a directory.
func readDir(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if notFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name()
	}
	return names, nil
}

// checkPhone looks for a bundle id among the results of phoneApps.
func checkPhone(apps []string, id string) Check {
	c := Check{State: Missing}
	for _, path := range apps {
		name := filepath.Base(path)
		if len(name) <= len(id)+1 || !strings.EqualFold(name[:len(id)], id) || name[len(id)] != '-' {
			continue
		}
		// An id can contain '-' itself; the version starts with a digit.
		if v := name[len(id)+1]; '0' <= v && v <= '9' {
			c.State = Present
			c.Paths = append(c.Paths, path)
		}
	}
	return c
}

func (l *Locator) addPhone(byID map[string]Result, ids []string) error {
	apps, err := phoneApps(l.home)
	if err != nil {
		if errors.Is(err, fs.ErrPermission) {
			return fmt.Errorf("%w (Full Disk Access is needed)", err)
		}
		return err
	}
	for _, id := range ids {
		r := byID[id]
		r.Phone = checkPhone(apps, id)
		if len(r.Phone.Paths) > 0 {
			r.PhoneName = phoneName(r.Phone.Paths[0])
		}
		byID[id] = r
	}
	return nil
}

// phoneName returns the name that a placeholder gives its application: the one
// shown on the iPhone, or else the name of the bundle. It returns "" if there
// is none. The name is not evidence, so a failure to read it is not an error.
func phoneName(placeholder string) string {
	names, err := readDir(placeholder)
	if err != nil {
		return ""
	}
	for _, name := range names {
		bundle, isApp := strings.CutSuffix(name, ".app")
		if !isApp {
			continue
		}
		info, err := readInfo(filepath.Join(placeholder, name, "Info.plist"))
		if err != nil {
			return bundle
		}
		for _, n := range []string{info.DisplayName, info.Name} {
			if n = strings.TrimSpace(n); n != "" {
				return n
			}
		}
		return bundle
	}
	return ""
}

type bundleInfo struct {
	DisplayName string `plist:"CFBundleDisplayName"`
	Name        string `plist:"CFBundleName"`
}

func readInfo(path string) (bundleInfo, error) {
	f, err := os.Open(path) // #nosec G304 -- below the user's own Library, read-only
	if err != nil {
		return bundleInfo{}, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxInfoSize+1))
	if err != nil {
		return bundleInfo{}, err
	}
	if len(data) > maxInfoSize {
		return bundleInfo{}, fmt.Errorf("%s is larger than %d bytes", path, maxInfoSize)
	}
	var info bundleInfo
	if _, err := plist.Unmarshal(data, &info); err != nil {
		return bundleInfo{}, fmt.Errorf("decode %s: %w", path, err)
	}
	return info, nil
}
