import { useCallback, useEffect, useState } from 'react'
import type { Instance } from '../api'
import { getProperties, updateProperties } from '../api'

export default function PropertiesModal({ instance, onClose }: { instance: Instance; onClose: () => void }) {
  const [content, setContent] = useState('')
  const [original, setOriginal] = useState('')
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [saved, setSaved] = useState(false)

  useEffect(() => {
    getProperties(instance.id)
      .then((res) => {
        setContent(res.content)
        setOriginal(res.content)
        setError(null)
      })
      .catch((err: unknown) => setError(err instanceof Error ? err.message : 'failed to load properties'))
      .finally(() => setLoading(false))
  }, [instance.id])

  const dirty = content !== original

  const requestClose = useCallback(() => {
    if (dirty && !window.confirm('Discard unsaved changes?')) {
      return
    }
    onClose()
  }, [dirty, onClose])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        requestClose()
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [requestClose])

  const onSave = async () => {
    setSaving(true)
    setError(null)
    try {
      await updateProperties(instance.id, content)
      setOriginal(content)
      setSaved(true)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'failed to save properties')
    } finally {
      setSaving(false)
    }
  }

  return (
    <div className="modal-backdrop" onClick={requestClose}>
      <div className="modal wide" onClick={(e) => e.stopPropagation()}>
        <div className="modal-head">
          <h2>server.properties — {instance.name}</h2>
          <button className="modal-close" onClick={requestClose} title="Close">
            ✕
          </button>
        </div>

        {error && <p className="error">{error}</p>}
        {saved && !dirty && <p className="notice">Saved. Restart the server for changes to take effect.</p>}

        {loading ? (
          <p className="muted">Loading…</p>
        ) : (
          <textarea
            className="props-editor"
            value={content}
            spellCheck={false}
            onChange={(e) => {
              setContent(e.target.value)
              setSaved(false)
            }}
          />
        )}

        <div className="modal-foot">
          <button onClick={onSave} disabled={loading || saving || !dirty}>
            {saving ? 'Saving…' : 'Save'}
          </button>
        </div>
      </div>
    </div>
  )
}
