import { useCallback, useEffect, useState } from 'react'
import type { FormEvent } from 'react'
import type { Role, User } from '../api'
import { createUser, currentUser, deleteUser, listUsers } from '../api'
import Avatar from '../components/Avatar'

export default function Users() {
  const [users, setUsers] = useState<User[]>([])
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState(false)
  const me = currentUser()

  const [username, setUsername] = useState('')
  const [name, setName] = useState('')
  const [role, setRole] = useState<Role>('customer')
  const [password, setPassword] = useState('')

  const reload = useCallback(() => {
    setLoading(true)
    listUsers()
      .then((res) => {
        setUsers(res.users ?? [])
        setError(null)
      })
      .catch((err: unknown) => setError(err instanceof Error ? err.message : 'failed to load users'))
      .finally(() => setLoading(false))
  }, [])

  useEffect(() => {
    reload()
  }, [reload])

  const onCreate = async (e: FormEvent) => {
    e.preventDefault()
    setError(null)
    setNotice(null)
    setBusy(true)
    try {
      await createUser({ username, name: name || undefined, role, password })
      setNotice(`user "${username}" created`)
      setUsername('')
      setName('')
      setRole('customer')
      setPassword('')
      reload()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'failed to create user')
    } finally {
      setBusy(false)
    }
  }

  const onDelete = async (u: User) => {
    if (!window.confirm(`Delete user "${u.username}"?`)) {
      return
    }
    setError(null)
    setNotice(null)
    try {
      await deleteUser(u.id)
      setNotice(`user "${u.username}" deleted`)
      reload()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'failed to delete user')
    }
  }

  return (
    <div className="page">
      <h1>User management</h1>

      <form className="card form" onSubmit={onCreate}>
        <h2>Add user</h2>
        <div className="form-row">
          <label>
            Username *
            <input
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              pattern="[A-Za-z0-9][A-Za-z0-9._-]{1,31}"
              title="Letters, digits, '.', '_' or '-' (2-32 chars)"
              required
            />
          </label>
          <label>
            Display name
            <input value={name} onChange={(e) => setName(e.target.value)} placeholder={username} />
          </label>
        </div>
        <div className="form-row">
          <label>
            Role
            <select value={role} onChange={(e) => setRole(e.target.value as Role)}>
              <option value="customer">customer</option>
              <option value="admin">admin</option>
            </select>
          </label>
          <label>
            Password *
            <input
              type="password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              minLength={8}
              required
            />
          </label>
        </div>
        <button type="submit" disabled={busy || !username || password.length < 8}>
          {busy ? 'Creating…' : 'Create user'}
        </button>
      </form>

      {error && <p className="error">{error}</p>}
      {notice && <p className="notice">{notice}</p>}

      {loading ? (
        <p className="muted">Loading…</p>
      ) : (
        <table>
          <thead>
            <tr>
              <th></th>
              <th>Username</th>
              <th>Name</th>
              <th>Role</th>
              <th>Created</th>
              <th></th>
            </tr>
          </thead>
          <tbody>
            {users.map((u) => (
              <tr key={u.id}>
                <td>
                  <Avatar user={u} size={28} />
                </td>
                <td>{u.username}</td>
                <td>{u.name}</td>
                <td>
                  <span className={`badge ${u.role === 'admin' ? 'ok' : ''}`}>{u.role}</span>
                </td>
                <td>{new Date(u.created_at).toLocaleDateString()}</td>
                <td className="actions">
                  {u.id !== me?.id && (
                    <button className="danger" onClick={() => onDelete(u)}>
                      Delete
                    </button>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </div>
  )
}
