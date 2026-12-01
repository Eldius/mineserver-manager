import { useEffect, useRef, useState } from 'react'
import type { Instance } from '../api'
import { getLogs, tailLogs } from '../api'

const POLL_MS = 3000
// cap the rendered lines so a long-lived modal does not grow without bounds
const MAX_RENDERED_LINES = 5000

export default function LogsModal({ instance, onClose }: { instance: Instance; onClose: () => void }) {
  const [lines, setLines] = useState<string[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [follow, setFollow] = useState(true)
  const offsetRef = useRef(0)
  const viewRef = useRef<HTMLPreElement>(null)

  useEffect(() => {
    let cancelled = false
    let timer: number

    const poll = async () => {
      try {
        const res = await tailLogs(instance.id, offsetRef.current)
        if (cancelled) {
          return
        }
        if (res.offset < offsetRef.current) {
          // log was rotated/truncated: the server answered a fresh tail
          setLines(res.lines ?? [])
        } else if (res.lines && res.lines.length > 0) {
          setLines((prev) => [...prev, ...res.lines].slice(-MAX_RENDERED_LINES))
        }
        offsetRef.current = res.offset
        setError(null)
      } catch (err) {
        if (!cancelled) {
          setError(err instanceof Error ? err.message : 'failed to load logs')
        }
      }
      if (!cancelled) {
        timer = window.setTimeout(poll, POLL_MS)
      }
    }

    getLogs(instance.id, 200)
      .then((res) => {
        if (cancelled) {
          return
        }
        setLines(res.lines ?? [])
        offsetRef.current = res.offset
        setError(null)
        timer = window.setTimeout(poll, POLL_MS)
      })
      .catch((err: unknown) => {
        if (!cancelled) {
          setError(err instanceof Error ? err.message : 'failed to load logs')
        }
      })
      .finally(() => {
        if (!cancelled) {
          setLoading(false)
        }
      })

    return () => {
      cancelled = true
      window.clearTimeout(timer)
    }
  }, [instance.id])

  useEffect(() => {
    if (follow && viewRef.current) {
      viewRef.current.scrollTop = viewRef.current.scrollHeight
    }
  }, [lines, follow])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        onClose()
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [onClose])

  return (
    <div className="modal-backdrop" onClick={onClose}>
      <div className="modal wide" onClick={(e) => e.stopPropagation()}>
        <div className="modal-head">
          <h2>server.log — {instance.name}</h2>
          <button className="modal-close" onClick={onClose} title="Close">
            ✕
          </button>
        </div>

        {error && <p className="error">{error}</p>}
        {loading ? (
          <p className="muted">Loading…</p>
        ) : lines.length === 0 ? (
          <p className="muted">Log is empty (the server writes to it on start).</p>
        ) : (
          <pre className="log-view" ref={viewRef}>
            {lines.join('\n')}
          </pre>
        )}

        <div className="modal-foot">
          <label className="follow">
            <input type="checkbox" checked={follow} onChange={(e) => setFollow(e.target.checked)} />
            Follow
          </label>
        </div>
      </div>
    </div>
  )
}
