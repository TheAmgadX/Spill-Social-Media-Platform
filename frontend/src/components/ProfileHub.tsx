import { useCallback, useEffect, useState, type ChangeEvent, type FormEvent, type ReactElement } from 'react'
import { Link, useParams } from 'react-router-dom'
import { api, ApiError } from '../services/api'
import {
  COVER_PRESETS,
  blockUser,
  canEditPost,
  clearActivity,
  getActivity,
  getBlocked,
  getDeletedPosts,
  getHiddenPosts,
  getProfileExtras,
  hidePost,
  logActivity,
  rememberDeletedPost,
  saveProfileExtras,
  sendFeedback,
  unblockUser,
  unhidePost,
  type AvatarStyle,
  type CoverPreset,
  type ProfileExtras,
} from '../services/profile-extras'
import { useAuth } from '../services/useAuth'
import type { Post, PrivateUser, PublicUser } from '../types'
import { Avatar } from './Avatar'
import { FireworksLayer } from './FireworksLayer'

type HubTab = 'posts' | 'edit' | 'settings' | 'history' | 'followers' | 'following'
type SettingsTab = 'deleted' | 'hidden' | 'blocked' | 'about' | 'contact'

function formatDate(value: string): string {
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? '' : date.toLocaleString()
}

function initialsOf(user: Pick<PublicUser, 'displayName' | 'username'>): string {
  const fromName = user.displayName?.split(/\s+/).map((part) => part[0]).join('').slice(0, 2).toUpperCase()
  return fromName || user.username.slice(0, 2).toUpperCase() || '?'
}

function resizeImage(file: File, maxSide: number): Promise<string> {
  return new Promise((resolve, reject) => {
    const url = URL.createObjectURL(file)
    const image = new Image()
    image.onload = () => {
      const scale = Math.min(1, maxSide / Math.max(image.width, image.height))
      const canvas = document.createElement('canvas')
      canvas.width = Math.max(1, Math.round(image.width * scale))
      canvas.height = Math.max(1, Math.round(image.height * scale))
      const context = canvas.getContext('2d')
      URL.revokeObjectURL(url)
      if (!context) {
        reject(new Error('Could not read that image.'))
        return
      }
      context.drawImage(image, 0, 0, canvas.width, canvas.height)
      resolve(canvas.toDataURL('image/jpeg', 0.82))
    }
    image.onerror = () => {
      URL.revokeObjectURL(url)
      reject(new Error('Could not read that image. Choose a JPEG, PNG or WebP picture.'))
    }
    image.src = url
  })
}

function Silhouette() {
  return (
    <svg className="silhouette" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
      <circle cx="12" cy="8" r="4" />
      <path d="M4 21c0-4.4 3.6-8 8-8s8 3.6 8 8z" />
    </svg>
  )
}

function ProfileAvatar({ user, extras, className }: { user: Pick<PublicUser, 'displayName' | 'username' | 'avatarUrl'>; extras: ProfileExtras; className: string }) {
  const picture = extras.avatarImage ?? (extras.avatarStyle === 'initials' ? user.avatarUrl : null)
  if (picture) return <div className={className}><img src={picture} alt="" /></div>
  if (extras.avatarStyle === 'purple-person') return <div className={`${className} is-purple`}><Silhouette /></div>
  if (extras.avatarStyle === 'olive-person') return <div className={`${className} is-olive`}><Silhouette /></div>
  return <div className={className}>{initialsOf(user)}</div>
}

/* Shows the full profile design for your own profile, and Ahmed's page for everyone else's. */
export function ProfileSwitch({ fallback }: { fallback: ReactElement }) {
  const { username = '' } = useParams()
  const { user } = useAuth()
  if (user && user.username.toLowerCase() === username.toLowerCase()) return <ProfileHub user={user} />
  return fallback
}

function useOwnPosts(userId: string) {
  const [items, setItems] = useState<Post[]>([])
  const [cursor, setCursor] = useState<string | null>(null)
  const [hasMore, setHasMore] = useState(false)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)

  const load = useCallback(async (next: string | null) => {
    setLoading(true)
    setError(null)
    try {
      const page = await api.getUserPosts(userId, next)
      const hidden = new Set(getHiddenPosts(userId).map((post) => post.id))
      const fresh = page.data.filter((post) => !hidden.has(post.id))
      setItems((current) => (next ? [...current, ...fresh] : fresh))
      setCursor(page.pagination.nextCursor)
      setHasMore(page.pagination.hasMore)
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : 'Could not load posts.')
    } finally {
      setLoading(false)
    }
  }, [userId])

  useEffect(() => {
    void load(null)
  }, [load])

  return { items, setItems, hasMore, loading, error, loadMore: () => load(cursor) }
}

function ProfileHub({ user }: { user: PrivateUser }) {
  const [tab, setTab] = useState<HubTab>('posts')
  const [extras, setExtras] = useState<ProfileExtras>(() => getProfileExtras(user.id))
  const posts = useOwnPosts(user.id)

  const postCount = `${posts.items.length}${posts.hasMore ? '+' : ''}`
  const coverStyle = extras.coverImage ? { backgroundImage: `url(${extras.coverImage})` } : undefined

  return (
    <div className="yp">
      <header className="page-header">
        <div>
          <div className="eyebrow">A SPILL PROFILE</div>
          <h1>Profile</h1>
        </div>
        <span className="muted">#{user.username}</span>
      </header>

      <section className="card profile-shell-card">
        <div className={`profile-cover cover-${extras.coverPreset}`} style={coverStyle}>
          <span className="cover-label">SPILL / PROFILE</span>
        </div>
        <div className="profile-body-wrap">
          <ProfileAvatar user={user} extras={extras} className="avatar-profile" />
          <div className="profile-meta">
            <h2>{user.displayName}</h2>
            <p className="muted">@{user.username}</p>
            <p className="bio-text">{extras.bio || 'Sharing thoughts on Spill.'}</p>
            <div className="stats-row mt-8">
              <button type="button" className={`stat-link-btn ${tab === 'followers' ? 'active' : ''}`} onClick={() => setTab('followers')}>
                <strong>{user.followerCount}</strong> Followers
              </button>
              <button type="button" className={`stat-link-btn ${tab === 'following' ? 'active' : ''}`} onClick={() => setTab('following')}>
                <strong>{user.followingCount}</strong> Following
              </button>
              <button type="button" className={`stat-link-btn ${tab === 'posts' ? 'active' : ''}`} onClick={() => setTab('posts')}>
                <strong>{postCount}</strong> Posts
              </button>
            </div>
          </div>
        </div>
        <div className="sub-tabs">
          {([['posts', 'Posts'], ['edit', 'Edit Profile'], ['settings', 'Settings'], ['history', 'History']] as const).map(([id, label]) => (
            <button key={id} type="button" className={`sub-tab ${tab === id ? 'active' : ''}`} onClick={() => setTab(id)}>{label}</button>
          ))}
        </div>
      </section>

      <div className="mt-16">
        {tab === 'posts' && <PostsPanel user={user} extras={extras} posts={posts} />}
        {tab === 'edit' && <EditProfilePanel user={user} extras={extras} onSaved={setExtras} />}
        {tab === 'settings' && <SettingsPanel user={user} onUnhide={(post) => posts.setItems((current) => [post, ...current])} />}
        {tab === 'history' && <HistoryPanel userId={user.id} />}
        {tab === 'followers' && <FollowList kind="followers" user={user} />}
        {tab === 'following' && <FollowList kind="following" user={user} />}
      </div>
    </div>
  )
}

/* ---------- Posts ---------- */

function PostsPanel({ user, extras, posts }: { user: PrivateUser; extras: ProfileExtras; posts: ReturnType<typeof useOwnPosts> }) {
  const { items, setItems, hasMore, loading, error, loadMore } = posts

  return (
    <div className="stack">
      {error && <div className="card"><p className="status">{error}</p></div>}
      {!loading && !error && items.length === 0 && (
        <div className="card center"><h3>No posts yet</h3><p className="muted">Posts you share will appear here.</p></div>
      )}
      {items.map((post) => (
        <ProfilePostCard
          key={post.id}
          post={post}
          user={user}
          extras={extras}
          onChange={(next) => setItems((current) => current.map((item) => (item.id === next.id ? next : item)))}
          onRemove={(id) => setItems((current) => current.filter((item) => item.id !== id))}
        />
      ))}
      {loading && <p className="muted center">Loading…</p>}
      {hasMore && !loading && <button type="button" className="btn-quiet load-more" onClick={() => void loadMore()}>Load more</button>}
    </div>
  )
}

function ProfilePostCard({ post, user, extras, onChange, onRemove }: {
  post: Post
  user: PrivateUser
  extras: ProfileExtras
  onChange: (post: Post) => void
  onRemove: (postId: string) => void
}) {
  const [editing, setEditing] = useState(false)
  const [draft, setDraft] = useState(post.body)
  const [busy, setBusy] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const [error, setError] = useState('')
  const editable = canEditPost(post)

  async function run(action: () => Promise<void>) {
    setBusy(true)
    setError('')
    try {
      await action()
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : 'Something went wrong.')
    } finally {
      setBusy(false)
    }
  }

  const toggleLike = () => run(async () => {
    const next = !post.liked
    await api.likePost(post.id, next)
    onChange({ ...post, liked: next, likeCount: Math.max(0, post.likeCount + (next ? 1 : -1)) })
  })

  const saveEdit = () => run(async () => {
    const body = draft.trim()
    if (!body) throw new Error('A post cannot be empty.')
    const updated = await api.updatePost(post.id, body)
    onChange({ ...post, ...updated })
    logActivity(user.id, 'Edited a post')
    setEditing(false)
  })

  const remove = () => run(async () => {
    await api.deletePost(post.id)
    rememberDeletedPost(user.id, post)
    onRemove(post.id)
  })

  function hide() {
    hidePost(user.id, post)
    onRemove(post.id)
  }

  return (
    <article className="post-card">
      <div className="post-header">
        <div className="post-author-wrap">
          <ProfileAvatar user={user} extras={extras} className="avatar-sm" />
          <div>
            <div className="post-author">{user.displayName}</div>
            <div className="post-handle">@{user.username} · {formatDate(post.createdAt)}</div>
          </div>
        </div>
        <div className="post-header-actions">
          {editable && !editing && <button type="button" className="btn-quiet" onClick={() => { setDraft(post.body); setEditing(true) }}>Edit</button>}
          <button type="button" className="btn-quiet" onClick={hide}>Hide</button>
          {confirming ? (
            <>
              <button type="button" className="btn-danger-quiet" disabled={busy} onClick={() => void remove()}>Confirm delete</button>
              <button type="button" className="btn-quiet" onClick={() => setConfirming(false)}>Cancel</button>
            </>
          ) : (
            <button type="button" className="btn-danger-quiet" onClick={() => setConfirming(true)}>Delete</button>
          )}
        </div>
      </div>

      {editing ? (
        <div className="stack">
          <textarea value={draft} maxLength={2000} onChange={(event) => setDraft(event.target.value)} />
          <div className="row">
            <button type="button" className="btn-primary" disabled={busy} onClick={() => void saveEdit()}>Save</button>
            <button type="button" className="btn-quiet" onClick={() => setEditing(false)}>Cancel</button>
          </div>
        </div>
      ) : (
        <p className="post-body">{post.body}</p>
      )}
      {error && <p className="status">{error}</p>}

      <div className="post-actions">
        <button type="button" className={`action-btn ${post.liked ? 'liked' : ''}`} disabled={busy} onClick={() => void toggleLike()} aria-pressed={Boolean(post.liked)}>
          <svg className="heart-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" aria-hidden="true">
            <path d="M12 21s-7-4.35-9.5-8.5C.5 9 2.5 5 6.5 5c2 0 3.5 1 5.5 3 2-2 3.5-3 5.5-3 4 0 6 4 4 7.5C19 16.65 12 21 12 21z" />
          </svg>
          {post.likeCount}
        </button>
        <span className="action-btn">Comments {post.commentCount}</span>
        <span className="action-btn">Shares {post.shareCount}</span>
      </div>
    </article>
  )
}

/* ---------- Edit profile ---------- */

function EditProfilePanel({ user, extras, onSaved }: { user: PrivateUser; extras: ProfileExtras; onSaved: (next: ProfileExtras) => void }) {
  const { updateCurrentUser } = useAuth()
  const [displayName, setDisplayName] = useState(user.displayName)
  const [handle, setHandle] = useState(user.username)
  const [bio, setBio] = useState(extras.bio)
  const [avatarStyle, setAvatarStyle] = useState<AvatarStyle>(extras.avatarStyle)
  const [avatarImage, setAvatarImage] = useState<string | null>(extras.avatarImage)
  const [avatarFile, setAvatarFile] = useState<File | null>(null)
  const [coverPreset, setCoverPreset] = useState<CoverPreset>(extras.coverPreset)
  const [coverImage, setCoverImage] = useState<string | null>(extras.coverImage)
  const [status, setStatus] = useState('')
  const [busy, setBusy] = useState(false)
  const [handleMessage, setHandleMessage] = useState<{ text: string; tone: 'available' | 'taken' | '' }>({ text: '', tone: '' })

  useEffect(() => {
    const candidate = handle.trim().toLowerCase()
    const own = user.username.toLowerCase()
    if (!candidate || candidate === own) {
      setHandleMessage({ text: '', tone: '' })
      return undefined
    }
    if (!/^[a-z0-9_]{3,20}$/.test(candidate)) {
      setHandleMessage({ text: 'Use 3 to 20 lowercase letters, numbers or underscores.', tone: '' })
      return undefined
    }
    let cancelled = false
    const timer = window.setTimeout(async () => {
      try {
        await api.getProfile(candidate)
        if (!cancelled) setHandleMessage({ text: `@${candidate} is taken`, tone: 'taken' })
      } catch (caught) {
        if (cancelled) return
        setHandleMessage(caught instanceof ApiError && caught.status === 404
          ? { text: `@${candidate} is available`, tone: 'available' }
          : { text: 'Could not check right now.', tone: '' })
      }
    }, 400)
    return () => {
      cancelled = true
      window.clearTimeout(timer)
    }
  }, [handle, user.username])

  async function pickAvatar(event: ChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0]
    event.target.value = ''
    if (!file) return
    try {
      setAvatarImage(await resizeImage(file, 256))
      setAvatarFile(file)
      setStatus('')
    } catch (caught) {
      setStatus(caught instanceof Error ? caught.message : 'Could not read that image.')
    }
  }

  async function pickCover(event: ChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0]
    event.target.value = ''
    if (!file) return
    try {
      setCoverImage(await resizeImage(file, 1100))
      setStatus('')
    } catch (caught) {
      setStatus(caught instanceof Error ? caught.message : 'Could not read that image.')
    }
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const name = displayName.trim()
    if (!name) {
      setStatus('Display name cannot be empty.')
      return
    }
    setBusy(true)
    setStatus('')
    const notes: string[] = []
    let localAvatar = avatarImage
    try {
      let avatarAssetId: string | undefined
      if (avatarFile) {
        try {
          const asset = await api.uploadImage(avatarFile, 'avatar')
          avatarAssetId = asset.id
          localAvatar = null
        } catch {
          notes.push('Photo upload is not available on this setup, so the photo is saved on this device only.')
        }
      }
      if (name !== user.displayName || avatarAssetId) {
        const updated = await api.updateMe({ displayName: name, ...(avatarAssetId ? { avatarAssetId } : {}) })
        updateCurrentUser(updated)
      }
      const next: ProfileExtras = { bio: bio.trim(), coverPreset, coverImage, avatarStyle, avatarImage: localAvatar }
      if (saveProfileExtras(user.id, next)) onSaved(next)
      else notes.push('Your pictures are too big to store here. Try smaller ones.')
      if (handle.trim().toLowerCase() !== user.username.toLowerCase()) notes.push('Changing the username needs backend support, so it was not changed.')
      setAvatarFile(null)
      setStatus(['Profile saved.', ...notes].join(' '))
    } catch (caught) {
      setStatus(caught instanceof Error ? caught.message : 'Could not save your profile.')
    } finally {
      setBusy(false)
    }
  }

  const avatarChoices: { id: AvatarStyle; label: string; tone: string }[] = [
    { id: 'initials', label: 'Initials', tone: '' },
    { id: 'purple-person', label: 'Purple Silhouette', tone: 'is-purple' },
    { id: 'olive-person', label: 'Olive Silhouette', tone: 'is-olive' },
  ]

  return (
    <form className="card stack" onSubmit={(event) => void submit(event)}>
      <div className="eyebrow">Edit Profile</div>

      <div>
        <label className="field-label">Choose Avatar Style</label>
        <div className="avatar-choices mt-8">
          {avatarChoices.map((choice) => (
            <button
              key={choice.id}
              type="button"
              className={`avatar-choice ${avatarStyle === choice.id && !avatarImage ? 'active' : ''}`}
              onClick={() => { setAvatarStyle(choice.id); setAvatarImage(null); setAvatarFile(null) }}
            >
              {choice.tone && <span className={`mini-silhouette ${choice.tone}`}><Silhouette /></span>}
              {choice.label}
            </button>
          ))}
          <label className="btn-quiet file-label">
            <span>Upload Photo</span>
            <input type="file" accept="image/jpeg,image/png,image/webp" hidden onChange={(event) => void pickAvatar(event)} />
          </label>
        </div>
      </div>

      <div>
        <label className="field-label">Cover Background</label>
        <div className="cover-choices mt-8">
          {COVER_PRESETS.map((preset) => (
            <button
              key={preset.id}
              type="button"
              className={`cover-choice ${coverPreset === preset.id && !coverImage ? 'active' : ''}`}
              onClick={() => { setCoverPreset(preset.id); setCoverImage(null) }}
            >
              <span className={`swatch ${preset.swatch}`} />
              <span>{preset.label}</span>
            </button>
          ))}
          <label className="btn-quiet file-label">
            <span>Upload Cover</span>
            <input type="file" accept="image/jpeg,image/png,image/webp" hidden onChange={(event) => void pickCover(event)} />
          </label>
        </div>
      </div>

      <div>
        <label className="field-label" htmlFor="yp-name">Display Name</label>
        <input id="yp-name" type="text" required maxLength={50} value={displayName} onChange={(event) => setDisplayName(event.target.value)} />
      </div>

      <div>
        <label className="field-label" htmlFor="yp-handle">Username (@handle)</label>
        <input id="yp-handle" type="text" required maxLength={20} value={handle} onChange={(event) => setHandle(event.target.value.toLowerCase())} />
        {handleMessage.text && <p className={`handle-msg ${handleMessage.tone}`}>{handleMessage.text}</p>}
      </div>

      <div>
        <label className="field-label" htmlFor="yp-bio">Bio</label>
        <input id="yp-bio" type="text" maxLength={160} value={bio} onChange={(event) => setBio(event.target.value)} />
      </div>

      <div className="row between">
        <span className="status" role="status">{status}</span>
        <button type="submit" className="btn-primary" disabled={busy}>{busy ? 'Saving…' : 'Save Changes'}</button>
      </div>
    </form>
  )
}

/* ---------- Settings ---------- */

function SettingsPanel({ user, onUnhide }: { user: PrivateUser; onUnhide: (post: Post) => void }) {
  const [section, setSection] = useState<SettingsTab>('deleted')
  const pills: { id: SettingsTab; label: string }[] = [
    { id: 'deleted', label: 'Deleted Posts' },
    { id: 'hidden', label: 'Hidden for Me' },
    { id: 'blocked', label: 'Blocked Accounts' },
    { id: 'about', label: 'About Us' },
    { id: 'contact', label: 'Contact Us' },
  ]

  return (
    <div>
      <div className="card">
        <div className="eyebrow">Settings</div>
        <div className="settings-menu mt-12">
          {pills.map((pill) => (
            <button key={pill.id} type="button" className={`settings-pill ${section === pill.id ? 'active' : ''}`} onClick={() => setSection(pill.id)}>{pill.label}</button>
          ))}
        </div>
      </div>
      <div className="mt-16">
        {section === 'deleted' && <DeletedPosts userId={user.id} />}
        {section === 'hidden' && <HiddenPosts userId={user.id} onUnhide={onUnhide} />}
        {section === 'blocked' && <BlockedAccounts userId={user.id} />}
        {section === 'about' && <AboutUs />}
        {section === 'contact' && <ContactUs userId={user.id} />}
      </div>
    </div>
  )
}

function DeletedPosts({ userId }: { userId: string }) {
  const items = getDeletedPosts(userId)
  const [message, setMessage] = useState('')
  return (
    <div className="card">
      <div className="eyebrow">Settings · Deleted Posts</div>
      <h3 className="mt-8">Deleted Posts</h3>
      <p className="muted">Posts you deleted from your profile. Restore anytime.</p>
      <div className="stack mt-16">
        {message && <p className="status">{message}</p>}
        {items.length === 0 && <p className="muted">Nothing deleted.</p>}
        {items.map(({ post, deletedAt }) => (
          <div key={post.id} className="post-card">
            <p className="post-body">{post.body}</p>
            <div className="row between">
              <span className="muted">Deleted {formatDate(deletedAt)}</span>
              <button type="button" className="btn-quiet" onClick={() => setMessage('Restore will work once the backend restore endpoint is connected.')}>Restore</button>
            </div>
          </div>
        ))}
      </div>
    </div>
  )
}

function HiddenPosts({ userId, onUnhide }: { userId: string; onUnhide: (post: Post) => void }) {
  const [items, setItems] = useState(() => getHiddenPosts(userId))
  return (
    <div className="card">
      <div className="eyebrow">Settings · Hidden for Me</div>
      <h3 className="mt-8">Hidden From Feed</h3>
      <p className="muted">Posts marked "Not interested" only disappear for you. Unhide anytime.</p>
      <div className="stack mt-16">
        {items.length === 0 && <p className="muted">Nothing hidden.</p>}
        {items.map((post) => (
          <div key={post.id} className="post-card">
            <p className="post-body">{post.body}</p>
            <button type="button" className="btn-quiet" onClick={() => { unhidePost(userId, post.id); onUnhide(post); setItems(getHiddenPosts(userId)) }}>Unhide</button>
          </div>
        ))}
      </div>
    </div>
  )
}

function BlockedAccounts({ userId }: { userId: string }) {
  const [items, setItems] = useState(() => getBlocked(userId))
  return (
    <div className="card">
      <div className="eyebrow">Settings · Blocked Accounts</div>
      <h3 className="mt-8">Blocked Accounts</h3>
      <p className="muted">Blocked accounts stay hidden until you unblock them and restore prior follow status.</p>
      <div className="stack mt-16">
        {items.length === 0 && <p className="muted">No blocked accounts.</p>}
        {items.map((person) => (
          <div key={person.id} className="follow-row">
            <div className="follow-person">
              <Avatar user={person} size="small" />
              <div><div className="name">{person.displayName}</div><div className="handle">@{person.username}</div></div>
            </div>
            <button type="button" className="btn-quiet" onClick={() => { unblockUser(userId, person.id); setItems(getBlocked(userId)) }}>Unblock</button>
          </div>
        ))}
      </div>
    </div>
  )
}

function AboutUs() {
  const [replay, setReplay] = useState(0)
  return (
    <div className="card about-inline-card">
      <FireworksLayer replayKey={replay} />
      <div className="eyebrow">Settings · About Us</div>
      <h3 className="mt-8">About Us</h3>
      <p className="about-copy">
        we are a team of 6<br />
        we meet online thx to the DEPI program in software development track go blockchain developer<br />
        we worked together to make this platform<br />
        hope you liked it
      </p>
      <p className="about-names">
        <strong>our names are:</strong> Yomna Said ,Eman Osama ,Ahmed Atif ,Amgad Deyaa ,Mohamed Tamer ,and Omar Abdelsalam
      </p>
      <div className="mt-16">
        <button type="button" className="btn-quiet" onClick={() => setReplay((value) => value + 1)}>Pop Fireworks Again</button>
      </div>
    </div>
  )
}

function ContactUs({ userId }: { userId: string }) {
  const [type, setType] = useState('Feature Idea')
  const [message, setMessage] = useState('')
  const [status, setStatus] = useState('')

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!message.trim()) return
    await sendFeedback(userId, { type, message: message.trim() })
    setMessage('')
    setStatus('Message saved. Thank you!')
  }

  return (
    <div className="card stack">
      <div>
        <div className="eyebrow">Settings · Contact Us</div>
        <h3 className="mt-8">Get in Touch</h3>
        <p className="muted mt-8">Email: support@spill-xxx.example · Phone: +XX XXX-XXX-XXXX · Address: XXX Spill Street</p>
      </div>
      <div className="divider" />
      <form className="stack" onSubmit={(event) => void submit(event)}>
        <div className="eyebrow">Message Us / Suggest a Feature</div>
        <select value={type} onChange={(event) => setType(event.target.value)}>
          <option value="Feature Idea">Feature Idea</option>
          <option value="Report an Issue">Report an Issue / Complaint</option>
          <option value="General Message">General Message</option>
        </select>
        <textarea value={message} maxLength={1000} placeholder="Write a message, complaint, or a feature idea you'd love to see..." required onChange={(event) => { setMessage(event.target.value); setStatus('') }} />
        <div className="row between">
          <span className="status" role="status">{status}</span>
          <button type="submit" className="btn-primary">Send Message</button>
        </div>
      </form>
    </div>
  )
}

/* ---------- History ---------- */

function HistoryPanel({ userId }: { userId: string }) {
  const [items, setItems] = useState(() => getActivity(userId))
  return (
    <div className="card">
      <div className="row between">
        <div>
          <div className="eyebrow">History</div>
          <h3 className="mt-8">Activity Log</h3>
        </div>
        <button type="button" className="btn-quiet" onClick={() => { clearActivity(userId); setItems([]) }}>Clear Log</button>
      </div>
      <div className="stack mt-16">
        {items.length === 0 && <p className="muted">No activity yet.</p>}
        {items.map((entry) => (
          <div key={entry.id} className="history-item"><span>{entry.text}</span><span className="muted">{formatDate(entry.at)}</span></div>
        ))}
      </div>
    </div>
  )
}

/* ---------- Followers / Following ---------- */

function FollowList({ kind, user }: { kind: 'followers' | 'following'; user: PrivateUser }) {
  const { updateCurrentUser } = useAuth()
  const [people, setPeople] = useState<PublicUser[]>([])
  const [cursor, setCursor] = useState<string | null>(null)
  const [hasMore, setHasMore] = useState(false)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')

  const load = useCallback(async (next: string | null) => {
    setLoading(true)
    setError('')
    try {
      const page = kind === 'followers' ? await api.getFollowers(user.id, next) : await api.getFollowing(user.id, next)
      setPeople((current) => (next ? [...current, ...page.data] : page.data))
      setCursor(page.pagination.nextCursor)
      setHasMore(page.pagination.hasMore)
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : 'Could not load this list.')
    } finally {
      setLoading(false)
    }
  }, [kind, user.id])

  useEffect(() => {
    void load(null)
  }, [load])

  async function unfollow(person: PublicUser) {
    try {
      await api.follow(person.id, false)
      setPeople((current) => current.filter((item) => item.id !== person.id))
      updateCurrentUser({ ...user, followingCount: Math.max(0, user.followingCount - 1) })
      logActivity(user.id, `Unfollowed @${person.username}`)
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : 'Could not unfollow.')
    }
  }

  function block(person: PublicUser) {
    blockUser(user.id, person)
    setPeople((current) => current.filter((item) => item.id !== person.id))
  }

  return (
    <div className="card">
      <div className="eyebrow">{kind === 'followers' ? 'Followers' : 'Following'}</div>
      <p className="muted">{kind === 'followers' ? 'People who follow your profile.' : 'Accounts you currently follow.'}</p>
      <div className="stack mt-16">
        {error && <p className="status">{error}</p>}
        {!loading && !error && people.length === 0 && <p className="muted">{kind === 'followers' ? 'No followers yet.' : 'You are not following anyone yet.'}</p>}
        {people.map((person) => (
          <div key={person.id} className="follow-row">
            <Link to={`/u/${encodeURIComponent(person.username)}`} className="follow-person">
              <Avatar user={person} size="small" />
              <div><div className="name">{person.displayName}</div><div className="handle">@{person.username}</div></div>
            </Link>
            <div className="follow-actions">
              {kind === 'following' && <button type="button" className="btn-quiet" onClick={() => void unfollow(person)}>Unfollow</button>}
              <button type="button" className="btn-danger-quiet" onClick={() => block(person)}>Block</button>
            </div>
          </div>
        ))}
        {loading && <p className="muted center">Loading…</p>}
        {hasMore && !loading && <button type="button" className="btn-quiet load-more" onClick={() => void load(cursor)}>Load more</button>}
      </div>
    </div>
  )
}
