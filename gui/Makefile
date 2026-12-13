# Makefile — notif-audit GUI (Wails 3, separate module, needs cgo)
#
# 'make help' lists the targets: a '## ' comment line directly above a target
# is its help text. Nothing is ever installed: npm is run by hand, see
# docs/gui.md. The Wails command is the version pinned in go.mod.
#
# Optional tools, installed and updated separately: staticcheck, gosec and
# govulncheck, as in the Makefile of the command-line tool.

SHELL := /bin/bash

BINARY    = notif-audit-gui
VERSION   = 0.1.0
BUILD_DIR = bin
APP       = $(BUILD_DIR)/Notif Audit.app

# Certificate in the keychain, see signing/create-identity.sh. For a build
# without it: make app IDENTITY=-
IDENTITY  = notif-audit local signing

# Stores that 'make demo' copies before it opens the application on the copies.
DEMO_PREFS = ../testdata/macos-26.7.3-25G342/ncprefs.real.plist
DEMO_DB    = ../testdata/macos-26.7.3-25G342/usernoted.real.db
DEMO_DIR   = $(CURDIR)/$(BUILD_DIR)/demo

export GOTOOLCHAIN := local
export CGO_ENABLED := 1
export CGO_CFLAGS  := -mmacosx-version-min=26.0
export CGO_LDFLAGS := -mmacosx-version-min=26.0

# Extra gosec flags, as in the Makefile of the command-line tool
GOSEC_FLAGS =

# $(call require_tool,<command>,<go install path>)
# Recipe line that stops when <command> is missing. Nothing is installed.
require_tool = @command -v $(1) >/dev/null 2>&1 || { \
	echo "[-] $(1) not found ($(2)). Not installed by this Makefile."; exit 1; }

.PHONY: all check staticcheck gosec vulncheck bindings frontend build app demo preview clean help

## Default target: the signed application
all: app

## Generate the TypeScript bindings of the Go service
bindings:
	go tool wails3 generate bindings -clean -silent -ts -i

## Build the interface into frontend/dist (needs npm ci once)
frontend: bindings
	@[[ -d frontend/node_modules ]] || { \
		echo "[-] frontend/node_modules is missing. Run: cd frontend && npm ci"; exit 1; }
	cd frontend && npm run --silent check && npm run --silent build

## Done gate: types, formatting, vet, build, tests with -race
check: frontend
	go mod tidy -diff
	@files=$$(gofmt -l .); [[ -z "$$files" ]] || { echo "[-] Not gofmt-formatted: $$files"; exit 1; }
	go vet ./...
	go vet -tags server ./...
	go test -race -count=1 ./...
	@echo "[✓] make check passed"

# These three need frontend/dist, which the program embeds.
## Run staticcheck (rebuild it with go install after upgrading Go)
staticcheck: frontend
	$(call require_tool,staticcheck,honnef.co/go/tools/cmd/staticcheck)
	staticcheck ./...
	staticcheck -tags server ./...

## Scan the code for security problems (CWE-mapped rules, review each finding)
gosec: frontend
	$(call require_tool,gosec,github.com/securego/gosec/v2/cmd/gosec)
	gosec $(GOSEC_FLAGS) ./...

## Scan code and dependencies for known vulnerabilities (needs network)
vulncheck: frontend
	$(call require_tool,govulncheck,golang.org/x/vuln/cmd/govulncheck)
	govulncheck ./...

## Compile the program, without a bundle
build: frontend
	@mkdir -p $(BUILD_DIR)
	go build -tags production -trimpath -ldflags "-X main.Version=$(VERSION)" -o $(BUILD_DIR)/$(BINARY) .

## Create and sign the application bundle. macOS asks for the key: choose Allow
app: build
	rm -rf "$(APP)"
	mkdir -p "$(APP)/Contents/MacOS" "$(APP)/Contents/Resources"
	cp $(BUILD_DIR)/$(BINARY) "$(APP)/Contents/MacOS/"
	cp build/darwin/Info.plist "$(APP)/Contents/"
	cp build/darwin/icon.icns "$(APP)/Contents/Resources/"
	codesign --force --options runtime --sign "$(IDENTITY)" "$(APP)"
	codesign --verify --strict "$(APP)"
	@codesign --display --requirements - "$(APP)" 2>&1 | grep designated

## Open the built application on fresh copies of DEMO_PREFS and DEMO_DB
demo:
	@[[ -d "$(APP)" ]] || { echo "[-] Build it first: make app"; exit 1; }
	rm -rf "$(DEMO_DIR)" && mkdir -p -m 700 "$(DEMO_DIR)"
	cp "$(DEMO_PREFS)" "$(DEMO_DIR)/ncprefs.plist" && cp "$(DEMO_DB)" "$(DEMO_DIR)/usernoted.db"
	open -n "$(APP)" --args --ncprefs "$(DEMO_DIR)/ncprefs.plist" --db "$(DEMO_DIR)/usernoted.db" --backup-dir "$(DEMO_DIR)/backups"

## Show the interface in a browser, on copies: make preview ARGS="--ncprefs … --db … --backup-dir …"
preview: frontend
	go run -tags server . $(ARGS)

## Remove the build output
clean:
	rm -rf $(BUILD_DIR) frontend/dist frontend/bindings

## List targets with their descriptions
help:
	@awk '/^## / { desc = substr($$0, 4); next } \
	     /^[A-Za-z0-9_.-]+:/ && desc != "" { t = $$1; sub(/:.*/, "", t); printf "  %-12s %s\n", t, desc } \
	     { desc = "" }' $(firstword $(MAKEFILE_LIST))
