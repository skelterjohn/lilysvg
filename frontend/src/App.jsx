import { useCallback, useEffect, useRef, useState } from 'react'
import './App.css'

export default function App() {
  const [files, setFiles] = useState([])
  const [current, setCurrent] = useState(null)
  const [svg, setSvg] = useState('')
  const viewerRef = useRef(null)

  const loadFiles = useCallback(async () => {
    const res = await fetch('/api/files')
    const data = await res.json()
    setFiles(data)
    setCurrent((prev) => prev ?? data[0]?.path ?? null)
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
    if (!current) return
    let cancelled = false
    fetch('/api/svg?path=' + encodeURIComponent(current) + '&page=0')
      .then((res) => (res.ok ? res.text() : Promise.reject(res)))
      .then((text) => {
        if (!cancelled) setSvg(text)
      })
      .catch(() => {
        if (!cancelled) setSvg('')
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
  }, [svg])

  const info = files.find((f) => f.path === current)

  return (
    <>
      <div className="tabs">
        {files.map((f) => (
          <div
            key={f.path}
            className={'tab' + (f.path === current ? ' active' : '') + (f.error ? ' error' : '')}
            onClick={() => setCurrent(f.path)}
          >
            {f.name}
          </div>
        ))}
      </div>
      {info?.error ? (
        <pre className="buildError">{info.error}</pre>
      ) : (
        <div className="viewer" ref={viewerRef} dangerouslySetInnerHTML={{ __html: svg }} />
      )}
    </>
  )
}

function toVSCodeURI(href) {
  const m = href.match(/^textedit:\/\/(.+):(\d+):(\d+):(\d+)$/)
  if (!m) return null
  const [, path, line, col] = m
  return `vscode://file/${path}:${line}:${col}`
}
