import { useCallback, useEffect, useRef, useState } from 'react'
import { Link } from 'react-router-dom'
import { api } from '../services/api'
import type { HistoryEntry } from '../types'
import { Icon, type IconName } from './Icon'

type ActivityFilter = 'all' | 'like' | 'comment' | 'repost'

const ACTIVITY_TABS: { id: ActivityFilter; label: string }[] = [
  { id: 'all', label: 'All' },
  { id: 'like', label: 'Likes' },
  { id: 'comment', label: 'Comments' },
  { id: 'repost', label: 'Reposts' },
]

function formatDate(value: string): string {
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? '' : date.toLocaleString()
}

function mergeUnique(existing: HistoryEntry[], incoming: HistoryEntry[]): HistoryEntry[] {
  const known = new Set(existing.map((item) => item.id))
  const additions = incoming.filter((item) => {
    if (known.has(item.id)) return false
    known.add(item.id)
    return true
  })
  return [...existing, ...additions]
}

function describeHistory(entry: HistoryEntry): string {
  if (entry.action === 'like') return 'Liked a post'
  if (entry.action === 'comment') return 'Commented on a post'
  if (entry.action === 'repost') return 'Reposted a post'
  return entry.action
}

function historyIcon(action: HistoryEntry['action']): { icon: IconName; tone: string } {
  if (action === 'like') return { icon: 'heart', tone: 'is-like' }
  if (action === 'comment') return { icon: 'message', tone: 'is-comment' }
  if (action === 'repost') return { icon: 'repost', tone: 'is-repost' }
  return { icon: 'activity', tone: '' }
}

function resolvePostId(entry: HistoryEntry): string | null {
  if (entry.postId) return entry.postId
  const metaPostId = entry.metadata?.postId
  if (typeof metaPostId === 'string' && metaPostId) return metaPostId
  const metaOrigId = entry.metadata?.repostedFromPostId
  if (typeof metaOrigId === 'string' && metaOrigId) return metaOrigId
  if (entry.entityType === 'post' && entry.entityId) return entry.entityId
  return null
}

export function ActivityLogSection({ headingLevel = 3 }: { headingLevel?: 2 | 3 }) {
  const [items, setItems] = useState<HistoryEntry[]>([])
  const [cursor, setCursor] = useState<string | null>(null)
  const [hasMore, setHasMore] = useState(false)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [filter, setFilter] = useState<ActivityFilter>('all')
  const [feedback, setFeedback] = useState<{ message: string; error: boolean } | null>(null)
  const [clearing, setClearing] = useState(false)
  const clearInFlight = useRef(false)
  const requestId = useRef(0)
  const inFlight = useRef(false)
  const failedCursor = useRef<string | null>(null)
  const seenCursors = useRef(new Set<string>())

  const load = useCallback(async (nextCursor: string | null = null) => {
    if (inFlight.current) return
    const activeRequest = ++requestId.current
    inFlight.current = true
    setLoading(true)
    setError(null)
    try {
      const page = await api.getHistory(nextCursor)
      if (requestId.current !== activeRequest) return
      failedCursor.current = null
      if (nextCursor !== null) seenCursors.current.add(nextCursor)
      const pageCursor = page.pagination.nextCursor
      const more = Boolean(page.pagination.hasMore && pageCursor && !seenCursors.current.has(pageCursor))
      setItems((current) => nextCursor !== null ? mergeUnique(current, page.data) : page.data)
      setCursor(more ? pageCursor : null)
      setHasMore(more)
    } catch (caught) {
      if (requestId.current === activeRequest) {
        failedCursor.current = nextCursor
        setError(caught instanceof Error ? caught.message : 'Could not load activity.')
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
    api.getHistory(null)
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
      .catch((caught: unknown) => {
        if (cancelled || requestId.current !== activeRequest) return
        failedCursor.current = null
        setError(caught instanceof Error ? caught.message : 'Could not load activity.')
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

  async function clear() {
    if (clearInFlight.current || !window.confirm('Clear your activity history? This cannot be undone.')) return
    clearInFlight.current = true
    setClearing(true)
    setFeedback(null)
    try {
      await api.clearHistory()
      setItems([])
      setCursor(null)
      setHasMore(false)
      setFeedback({ message: 'History cleared.', error: false })
    } catch (caught) {
      setFeedback({ message: caught instanceof Error ? caught.message : 'Could not clear your history.', error: true })
    } finally {
      clearInFlight.current = false
      setClearing(false)
    }
  }

  const visibleItems = filter === 'all' ? items : items.filter((entry) => entry.action === filter)

  return (
    <section className="history-section" aria-labelledby="history-activity-heading">
      <div className="history-section-header">
        {headingLevel === 2
          ? <h2 id="history-activity-heading">Activity Log</h2>
          : <h3 id="history-activity-heading">Activity Log</h3>}
        <button
          type="button"
          className="btn-quiet button button--quiet button--small"
          onClick={() => void clear()}
          disabled={clearing || loading}
        >
          {clearing ? 'Clearing…' : 'Clear Log'}
        </button>
      </div>

      <div className="search-tabs activity-tabs" role="tablist" aria-label="Filter activity">
        {ACTIVITY_TABS.map((tab) => (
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

      <div className="stack mt-16">
        {feedback && (
          <p className={feedback.error ? 'inline-error' : 'status'} role={feedback.error ? 'alert' : 'status'}>
            {feedback.message}
          </p>
        )}
        {loading && items.length === 0 && (
          <div className="state-card state-card--loading">
            <span className="spinner" />
            <span>Loading activity…</span>
          </div>
        )}
        {error && (
          <div className="inline-error" role="alert">
            <span>{error}</span>{' '}
            <button type="button" className="text-button" onClick={() => void load(failedCursor.current)}>Try again</button>
          </div>
        )}
        {!loading && !error && visibleItems.length === 0 && (
          <p className="history-empty">
            {filter === 'all' ? 'No activity yet.' : `No ${filter} activity yet.`}
          </p>
        )}
        {visibleItems.length > 0 && (
          <ol className="history-list">
            {visibleItems.map((entry) => {
              const meta = historyIcon(entry.action)
              const targetPostId = resolvePostId(entry)
              return (
                <li key={entry.id} className="history-item">
                  <span className={`notification-icon ${meta.tone}`} aria-hidden="true">
                    <Icon name={meta.icon} size={16} />
                  </span>
                  <div className="history-item-body">
                    <div className="history-item-head">
                      <span className="history-item-action">{describeHistory(entry)}</span>
                      {entry.targetAuthorUsername && (
                        <Link className="history-item-author" to={`/u/${encodeURIComponent(entry.targetAuthorUsername)}`}>
                          by @{entry.targetAuthorUsername}
                        </Link>
                      )}
                      <time className="muted" dateTime={entry.createdAt}>{formatDate(entry.createdAt)}</time>
                    </div>
                    {entry.commentPreview && (
                      <p className="notification-comment">“{entry.commentPreview}”</p>
                    )}
                    {entry.postPreview && (
                      <p className="notification-preview">{entry.postPreview}</p>
                    )}
                    {targetPostId && (
                      <Link className="notification-link" to={`/p/${encodeURIComponent(targetPostId)}`}>
                        View post <Icon name="arrow-right" size={13} />
                      </Link>
                    )}
                  </div>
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
      </div>
    </section>
  )
}

export function ActivityPage() {
  return (
    <main className="page-content">
      <header className="page-header">
        <div>
          <span className="eyebrow">YOUR TRACKED ACTIONS</span>
          <h1>Activity</h1>
        </div>
      </header>
      <div className="activity-page-card">
        <ActivityLogSection headingLevel={2} />
      </div>
    </main>
  )
}
