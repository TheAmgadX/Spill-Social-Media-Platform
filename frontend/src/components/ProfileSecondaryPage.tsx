import type { ReactNode } from 'react'
import { Link } from 'react-router-dom'
import type { PublicUser } from '../types'
import { Avatar } from './Avatar'
import { Icon } from './Icon'

export function ProfileSecondaryPage({
  title,
  description,
  onBack,
  children,
  className = '',
}: {
  title: string
  description?: string
  onBack?: () => void
  children: ReactNode
  className?: string
}) {
  return (
    <section className={`profile-secondary-page ${className}`} aria-labelledby="profile-secondary-title">
      <header className="profile-secondary-header">
        {onBack && (
          <button type="button" className="profile-secondary-back" onClick={onBack}>
            <Icon name="arrow-left" size={15} />
            <span>Back to posts</span>
          </button>
        )}
        <div>
          <p className="eyebrow">Profile</p>
          <h2 id="profile-secondary-title">{title}</h2>
          {description && <p className="profile-secondary-description">{description}</p>}
        </div>
      </header>
      <div className="profile-secondary-content">{children}</div>
    </section>
  )
}

export function ProfileAccountRow({
  user,
  followsYou = false,
  trailing,
}: {
  user: PublicUser
  followsYou?: boolean
  trailing?: ReactNode
}) {
  return (
    <article className="profile-account-row">
      <Link to={`/u/${encodeURIComponent(user.username)}`} className="profile-account-identity">
        <Avatar user={user} size="medium" />
        <span className="profile-account-copy">
          <strong>{user.displayName}</strong>
          <span>@{user.username}{followsYou ? ' · follows you' : ''}</span>
        </span>
      </Link>
      {trailing && <div className="profile-account-trailing">{trailing}</div>}
    </article>
  )
}
