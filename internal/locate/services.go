package locate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// Runner runs a program with stdin and returns its standard output.
type Runner func(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error)

// Exec is the Runner that really runs the program.
func Exec(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...) // #nosec G204 -- fixed programs, no shell; see spotlight for the one variable argument
	cmd.Stdin = bytes.NewReader(stdin)
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && len(exit.Stderr) > 0 {
			return nil, fmt.Errorf("%s: %w: %s", name, err, bytes.TrimSpace(exit.Stderr))
		}
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return out, nil
}

// workspaceScript reads a JSON array of bundle ids from stdin, and prints a
// JSON array with the array of bundle paths of each. The ids are data, never
// part of the script.
const workspaceScript = `
ObjC.import('AppKit')
function run() {
  const input = $.NSFileHandle.fileHandleWithStandardInput.readDataToEndOfFile
  const ids = JSON.parse($.NSString.alloc.initWithDataEncoding(input, $.NSUTF8StringEncoding).js)
  const workspace = $.NSWorkspace.sharedWorkspace
  return JSON.stringify(ids.map(id =>
    workspace.URLsForApplicationsWithBundleIdentifier($(id)).js.map(url => url.path.js)))
}`

// launchServices returns the paths for each id, in the order of ids. The first
// id must be controlID.
func (l *Locator) launchServices(ctx context.Context, ids []string) ([][]string, error) {
	input, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	out, err := l.run(ctx, input, "/usr/bin/osascript", "-l", "JavaScript", "-e", workspaceScript)
	if err != nil {
		return nil, err
	}
	var found [][]string
	if err := json.Unmarshal(out, &found); err != nil {
		return nil, fmt.Errorf("decode the answer: %w", err)
	}
	if len(found) != len(ids) {
		return nil, fmt.Errorf("%d answers to %d questions", len(found), len(ids))
	}
	for i, paths := range found {
		if paths == nil { // JSON null, which is not "none"
			return nil, fmt.Errorf("no answer for %q", ids[i])
		}
	}
	if checkPaths(found[0]).State != Present {
		return nil, fmt.Errorf("it does not find %s", controlID)
	}
	return found, nil
}

// spotlight returns the paths of the bundles with this id, which must be
// searchable. mdfind also prints nothing, and succeeds, for a query that it
// cannot parse.
func (l *Locator) spotlight(ctx context.Context, id string) ([]string, error) {
	if !searchable(id) {
		return nil, fmt.Errorf("bundle id %q cannot be put in a query", id)
	}
	out, err := l.run(ctx, nil, "/usr/bin/mdfind", "-0", "kMDItemCFBundleIdentifier == '"+id+"'c")
	if err != nil {
		return nil, err
	}
	return strings.FieldsFunc(string(out), func(r rune) bool { return r == 0 }), nil
}

// searchable accepts the characters that Apple allows in a bundle id, and the
// underscore. None has a meaning inside a quoted Spotlight query.
func searchable(id string) bool {
	for _, c := range []byte(id) {
		switch {
		case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', '0' <= c && c <= '9':
		case c == '.', c == '-', c == '_':
		default:
			return false
		}
	}
	return id != ""
}
