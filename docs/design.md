# lilysvg design

Status: draft v0, expect this to change as we build.

## Problem

Editing LilyPond with an AI assistant (or really, any editor + Frescobaldi) means
switching apps to see the result every time something changes: save the file,
alt-tab to Frescobaldi, wait for it to notice and rebuild, look at the PDF,
alt-tab back. That context switch is the thing this project removes.

Frescobaldi already solves the hard problem of mapping engraved notation back
to source locations (LilyPond's `-dpoint-and-click`). We don't need to
reinvent that — just expose it in a lighter-weight, browser-based way that
stays out from underfoot of whatever editor/AI workflow is actually producing
the `.ly` changes.

## Non-goals

- Not a LilyPond editor. No text editing UI, no syntax highlighting, no
  project management. Edit `.ly` files with whatever you already use.
- Not a Frescobaldi replacement for composing from scratch — this is a
  preview/feedback-loop tool, not a full notation IDE.
- Not aiming for multi-user / hosted / published-score use cases (see
  Hacklily for that). This is a local, single-user dev tool.

## v1 feature set

- Watch one or more `.ly` files (e.g. individual ensemble parts plus a full
  score) for changes on disk.
- On change, rebuild to SVG via the local `lilypond` binary
  (`-dbackend=svg -dpoint-and-click`).
- Serve the SVG(s) over local HTTP; push a reload signal over a websocket so
  open browser tabs update automatically — no manual refresh.
- One browser tab per watched file (or a tab-switcher UI within one page —
  TBD), so an ensemble's parts and full score can all be open at once.
  **Implemented**: tabs within a single page, each closable with an `×`; a
  `+` button opens a modal to add another file by path; `/api/open` and
  `/api/close` mutate the live watched-file set at runtime (the set no
  longer has to be fixed at startup). Dragging a `.ly` file onto the page
  also opens it, with a caveat: a plain browser page can't read a dropped
  file's absolute disk path (that's an Electron-only extension, not a web
  standard), so the drop falls back to pre-filling the open-file modal with
  just the filename for the user to complete into a full path.
- Click a note in the rendered SVG → jump to that line/column in VS Code.
  LilyPond's point-and-click already embeds `textedit://<file>:<line>:<col>`
  as the `href` on each SVG `<a>`; the frontend rewrites/opens that as
  `vscode://file/<path>:<line>:<col>`, which the OS hands to VS Code directly.
  No round-trip through the backend needed for this specific feature.
- Select which installed LilyPond version runs the build, and switch between
  them without restarting. Motivating case, confirmed in real use: opening
  an existing score (`alegrias.ly` from the guitar repo) against the
  auto-detected newest install (2.26.0) failed with an unknown-command
  error that the same score doesn't hit on 2.24.1 - exactly the "a given
  score may need a specific version" scenario this was scoped for.
  **Implemented**: a hamburger menu in the top-right of the header opens a
  modal with a dropdown of known versions (persisted to
  `%AppData%\lilysvg\config.json` on Windows, auto-discovered from
  `C:\Program Files (x86)\lilypond-*\bin\lilypond.exe` plus `PATH` on first
  run) and a "Find another…" action to add one not already known - the
  native file dialog in the Wails shell, a typed path in a plain browser
  tab. Switching the dropdown rebuilds every open file immediately.
  Probing a candidate binary (`--version`) is bounded by a 5s timeout,
  since pointing it at an arbitrary non-CLI `.exe` can otherwise hang
  forever waiting on a GUI window that will never close on its own.
- Render a finished PDF. The live view uses the fast SVG backend for the
  dev loop; a "Render PDF" button on a file runs a real build through
  LilyPond's actual PDF backend (slower, goes through Ghostscript, but
  that's fine for a deliberate one-off action rather than something that
  runs on every keystroke) and writes it to a configurable output location.

## UI layout

- **Header (global).** Not tied to any particular open file: the LilyPond
  version picker, the default PDF output directory, and anything else that
  applies across the whole session rather than to one score.
- **Per-file view.** The live SVG preview for that file, plus its own
  "Render PDF" button. Output lands in the configured directory — default
  is next to the source `.ly` file, matching the convention already used
  elsewhere (e.g. the guitar repo keeps `foo.pdf` beside `foo.ly`), with the
  header setting able to override it.

## Architecture

- **No desktop shell for v1.** A single Go binary (`lilysvg serve` or similar)
  runs an HTTP server; you open `localhost:<port>` in whatever browser you
  already have. This matches the actual shape of the problem (it's a local
  web app) and avoids packaging/webview concerns entirely.
  - If we later want a dedicated window/dock icon, **Wails** (Go + the OS's
    native webview) is the natural next step — no rewrite of the backend or
    frontend needed, just a thin shell around the same HTTP/websocket
    interface. Decided against Electron: that call for subitosfz was about
    Chromium's more reliable `getUserMedia` handling, which doesn't apply
    here (no mic/camera, just SVG + click events, which all native webviews
    handle fine).
- **Backend: Go.** This is simple data piping, not something that needs
  Rust's ecosystem:
  - `fsnotify` for watching the `.ly` file(s).
  - `os/exec` to shell out to `lilypond`.
  - Server-Sent Events (one connection per open browser tab) to push
    "rebuilt, reload" notifications — stdlib-only (`net/http`'s chunked
    streaming), no websocket library needed since the push is one-directional.
  - Plain HTTP handlers to serve the generated SVG(s) and the built frontend.
- **Frontend: React, via Vite** (`frontend/`). Chosen over staying plain for
  no reason beyond preference — the UI surface is still small (tabs, an SVG
  viewer, an SSE listener, click handling on `<a>` elements), so this is
  about ergonomics, not necessity. `npm run build` outputs static files to
  `frontend/dist`, which the Go binary pulls in via `go:embed` — so the
  frontend has to be built before `go build`/`go run` will work; there's no
  watch/rebuild wiring between the two processes yet. `vite.config.js`
  proxies `/api` to the Go server on `:8787` for local frontend development
  with HMR.
- **Version selection.** A config file (likely
  `~/.config/lilysvg/config.json`, with a per-project override) holds a list
  of `{label, path}` entries plus which one is active. On Windows, installs
  live at `C:\Program Files (x86)\lilypond-<version>\bin\lilypond.exe`
  (never on `PATH`), so the version number can be read straight out of the
  directory name and the list auto-populated on first run by globbing
  `lilypond-*`; macOS/Linux installs don't follow one consistent layout, so
  entries there are added manually. The web UI gets a version dropdown that
  hits a backend endpoint to change the active binary and kick off an
  immediate rebuild.

## Open questions

- **Process-per-build vs. warm process.** Spawning `lilypond` fresh on every
  save pays Guile/Scheme startup cost each time. Hacklily avoids this with a
  long-lived LilyPond process reading one request per line over stdin/stdout.
  Worth doing if rebuild latency is noticeable; adds complexity we might not
  need for small files.
- **Multi-page scores.** LilyPond's SVG backend emits one file per page.
  Need a continuous-scroll stacking approach in the frontend.
- **Compile errors.** How do we surface LilyPond syntax/compile errors in the
  browser instead of just silently failing to update?
- **Multi-file scores with shared includes** (e.g. a `common.ly` included by
  several parts). A change to the shared file needs to trigger rebuilds of
  everything that includes it, not just itself.
- **Editor integration beyond VS Code.** `vscode://` is the easy first case;
  anything else (e.g. a plain `file://` + line number) would need a different
  URI scheme or a local helper.
- **Output directory picker.** Plain text path input backed by the config
  file is the simplest option and fits "simple data piping." A native
  OS folder-browse dialog would be nicer but pulls in a per-OS dependency
  (no good pure-Go cross-platform option) — probably not worth it unless
  the text-path version turns out to be annoying in practice.

## Prior art considered

- **Frescobaldi** — the reference implementation for point-and-click; desktop
  Qt app, PDF/poppler-based. Source of the point-and-click mechanism we're
  reusing.
- **[velet5/lily](https://github.com/velet5/lily)** — VS Code extension,
  right shape (SVG preview, click-to-source, even a headless mode for coding
  agents) but very early (6 commits at time of writing) and not on the
  marketplace.
- **[Hacklily](https://github.com/jocelyn-stericker/hacklily)** — mature,
  production browser-based LilyPond editor, but built around in-browser
  editing synced to GitHub rather than watching local files, and self-hosting
  means running a Rust coordinator plus a pool of Docker containers. Wrong
  shape for this use case; the warm-process trick is worth borrowing though.
- **Verovio Humdrum Viewer** — different input language (Humdrum/MEI, not
  LilyPond), but the closest UX precedent for bidirectional click↔source
  highlighting in a pure-SVG-in-browser context.
- **Overleaf + SyncTeX** — same pattern (autobuild, source-mapped click to
  jump) in the LaTeX world, at production maturity. Good reference for how
  the click-to-jump UX should feel once this is past prototype stage.
