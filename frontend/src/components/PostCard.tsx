import { useRef, useState, type FormEvent } from 'react'
import { Link } from 'react-router-dom'
import { api } from '../services/api'
import type { Post } from '../types'
import { Avatar } from './Avatar'
import { Icon } from './Icon'
import { useAuth } from '../services/useAuth'
import { publishPostChange } from '../services/post-sync'

function timeAgo(value: string): string {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  const minutes = Math.max(0, Math.floor((Date.now() - date.getTime()) / 60_000))
  if (minutes < 1) return 'now'
  if (minutes < 60) return `${minutes}m`
  const hours = Math.floor(minutes / 60)
  if (hours < 24) return `${hours}h`
  const days = Math.floor(hours / 24)
  if (days < 7) return `${days}d`
  return date.toLocaleDateString(undefined, { month: 'short', day: 'numeric' })
}

export function PostCard({
  post: initialPost,
  onChange,
  onDeleted,
  onHidden,
  editAllowed = true,
}: {
  post: Post
  onChange: (post: Post) => void
  onDeleted?: (postId: string) => void
  onHidden?: (postId: string) => void
  editAllowed?: boolean
}) {
  const { user } = useAuth()
  const post = initialPost
  const [busy, setBusy] = useState(false)
  const [hiding, setHiding] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [shareOpen, setShareOpen] = useState(false)
  const [quote, setQuote] = useState('')
  const [editOpen, setEditOpen] = useState(false)
  const [deleteOpen, setDeleteOpen] = useState(false)
  const [editBody, setEditBody] = useState(post.body)
  const shareInFlight = useRef(false)
  const hideInFlight = useRef(false)
  const canManage = user?.id === post.authorId || user?.role === 'admin'

  function update(next: Post) {
    onChange(next)
  }

  async function toggleLike() {
    if (busy) return
    setBusy(true)
    setError(null)
    try {
      const wasLiked = Boolean(post.liked)
      const result = await api.likePost(post.id, !wasLiked)
      const nextPost = {
        ...post,
        liked: result.liked,
        likeCount: Math.max(0, post.likeCount + (result.liked === wasLiked ? 0 : result.liked ? 1 : -1)),
      }
      update(nextPost)
      publishPostChange({ type: 'updated', post: nextPost })
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : 'Could not update the like.')
    } finally {
      setBusy(false)
    }
  }

  async function share() {
    if (busy || shareInFlight.current) return
    shareInFlight.current = true
    setBusy(true)
    setError(null)
    let shareSucceeded = false
    try {
      const share = await api.sharePost(post.id, quote.trim())
      shareSucceeded = true
      setQuote('')
      setShareOpen(false)
      const sharedPost = { ...post, shareCount: post.shareCount + 1 }
      update(sharedPost)
      publishPostChange({ type: 'updated', post: sharedPost })
      const refreshedPost = await api.getPost(share.postId)
      update(refreshedPost)
      publishPostChange({ type: 'updated', post: refreshedPost })
    } catch (reason) {
      const message = reason instanceof Error ? reason.message : 'Could not share this post.'
      setError(shareSucceeded
        ? `Shared successfully, but the post could not be refreshed: ${message}`
        : message)
    } finally {
      shareInFlight.current = false
      setBusy(false)
    }
  }

  async function saveEdit(event: FormEvent) {
    event.preventDefault()
    if (!editBody.trim()) {
      setError('A post cannot be empty.')
      return
    }
    setBusy(true)
    setError(null)
    try {
      const next = await api.updatePost(post.id, editBody.trim())
      update(next)
      publishPostChange({ type: 'updated', post: next })
      setEditOpen(false)
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : 'Could not update this post.')
    } finally {
      setBusy(false)
    }
  }

  async function deletePost() {
    setBusy(true)
    setError(null)
    try {
      await api.deletePost(post.id)
      publishPostChange({ type: 'deleted', postId: post.id })
      onDeleted?.(post.id)
      setDeleteOpen(false)
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : 'Could not delete this post.')
    } finally {
      setBusy(false)
    }
  }

  async function hidePost() {
    if (busy || hideInFlight.current) return
    hideInFlight.current = true
    setBusy(true)
    setHiding(true)
    setError(null)
    try {
      await api.hidePost(post.id)
      onHidden?.(post.id)
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : 'Could not hide this post.')
    } finally {
      hideInFlight.current = false
      setHiding(false)
      setBusy(false)
    }
  }

  const author = post.author
  const authorSummary = (
    <>
      <Avatar user={author} />
      <span>
        <strong>{author?.displayName ?? 'Spill member'}</strong>
        <small>{author ? `@${author.username}` : `Member ${post.authorId.slice(0, 8)}`} <span aria-hidden="true">·</span> {timeAgo(post.createdAt)}</small>
      </span>
    </>
  )

  return (
    <article className="post-card">
      <header className="post-head">
        {author ? (
          <Link className="author-link" to={`/u/${encodeURIComponent(author.username)}`} aria-label={`View ${author.displayName} profile`}>
            {authorSummary}
          </Link>
        ) : <div className="author-link">{authorSummary}</div>}
        <span className="post-head-actions">
          {author?.role === 'admin' && <span className="role-pill">Admin</span>}
          {canManage && (
            <>
              {editAllowed && <button type="button" className="text-button post-manage-button" onClick={() => {
                setEditBody(post.body)
                setEditOpen(true)
              }}>Edit</button>}
              <button type="button" className="text-button post-manage-button post-delete-button" onClick={() => setDeleteOpen(true)}>Delete</button>
            </>
          )}
          {user && onHidden && (
            <button type="button" className="text-button post-manage-button" onClick={() => void hidePost()} disabled={busy}>
              {hiding ? 'Hiding…' : 'Hide'}
            </button>
          )}
        </span>
      </header>

      <PostContent post={post} />
      {post.repostedFromPostId && (
        <div className="post-repost">
          {post.repostedFromPost
            ? post.repostedFromPost.body.trim()
              ? <p className="post-body">{post.repostedFromPost.body}</p>
              : <p className="muted-copy">Original post has no text.</p>
            : <p className="muted-copy">Original post unavailable</p>}
        </div>
      )}

      <div className="post-stats" aria-label="Post engagement">
        <span>{post.likeCount} likes</span>
        <Link to={`/p/${encodeURIComponent(post.id)}`}>{post.commentCount} comments</Link>
        <span>{post.shareCount} shares</span>
      </div>

      <div className="post-actions">
        <button
          type="button"
          className={`post-action ${post.liked ? 'post-action--liked' : ''}`}
          onClick={() => void toggleLike()}
          disabled={busy}
          aria-pressed={Boolean(post.liked)}
        >
          <Icon name="heart" size={19} />
          <span>{post.liked ? 'Liked' : 'Like'}</span>
        </button>
        <Link className="post-action" to={`/p/${encodeURIComponent(post.id)}`}>
          <Icon name="message" size={19} />
          <span>Comment</span>
        </Link>
        <button type="button" className="post-action" onClick={() => setShareOpen(true)}>
          <Icon name="share" size={18} />
          <span>Share</span>
        </button>
      </div>

      {error && <p className="inline-error" role="alert">{error}</p>}

      {shareOpen && (
        <div className="modal-backdrop" role="presentation" onMouseDown={(event) => {
          if (event.target === event.currentTarget) setShareOpen(false)
        }}>
          <section className="dialog-card" role="dialog" aria-modal="true" aria-labelledby={`share-title-${post.id}`}>
            <div className="dialog-head">
              <h2 id={`share-title-${post.id}`}>Share this post</h2>
              <button type="button" className="icon-button" aria-label="Close dialog" onClick={() => setShareOpen(false)}>
                <Icon name="close" />
              </button>
            </div>
            <p className="muted-copy">Add a note, or share it as is.</p>
            <textarea
              value={quote}
              onChange={(event) => setQuote(event.target.value)}
              placeholder="Write a note…"
              rows={4}
              maxLength={500}
              aria-label="Optional share note"
            />
            <div className="dialog-actions">
              <button type="button" className="button button--quiet" onClick={() => setShareOpen(false)}>Cancel</button>
              <button type="button" className="button button--primary" onClick={() => void share()} disabled={busy}>
                {busy ? 'Sharing…' : 'Share post'}
              </button>
            </div>
          </section>
        </div>
      )}

      {editOpen && (
        <div className="modal-backdrop" role="presentation" onMouseDown={(event) => {
          if (event.target === event.currentTarget) setEditOpen(false)
        }}>
          <section className="dialog-card" role="dialog" aria-modal="true" aria-labelledby={`edit-title-${post.id}`}>
            <div className="dialog-head">
              <h2 id={`edit-title-${post.id}`}>Edit post</h2>
              <button type="button" className="icon-button" aria-label="Close edit dialog" onClick={() => setEditOpen(false)}>
                <Icon name="close" />
              </button>
            </div>
            <form onSubmit={(event) => void saveEdit(event)}>
              <textarea
                value={editBody}
                onChange={(event) => setEditBody(event.target.value)}
                rows={6}
                maxLength={2000}
                aria-label="Post text"
              />
              <small className="character-count">{editBody.length} / 2000</small>
              {error && <p className="inline-error" role="alert">{error}</p>}
              <div className="dialog-actions">
                <button type="button" className="button button--quiet" onClick={() => setEditOpen(false)} disabled={busy}>Cancel</button>
                <button type="submit" className="button button--primary" disabled={busy || !editBody.trim()}>
                  {busy ? 'Saving…' : 'Save changes'}
                </button>
              </div>
            </form>
          </section>
        </div>
      )}

      {deleteOpen && (
        <div className="modal-backdrop" role="presentation" onMouseDown={(event) => {
          if (event.target === event.currentTarget) setDeleteOpen(false)
        }}>
          <section className="dialog-card" role="alertdialog" aria-modal="true" aria-labelledby={`delete-title-${post.id}`}>
            <div className="dialog-head">
              <h2 id={`delete-title-${post.id}`}>Delete this post?</h2>
              <button type="button" className="icon-button" aria-label="Close delete dialog" onClick={() => setDeleteOpen(false)}>
                <Icon name="close" />
              </button>
            </div>
            <p className="muted-copy">This removes the post and cannot be undone.</p>
            {error && <p className="inline-error" role="alert">{error}</p>}
            <div className="dialog-actions">
              <button type="button" className="button button--quiet" onClick={() => setDeleteOpen(false)} disabled={busy}>Cancel</button>
              <button type="button" className="button button--danger" onClick={() => void deletePost()} disabled={busy}>
                {busy ? 'Deleting…' : 'Delete post'}
              </button>
            </div>
          </section>
        </div>
      )}
    </article>
  )
}

export function PostContent({ post }: { post: Pick<Post, 'body' | 'assets'> }) {
  const body = typeof post.body === 'string' ? post.body : ''
  const assets = Array.isArray(post.assets)
    ? post.assets.filter((asset) => Boolean(asset) && typeof asset.url === 'string' && asset.url.length > 0)
    : []

  return (
    <>
      {body.trim() && <p className="post-body">{body}</p>}
      {!!assets.length && (
        <div className={`post-images ${assets.length > 1 ? 'post-images--grid' : ''}`}>
          {assets.map((asset) => (
            <a key={asset.id || asset.url} href={asset.url} target="_blank" rel="noreferrer" className="post-image-link">
              <img src={asset.url} alt="Attached to post" loading="lazy" />
            </a>
          ))}
        </div>
      )}
    </>
  )
}
