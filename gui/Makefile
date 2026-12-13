# Makefile — notif-audit GUI (Wails 3, separate module, needs cgo)
#
# 'make help' lists the targets: a '## ' comment line directly above a target
# is its help text. Nothing is ever installed: npm is run by hand, see
# docs/gui.md. The Wails command is the version pinned in go.mod.

SHELL := /bin/bash

BINARY    = notif-audit-gui
VERSION   = 0.1.0
BUILD_DIR = bin
APP       = $(BUILD_DIR)/Notif Audit.app

# Certificate in the keychain, see signing/create-identity.sh. For a build
# without it: make app IDENTITY=-
IDENTITY  = notif-audit local signing

export GOTOOLCHAIN := local
export CGO_ENABLED := 1
export CGO_CFLAGS  := -mmacosx-version-min=26.0
export CGO_LDFLAGS := -mmacosx-version-min=26.0

.PHONY: all bindings build app clean help

## Default target: the signed application
all: app

## Generate the TypeScript bindings of the Go service
bindings:
	go tool wails3 generate bindings -clean -silent -ts

## Compile the program, without a bundle
build:
	@mkdir -p $(BUILD_DIR)
	go build -tags production -trimpath -ldflags "-X main.Version=$(VERSION)" -o $(BUILD_DIR)/$(BINARY) .

## Create and sign the application bundle. macOS asks for the key: choose Allow
app: build
	rm -rf "$(APP)"
	mkdir -p "$(APP)/Contents/MacOS" "$(APP)/Contents/Resources"
	cp $(BUILD_DIR)/$(BINARY) "$(APP)/Contents/MacOS/"
	cp build/darwin/Info.plist "$(APP)/Contents/"
	codesign --force --options runtime --sign "$(IDENTITY)" "$(APP)"
	codesign --verify --strict "$(APP)"
	@codesign --display --requirements - "$(APP)" 2>&1 | grep designated

## Remove the build output
clean:
	rm -rf $(BUILD_DIR)

## List targets with their descriptions
help:
	@awk '/^## / { desc = substr($$0, 4); next } \
	     /^[A-Za-z0-9_.-]+:/ && desc != "" { t = $$1; sub(/:.*/, "", t); printf "  %-12s %s\n", t, desc } \
	     { desc = "" }' $(firstword $(MAKEFILE_LIST))
