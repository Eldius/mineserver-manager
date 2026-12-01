import { useState } from 'react'
import type { FormEvent } from 'react'
import { useNavigate } from 'react-router-dom'
import type { User } from '../api'
import { changePassword, currentUser, logout, onUserChange, setCurrentUser, updateMe, uploadPicture } from '../api'
import Avatar from '../components/Avatar'
import { useEffect } from 'react'

export default function Profile() {
  const [user, setUser] = useState<User | null>(currentUser())
  const [name, setName] = useState(user?.name ?? '')
  const [profileMsg, setProfileMsg] = useState<string | null>(null)
  const [pictureMsg, setPictureMsg] = useState<string | null>(null)
  const [passwordMsg, setPasswordMsg] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [currentPassword, setCurrentPassword] = useState('')
  const [newPassword, setNewPassword] = useState('')
  const [confirmPassword, setConfirmPassword] = useState('')
  const navigate = useNavigate()

  useEffect(() => onUserChange(() => setUser(currentUser())), [])

  if (!user) {
    return null
  }

  const onSaveName = async (e: FormEvent) => {
    e.preventDefault()
    setError(null)
    setProfileMsg(null)
    setBusy(true)
    try {
      setCurrentUser(await updateMe(name))
      setProfileMsg('profile updated')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'failed to update profile')
    } finally {
      setBusy(false)
    }
  }

  const onPicture = async (file: File | undefined) => {
    if (!file) {
      return
    }
    setError(null)
    setPictureMsg(null)
    setBusy(true)
    try {
      setCurrentUser(await uploadPicture(file))
      setPictureMsg('picture updated')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'failed to upload picture')
    } finally {
      setBusy(false)
    }
  }

  const onChangePassword = async (e: FormEvent) => {
    e.preventDefault()
    setError(null)
    setPasswordMsg(null)
    if (newPassword !== confirmPassword) {
      setError('new passwords do not match')
      return
    }
    setBusy(true)
    try {
      await changePassword(currentPassword, newPassword)
      // the server invalidates all tokens on password change
      logout()
      navigate('/login')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'failed to change password')
      setBusy(false)
    }
  }

  return (
    <div className="page">
      <h1>Your profile</h1>

      <div className="card form">
        <div className="profile-head">
          <Avatar user={user} size={72} />
          <div>
            <strong>{user.username}</strong>
            <p className="muted">
              {user.role} · member since {new Date(user.created_at).toLocaleDateString()}
            </p>
          </div>
        </div>

        <form onSubmit={onSaveName} className="form-inline">
          <label>
            Display name
            <input value={name} onChange={(e) => setName(e.target.value)} required />
          </label>
          <button type="submit" disabled={busy || !name}>
            Save
          </button>
        </form>
        {profileMsg && <p className="notice">{profileMsg}</p>}

        <label>
          Profile picture (png, jpeg, gif or webp — max 5 MiB)
          <input
            type="file"
            accept="image/png,image/jpeg,image/gif,image/webp"
            onChange={(e) => onPicture(e.target.files?.[0])}
            disabled={busy}
          />
        </label>
        {pictureMsg && <p className="notice">{pictureMsg}</p>}
      </div>

      <form className="card form" onSubmit={onChangePassword}>
        <h2>Change password</h2>
        <p className="muted">You will be logged out after changing it.</p>
        <label>
          Current password
          <input
            type="password"
            value={currentPassword}
            onChange={(e) => setCurrentPassword(e.target.value)}
            required
          />
        </label>
        <label>
          New password (min 8 characters)
          <input
            type="password"
            value={newPassword}
            onChange={(e) => setNewPassword(e.target.value)}
            minLength={8}
            required
          />
        </label>
        <label>
          Confirm new password
          <input
            type="password"
            value={confirmPassword}
            onChange={(e) => setConfirmPassword(e.target.value)}
            minLength={8}
            required
          />
        </label>
        <button type="submit" disabled={busy || !currentPassword || newPassword.length < 8}>
          Change password
        </button>
        {passwordMsg && <p className="notice">{passwordMsg}</p>}
      </form>

      {error && <p className="error">{error}</p>}
    </div>
  )
}
