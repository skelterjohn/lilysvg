# lilysvg

A fast feedback loop for editing LilyPond files: watch one or more `.ly` files, rebuild to SVG on change, and live-refresh a browser view. Click a note to jump to its spot in the source.

Not an editor, not a Frescobaldi replacement — just the render-and-refresh loop, so you can edit with whatever tool you want (including an AI assistant) without switching apps to see the result.

Status: early skeleton. See [docs/design.md](docs/design.md) for the current thinking — it's a living doc we're iterating on, not a spec.

## Running it

Requires Go, Node, and a `lilypond` binary (on `PATH`, auto-detected on
Windows under `C:\Program Files (x86)\lilypond-*`, or pass
`-lilypond /path/to/lilypond`).

The frontend (React, via Vite) is embedded into the Go binary at build time,
so it needs to be built once before `go build`/`go run` will work:

```
cd frontend && npm install && npm run build && cd ..
go run . path/to/score.ly [path/to/another.ly ...]
```

Then open `http://localhost:8787` (`-port` to change it). Each argument gets
its own tab; saving any watched `.ly` file rebuilds it and refreshes the open
tab automatically. There's a `testdata/hello.ly` fixture to try this against
without pointing it at real work.

Re-run `npm run build` after changing anything in `frontend/src` — there's no
watch mode wired up between the two yet, so the Go binary needs a rebuild to
pick up a new frontend build.

## License

MIT — see [LICENSE](LICENSE).
