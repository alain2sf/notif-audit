package ncprefs

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/alain2sf/notif-audit/internal/atomicfile"
)

// Domain is a preferences domain, read and written through the preferences
// service with the "defaults" program. The file on disk can be older than what
// that service holds, and a direct change to it can be overwritten.
type Domain struct {
	name string
}

// Live returns the domain that macOS uses.
func Live() Domain { return Domain{name: "com.apple.ncprefs"} }

// NewDomain returns another domain. The name can be an absolute path without
// the .plist extension, which is how the tests avoid the live domain.
func NewDomain(name string) Domain { return Domain{name: name} }

// Name identifies the domain.
func (d Domain) Name() string { return d.name }

// Load reads the domain.
func (d Domain) Load(ctx context.Context) (*Document, error) {
	out, err := d.defaults(ctx, nil, "export")
	if err != nil {
		return nil, err
	}
	return Parse(out)
}

// Write replaces the entries of the domain with those of the document.
// "defaults import" keeps the keys that it is not given, so only "apps" is
// written and every other setting stays as it is. The caller must read the
// domain back: success only means that the service accepted the data.
func (d Domain) Write(ctx context.Context, v *Verified) error {
	data, err := (&Document{root: map[string]any{"apps": v.doc.root["apps"]}}).Binary()
	if err != nil {
		return err
	}
	_, err = d.defaults(ctx, data, "import")
	return err
}

// RestoreCommand returns the shell command that imports a backup by hand.
func (d Domain) RestoreCommand(backup string) string {
	return "defaults import " + shellQuote(d.name) + " " + shellQuote(backup)
}

func (d Domain) defaults(ctx context.Context, stdin []byte, verb string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "/usr/bin/defaults", verb, d.name, "-") // #nosec G204 -- fixed program, no shell
	cmd.Stdin = bytes.NewReader(stdin)
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && len(exit.Stderr) > 0 {
			return nil, fmt.Errorf("defaults %s %s: %w: %s", verb, d.name, err, bytes.TrimSpace(exit.Stderr))
		}
		return nil, fmt.Errorf("defaults %s %s: %w", verb, d.name, err)
	}
	return out, nil
}

// File is a property list file, such as a copy of the domain.
type File struct {
	path string
}

// NewFile returns the file at path.
func NewFile(path string) File { return File{path: path} }

// Name identifies the file.
func (f File) Name() string { return f.path }

// Load reads the file.
func (f File) Load(context.Context) (*Document, error) {
	file, err := os.Open(f.path)
	if err != nil {
		return nil, fmt.Errorf("load ncprefs: %w", err)
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxSize+1)) // Parse refuses more than maxSize
	if err != nil {
		return nil, fmt.Errorf("load ncprefs: %w", err)
	}
	return Parse(data)
}

// Write replaces the file with the document, as a binary property list.
func (f File) Write(_ context.Context, v *Verified) error {
	info, err := os.Stat(f.path)
	if err != nil {
		return fmt.Errorf("write ncprefs: %w", err)
	}
	return v.doc.save(f.path, info.Mode().Perm())
}

// RestoreCommand returns the shell command that copies a backup back by hand.
func (f File) RestoreCommand(backup string) string {
	return "cp " + shellQuote(backup) + " " + shellQuote(f.path)
}

// Save writes the complete document to a file that only the user can read.
func (d *Document) Save(path string) error { return d.save(path, 0o600) }

func (d *Document) save(path string, perm os.FileMode) error {
	data, err := d.Binary()
	if err != nil {
		return err
	}
	return atomicfile.Write(path, data, perm)
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
