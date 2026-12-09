import { useCallback, useEffect, useRef, useState, type ChangeEvent, type FormEvent, type ReactElement } from 'react'
import { useNavigate, useParams, useSearchParams } from 'react-router-dom'
import { api, ApiError } from '../services/api'
import { subscribePostChanges } from '../services/post-sync'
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
import { Icon } from './Icon'
import { ProfileAccountRow, ProfileSecondaryPage } from './ProfileSecondaryPage'
import { PostCard, PostContent } from './PostCard'
import { ProfileLayout, type ProfileSection } from './ProfileLayout'
import { ThemeSelect } from './ThemeSelect'

type ManagementView = 'edit' | 'settings' | 'history' | null
type SettingsTab = 'deleted' | 'hidden' | 'blocked' | 'about' | 'contact'

function isSettingsTab(value: string | null): value is SettingsTab {
  return value === 'deleted' || value === 'hidden' || value === 'blocked' || value === 'about' || value === 'contact'
}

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

/* Routes the signed-in user's profile through its editable controller. */
export function ProfileSwitch({ fallback }: { fallback: ReactElement }) {
  const { username = '' } = useParams()
  const { user } = useAuth()
  if (user && user.username.toLowerCase() === username.toLowerCase()) return <ProfileHub key={user.id} user={user} />
  return fallback
}

function mergeUnique<T extends { id: string }>(existing: T[], incoming: T[]): T[] {
  const known = new Set(existing.map((item) => item.id))
  const additions = incoming.filter((item) => {
    if (known.has(item.id)) return false
    known.add(item.id)
    return true
  })
  return [...existing, ...additions]
}

/* A cursor list that keeps pages unique and retries the cursor that failed. */
function useCursorList<T extends { id: string }>(fetchPage: (cursor: string | null) => Promise<Page<T>>) {
  const [items, setItems] = useState<T[]>([])
  const [cursor, setCursor] = useState<string | null>(null)
  const [hasMore, setHasMore] = useState(false)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const requestId = useRef(0)
  const inFlight = useRef(false)
  const failedCursor = useRef<string | null>(null)
  const seenCursors = useRef(new Set<string>())

  const load = useCallback(async (next: string | null) => {
    if (inFlight.current) return
    const activeRequest = ++requestId.current
    inFlight.current = true
    setLoading(true)
    setError(null)
    try {
      const page = await fetchPage(next)
      if (requestId.current !== activeRequest) return
      failedCursor.current = null
      if (next !== null) seenCursors.current.add(next)
      const nextCursor = page.pagination.nextCursor
      const canContinue = Boolean(page.pagination.hasMore && nextCursor && !seenCursors.current.has(nextCursor))
      setItems((current) => (next ? mergeUnique(current, page.data) : page.data))
      setCursor(canContinue ? nextCursor : null)
      setHasMore(canContinue)
    } catch (caught) {
      if (requestId.current === activeRequest) {
        failedCursor.current = next
        setError(messageOf(caught, 'Could not load this list.'))
      }
    } finally {
      if (requestId.current === activeRequest) {
        inFlight.current = false
        setLoading(false)
      }
    }
  }, [fetchPage])

  useEffect(() => {
    requestId.current += 1
    inFlight.current = false
    failedCursor.current = null
    seenCursors.current.clear()
    setItems([])
    setCursor(null)
    setHasMore(false)
    setLoading(true)
    setError(null)
    void load(null)
    return () => {
      requestId.current += 1
      inFlight.current = false
    }
  }, [load])

  const retry = useCallback(() => void load(failedCursor.current), [load])
  const loadMore = useCallback(() => void load(cursor), [cursor, load])
  const reset = useCallback(() => {
    requestId.current += 1
    inFlight.current = false
    failedCursor.current = null
    seenCursors.current.clear()
    setItems([])
    setCursor(null)
    setHasMore(false)
    setLoading(false)
    setError(null)
  }, [])

  return { items, setItems, hasMore, loading, error, retry, loadMore, reset }
}

function ListFooter({ loading, hasMore, error, onMore, onRetry }: { loading: boolean; hasMore: boolean; error: string | null; onMore: () => void; onRetry: () => void }) {
  return (
    <>
      {error && (
        <div className="inline-error" role="alert">
          <span>{error}</span>
          <button type="button" className="text-button" onClick={onRetry}>Try again</button>
        </div>
      )}
      {loading && <p className="muted center">Loading…</p>}
      {hasMore && !loading && !error && <button type="button" className="btn-quiet load-more" onClick={onMore}>Load more</button>}
    </>
  )
}

function useOwnPosts(userId: string) {
  const fetchPosts = useCallback((cursor: string | null) => api.getUserPosts(userId, cursor), [userId])
  const list = useCursorList<Post>(fetchPosts)
  const [hiddenIds, setHiddenIds] = useState<Set<string>>(new Set())
  const [hiddenLoading, setHiddenLoading] = useState(true)
  const [hiddenError, setHiddenError] = useState<string | null>(null)
  const hiddenRequestId = useRef(0)

  const loadHidden = useCallback(async () => {
    const activeRequest = ++hiddenRequestId.current
    setHiddenLoading(true)
    setHiddenError(null)
    try {
      const page = await api.getHiddenPosts(null)
      if (hiddenRequestId.current === activeRequest) setHiddenIds(new Set(page.data.map((post) => post.id)))
    } catch (caught) {
      if (hiddenRequestId.current === activeRequest) {
        setHiddenError(messageOf(caught, 'Could not load hidden posts.'))
      }
    } finally {
      if (hiddenRequestId.current === activeRequest) setHiddenLoading(false)
    }
  }, [])

  useEffect(() => {
    setHiddenIds(new Set())
    void loadHidden()
    return () => {
      hiddenRequestId.current += 1
    }
  }, [loadHidden])

  const unhide = useCallback((postId: string) => {
    setHiddenIds((current) => {
      const next = new Set(current)
      next.delete(postId)
      return next
    })
  }, [])
  const hide = useCallback((postId: string) => {
    setHiddenIds((current) => new Set(current).add(postId))
  }, [])

  return {
    ...list,
    items: list.items.filter((post) => !hiddenIds.has(post.id)),
    hiddenLoading,
    hiddenError,
    retryHidden: loadHidden,
    hide,
    unhide,
  }
}

function ProfileHub({ user }: { user: PrivateUser }) {
  const [section, setSection] = useState<ProfileSection>('posts')
  const [isEditing, setIsEditing] = useState(false)
  const [searchParams, setSearchParams] = useSearchParams()
  const [avatarStyle, setAvatarStyle] = useState<AvatarStyle>(() => getAvatarStyle(user.id))
  const accountRoute = searchParams.get('account')
  const requestedSettingsTab = searchParams.get('settings')
  const managementView: ManagementView = accountRoute === 'settings' || accountRoute === 'history'
    ? accountRoute
    : isEditing ? 'edit' : null
  const settingsTab = isSettingsTab(requestedSettingsTab) ? requestedSettingsTab : 'deleted'
  const posts = useOwnPosts(user.id)
  const setPostItems = posts.setItems
  const leaveAccountManagement = useCallback(() => {
    setSearchParams((current) => {
      const next = new URLSearchParams(current)
      next.delete('account')
      next.delete('settings')
      return next
    })
  }, [setSearchParams])
  const closeEdit = useCallback(() => setIsEditing(false), [])
  const backToPosts = useCallback(() => {
    setSection('posts')
    setIsEditing(false)
    leaveAccountManagement()
  }, [leaveAccountManagement])

  useEffect(() => subscribePostChanges((change) => {
    setPostItems((current) => change.type === 'deleted'
      ? current.filter((post) => post.id !== change.postId)
      : current.map((post) => post.id === change.post.id ? change.post : post))
  }), [setPostItems])

  return (
    <ProfileLayout
      profile={user}
      avatar={<ProfileAvatar user={user} avatarStyle={avatarStyle} className="profile-avatar-image" />}
      activeSection={managementView ? null : section}
      onSectionChange={(next) => {
        setSection(next)
        setIsEditing(false)
        leaveAccountManagement()
      }}
      action={<button type="button" className="button button--quiet" onClick={() => { setIsEditing(true); leaveAccountManagement() }}>Edit profile</button>}
    >
      {managementView === 'edit' && (
        <EditProfileDialog
          user={user}
          avatarStyle={avatarStyle}
          onAvatarStyle={(style) => { saveAvatarStyle(user.id, style); setAvatarStyle(style) }}
          onClose={closeEdit}
        />
      )}
      {managementView === 'settings' && (
        <SettingsPanel
          key={settingsTab}
          initialSection={settingsTab}
          onBack={backToPosts}
          onSectionChange={(nextSection) => {
            setSearchParams((current) => {
              const next = new URLSearchParams(current)
              next.set('account', 'settings')
              if (nextSection === 'deleted') next.delete('settings')
              else next.set('settings', nextSection)
              return next
            })
          }}
          onRestored={(post) => posts.setItems((current) => [post, ...current.filter((item) => item.id !== post.id)])}
          onUnhidden={posts.unhide}
        />
      )}
      {managementView === 'history' && <HistoryPanel onBack={backToPosts} />}
      {!managementView && section === 'posts' && <PostsPanel user={user} posts={posts} />}
      {!managementView && section === 'followers' && <FollowList key={`${user.id}-followers`} kind="followers" user={user} onBack={backToPosts} />}
      {!managementView && section === 'following' && <FollowList key={`${user.id}-following`} kind="following" user={user} onBack={backToPosts} />}
    </ProfileLayout>
  )
}

/* ---------- Posts ---------- */

function PostsPanel({ user, posts }: { user: PrivateUser; posts: ReturnType<typeof useOwnPosts> }) {
  const { items, setItems, hasMore, loading, error, retry, loadMore, hiddenLoading, hiddenError, retryHidden } = posts

  return (
    <div className="stack">
      {hiddenError && (
        <div className="inline-error" role="alert">
          <span>Could not check hidden posts: {hiddenError}</span>
          <button type="button" className="text-button" onClick={() => void retryHidden()}>Try again</button>
        </div>
      )}
      {hiddenLoading && <p className="muted center" role="status">Checking hidden posts…</p>}
      {!loading && !error && items.length === 0 && (
        <div className="card center"><h3>No posts yet</h3><p className="muted">Posts you share will appear here.</p></div>
      )}
      {items.map((post) => (
        <PostCard
          key={post.id}
          post={{ ...post, author: post.author ?? user }}
          onChange={(next) => setItems((current) => current.map((item) => (item.id === next.id ? next : item)))}
          onDeleted={(id) => setItems((current) => current.filter((item) => item.id !== id))}
          onHidden={posts.hide}
          editAllowed={canEditPost(post)}
        />
      ))}
      <ListFooter loading={loading} hasMore={hasMore} error={error} onMore={loadMore} onRetry={retry} />
    </div>
  )
}

/* ---------- Edit profile ---------- */

type AvatarAction = 'keep' | 'remove' | 'upload'

function EditProfileDialog({
  user,
  avatarStyle,
  onAvatarStyle,
  onClose,
}: {
  user: PrivateUser
  avatarStyle: AvatarStyle
  onAvatarStyle: (style: AvatarStyle) => void
  onClose: () => void
}) {
  const dialogRef = useRef<HTMLElement>(null)

  useEffect(() => {
    const dialog = dialogRef.current
    if (!dialog) return
    const activeDialog = dialog

    const previousFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null
    const previousOverflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    activeDialog.querySelector<HTMLElement>('[data-dialog-close]')?.focus()

    function handleKeyDown(event: KeyboardEvent) {
      if (event.key === 'Escape') {
        event.preventDefault()
        onClose()
        return
      }
      if (event.key !== 'Tab') return

      const focusable = Array.from(activeDialog.querySelectorAll<HTMLElement>(
        'button:not([disabled]), a[href], input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])',
      )).filter((element) => !element.hidden && !element.closest('[hidden]'))
      const first = focusable[0]
      const last = focusable[focusable.length - 1]
      if (!first || !last) {
        event.preventDefault()
        activeDialog.focus()
      } else if (event.shiftKey && (document.activeElement === first || document.activeElement === activeDialog)) {
        event.preventDefault()
        last.focus()
      } else if (!event.shiftKey && (document.activeElement === last || document.activeElement === activeDialog)) {
        event.preventDefault()
        first.focus()
      }
    }

    activeDialog.addEventListener('keydown', handleKeyDown)
    return () => {
      activeDialog.removeEventListener('keydown', handleKeyDown)
      document.body.style.overflow = previousOverflow
      previousFocus?.focus()
    }
  }, [onClose])

  return (
    <div
      className="modal-backdrop profile-edit-backdrop"
      role="presentation"
      onMouseDown={(event) => {
        if (event.target === event.currentTarget) onClose()
      }}
    >
      <section
        ref={dialogRef}
        className="dialog-card profile-edit-dialog"
        role="dialog"
        aria-modal="true"
        aria-labelledby="edit-profile-dialog-title"
        tabIndex={-1}
      >
        <header className="dialog-head profile-edit-dialog-head">
          <div>
            <p className="eyebrow">Profile</p>
            <h2 id="edit-profile-dialog-title">Edit Profile</h2>
          </div>
          <button type="button" className="icon-button" aria-label="Close edit profile dialog" data-dialog-close onClick={onClose}>
            <Icon name="close" />
          </button>
        </header>
        <EditProfilePanel
          user={user}
          avatarStyle={avatarStyle}
          onAvatarStyle={onAvatarStyle}
          onCancel={onClose}
        />
      </section>
    </div>
  )
}

function EditProfilePanel({
  user,
  avatarStyle,
  onAvatarStyle,
  onCancel,
}: {
  user: PrivateUser
  avatarStyle: AvatarStyle
  onAvatarStyle: (style: AvatarStyle) => void
  onCancel: () => void
}) {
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
  const [statusError, setStatusError] = useState(false)
  const [busy, setBusy] = useState(false)
  const submitInFlight = useRef(false)
  const [handleMessage, setHandleMessage] = useState<{ text: string; tone: 'available' | 'taken' | '' }>({ text: '', tone: '' })

  function showStatus(message: string, isError = false) {
    setStatus(message)
    setStatusError(isError)
  }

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
    showStatus(`Photo selected: ${file.name}. Press Save Changes to upload it.`)
  }

  function pickCover(event: ChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0]
    event.target.value = ''
    if (!file) return
    setCoverFile(file)
    setCoverColor(null)
    setCoverCleared(false)
    showStatus(`Cover selected: ${file.name}. Press Save Changes to upload it.`)
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (submitInFlight.current) return
    const name = displayName.trim()
    if (!name) {
      showStatus('Display name cannot be empty.', true)
      return
    }
    const nextHandle = handle.trim().toLowerCase()
    const nextBio = bio.trim()
    const payload: Parameters<typeof api.updateMe>[0] = {}
    if (name !== user.displayName) payload.displayName = name
    if (nextHandle !== user.username.toLowerCase()) payload.username = nextHandle
    if (nextBio !== (user.bio ?? '')) payload.bio = nextBio || null

    const hasExistingCover = Boolean(user.coverUrl || user.coverColor)
    if (coverCleared && hasExistingCover) {
      payload.coverColor = null
    } else if (
      !coverFile
      && coverColor
      && (Boolean(user.coverUrl) || coverColor.toLowerCase() !== (user.coverColor ?? '').toLowerCase())
    ) {
      payload.coverColor = coverColor
    }

    submitInFlight.current = true
    setBusy(true)
    showStatus('')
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

      if (coverFile) {
        try {
          const asset = await api.uploadImage(coverFile, 'post_image')
          payload.coverAssetId = asset.id
        } catch (caught) {
          notes.push(`Cover not uploaded: ${messageOf(caught, 'upload failed.')}`)
        }
      }

      if (Object.keys(payload).length === 0) {
        showStatus(notes.length > 0 ? `Nothing was saved. ${notes.join(' ')}` : 'Nothing to save.', notes.length > 0)
        return
      }
      const updated = await api.updateMe(payload)
      updateCurrentUser((current) => current?.id === user.id ? { ...current, ...updated } : current)
      setDisplayName(updated.displayName)
      setHandle(updated.username)
      setBio(updated.bio ?? '')
      if ('avatarAssetId' in payload) {
        setAvatarFile(null)
        setAvatarAction('keep')
      }
      if ('coverColor' in payload || 'coverAssetId' in payload) {
        setCoverFile(null)
        setCoverCleared(false)
        setCoverColor(updated.coverUrl ? null : (updated.coverColor ?? null))
      }
      if (updated.username.toLowerCase() !== user.username.toLowerCase()) {
        navigate(`/u/${encodeURIComponent(updated.username)}`, { replace: true })
      }
      showStatus(['Profile changes saved.', ...notes].join(' '), notes.length > 0)
    } catch (caught) {
      if (caught instanceof ApiError && caught.status === 409) showStatus('That username is already taken.', true)
      else showStatus(messageOf(caught, 'Could not save your profile.'), true)
    } finally {
      submitInFlight.current = false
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
    <form className="profile-edit-form stack" onSubmit={(event) => void submit(event)}>
      <section className="profile-edit-section" aria-labelledby="profile-edit-photo-heading">
        <h3 id="profile-edit-photo-heading">Profile photo</h3>
        <span className="field-label">Choose Avatar Style</span>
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
      </section>

      <section className="profile-edit-section" aria-labelledby="profile-edit-cover-heading">
        <h3 id="profile-edit-cover-heading">Cover background</h3>
        <span className="field-label">Choose a color or image</span>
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
      </section>

      <section className="profile-edit-section" aria-labelledby="profile-edit-details-heading">
        <h3 id="profile-edit-details-heading">Profile details</h3>
        <div>
          <label className="field-label" htmlFor="yp-name">Display Name</label>
          <input id="yp-name" type="text" required maxLength={50} value={displayName} onChange={(event) => setDisplayName(event.target.value)} />
        </div>

        <div>
          <label className="field-label" htmlFor="yp-handle">Username (@handle)</label>
          <input id="yp-handle" type="text" required maxLength={20} value={handle} onChange={(event) => setHandle(event.target.value.toLowerCase())} />
          {handleMessage.text && <p className={`handle-msg ${handleMessage.tone}`} role="status">{handleMessage.text}</p>}
        </div>

        <div>
          <label className="field-label" htmlFor="yp-bio">Bio</label>
          <input id="yp-bio" type="text" maxLength={250} value={bio} onChange={(event) => setBio(event.target.value)} />
        </div>
      </section>

      <section className="profile-edit-section" aria-labelledby="profile-edit-appearance-heading">
        <h3 id="profile-edit-appearance-heading">Appearance</h3>
        <ThemeSelect />
      </section>

      <div className="profile-edit-actions">
        <span className={statusError ? 'inline-error' : 'status'} role={statusError ? 'alert' : 'status'} aria-live={statusError ? 'assertive' : 'polite'}>{status}</span>
        <div className="row">
          <button type="button" className="btn-quiet" onClick={onCancel}>Cancel</button>
          <button type="submit" className="btn-primary" disabled={busy}>{busy ? 'Saving…' : 'Save Changes'}</button>
        </div>
      </div>
    </form>
  )
}

/* ---------- Settings ---------- */

function SettingsPanel({
  initialSection,
  onSectionChange,
  onBack,
  onRestored,
  onUnhidden,
}: {
  initialSection: SettingsTab
  onSectionChange: (section: SettingsTab) => void
  onBack: () => void
  onRestored: (post: Post) => void
  onUnhidden: (postId: string) => void
}) {
  const [section, setSection] = useState<SettingsTab>(initialSection)
  const pills: { id: SettingsTab; label: string }[] = [
    { id: 'deleted', label: 'Deleted Posts' },
    { id: 'hidden', label: 'Hidden for Me' },
    { id: 'blocked', label: 'Blocked Accounts' },
  ]

  if (section === 'about') return <AboutUs onBack={onBack} />
  if (section === 'contact') return <ContactUs onBack={onBack} />

  return (
    <ProfileSecondaryPage
      title="Settings"
      description="Manage deleted posts, hidden posts, and blocked accounts."
      onBack={onBack}
      className="profile-settings-page"
    >
      <nav className="settings-menu" aria-label="Settings sections">
        {pills.map((pill) => (
          <button
            key={pill.id}
            type="button"
            className={`settings-pill ${section === pill.id ? 'active' : ''}`}
            aria-pressed={section === pill.id}
            onClick={() => { setSection(pill.id); onSectionChange(pill.id) }}
          >
            {pill.label}
          </button>
        ))}
      </nav>
      <div className="settings-content">
        {section === 'deleted' && <DeletedPosts onRestored={onRestored} />}
        {section === 'hidden' && <HiddenPosts onUnhide={onUnhidden} />}
        {section === 'blocked' && <BlockedAccounts />}
      </div>
    </ProfileSecondaryPage>
  )
}

const fetchDeleted = (cursor: string | null) => api.getDeletedPosts(cursor)
const fetchHidden = (cursor: string | null) => api.getHiddenPosts(cursor)
const fetchBlocks = (cursor: string | null) => api.getBlocks(cursor)
const fetchHistory = (cursor: string | null) => api.getHistory(cursor)

function DeletedPosts({ onRestored }: { onRestored: (post: Post) => void }) {
  const list = useCursorList<Post>(fetchDeleted)
  const [feedback, setFeedback] = useState<{ message: string; error: boolean } | null>(null)
  const [busyPostId, setBusyPostId] = useState<string | null>(null)
  const busyRef = useRef(false)

  async function restore(post: Post) {
    if (busyRef.current) return
    busyRef.current = true
    setBusyPostId(post.id)
    setFeedback(null)
    try {
      const restored = await api.restorePost(post.id)
      list.setItems((current) => current.filter((item) => item.id !== post.id))
      onRestored({ ...post, ...restored })
      setFeedback({ message: 'Post restored.', error: false })
    } catch (caught) {
      setFeedback({ message: messageOf(caught, 'Could not restore this post.'), error: true })
    } finally {
      busyRef.current = false
      setBusyPostId(null)
    }
  }

  return (
    <section className="settings-section">
      <div className="eyebrow">Settings · Deleted Posts</div>
      <h3 className="mt-8">Deleted Posts</h3>
      <p className="muted">Posts you deleted from your profile. Restore anytime.</p>
      <div className="stack mt-16">
        {feedback && <p className={feedback.error ? 'inline-error' : 'status'} role={feedback.error ? 'alert' : 'status'}>{feedback.message}</p>}
        {!list.loading && !list.error && list.items.length === 0 && <p className="muted">Nothing deleted.</p>}
        {list.items.map((post) => (
          <div key={post.id} className="post-card">
            <PostContent post={post} />
            <div className="row between">
              <span className="muted">Posted {formatDate(post.createdAt)}</span>
              <button type="button" className="btn-quiet" onClick={() => void restore(post)} disabled={busyPostId !== null}>
                {busyPostId === post.id ? 'Restoring…' : 'Restore'}
              </button>
            </div>
          </div>
        ))}
        <ListFooter loading={list.loading} hasMore={list.hasMore} error={list.error} onMore={list.loadMore} onRetry={list.retry} />
      </div>
    </section>
  )
}

function HiddenPosts({ onUnhide }: { onUnhide: (postId: string) => void }) {
  const list = useCursorList<Post>(fetchHidden)
  const [feedback, setFeedback] = useState<{ message: string; error: boolean } | null>(null)
  const [busyPostId, setBusyPostId] = useState<string | null>(null)
  const busyRef = useRef(false)

  async function unhide(post: Post) {
    if (busyRef.current) return
    busyRef.current = true
    setBusyPostId(post.id)
    setFeedback(null)
    try {
      await api.unhidePost(post.id)
      list.setItems((current) => current.filter((item) => item.id !== post.id))
      onUnhide(post.id)
    } catch (caught) {
      setFeedback({ message: messageOf(caught, 'Could not unhide this post.'), error: true })
    } finally {
      busyRef.current = false
      setBusyPostId(null)
    }
  }

  return (
    <section className="settings-section">
      <div className="eyebrow">Settings · Hidden for Me</div>
      <h3 className="mt-8">Hidden From Feed</h3>
      <p className="muted">Posts marked "Not interested" only disappear for you. Unhide anytime.</p>
      <div className="stack mt-16">
        {feedback && <p className={feedback.error ? 'inline-error' : 'status'} role={feedback.error ? 'alert' : 'status'}>{feedback.message}</p>}
        {!list.loading && !list.error && list.items.length === 0 && <p className="muted">Nothing hidden.</p>}
        {list.items.map((post) => (
          <div key={post.id} className="post-card">
            <PostContent post={post} />
            <button type="button" className="btn-quiet" onClick={() => void unhide(post)} disabled={busyPostId !== null}>
              {busyPostId === post.id ? 'Unhiding…' : 'Unhide'}
            </button>
          </div>
        ))}
        <ListFooter loading={list.loading} hasMore={list.hasMore} error={list.error} onMore={list.loadMore} onRetry={list.retry} />
      </div>
    </section>
  )
}

function BlockedAccounts() {
  const list = useCursorList<BlockedUser>(fetchBlocks)
  const [feedback, setFeedback] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const busyRef = useRef(false)

  async function unblock(person: BlockedUser) {
    if (busyRef.current) return
    busyRef.current = true
    setBusy(true)
    setFeedback(null)
    try {
      await api.unblockUser(person.id)
      list.setItems((current) => current.filter((item) => item.id !== person.id))
    } catch (caught) {
      setFeedback(messageOf(caught, 'Could not unblock this account.'))
    } finally {
      busyRef.current = false
      setBusy(false)
    }
  }

  return (
    <section className="settings-section">
      <div className="eyebrow">Settings · Blocked Accounts</div>
      <h3 className="mt-8">Blocked Accounts</h3>
      <p className="muted">Blocked accounts stay hidden until you unblock them.</p>
      <div className="stack mt-16">
        {feedback && <p className="inline-error" role="alert">{feedback}</p>}
        {!list.loading && !list.error && list.items.length === 0 && <p className="muted">No blocked accounts.</p>}
        {list.items.map((person) => (
          <div key={person.id} className="follow-row">
            <div className="follow-person">
              <Avatar user={person} size="small" />
              <div><div className="name">{person.displayName}</div><div className="handle">@{person.username}</div></div>
            </div>
            <button type="button" className="btn-quiet" onClick={() => void unblock(person)} disabled={busy}>
              {busy ? 'Unblocking…' : 'Unblock'}
            </button>
          </div>
        ))}
        <ListFooter loading={list.loading} hasMore={list.hasMore} error={list.error} onMore={list.loadMore} onRetry={list.retry} />
      </div>
    </section>
  )
}

function AboutUs({ onBack }: { onBack: () => void }) {
  const [replay, setReplay] = useState(0)
  return (
    <ProfileSecondaryPage
      title="About Us"
      description="Spill is a social space for your point of view."
      onBack={onBack}
      className="profile-about-page"
    >
      <article className="about-editorial">
        <FireworksLayer replayKey={replay} />
        <p className="about-copy">
          <strong>We are a team of six.</strong>
          <span>We met online through the DEPI program in the software development track for Go blockchain developers.</span>
          <span>We worked together to make this platform, and hope you like it.</span>
        </p>
        <p className="about-names">
          <strong>Our names</strong>
          <span>Yomna Said, Eman Osama, Ahmed Atif, Amgad Deyaa, Mohamed Tamer, and Omar Abdelsalam</span>
        </p>
        <button type="button" className="btn-quiet" onClick={() => setReplay((value) => value + 1)}>Pop Fireworks Again</button>
      </article>
    </ProfileSecondaryPage>
  )
}

function ContactUs({ onBack }: { onBack: () => void }) {
  const [type, setType] = useState('Feature Idea')
  const [message, setMessage] = useState('')
  const [status, setStatus] = useState<{ message: string; error: boolean } | null>(null)
  const [busy, setBusy] = useState(false)
  const submitInFlight = useRef(false)

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (submitInFlight.current) return

    const category = type.trim()
    const feedbackMessage = message.trim()
    if (!category || !feedbackMessage) {
      setStatus({ message: 'Choose a message type and write a message before sending.', error: true })
      return
    }

    submitInFlight.current = true
    setBusy(true)
    setStatus(null)
    try {
      await api.submitFeedback({ category, message: feedbackMessage })
      setMessage('')
      setStatus({ message: 'Your message has been sent. Thank you for your feedback.', error: false })
    } catch (caught) {
      setStatus({ message: messageOf(caught, 'Could not submit your feedback.'), error: true })
    } finally {
      submitInFlight.current = false
      setBusy(false)
    }
  }

  return (
    <ProfileSecondaryPage
      title="Get in Touch"
      description="Share a feature idea, report an issue, or send us a message."
      onBack={onBack}
      className="profile-contact-page"
    >
      <form className="contact-form" onSubmit={(event) => void submit(event)}>
        <label className="field-label" htmlFor="contact-type">Message type</label>
        <select
          id="contact-type"
          value={type}
          required
          disabled={busy}
          onChange={(event) => { setType(event.target.value); setStatus(null) }}
        >
          <option value="Feature Idea">Feature Idea</option>
          <option value="Report an Issue">Report an Issue / Complaint</option>
          <option value="General Message">General Message</option>
        </select>
        <label className="field-label" htmlFor="contact-message">Your message</label>
        <textarea
          id="contact-message"
          value={message}
          maxLength={2000}
          placeholder="Write a message, complaint, or a feature idea you'd love to see..."
          required
          disabled={busy}
          onChange={(event) => { setMessage(event.target.value); setStatus(null) }}
        />
        <div className="contact-form-actions">
          {status && <p className={status.error ? 'inline-error' : 'status'} role={status.error ? 'alert' : 'status'}>{status.message}</p>}
          <button type="submit" className="btn-primary" disabled={busy}>{busy ? 'Sending…' : 'Send Message'}</button>
        </div>
      </form>
    </ProfileSecondaryPage>
  )
}

/* ---------- History ---------- */

function describeHistory(entry: HistoryEntry): string {
  if (entry.action === 'like') return 'Liked a post'
  if (entry.action === 'comment') return 'Commented on a post'
  if (entry.action === 'repost') return 'Reposted a post'
  return entry.action
}

function HistoryPanel({ onBack }: { onBack: () => void }) {
  const list = useCursorList<HistoryEntry>(fetchHistory)
  const [feedback, setFeedback] = useState<{ message: string; error: boolean } | null>(null)
  const [clearing, setClearing] = useState(false)
  const clearInFlight = useRef(false)

  async function clear() {
    if (clearInFlight.current || !window.confirm('Clear your activity history? This cannot be undone.')) return
    clearInFlight.current = true
    setClearing(true)
    setFeedback(null)
    try {
      await api.clearHistory()
      list.reset()
      setFeedback({ message: 'History cleared.', error: false })
    } catch (caught) {
      setFeedback({ message: messageOf(caught, 'Could not clear your history.'), error: true })
    } finally {
      clearInFlight.current = false
      setClearing(false)
    }
  }

  return (
    <ProfileSecondaryPage
      title="History"
      description="A chronological record of your activity."
      onBack={onBack}
      className="profile-history-page"
    >
      <section className="history-section" aria-labelledby="history-activity-heading">
        <div className="history-section-header">
          <h3 id="history-activity-heading">Activity Log</h3>
          <button type="button" className="btn-quiet" onClick={() => void clear()} disabled={clearing || list.loading}>
            {clearing ? 'Clearing…' : 'Clear Log'}
          </button>
        </div>
        <div className="stack mt-16">
          {feedback && <p className={feedback.error ? 'inline-error' : 'status'} role={feedback.error ? 'alert' : 'status'}>{feedback.message}</p>}
          {!list.loading && !list.error && list.items.length === 0 && <p className="history-empty">No activity yet.</p>}
          {!!list.items.length && (
            <ol className="history-list">
              {list.items.map((entry) => (
                <li key={entry.id} className="history-item">
                  <span>{describeHistory(entry)}</span>
                  <time className="muted" dateTime={entry.createdAt}>{formatDate(entry.createdAt)}</time>
                </li>
              ))}
            </ol>
          )}
          <ListFooter loading={list.loading} hasMore={list.hasMore} error={list.error} onMore={list.loadMore} onRetry={list.retry} />
        </div>
      </section>
    </ProfileSecondaryPage>
  )
}

/* ---------- Followers / Following ---------- */

function FollowList({ kind, user, onBack }: { kind: 'followers' | 'following'; user: PrivateUser; onBack: () => void }) {
  const { updateCurrentUser } = useAuth()
  const fetchPage = useCallback(
    (cursor: string | null) => (kind === 'followers' ? api.getFollowers(user.id, cursor) : api.getFollowing(user.id, cursor)),
    [kind, user.id],
  )
  const list = useCursorList<PublicUser>(fetchPage)
  const [followingIds, setFollowingIds] = useState<Set<string> | null>(null)
  const [relationshipLoading, setRelationshipLoading] = useState(kind === 'followers')
  const [relationshipError, setRelationshipError] = useState<string | null>(null)
  const [feedback, setFeedback] = useState<string | null>(null)
  const [actionBusy, setActionBusy] = useState(false)
  const actionInFlight = useRef(false)
  const relationshipRequestId = useRef(0)

  const loadFollowingState = useCallback(async () => {
    if (kind !== 'followers') return
    const activeRequest = ++relationshipRequestId.current
    setRelationshipLoading(true)
    setRelationshipError(null)
    try {
      const ids = new Set<string>()
      const cursors = new Set<string>()
      let cursor: string | null = null
      let hasMore = true
      while (hasMore) {
        const page = await api.getFollowing(user.id, cursor)
        page.data.forEach((person) => ids.add(person.id))
        const nextCursor = page.pagination.nextCursor
        hasMore = Boolean(page.pagination.hasMore && nextCursor && !cursors.has(nextCursor))
        if (hasMore && nextCursor) {
          cursors.add(nextCursor)
          cursor = nextCursor
        }
      }
      if (relationshipRequestId.current === activeRequest) setFollowingIds(ids)
    } catch (caught) {
      if (relationshipRequestId.current === activeRequest) {
        setRelationshipError(messageOf(caught, 'Could not check follow relationships.'))
      }
    } finally {
      if (relationshipRequestId.current === activeRequest) setRelationshipLoading(false)
    }
  }, [kind, user.id])

  useEffect(() => {
    if (kind !== 'followers') {
      setRelationshipLoading(false)
      setFollowingIds(null)
      setRelationshipError(null)
      return
    }
    setFollowingIds(null)
    void loadFollowingState()
    return () => { relationshipRequestId.current += 1 }
  }, [kind, loadFollowingState])

  async function setFollow(person: PublicUser, following: boolean) {
    if (actionInFlight.current) return
    const previousFollowing = kind === 'following'
      ? true
      : followingIds?.has(person.id) ?? (typeof person.is_following === 'boolean' ? person.is_following : null)
    if (previousFollowing === null) {
      setFeedback('Follow status is not available yet. Try again after it loads.')
      return
    }
    actionInFlight.current = true
    setActionBusy(true)
    setFeedback(null)
    try {
      const result = await api.follow(person.id, following)
      const countDelta = result.following === previousFollowing ? 0 : result.following ? 1 : -1
      if (countDelta !== 0) {
        updateCurrentUser((current) => current?.id === user.id
          ? { ...current, followingCount: Math.max(0, current.followingCount + countDelta) }
          : current)
      }
      setFollowingIds((current) => {
        if (!current) return current
        const next = new Set(current)
        if (result.following) next.add(person.id)
        else next.delete(person.id)
        return next
      })
      if (kind === 'following' && !result.following) {
        list.setItems((current) => current.filter((item) => item.id !== person.id))
      } else {
        list.setItems((current) => current.map((item) => (
          item.id === person.id ? { ...item, is_following: result.following } : item
        )))
      }
      if (result.following !== following) setFeedback('The follow state did not change as requested.')
    } catch (caught) {
      setFeedback(messageOf(caught, 'Could not update follow.'))
    } finally {
      actionInFlight.current = false
      setActionBusy(false)
    }
  }

  async function block(person: PublicUser) {
    if (actionInFlight.current) return
    actionInFlight.current = true
    setActionBusy(true)
    setFeedback(null)
    try {
      await api.blockUser(person.id)
      list.setItems((current) => current.filter((item) => item.id !== person.id))
    } catch (caught) {
      setFeedback(messageOf(caught, 'Could not block this account.'))
    } finally {
      actionInFlight.current = false
      setActionBusy(false)
    }
  }

  const canChangeFollow = kind === 'following' || followingIds !== null

  return (
    <ProfileSecondaryPage
      title={kind === 'followers' ? 'Followers' : 'Following'}
      description={kind === 'followers' ? 'People who follow your profile.' : 'Accounts you currently follow.'}
      onBack={onBack}
      className="profile-follow-page"
    >
      <div className="profile-account-list">
        {feedback && <p className="inline-error" role="alert">{feedback}</p>}
        {relationshipLoading && <p className="muted" role="status">Checking follow relationships…</p>}
        {relationshipError && (
          <div className="inline-error" role="alert">
            <span>{relationshipError}</span>
            <button type="button" className="text-button" onClick={() => void loadFollowingState()}>Try again</button>
          </div>
        )}
        {!list.loading && !list.error && list.items.length === 0 && <p className="muted">{kind === 'followers' ? 'No followers yet.' : 'You are not following anyone yet.'}</p>}
        {list.items.map((person) => {
          const following = kind === 'following' || followingIds?.has(person.id) === true || person.is_following === true
          return (
            <ProfileAccountRow
              key={person.id}
              user={person}
              followsYou={person.is_followed_by}
              trailing={(
                <div className="follow-actions">
                <button
                  type="button"
                  className="btn-quiet"
                  onClick={() => void setFollow(person, !following)}
                  disabled={actionBusy || !canChangeFollow}
                >
                  {actionBusy ? 'Updating…' : following ? 'Unfollow' : 'Follow back'}
                </button>
                <button type="button" className="btn-danger-quiet" onClick={() => void block(person)} disabled={actionBusy}>
                  {actionBusy ? 'Updating…' : 'Block'}
                </button>
                </div>
              )}
            />
          )
        })}
        <ListFooter loading={list.loading} hasMore={list.hasMore} error={list.error} onMore={list.loadMore} onRetry={list.retry} />
      </div>
    </ProfileSecondaryPage>
  )
}
