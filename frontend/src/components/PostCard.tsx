import { useEffect, useRef, useState, type FormEvent } from 'react'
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
  const isRepost = Boolean(post.repostedFromPostId)
  const hasOwnContent = Boolean(post.body.trim()) || Boolean(
    post.assets?.some((asset) => Boolean(asset) && typeof asset.url === 'string' && asset.url.length > 0),
  )
  const isPlainRepost = isRepost && !hasOwnContent
  const repostedOriginal = post.repostedFromPost ?? null

  useEffect(() => {
    if (!shareOpen) return undefined
    function onKeyDown(event: KeyboardEvent) {
      if (event.key === 'Escape' && !busy) setShareOpen(false)
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [shareOpen, busy])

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
    const targetPostId = isPlainRepost && repostedOriginal ? repostedOriginal.id : post.id
    try {
      const createdRepost = await api.repostPost(targetPostId, quote.trim())
      shareSucceeded = true
      setQuote('')
      setShareOpen(false)
      publishPostChange({ type: 'created', post: createdRepost })
      if (targetPostId === post.id) {
        const sharedPost = { ...post, shareCount: post.shareCount + 1 }
        update(sharedPost)
        publishPostChange({ type: 'updated', post: sharedPost })
        const refreshedPost = await api.getPost(post.id)
        update(refreshedPost)
        publishPostChange({ type: 'updated', post: refreshedPost })
      } else {
        const refreshedOriginal = await api.getPost(targetPostId)
        publishPostChange({ type: 'updated', post: refreshedOriginal })
        const updatedCard = { ...post, repostedFromPost: refreshedOriginal }
        update(updatedCard)
        publishPostChange({ type: 'updated', post: updatedCard })
      }
    } catch (reason) {
      const message = reason instanceof Error ? reason.message : 'Could not repost this post.'
      setError(shareSucceeded
        ? `Reposted successfully, but the post could not be refreshed: ${message}`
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
      if (post.repostedFromPostId) {
        try {
          const refreshedOriginal = await api.getPost(post.repostedFromPostId)
          publishPostChange({ type: 'updated', post: refreshedOriginal })
        } catch {
          // Original post may no longer be accessible.
        }
      }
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

  const displayPost = isPlainRepost && repostedOriginal ? repostedOriginal : post
  const displayAuthor = displayPost.author
  const authorSummary = (
    <>
      <Avatar user={displayAuthor} />
      <span>
        <strong>{displayAuthor?.displayName ?? 'Spill member'}</strong>
        <small>{displayAuthor ? `@${displayAuthor.username}` : `Member ${displayPost.authorId.slice(0, 8)}`} <span aria-hidden="true">·</span> {timeAgo(displayPost.createdAt)}</small>
      </span>
    </>
  )

  const reposterLabel = post.author?.displayName ?? `Member ${post.authorId.slice(0, 8)}`
  const originalHasContent = Boolean(repostedOriginal?.body.trim()) || Boolean(
    repostedOriginal?.assets?.some((asset) => Boolean(asset) && typeof asset.url === 'string' && asset.url.length > 0),
  )

  return (
    <article className={`post-card ${isPlainRepost ? 'post-card--repost' : ''}`}>
      {isPlainRepost && (
        <div className="post-repost-banner">
          <Icon name="repost" size={14} />
          {post.author ? (
            <Link to={`/u/${encodeURIComponent(post.author.username)}`}>{reposterLabel}</Link>
          ) : (
            <span>{reposterLabel}</span>
          )}
          <span>reposted</span>
          <span aria-hidden="true">·</span>
          <time dateTime={post.createdAt}>{timeAgo(post.createdAt)}</time>
        </div>
      )}

      <header className="post-head">
        {displayAuthor ? (
          <Link className="author-link" to={`/u/${encodeURIComponent(displayAuthor.username)}`} aria-label={`View ${displayAuthor.displayName} profile`}>
            {authorSummary}
          </Link>
        ) : <div className="author-link">{authorSummary}</div>}
        <span className="post-head-actions">
          {displayAuthor?.role === 'admin' && <span className="role-pill">Admin</span>}
          {isPlainRepost && repostedOriginal && (
            <Link className="text-button post-manage-button" to={`/p/${encodeURIComponent(repostedOriginal.id)}`}>Original</Link>
          )}
          {canManage && (
            <>
              {editAllowed && !isPlainRepost && <button type="button" className="text-button post-manage-button" onClick={() => {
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

      {isPlainRepost ? (
        repostedOriginal ? (
          originalHasContent
            ? <PostContent post={repostedOriginal} />
            : <p className="muted-copy">Original post has no text.</p>
        ) : (
          <div className="post-repost post-repost--unavailable">
            <p className="muted-copy">Original post unavailable.</p>
          </div>
        )
      ) : (
        <>
          <PostContent post={post} />
          {isRepost && (
            <div className="post-repost">
              {repostedOriginal ? (
                <>
                  <div className="post-repost-head">
                    {repostedOriginal.author ? (
                      <Link
                        className="post-repost-author"
                        to={`/u/${encodeURIComponent(repostedOriginal.author.username)}`}
                      >
                        <Avatar user={repostedOriginal.author} size="small" />
                        <strong>{repostedOriginal.author.displayName}</strong>
                        <span>@{repostedOriginal.author.username}</span>
                        <span aria-hidden="true">·</span>
                        <time dateTime={repostedOriginal.createdAt}>{timeAgo(repostedOriginal.createdAt)}</time>
                      </Link>
                    ) : (
                      <div className="post-repost-author">
                        <Avatar user={undefined} size="small" />
                        <strong>Spill member</strong>
                        <span>Member {repostedOriginal.authorId.slice(0, 8)}</span>
                        <span aria-hidden="true">·</span>
                        <time dateTime={repostedOriginal.createdAt}>{timeAgo(repostedOriginal.createdAt)}</time>
                      </div>
                    )}
                    <Link className="post-repost-link" to={`/p/${encodeURIComponent(repostedOriginal.id)}`}>View post</Link>
                  </div>
                  {originalHasContent
                    ? <PostContent post={repostedOriginal} />
                    : <p className="muted-copy">Original post has no text.</p>}
                </>
              ) : (
                <p className="muted-copy">Original post unavailable.</p>
              )}
            </div>
          )}
        </>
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
        <button type="button" className="post-action" onClick={() => {
          setError(null)
          setShareOpen(true)
        }}>
          <Icon name="repost" size={18} />
          <span>Share</span>
        </button>
      </div>

      {error && !shareOpen && <p className="inline-error" role="alert">{error}</p>}

      {shareOpen && (
        <div className="modal-backdrop" role="presentation" onMouseDown={(event) => {
          if (event.target === event.currentTarget && !busy) setShareOpen(false)
        }}>
          <section className="dialog-card" role="dialog" aria-modal="true" aria-labelledby={`share-title-${post.id}`}>
            <div className="dialog-head">
              <h2 id={`share-title-${post.id}`}>Repost</h2>
              <button type="button" className="icon-button" aria-label="Close dialog" onClick={() => setShareOpen(false)} disabled={busy}>
                <Icon name="close" />
              </button>
            </div>
            <label htmlFor={`repost-note-${post.id}`} className="dialog-label">Quote (optional)</label>
            <p id={`repost-hint-${post.id}`} className="muted-copy">Add your thoughts to quote-repost, or leave it blank to repost as is.</p>
            <textarea
              id={`repost-note-${post.id}`}
              value={quote}
              onChange={(event) => setQuote(event.target.value)}
              placeholder="Add a comment…"
              rows={4}
              maxLength={2000}
              aria-describedby={`repost-hint-${post.id}`}
            />
            {error && <p className="inline-error" role="alert">{error}</p>}
            <div className="dialog-actions">
              <button type="button" className="button button--quiet" onClick={() => setShareOpen(false)} disabled={busy}>Cancel</button>
              <button type="button" className="button button--primary" onClick={() => void share()} disabled={busy}>
                {busy ? 'Reposting…' : quote.trim() ? 'Quote repost' : 'Repost'}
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
