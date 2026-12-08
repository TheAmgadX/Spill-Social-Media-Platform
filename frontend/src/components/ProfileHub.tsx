import { useCallback, useEffect, useState, type ChangeEvent, type FormEvent, type ReactElement } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { api, ApiError } from '../services/api'
import {
  COVER_PRESETS,
  canEditPost,
  getAvatarStyle,
  saveAvatarStyle,
  type AvatarStyle,
} from '../services/profile-extras'
import { useAuth } from '../services/useAuth'
import type { BlockedUser, HistoryEntry, Page, Post, PrivateUser, PublicUser } from '../types'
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

function messageOf(caught: unknown, fallback: string): string {
  return caught instanceof Error ? caught.message : fallback
}

function Silhouette() {
  return (
    <svg className="silhouette" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
      <circle cx="12" cy="8" r="4" />
      <path d="M4 21c0-4.4 3.6-8 8-8s8 3.6 8 8z" />
    </svg>
  )
}

function ProfileAvatar({ user, avatarStyle, className }: { user: Pick<PublicUser, 'displayName' | 'username' | 'avatarUrl'>; avatarStyle: AvatarStyle; className: string }) {
  if (user.avatarUrl) return <div className={className}><img src={user.avatarUrl} alt="" /></div>
  if (avatarStyle === 'purple-person') return <div className={`${className} is-purple`}><Silhouette /></div>
  if (avatarStyle === 'olive-person') return <div className={`${className} is-olive`}><Silhouette /></div>
  return <div className={className}>{initialsOf(user)}</div>
}

/* Shows the full profile design for your own profile, and Ahmed's page for everyone else's. */
export function ProfileSwitch({ fallback }: { fallback: ReactElement }) {
  const { username = '' } = useParams()
  const { user } = useAuth()
  if (user && user.username.toLowerCase() === username.toLowerCase()) return <ProfileHub user={user} />
  return fallback
}

/* A list that loads page by page from a cursor-paginated endpoint. */
function useCursorList<T>(fetchPage: (cursor: string | null) => Promise<Page<T>>) {
  const [items, setItems] = useState<T[]>([])
  const [cursor, setCursor] = useState<string | null>(null)
  const [hasMore, setHasMore] = useState(false)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)

  const load = useCallback(async (next: string | null) => {
    setLoading(true)
    setError(null)
    try {
      const page = await fetchPage(next)
      setItems((current) => (next ? [...current, ...page.data] : page.data))
      setCursor(page.pagination.nextCursor)
      setHasMore(page.pagination.hasMore)
    } catch (caught) {
      setError(messageOf(caught, 'Could not load this list.'))
    } finally {
      setLoading(false)
    }
  }, [fetchPage])

  useEffect(() => {
    void load(null)
  }, [load])

  return { items, setItems, hasMore, loading, error, loadMore: () => load(cursor) }
}

function ListFooter({ loading, hasMore, error, onMore }: { loading: boolean; hasMore: boolean; error: string | null; onMore: () => void }) {
  return (
    <>
      {error && <p className="status">{error}</p>}
      {loading && <p className="muted center">Loading…</p>}
      {hasMore && !loading && <button type="button" className="btn-quiet load-more" onClick={onMore}>Load more</button>}
    </>
  )
}

function useOwnPosts(userId: string) {
  const fetchPosts = useCallback((cursor: string | null) => api.getUserPosts(userId, cursor), [userId])
  const list = useCursorList<Post>(fetchPosts)
  const [hiddenIds, setHiddenIds] = useState<Set<string>>(new Set())

  useEffect(() => {
    let cancelled = false
    api.getHiddenPosts(null)
      .then((page) => {
        if (!cancelled) setHiddenIds(new Set(page.data.map((post) => post.id)))
      })
      .catch(() => undefined)
    return () => {
      cancelled = true
    }
  }, [userId])

  return { ...list, items: list.items.filter((post) => !hiddenIds.has(post.id)) }
}

function ProfileHub({ user }: { user: PrivateUser }) {
  const [tab, setTab] = useState<HubTab>('posts')
  const [avatarStyle, setAvatarStyle] = useState<AvatarStyle>(() => getAvatarStyle(user.id))
  const posts = useOwnPosts(user.id)

  const postCount = `${posts.items.length}${posts.hasMore ? '+' : ''}`
  const coverStyle = user.coverUrl
    ? { backgroundImage: `url(${user.coverUrl})` }
    : user.coverColor
      ? { background: `linear-gradient(135deg, ${user.coverColor}, color-mix(in srgb, ${user.coverColor} 65%, #000))` }
      : undefined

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
        <div className="profile-cover cover-rose-dusk" style={coverStyle}>
          <span className="cover-label">SPILL / PROFILE</span>
        </div>
        <div className="profile-body-wrap">
          <ProfileAvatar user={user} avatarStyle={avatarStyle} className="avatar-profile" />
          <div className="profile-meta">
            <h2>{user.displayName}</h2>
            <p className="muted">@{user.username}</p>
            <p className="bio-text">{user.bio || 'Sharing thoughts on Spill.'}</p>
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
        {tab === 'posts' && <PostsPanel user={user} avatarStyle={avatarStyle} posts={posts} />}
        {tab === 'edit' && <EditProfilePanel user={user} avatarStyle={avatarStyle} onAvatarStyle={(style) => { saveAvatarStyle(user.id, style); setAvatarStyle(style) }} />}
        {tab === 'settings' && <SettingsPanel onRestored={(post) => posts.setItems((current) => [post, ...current.filter((item) => item.id !== post.id)])} />}
        {tab === 'history' && <HistoryPanel />}
        {tab === 'followers' && <FollowList kind="followers" user={user} />}
        {tab === 'following' && <FollowList kind="following" user={user} />}
      </div>
    </div>
  )
}

/* ---------- Posts ---------- */

function PostsPanel({ user, avatarStyle, posts }: { user: PrivateUser; avatarStyle: AvatarStyle; posts: ReturnType<typeof useOwnPosts> }) {
  const { items, setItems, hasMore, loading, error, loadMore } = posts

  return (
    <div className="stack">
      {!loading && !error && items.length === 0 && (
        <div className="card center"><h3>No posts yet</h3><p className="muted">Posts you share will appear here.</p></div>
      )}
      {items.map((post) => (
        <ProfilePostCard
          key={post.id}
          post={post}
          user={user}
          avatarStyle={avatarStyle}
          onChange={(next) => setItems((current) => current.map((item) => (item.id === next.id ? next : item)))}
          onRemove={(id) => setItems((current) => current.filter((item) => item.id !== id))}
        />
      ))}
      <ListFooter loading={loading} hasMore={hasMore} error={error} onMore={() => void loadMore()} />
    </div>
  )
}

function ProfilePostCard({ post, user, avatarStyle, onChange, onRemove }: {
  post: Post
  user: PrivateUser
  avatarStyle: AvatarStyle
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
      setError(messageOf(caught, 'Something went wrong.'))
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
    setEditing(false)
  })

  const remove = () => run(async () => {
    await api.deletePost(post.id)
    onRemove(post.id)
  })

  const hide = () => run(async () => {
    await api.hidePost(post.id)
    onRemove(post.id)
  })

  return (
    <article className="post-card">
      <div className="post-header">
        <div className="post-author-wrap">
          <ProfileAvatar user={user} avatarStyle={avatarStyle} className="avatar-sm" />
          <div>
            <div className="post-author">{user.displayName}</div>
            <div className="post-handle">@{user.username} · {formatDate(post.createdAt)}</div>
          </div>
        </div>
        <div className="post-header-actions">
          {editable && !editing && <button type="button" className="btn-quiet" onClick={() => { setDraft(post.body); setEditing(true) }}>Edit</button>}
          <button type="button" className="btn-quiet" disabled={busy} onClick={() => void hide()}>Hide</button>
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
        post.body && <p className="post-body">{post.body}</p>
      )}

      {post.repostedFromPostId && (
        <div className="post-card" style={{ marginTop: 10 }}>
          {post.repostedFromPost ? <p className="post-body">{post.repostedFromPost.body}</p> : <p className="muted">Original post unavailable</p>}
        </div>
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

type AvatarAction = 'keep' | 'remove' | 'upload'

function EditProfilePanel({ user, avatarStyle, onAvatarStyle }: { user: PrivateUser; avatarStyle: AvatarStyle; onAvatarStyle: (style: AvatarStyle) => void }) {
  const { updateCurrentUser } = useAuth()
  const navigate = useNavigate()
  const [displayName, setDisplayName] = useState(user.displayName)
  const [handle, setHandle] = useState(user.username)
  const [bio, setBio] = useState(user.bio ?? '')
  const [avatarAction, setAvatarAction] = useState<AvatarAction>('keep')
  const [avatarFile, setAvatarFile] = useState<File | null>(null)
  const [coverColor, setCoverColor] = useState<string | null>(user.coverUrl ? null : (user.coverColor ?? null))
  const [coverFile, setCoverFile] = useState<File | null>(null)
  const [coverCleared, setCoverCleared] = useState(false)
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

  function pickAvatar(event: ChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0]
    event.target.value = ''
    if (!file) return
    setAvatarFile(file)
    setAvatarAction('upload')
    setStatus(`Photo selected: ${file.name}. Press Save Changes to upload it.`)
  }

  function pickCover(event: ChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0]
    event.target.value = ''
    if (!file) return
    setCoverFile(file)
    setCoverColor(null)
    setCoverCleared(false)
    setStatus(`Cover selected: ${file.name}. Press Save Changes to upload it.`)
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const name = displayName.trim()
    if (!name) {
      setStatus('Display name cannot be empty.')
      return
    }
    const nextHandle = handle.trim().toLowerCase()
    const nextBio = bio.trim()
    const payload: Parameters<typeof api.updateMe>[0] = {}
    if (name !== user.displayName) payload.displayName = name
    if (nextHandle && nextHandle !== user.username.toLowerCase()) payload.username = nextHandle
    if (nextBio !== (user.bio ?? '')) payload.bio = nextBio === '' ? null : nextBio

    setBusy(true)
    setStatus('')
    const notes: string[] = []
    try {
      if (avatarAction === 'upload' && avatarFile) {
        try {
          const asset = await api.uploadImage(avatarFile, 'avatar')
          payload.avatarAssetId = asset.id
        } catch (caught) {
          notes.push(`Photo not uploaded: ${messageOf(caught, 'upload failed.')}`)
        }
      } else if (avatarAction === 'remove' && user.avatarUrl) {
        payload.avatarAssetId = null
      }

      // The backend accepts one cover field per request, so only one of these is sent.
      let coverHandled = false
      if (coverFile) {
        coverHandled = true
        try {
          const asset = await api.uploadImage(coverFile, 'post_image')
          payload.coverAssetId = asset.id
        } catch (caught) {
          notes.push(`Cover not uploaded: ${messageOf(caught, 'upload failed.')}`)
        }
      }
      if (!coverHandled) {
        if (coverCleared) {
          if (user.coverUrl) payload.coverAssetId = null
          else if (user.coverColor) payload.coverColor = null
        } else if (coverColor && coverColor.toLowerCase() !== (user.coverColor ?? '').toLowerCase()) {
          payload.coverColor = coverColor
        }
      }

      if (Object.keys(payload).length === 0) {
        setStatus(notes.length > 0 ? `Nothing was saved. ${notes.join(' ')}` : 'Nothing to save.')
        return
      }
      const updated = await api.updateMe(payload)
      updateCurrentUser(updated)
      setAvatarFile(null)
      setCoverFile(null)
      setCoverCleared(false)
      setAvatarAction('keep')
      setStatus(['Profile saved.', ...notes].join(' '))
      if (updated.username.toLowerCase() !== user.username.toLowerCase()) {
        navigate(`/u/${encodeURIComponent(updated.username)}`, { replace: true })
      }
    } catch (caught) {
      if (caught instanceof ApiError && caught.status === 409) setStatus('That username is already taken.')
      else setStatus(messageOf(caught, 'Could not save your profile.'))
    } finally {
      setBusy(false)
    }
  }

  const avatarChoices: { id: AvatarStyle; label: string; tone: string }[] = [
    { id: 'initials', label: 'Initials', tone: '' },
    { id: 'purple-person', label: 'Purple Silhouette', tone: 'is-purple' },
    { id: 'olive-person', label: 'Olive Silhouette', tone: 'is-olive' },
  ]
  const hasCover = Boolean(coverFile) || (!coverCleared && (Boolean(coverColor) || Boolean(user.coverUrl)))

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
              className={`avatar-choice ${avatarStyle === choice.id && !user.avatarUrl && avatarAction !== 'upload' ? 'active' : ''}`}
              onClick={() => { onAvatarStyle(choice.id); setAvatarAction(user.avatarUrl ? 'remove' : 'keep'); setAvatarFile(null) }}
            >
              {choice.tone && <span className={`mini-silhouette ${choice.tone}`}><Silhouette /></span>}
              {choice.label}
            </button>
          ))}
          <label className="btn-quiet file-label">
            <span>Upload Photo</span>
            <input type="file" accept="image/jpeg,image/png,image/webp" hidden onChange={pickAvatar} />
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
              className={`cover-choice ${coverColor === preset.color && !coverFile && !coverCleared ? 'active' : ''}`}
              onClick={() => { setCoverColor(preset.color); setCoverFile(null); setCoverCleared(false) }}
            >
              <span className={`swatch ${preset.swatch}`} />
              <span>{preset.label}</span>
            </button>
          ))}
          <label className="btn-quiet file-label">
            <span>Upload Cover</span>
            <input type="file" accept="image/jpeg,image/png,image/webp" hidden onChange={pickCover} />
          </label>
          {hasCover && (
            <button type="button" className="btn-quiet" onClick={() => { setCoverCleared(true); setCoverFile(null); setCoverColor(null) }}>Remove cover</button>
          )}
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
        <input id="yp-bio" type="text" maxLength={250} value={bio} onChange={(event) => setBio(event.target.value)} />
      </div>

      <div className="row between">
        <span className="status" role="status">{status}</span>
        <button type="submit" className="btn-primary" disabled={busy}>{busy ? 'Saving…' : 'Save Changes'}</button>
      </div>
    </form>
  )
}

/* ---------- Settings ---------- */

function SettingsPanel({ onRestored }: { onRestored: (post: Post) => void }) {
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
        {section === 'deleted' && <DeletedPosts onRestored={onRestored} />}
        {section === 'hidden' && <HiddenPosts onUnhide={onRestored} />}
        {section === 'blocked' && <BlockedAccounts />}
        {section === 'about' && <AboutUs />}
        {section === 'contact' && <ContactUs />}
      </div>
    </div>
  )
}

const fetchDeleted = (cursor: string | null) => api.getDeletedPosts(cursor)
const fetchHidden = (cursor: string | null) => api.getHiddenPosts(cursor)
const fetchBlocks = (cursor: string | null) => api.getBlocks(cursor)
const fetchHistory = (cursor: string | null) => api.getHistory(cursor)

function DeletedPosts({ onRestored }: { onRestored: (post: Post) => void }) {
  const list = useCursorList<Post>(fetchDeleted)
  const [message, setMessage] = useState('')

  async function restore(post: Post) {
    try {
      const restored = await api.restorePost(post.id)
      list.setItems((current) => current.filter((item) => item.id !== post.id))
      onRestored({ ...post, ...restored })
      setMessage('Post restored.')
    } catch (caught) {
      setMessage(messageOf(caught, 'Could not restore this post.'))
    }
  }

  return (
    <div className="card">
      <div className="eyebrow">Settings · Deleted Posts</div>
      <h3 className="mt-8">Deleted Posts</h3>
      <p className="muted">Posts you deleted from your profile. Restore anytime.</p>
      <div className="stack mt-16">
        {message && <p className="status">{message}</p>}
        {!list.loading && !list.error && list.items.length === 0 && <p className="muted">Nothing deleted.</p>}
        {list.items.map((post) => (
          <div key={post.id} className="post-card">
            <p className="post-body">{post.body}</p>
            <div className="row between">
              <span className="muted">Posted {formatDate(post.createdAt)}</span>
              <button type="button" className="btn-quiet" onClick={() => void restore(post)}>Restore</button>
            </div>
          </div>
        ))}
        <ListFooter loading={list.loading} hasMore={list.hasMore} error={list.error} onMore={() => void list.loadMore()} />
      </div>
    </div>
  )
}

function HiddenPosts({ onUnhide }: { onUnhide: (post: Post) => void }) {
  const list = useCursorList<Post>(fetchHidden)
  const [message, setMessage] = useState('')

  async function unhide(post: Post) {
    try {
      await api.unhidePost(post.id)
      list.setItems((current) => current.filter((item) => item.id !== post.id))
      onUnhide(post)
    } catch (caught) {
      setMessage(messageOf(caught, 'Could not unhide this post.'))
    }
  }

  return (
    <div className="card">
      <div className="eyebrow">Settings · Hidden for Me</div>
      <h3 className="mt-8">Hidden From Feed</h3>
      <p className="muted">Posts marked "Not interested" only disappear for you. Unhide anytime.</p>
      <div className="stack mt-16">
        {message && <p className="status">{message}</p>}
        {!list.loading && !list.error && list.items.length === 0 && <p className="muted">Nothing hidden.</p>}
        {list.items.map((post) => (
          <div key={post.id} className="post-card">
            <p className="post-body">{post.body}</p>
            <button type="button" className="btn-quiet" onClick={() => void unhide(post)}>Unhide</button>
          </div>
        ))}
        <ListFooter loading={list.loading} hasMore={list.hasMore} error={list.error} onMore={() => void list.loadMore()} />
      </div>
    </div>
  )
}

function BlockedAccounts() {
  const list = useCursorList<BlockedUser>(fetchBlocks)
  const [message, setMessage] = useState('')

  async function unblock(person: BlockedUser) {
    try {
      await api.unblockUser(person.id)
      list.setItems((current) => current.filter((item) => item.id !== person.id))
    } catch (caught) {
      setMessage(messageOf(caught, 'Could not unblock this account.'))
    }
  }

  return (
    <div className="card">
      <div className="eyebrow">Settings · Blocked Accounts</div>
      <h3 className="mt-8">Blocked Accounts</h3>
      <p className="muted">Blocked accounts stay hidden until you unblock them.</p>
      <div className="stack mt-16">
        {message && <p className="status">{message}</p>}
        {!list.loading && !list.error && list.items.length === 0 && <p className="muted">No blocked accounts.</p>}
        {list.items.map((person) => (
          <div key={person.id} className="follow-row">
            <div className="follow-person">
              <Avatar user={person} size="small" />
              <div><div className="name">{person.displayName}</div><div className="handle">@{person.username}</div></div>
            </div>
            <button type="button" className="btn-quiet" onClick={() => void unblock(person)}>Unblock</button>
          </div>
        ))}
        <ListFooter loading={list.loading} hasMore={list.hasMore} error={list.error} onMore={() => void list.loadMore()} />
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

function ContactUs() {
  const [type, setType] = useState('Feature Idea')
  const [message, setMessage] = useState('')
  const [status, setStatus] = useState('')
  const [busy, setBusy] = useState(false)

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!message.trim()) return
    setBusy(true)
    try {
      await api.sendFeedback({ category: type, message: message.trim() })
      setMessage('')
      setStatus('Message sent. Thank you!')
    } catch (caught) {
      setStatus(messageOf(caught, 'Could not send your message.'))
    } finally {
      setBusy(false)
    }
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
        <textarea value={message} maxLength={2000} placeholder="Write a message, complaint, or a feature idea you'd love to see..." required onChange={(event) => { setMessage(event.target.value); setStatus('') }} />
        <div className="row between">
          <span className="status" role="status">{status}</span>
          <button type="submit" className="btn-primary" disabled={busy}>Send Message</button>
        </div>
      </form>
    </div>
  )
}

/* ---------- History ---------- */

function describeHistory(entry: HistoryEntry): string {
  if (entry.action === 'like') return 'Liked a post'
  if (entry.action === 'comment') return 'Commented on a post'
  if (entry.action === 'repost') return 'Reposted a post'
  return entry.action
}

function HistoryPanel() {
  const list = useCursorList<HistoryEntry>(fetchHistory)
  const [message, setMessage] = useState('')

  async function clear() {
    try {
      await api.clearHistory()
      list.setItems([])
      setMessage('')
    } catch (caught) {
      setMessage(messageOf(caught, 'Could not clear your history.'))
    }
  }

  return (
    <div className="card">
      <div className="row between">
        <div>
          <div className="eyebrow">History</div>
          <h3 className="mt-8">Activity Log</h3>
        </div>
        <button type="button" className="btn-quiet" onClick={() => void clear()}>Clear Log</button>
      </div>
      <div className="stack mt-16">
        {message && <p className="status">{message}</p>}
        {!list.loading && !list.error && list.items.length === 0 && <p className="muted">No activity yet.</p>}
        {list.items.map((entry) => (
          <div key={entry.id} className="history-item"><span>{describeHistory(entry)}</span><span className="muted">{formatDate(entry.createdAt)}</span></div>
        ))}
        <ListFooter loading={list.loading} hasMore={list.hasMore} error={list.error} onMore={() => void list.loadMore()} />
      </div>
    </div>
  )
}

/* ---------- Followers / Following ---------- */

function FollowList({ kind, user }: { kind: 'followers' | 'following'; user: PrivateUser }) {
  const { updateCurrentUser } = useAuth()
  const fetchPage = useCallback(
    (cursor: string | null) => (kind === 'followers' ? api.getFollowers(user.id, cursor) : api.getFollowing(user.id, cursor)),
    [kind, user.id],
  )
  const list = useCursorList<PublicUser>(fetchPage)
  const [message, setMessage] = useState('')

  async function setFollow(person: PublicUser, following: boolean) {
    try {
      await api.follow(person.id, following)
      if (kind === 'following' && !following) list.setItems((current) => current.filter((item) => item.id !== person.id))
      else list.setItems((current) => current.map((item) => (item.id === person.id ? { ...item, is_following: following } : item)))
      updateCurrentUser({ ...user, followingCount: Math.max(0, user.followingCount + (following ? 1 : -1)) })
    } catch (caught) {
      setMessage(messageOf(caught, 'Could not update follow.'))
    }
  }

  async function block(person: PublicUser) {
    try {
      await api.blockUser(person.id)
      list.setItems((current) => current.filter((item) => item.id !== person.id))
    } catch (caught) {
      setMessage(messageOf(caught, 'Could not block this account.'))
    }
  }

  return (
    <div className="card">
      <div className="eyebrow">{kind === 'followers' ? 'Followers' : 'Following'}</div>
      <p className="muted">{kind === 'followers' ? 'People who follow your profile.' : 'Accounts you currently follow.'}</p>
      <div className="stack mt-16">
        {message && <p className="status">{message}</p>}
        {!list.loading && !list.error && list.items.length === 0 && <p className="muted">{kind === 'followers' ? 'No followers yet.' : 'You are not following anyone yet.'}</p>}
        {list.items.map((person) => {
          const following = kind === 'following' || Boolean(person.is_following)
          return (
            <div key={person.id} className="follow-row">
              <Link to={`/u/${encodeURIComponent(person.username)}`} className="follow-person">
                <Avatar user={person} size="small" />
                <div><div className="name">{person.displayName}</div><div className="handle">@{person.username}{person.is_followed_by ? ' · follows you' : ''}</div></div>
              </Link>
              <div className="follow-actions">
                <button type="button" className="btn-quiet" onClick={() => void setFollow(person, !following)}>{following ? 'Unfollow' : 'Follow back'}</button>
                <button type="button" className="btn-danger-quiet" onClick={() => void block(person)}>Block</button>
              </div>
            </div>
          )
        })}
        <ListFooter loading={list.loading} hasMore={list.hasMore} error={list.error} onMore={() => void list.loadMore()} />
      </div>
    </div>
  )
}
