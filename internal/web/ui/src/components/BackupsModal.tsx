import { useCallback, useEffect, useState } from 'react'
import type { BackupFile, Instance } from '../api'
import { downloadBackup, listBackups } from '../api'

function formatBytes(bytes: number): string {
  if (bytes < 1024) {
    return `${bytes} B`
  }
  const units = ['KiB', 'MiB', 'GiB']
  let value = bytes
  let unit = -1
  do {
    value /= 1024
    unit++
  } while (value >= 1024 && unit < units.length - 1)
  return `${value.toFixed(1)} ${units[unit]}`
}

export default function BackupsModal({ instance, onClose }: { instance: Instance; onClose: () => void }) {
  const [backups, setBackups] = useState<BackupFile[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [busyFile, setBusyFile] = useState<string | null>(null)

  const reload = useCallback(() => {
    setLoading(true)
    listBackups(instance.id)
      .then((res) => {
        setBackups(res.backups ?? [])
        setError(null)
      })
      .catch((err: unknown) => setError(err instanceof Error ? err.message : 'failed to load backups'))
      .finally(() => setLoading(false))
  }, [instance.id])

  useEffect(() => {
    reload()
  }, [reload])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        onClose()
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [onClose])

  const onDownload = async (file: string) => {
    setBusyFile(file)
    setError(null)
    try {
      await downloadBackup(instance.id, file)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'download failed')
    } finally {
      setBusyFile(null)
    }
  }

  return (
    <div className="modal-backdrop" onClick={onClose}>
      <div className="modal" onClick={(e) => e.stopPropagation()}>
        <div className="modal-head">
          <h2>
            Backups — {instance.name}
          </h2>
          <button className="modal-close" onClick={onClose} title="Close">
            ✕
          </button>
        </div>

        {error && <p className="error">{error}</p>}
        {loading ? (
          <p className="muted">Loading…</p>
        ) : backups.length === 0 ? (
          <p className="muted">No backups for this instance yet.</p>
        ) : (
          <table>
            <thead>
              <tr>
                <th>Timestamp</th>
                <th>Size</th>
                <th></th>
              </tr>
            </thead>
            <tbody>
              {backups.map((b) => (
                <tr key={b.file}>
                  <td title={b.file}>{new Date(b.timestamp).toLocaleString()}</td>
                  <td>{formatBytes(b.size)}</td>
                  <td className="actions">
                    <button onClick={() => onDownload(b.file)} disabled={busyFile === b.file}>
                      {busyFile === b.file ? 'Downloading…' : 'Download'}
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}

        <div className="modal-foot">
          <button onClick={reload} disabled={loading}>
            Refresh
          </button>
        </div>
      </div>
    </div>
  )
}
