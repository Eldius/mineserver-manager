import { useEffect, useState } from 'react'
import type { User } from '../api'
import { pictureURL } from '../api'

function initials(name: string): string {
  return name
    .split(/\s+/)
    .map((p) => p[0])
    .filter(Boolean)
    .slice(0, 2)
    .join('')
    .toUpperCase()
}

export default function Avatar({ user, size = 32 }: { user: User; size?: number }) {
  const [url, setUrl] = useState<string | null>(null)

  useEffect(() => {
    let alive = true
    if (user.has_picture) {
      pictureURL(user.id).then((u) => {
        if (alive) {
          setUrl(u)
        }
      })
    } else {
      setUrl(null)
    }
    return () => {
      alive = false
    }
  }, [user.id, user.has_picture])

  if (url) {
    return <img className="avatar" style={{ width: size, height: size }} src={url} alt={user.name} />
  }
  return (
    <span
      className="avatar avatar-fallback"
      style={{ width: size, height: size, fontSize: Math.round(size * 0.42) }}
    >
      {initials(user.name)}
    </span>
  )
}
