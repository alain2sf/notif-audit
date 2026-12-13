# The application

`Notif Audit.app` is a window for the same work as the command line. It uses the same Go packages, so every check,
backup and undo described in [How it works](how-it-works.md) applies to it too.

There is no download. You build it yourself, as below.

<p>
  <a href="images/app-light.png"><img width="49%" alt="The application in light mode: filters on the left, the list of entries in the middle, and the evidence for the selected entry on the right" src="images/app-light.png"></a>
  <a href="images/app-dark.png"><img width="49%" alt="The same window in dark mode" src="images/app-dark.png"></a>
</p>

*Light and dark mode, shown with invented entries. Click a picture to enlarge it.*

## Use

- **Left:** filters, the number of entries for each, and the safety card. Green means that the formats are verified and
  changes are possible. Amber means read-only, with the reason.
- **Middle:** the entries. Only those that can be removed have a checkbox.
- **Right:** the evidence for the selected entry, and exactly what removing it deletes. Drag the left border to resize it,
  double-click the border for the usual width.

To remove entries, tick them and choose **Review changes**. Nothing is changed until you choose **Remove** in the review.
The steps and the result are shown, and **Undo…** puts everything back. Later, use **Undo last removal…** in the
sidebar or in the List menu. It undoes the last removal only, also one made with the command line. See
[Undo](usage.md#undo) for what it puts back and which backup it uses.

**Notification Settings…**, in the sidebar and in the List menu, opens System Settings → Notifications. That page does
not list everything that the application finds: entries of missing apps may be hidden there. Apple does not document the
link to the page, so another macOS version may open System Settings somewhere else.

While a change runs, the application does not quit: the change finishes or is put back.

| Key | Action |
|---|---|
| ⌘R | Rescan |
| ⌘F | Search |
| ↑ ↓ Home End | Move in the list |
| Space | Tick or untick the selected entry |
| ⌘⏎ | Review changes |
| Esc | Close the review, but not while a change runs |

| Colour of the label | Status |
|---|---|
| Red | Missing app, Broken entry |
| Strong amber | Stale source |
| Grey | Unknown |
| Pale orange | System |
| Cyan | Helper |
| Violet | iPhone app |
| Blue | Moved |
| Green | OK |

## Build

You need macOS 26 or newer, Xcode or its command-line tools, Go 1.27.3 or newer, and Node.js 22.12 or newer with npm.
The signing scripts also need `/opt/local/bin/openssl` from MacPorts.

```bash
cd gui/frontend && npm ci && cd ..   # once, and after package-lock.json changes
signing/create-identity.sh           # once, see below
make app                             # creates bin/Notif Audit.app
```

Then give **Notif Audit** Full Disk Access in System Settings → Privacy & Security → Full Disk Access (choose **+** and
the application), and open it. Without it, the notification database cannot be read.

### The certificate

macOS ties Full Disk Access to the signature of an application. An application signed with the same certificate keeps its
access when you build it again. `signing/create-identity.sh` creates such a certificate and its key in your login
keychain. Nobody else trusts it, and it needs no administrator rights.

- When macOS asks whether `codesign` may use the key, choose **Allow**, not **Always Allow**. Whoever can sign with this key
  could make a program that inherits the Full Disk Access.
- `signing/remove-identity.sh` deletes the certificate and the key again, and can withdraw the access. It asks first.
- Without a certificate, `make app IDENTITY=-` works too, but expect to grant the access again after each build.

### What npm and Go download

Nothing is installed globally: no new command on your `PATH`, nothing in `~/go/bin`.

**Go.** `go tool wails3` is not an installation. `gui/go.mod` names the exact version of Wails, and Go downloads its source,
compiles it and runs it. The build needs it only to generate the code that connects the Go side to the interface.

**npm** downloads the tools that build the interface: Svelte, Vite and TypeScript.

| Command | Purpose | When |
|---|---|---|
| `npm ci` | installs exactly what `package-lock.json` lists | to build the application |
| `npm install` | chooses the versions and records them in `package-lock.json` | only to change the packages |

Packages may not run their own install programs: `gui/frontend/.npmrc` forbids it. Almost all of them are only needed for
building. The application contains the compiled interface with two small runtimes, those of Svelte and Wails.

| Place | Content | Remove with |
|---|---|---|
| `gui/frontend/node_modules` | the npm packages, not in git | `rm -rf gui/frontend/node_modules` |
| `~/.npm` | npm's copies of the downloads, for all projects | `npm cache clean --force` |
| `~/go/pkg/mod` | source code of Go modules, for all projects | `go clean -modcache` |
| `~/Library/Caches/go-build` | compiled Go files, for all projects | `go clean -cache` |

The last three are shared caches. Emptying them is safe, but your other projects then download or compile their packages
again. These are the usual places; `npm config get cache` and `go env GOMODCACHE GOCACHE` show yours.

## Develop

`gui/` is a Go module of its own, so that cgo and the modules of Wails stay out of the command-line tool.

| Path | Content |
|---|---|
| `main.go`, `menu.go` | the window, the menu and the events |
| `internal/service` | everything that the interface can call, with its tests |
| `frontend/src` | the interface, in Svelte and TypeScript |
| `frontend/bindings` | generated from the Go service, not in git |
| `build/icon/icon.svg` | source of the icon |

```bash
make check     # types, formatting, vet, build, tests with -race
make staticcheck gosec vulncheck   # these need the tools installed, and vulncheck needs the network
make demo      # open the application on fresh copies of two stores
make preview ARGS="--ncprefs … --db … --backup-dir …"   # the interface in a browser, on copies
```

- **Never develop on the live stores.** `make demo` copies the stores named by `DEMO_PREFS` and `DEMO_DB` to `bin/demo`
  first, and the window says that it shows copies. `make preview` refuses the live stores, because any program on the Mac
  could connect to it.
- **The interface is not trusted.** It names entries by a key that is valid for one scan, never by path or position. A
  change needs a review of the current list, and a review can be applied once. Keep it that way.
- **Text is only text.** Names in the stores come from other programs. The service makes them safe, `{@html}` is not used, and
  the content security policy allows no remote content.
- **The icon** is made from `icon.svg` with any program that renders SVG to PNG, then `iconutil -c icns`.
