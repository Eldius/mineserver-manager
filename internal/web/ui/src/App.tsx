import { useEffect, useState } from 'react'
import type { ReactNode } from 'react'
import { Link, Navigate, Route, Routes, useNavigate } from 'react-router-dom'
import type { User } from './api'
import { currentUser, getMe, logout, onUserChange, setCurrentUser } from './api'
import Avatar from './components/Avatar'
import Install from './pages/Install'
import Instances from './pages/Instances'
import Login from './pages/Login'
import Profile from './pages/Profile'
import Users from './pages/Users'

function RequireAuth({ children }: { children: ReactNode }) {
  if (!currentUser()) {
    return <Navigate to="/login" replace />
  }
  return children
}

function RequireAdmin({ children }: { children: ReactNode }) {
  const user = currentUser()
  if (!user) {
    return <Navigate to="/login" replace />
  }
  if (user.role !== 'admin') {
    return <Navigate to="/" replace />
  }
  return children
}

function Layout({ children }: { children: ReactNode }) {
  const navigate = useNavigate()
  const [user, setUser] = useState<User | null>(currentUser())

  useEffect(() => {
    // keep the nav in sync with profile edits and refresh the cached
    // user from the server on load
    const off = onUserChange(() => setUser(currentUser()))
    getMe()
      .then(setCurrentUser)
      .catch(() => {})
    return off
  }, [])

  const onLogout = () => {
    logout()
    navigate('/login')
  }

  return (
    <div className="layout">
      <header className="topbar">
        <span className="brand">⛏ mineserver manager</span>
        <nav>
          <Link to="/">Instances</Link>
          <Link to="/install">Install</Link>
          {user?.role === 'admin' && <Link to="/users">Users</Link>}
          <Link to="/profile">Profile</Link>
          <button className="link" onClick={onLogout}>
            Logout
          </button>
        </nav>
        {user && (
          <span className="whoami" title={`${user.username} (${user.role})`}>
            <Avatar user={user} size={28} />
            <span>{user.name}</span>
          </span>
        )}
      </header>
      <main>{children}</main>
    </div>
  )
}

export default function App() {
  return (
    <Routes>
      <Route path="/login" element={<Login />} />
      <Route
        path="/"
        element={
          <RequireAuth>
            <Layout>
              <Instances />
            </Layout>
          </RequireAuth>
        }
      />
      <Route
        path="/install"
        element={
          <RequireAuth>
            <Layout>
              <Install />
            </Layout>
          </RequireAuth>
        }
      />
      <Route
        path="/users"
        element={
          <RequireAdmin>
            <Layout>
              <Users />
            </Layout>
          </RequireAdmin>
        }
      />
      <Route
        path="/profile"
        element={
          <RequireAuth>
            <Layout>
              <Profile />
            </Layout>
          </RequireAuth>
        }
      />
      <Route path="*" element={<Navigate to="/" replace />} />
    </Routes>
  )
}
