import { useCallback, useEffect, useRef, useState } from 'react'
import './App.css'

export default function App() {
  const [files, setFiles] = useState([])
  const [current, setCurrent] = useState(null)
  const [pages, setPages] = useState([])
  const [modalPath, setModalPath] = useState(null) // null = closed, string (possibly '') = open
  const viewerRef = useRef(null)

  const loadFiles = useCallback(async () => {
    const res = await fetch('/api/files')
    const data = await res.json()
    setFiles(data)
    setCurrent((prev) => prev ?? data[0]?.path ?? null)
    return data
  }, [])

  useEffect(() => {
    loadFiles()
  }, [loadFiles])

  useEffect(() => {
    const es = new EventSource('/api/events')
    let retry
    es.onmessage = () => loadFiles()
    es.onerror = () => {
      es.close()
      retry = setTimeout(() => window.location.reload(), 1000)
    }
    return () => {
      es.close()
      clearTimeout(retry)
    }
  }, [loadFiles])

  useEffect(() => {
    if (!current) {
      setPages([])
      return
    }
    const count = files.find((f) => f.path === current)?.pages ?? 0
    if (count === 0) {
      setPages([])
      return
    }
    let cancelled = false
    Promise.all(
      Array.from({ length: count }, (_, i) =>
        fetch('/api/svg?path=' + encodeURIComponent(current) + '&page=' + i).then((res) =>
          res.ok ? res.text() : '',
        ),
      ),
    ).then((texts) => {
      if (!cancelled) setPages(texts)
    })
    return () => {
      cancelled = true
    }
  }, [current, files])

  useEffect(() => {
    const viewer = viewerRef.current
    if (!viewer) return
    const bound = []
    for (const a of viewer.querySelectorAll('a')) {
      const href = a.getAttribute('xlink:href') || a.getAttribute('href')
      if (!href || !href.startsWith('textedit://')) continue
      a.style.cursor = 'pointer'
      const handler = (e) => {
        e.preventDefault()
        const target = toVSCodeURI(href)
        if (target) window.location.href = target
      }
      a.addEventListener('click', handler)
      bound.push([a, handler])
    }
    return () => {
      for (const [a, handler] of bound) a.removeEventListener('click', handler)
    }
  }, [pages])

  async function openPath(path) {
    const res = await fetch('/api/open', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ path }),
    })
    if (!res.ok) {
      throw new Error(await res.text())
    }
    const data = await res.json()
    await loadFiles()
    setCurrent(data.path)
    return data.path
  }

  async function closeTab(e, path) {
    e.stopPropagation()
    await fetch('/api/close', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ path }),
    })
    const data = await loadFiles()
    setCurrent((prev) => (prev === path ? (data[0]?.path ?? null) : prev))
  }

  async function pickFile() {
    // Only present when running inside the Wails desktop shell, which can
    // show a real native dialog and hand back a real path - a plain
    // browser tab has no way to do that (see OpenFileModal).
    const selectLyFile = window.go?.main?.App?.SelectLyFile
    if (!selectLyFile) {
      setModalPath('')
      return
    }
    try {
      const path = await selectLyFile()
      if (path) {
        await openPath(path)
      }
    } catch (err) {
      alert(err.message || String(err))
    }
  }

  function onDragOver(e) {
    e.preventDefault()
  }

  function onDrop(e) {
    e.preventDefault()
    const file = e.dataTransfer.files[0]
    if (!file) return
    // Regular (non-Electron) browsers don't expose a dropped file's absolute
    // path for security reasons - file.path only works in Electron-like
    // contexts. When it's missing, fall back to the modal pre-filled with
    // just the filename so the user only has to add the directory.
    if (file.path) {
      openPath(file.path).catch(() => {})
    } else {
      setModalPath(file.name)
    }
  }

  const info = files.find((f) => f.path === current)

  return (
    <div className="app" onDragOver={onDragOver} onDrop={onDrop}>
      <div className="tabs">
        {files.map((f) => (
          <div
            key={f.path}
            className={'tab' + (f.path === current ? ' active' : '') + (f.error ? ' error' : '')}
            onClick={() => setCurrent(f.path)}
          >
            <span className="tabLabel">{f.name}</span>
            <span className="tabClose" onClick={(e) => closeTab(e, f.path)}>
              ×
            </span>
          </div>
        ))}
        <div className="tabAdd" onClick={pickFile} title="Open a file">
          +
        </div>
      </div>
      {info?.error ? (
        <pre className="buildError">{info.error}</pre>
      ) : (
        <div className="viewer" ref={viewerRef}>
          {pages.map((p, i) => (
            <div className="page" key={i} dangerouslySetInnerHTML={{ __html: p }} />
          ))}
        </div>
      )}
      {modalPath !== null && (
        <OpenFileModal
          initialPath={modalPath}
          onClose={() => setModalPath(null)}
          onOpen={openPath}
        />
      )}
    </div>
  )
}

function OpenFileModal({ initialPath, onClose, onOpen }) {
  const [path, setPath] = useState(initialPath)
  const [error, setError] = useState('')
  const inputRef = useRef(null)

  useEffect(() => {
    inputRef.current?.focus()
    inputRef.current?.select()
  }, [])

  async function submit(e) {
    e.preventDefault()
    if (!path.trim()) {
      setError('Enter a file path')
      return
    }
    try {
      await onOpen(path.trim())
      onClose()
    } catch (err) {
      setError(err.message || 'Failed to open file')
    }
  }

  return (
    <div className="modalOverlay" onClick={onClose}>
      <form className="modal" onClick={(e) => e.stopPropagation()} onSubmit={submit}>
        <div className="modalTitle">Open a .ly file</div>
        <input
          ref={inputRef}
          type="text"
          value={path}
          onChange={(e) => {
            setPath(e.target.value)
            setError('')
          }}
          placeholder="path/to/score.ly"
        />
        {error && <div className="modalError">{error}</div>}
        <div className="modalActions">
          <button type="button" onClick={onClose}>
            Cancel
          </button>
          <button type="submit">Open</button>
        </div>
      </form>
    </div>
  )
}

function toVSCodeURI(href) {
  const m = href.match(/^textedit:\/\/(.+):(\d+):(\d+):(\d+)$/)
  if (!m) return null
  const [, path, line, col] = m
  return `vscode://file/${path}:${line}:${col}`
}
