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
- Click a note in the rendered SVG → jump to that line/column in VS Code.
  LilyPond's point-and-click already embeds `textedit://<file>:<line>:<col>`
  as the `href` on each SVG `<a>`; the frontend rewrites/opens that as
  `vscode://file/<path>:<line>:<col>`, which the OS hands to VS Code directly.
  No round-trip through the backend needed for this specific feature.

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
  - A websocket connection per open browser tab to push "rebuilt, reload"
    events.
  - Plain HTTP handlers to serve the generated SVG(s) and any static
    frontend assets.
- **Frontend:** TBD, leaning toward staying plain (vanilla JS/HTML) rather
  than pulling in a framework — the UI surface is small (render SVG, listen
  for reload, handle clicks on `<a>` elements).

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
