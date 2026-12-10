import { useCallback, useEffect, useRef, useState } from 'react'
import { Link } from 'react-router-dom'
import { api } from '../services/api'
import type { NotificationItem } from '../types'
import { Avatar } from './Avatar'
import { Icon, type IconName } from './Icon'

type NotificationFilter = 'all' | 'like' | 'comment' | 'repost' | 'follow'

const NOTIFICATION_TABS: { id: NotificationFilter; label: string }[] = [
  { id: 'all', label: 'All' },
  { id: 'like', label: 'Likes' },
  { id: 'comment', label: 'Comments' },
  { id: 'repost', label: 'Reposts' },
  { id: 'follow', label: 'Follows' },
]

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

function mergeUnique(existing: NotificationItem[], incoming: NotificationItem[]): NotificationItem[] {
  const known = new Set(existing.map((item) => item.id))
  const additions = incoming.filter((item) => {
    if (known.has(item.id)) return false
    known.add(item.id)
    return true
  })
  return [...existing, ...additions]
}

function notificationMeta(item: NotificationItem): { icon: IconName; tone: string; verb: string } {
  switch (item.type) {
    case 'like':
      return { icon: 'heart', tone: 'is-like', verb: 'liked your post' }
    case 'comment':
      return { icon: 'message', tone: 'is-comment', verb: 'commented on your post' }
    case 'repost':
      return { icon: 'repost', tone: 'is-repost', verb: 'reposted your post' }
    case 'follow':
      return { icon: 'user-plus', tone: 'is-follow', verb: 'followed you' }
    default:
      return { icon: 'bell', tone: '', verb: 'interacted with you' }
  }
}

export function NotificationsPage({
  unreadCount,
  onUnreadCountChange,
}: {
  unreadCount: number
  onUnreadCountChange: (next: number) => void
}) {
  const [items, setItems] = useState<NotificationItem[]>([])
  const [cursor, setCursor] = useState<string | null>(null)
  const [hasMore, setHasMore] = useState(false)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [filter, setFilter] = useState<NotificationFilter>('all')
  const [markingAll, setMarkingAll] = useState(false)
  const requestId = useRef(0)
  const inFlight = useRef(false)
  const failedCursor = useRef<string | null>(null)
  const seenCursors = useRef(new Set<string>())
  const unreadRef = useRef(unreadCount)

  useEffect(() => {
    unreadRef.current = unreadCount
  }, [unreadCount])

  const load = useCallback(async (nextCursor: string | null = null) => {
    if (inFlight.current) return
    const activeRequest = ++requestId.current
    inFlight.current = true
    setLoading(true)
    setError(null)
    try {
      const page = await api.getNotifications(nextCursor)
      if (requestId.current !== activeRequest) return
      failedCursor.current = null
      if (nextCursor !== null) seenCursors.current.add(nextCursor)
      const pageCursor = page.pagination.nextCursor
      const more = Boolean(page.pagination.hasMore && pageCursor && !seenCursors.current.has(pageCursor))
      setItems((current) => nextCursor !== null ? mergeUnique(current, page.data) : page.data)
      setCursor(more ? pageCursor : null)
      setHasMore(more)
    } catch (reason) {
      if (requestId.current === activeRequest) {
        failedCursor.current = nextCursor
        setError(reason instanceof Error ? reason.message : 'Could not load notifications.')
      }
    } finally {
      if (requestId.current === activeRequest) {
        inFlight.current = false
        setLoading(false)
      }
    }
  }, [])

  useEffect(() => {
    let cancelled = false
    const activeRequest = ++requestId.current
    inFlight.current = true
    api.getNotifications(null)
      .then((page) => {
        if (cancelled || requestId.current !== activeRequest) return
        failedCursor.current = null
        const pageCursor = page.pagination.nextCursor
        const more = Boolean(page.pagination.hasMore && pageCursor)
        setItems(page.data)
        setCursor(more ? pageCursor : null)
        setHasMore(more)
        setError(null)
      })
      .catch((reason: unknown) => {
        if (cancelled || requestId.current !== activeRequest) return
        failedCursor.current = null
        setError(reason instanceof Error ? reason.message : 'Could not load notifications.')
      })
      .finally(() => {
        if (!cancelled && requestId.current === activeRequest) {
          inFlight.current = false
          setLoading(false)
        }
      })

    return () => {
      cancelled = true
      requestId.current += 1
      inFlight.current = false
    }
  }, [])

  async function markOneRead(item: NotificationItem) {
    if (item.readAt) return
    const now = new Date().toISOString()
    setItems((current) => current.map((candidate) => candidate.id === item.id ? { ...candidate, readAt: now } : candidate))
    onUnreadCountChange(Math.max(0, unreadRef.current - 1))
    try {
      await api.markNotificationRead(item.id)
    } catch {
      // Keep UI responsive; next sync will reconcile if the call failed.
    }
  }

  async function markAllRead() {
    if (markingAll || unreadCount === 0) return
    setMarkingAll(true)
    setError(null)
    try {
      await api.markAllNotificationsRead()
      const now = new Date().toISOString()
      setItems((current) => current.map((item) => item.readAt ? item : { ...item, readAt: now }))
      onUnreadCountChange(0)
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : 'Could not mark notifications as read.')
    } finally {
      setMarkingAll(false)
    }
  }

  const visibleItems = filter === 'all' ? items : items.filter((item) => item.type === filter)
  const hasUnread = unreadCount > 0 || items.some((item) => !item.readAt)

  return (
    <main className="page-content">
      <header className="page-header">
        <div>
          <span className="eyebrow">STAY IN THE LOOP</span>
          <h1>Notifications</h1>
        </div>
        {hasUnread && (
          <button
            type="button"
            className="button button--quiet button--small"
            onClick={() => void markAllRead()}
            disabled={markingAll}
          >
            <Icon name="check" size={14} />
            <span>{markingAll ? 'Marking…' : 'Mark all read'}</span>
          </button>
        )}
      </header>

      <div className="search-tabs" role="tablist" aria-label="Filter notifications">
        {NOTIFICATION_TABS.map((tab) => (
          <button
            key={tab.id}
            type="button"
            role="tab"
            aria-selected={filter === tab.id}
            className={filter === tab.id ? 'search-tab is-active' : 'search-tab'}
            onClick={() => setFilter(tab.id)}
          >
            {tab.label}
          </button>
        ))}
      </div>

      {loading && !items.length && (
        <div className="state-card state-card--loading">
          <span className="spinner" />
          <span>Checking your notifications…</span>
        </div>
      )}

      {error && (
        <div className={`state-card state-card--error ${items.length ? 'state-card--compact' : ''}`} role="alert">
          <strong>That didn’t load.</strong>
          <p>{error}</p>
          <button type="button" className="text-button" onClick={() => void load(failedCursor.current)}>Try again</button>
        </div>
      )}

      {!loading && !error && visibleItems.length === 0 && (
        <div className="state-card state-card--empty">
          <strong>Nothing here yet.</strong>
          <p>
            {filter === 'all'
              ? 'When people like, comment, repost, or follow you, it will show up here.'
              : `No ${filter} notifications yet.`}
          </p>
        </div>
      )}

      {visibleItems.length > 0 && (
        <ol className="notification-list">
          {visibleItems.map((item) => {
            const meta = notificationMeta(item)
            const isUnread = !item.readAt
            return (
              <li
                key={item.id}
                className={`notification-item ${isUnread ? 'notification-item--unread' : ''}`}
              >
                <span className={`notification-icon ${meta.tone}`} aria-hidden="true">
                  <Icon name={meta.icon} size={17} />
                </span>
                <div className="notification-body">
                  <div className="notification-head">
                    <Link
                      className="notification-actor"
                      to={`/u/${encodeURIComponent(item.actor.username)}`}
                      onClick={() => void markOneRead(item)}
                    >
                      <Avatar user={item.actor} size="small" />
                      <strong>{item.actor.displayName}</strong>
                      <span className="notification-handle">@{item.actor.username}</span>
                    </Link>
                    <span className="notification-verb">{meta.verb}</span>
                    <time className="notification-time" dateTime={item.createdAt}>{timeAgo(item.createdAt)}</time>
                  </div>

                  {item.commentPreview && (
                    <p className="notification-comment">“{item.commentPreview}”</p>
                  )}

                  {item.postPreview && (
                    <p className="notification-preview">{item.postPreview}</p>
                  )}

                  <div className="notification-foot">
                    {item.postId ? (
                      <Link
                        className="notification-link"
                        to={`/p/${encodeURIComponent(item.postId)}`}
                        onClick={() => void markOneRead(item)}
                      >
                        View post <Icon name="arrow-right" size={13} />
                      </Link>
                    ) : (
                      <Link
                        className="notification-link"
                        to={`/u/${encodeURIComponent(item.actor.username)}`}
                        onClick={() => void markOneRead(item)}
                      >
                        View profile <Icon name="arrow-right" size={13} />
                      </Link>
                    )}
                    {isUnread && (
                      <button
                        type="button"
                        className="text-button notification-read-button"
                        onClick={() => void markOneRead(item)}
                      >
                        Mark read
                      </button>
                    )}
                  </div>
                </div>
                {isUnread && <span className="notification-dot" aria-label="Unread notification" />}
              </li>
            )
          })}
        </ol>
      )}

      {hasMore && !error && (
        <button
          type="button"
          className="button button--quiet load-more"
          onClick={() => void load(cursor)}
          disabled={loading}
        >
          {loading ? 'Loading…' : 'Load more'}
        </button>
      )}
    </main>
  )
}
