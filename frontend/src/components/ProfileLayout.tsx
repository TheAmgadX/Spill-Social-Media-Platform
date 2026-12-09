import type { CSSProperties, ReactNode } from 'react'
import type { PublicUser } from '../types'
import { Avatar } from './Avatar'

export type ProfileSection = 'posts' | 'followers' | 'following'

const PROFILE_SECTIONS: { id: ProfileSection; label: string }[] = [
  { id: 'posts', label: 'Posts' },
  { id: 'followers', label: 'Followers' },
  { id: 'following', label: 'Following' },
]

export function ProfileLayout({
  profile,
  activeSection,
  onSectionChange,
  action,
  avatar,
  children,
}: {
  profile: PublicUser
  activeSection: ProfileSection | null
  onSectionChange: (section: ProfileSection) => void
  action: ReactNode
  avatar?: ReactNode
  children: ReactNode
}) {
  const coverStyle: CSSProperties | undefined = profile.coverUrl
    ? { backgroundImage: `url(${profile.coverUrl})` }
    : profile.coverColor
      ? { background: `linear-gradient(135deg, ${profile.coverColor}, color-mix(in srgb, ${profile.coverColor} 65%, #000))` }
      : undefined

  return (
    <main className="page-content profile-layout">
      <section className="profile-card profile-layout-card" aria-labelledby="profile-name">
        <div className="profile-cover profile-layout-cover" style={coverStyle} aria-hidden="true" />
        <div className="profile-layout-main">
          <div className="profile-layout-avatar">
            {avatar ?? <Avatar user={profile} size="large" />}
          </div>
          <div className="profile-layout-identity">
            <h1 id="profile-name" className="profile-layout-name">{profile.displayName}</h1>
            <p className="profile-handle">@{profile.username}{profile.role === 'admin' && <span className="role-pill">Admin</span>}</p>
            <section className="profile-bio" aria-labelledby="profile-bio-heading">
              <h2 id="profile-bio-heading">Bio</h2>
              <p>{profile.bio ?? ''}</p>
            </section>
          </div>
          <div className="profile-layout-action">{action}</div>
          <div className="profile-metrics">
            <button type="button" className="profile-metric" aria-label="View followers" onClick={() => onSectionChange('followers')}>
              <strong>{profile.followerCount}</strong><span>Followers</span>
            </button>
            <button type="button" className="profile-metric" aria-label="View following" onClick={() => onSectionChange('following')}>
              <strong>{profile.followingCount}</strong><span>Following</span>
            </button>
          </div>
        </div>

        <div className="profile-layout-navigation">
          <nav className="profile-section-navigation" aria-label="Profile sections">
            {PROFILE_SECTIONS.map(({ id, label }) => (
              <button
                key={id}
                type="button"
                className={`profile-section-tab ${activeSection === id ? 'active' : ''}`}
                aria-current={activeSection === id ? 'page' : undefined}
                onClick={() => onSectionChange(id)}
              >
                {label}
              </button>
            ))}
          </nav>
        </div>
      </section>
      <div className="profile-layout-content">{children}</div>
    </main>
  )
}
