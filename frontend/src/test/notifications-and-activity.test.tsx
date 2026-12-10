import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import App from '../App'
import { api, setAccessToken } from '../services/api'
import type { HistoryEntry, NotificationItem, PrivateUser, PublicUser } from '../types'

const viewer: PrivateUser = {
  id: 'viewer-id',
  username: 'viewer',
  displayName: 'Viewer',
  email: 'viewer@example.com',
  birthdate: '1990-01-01',
  avatarUrl: null,
  role: 'user',
  followerCount: 2,
  followingCount: 1,
  createdAt: '2026-01-01T00:00:00Z',
}

const actor: PublicUser = {
  id: 'alice-id',
  username: 'alice',
  displayName: 'Alice',
  avatarUrl: null,
  role: 'user',
  followerCount: 10,
  followingCount: 4,
  createdAt: '2026-01-01T00:00:00Z',
}

const page = <T,>(data: T[]) => ({
  data,
  pagination: { nextCursor: null, limit: 20, hasMore: false },
})

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  setAccessToken(null)
  window.history.replaceState({}, '', '/')
})

describe('notifications and activity pages', () => {
  it('renders notifications, filters by type, and syncs unread badge on mark read / mark all read', async () => {
    const notifications: NotificationItem[] = [
      {
        id: 'notif-like',
        type: 'like',
        actor,
        postId: 'post-1',
        postPreview: 'Hello world post',
        readAt: null,
        createdAt: '2026-01-02T00:00:00Z',
      },
      {
        id: 'notif-comment',
        type: 'comment',
        actor,
        postId: 'post-1',
        postPreview: 'Hello world post',
        commentId: 'comment-1',
        commentPreview: 'Great post!',
        readAt: null,
        createdAt: '2026-01-02T00:01:00Z',
      },
      {
        id: 'notif-follow',
        type: 'follow',
        actor,
        readAt: '2026-01-02T00:02:00Z',
        createdAt: '2026-01-02T00:02:00Z',
      },
    ]

    window.history.replaceState({}, '', '/notifications')
    vi.spyOn(api, 'refresh').mockResolvedValue('test-token')
    vi.spyOn(api, 'getMe').mockResolvedValue(viewer)
    vi.spyOn(api, 'getUnreadNotificationCount').mockResolvedValue({ unreadCount: 2 })
    vi.spyOn(api, 'getNotifications').mockResolvedValue(page(notifications))
    const markRead = vi.spyOn(api, 'markNotificationRead').mockResolvedValue({ read: true })
    const markAll = vi.spyOn(api, 'markAllNotificationsRead').mockResolvedValue({ unreadCount: 0 })

    render(<App />)

    expect(await screen.findByRole('heading', { name: 'Notifications', level: 1 })).toBeInTheDocument()
    expect(await screen.findByText('liked your post')).toBeInTheDocument()
    expect(screen.getByText('commented on your post')).toBeInTheDocument()
    expect(screen.getByText('“Great post!”')).toBeInTheDocument()
    expect(screen.getByText('followed you')).toBeInTheDocument()
    expect(await screen.findByLabelText('2 unread notifications')).toHaveTextContent('2')

    // Filter to Follows only.
    fireEvent.click(screen.getByRole('tab', { name: 'Follows' }))
    expect(screen.getByText('followed you')).toBeInTheDocument()
    expect(screen.queryByText('liked your post')).not.toBeInTheDocument()

    // Back to All, mark one read, then mark all read.
    fireEvent.click(screen.getByRole('tab', { name: 'All' }))
    const markReadButtons = screen.getAllByRole('button', { name: 'Mark read' })
    fireEvent.click(markReadButtons[0])
    await waitFor(() => expect(markRead).toHaveBeenCalledWith('notif-like'))
    expect(screen.getByLabelText('1 unread notifications')).toHaveTextContent('1')

    fireEvent.click(screen.getByRole('button', { name: 'Mark all read' }))
    await waitFor(() => expect(markAll).toHaveBeenCalledOnce())
    expect(screen.queryByLabelText(/unread notifications/)).not.toBeInTheDocument()
  })

  it('renders tracked user actions on /activity with previews, links, filters, and clear log', async () => {
    const entries: HistoryEntry[] = [
      {
        id: 'hist-1',
        action: 'like',
        entityType: 'post',
        entityId: 'post-1',
        postId: 'post-1',
        postPreview: 'A liked post preview',
        targetAuthorUsername: 'alice',
        createdAt: '2026-01-02T00:00:00Z',
      },
      {
        id: 'hist-2',
        action: 'comment',
        entityType: 'comment',
        entityId: 'comment-1',
        metadata: { postId: 'post-2' },
        postId: 'post-2',
        commentPreview: 'My comment text',
        postPreview: 'Commented post preview',
        createdAt: '2026-01-02T00:01:00Z',
      },
    ]

    window.history.replaceState({}, '', '/activity')
    vi.spyOn(api, 'refresh').mockResolvedValue('test-token')
    vi.spyOn(api, 'getMe').mockResolvedValue(viewer)
    vi.spyOn(api, 'getUnreadNotificationCount').mockResolvedValue({ unreadCount: 0 })
    vi.spyOn(api, 'getHistory').mockResolvedValue(page(entries))
    const clearHistory = vi.spyOn(api, 'clearHistory').mockResolvedValue()
    vi.spyOn(window, 'confirm').mockReturnValue(true)

    render(<App />)

    expect(await screen.findByRole('heading', { name: 'Activity', level: 1 })).toBeInTheDocument()
    expect(await screen.findByText('Liked a post')).toBeInTheDocument()
    expect(screen.getByText('A liked post preview')).toBeInTheDocument()
    expect(screen.getByText('Commented on a post')).toBeInTheDocument()
    expect(screen.getByText('“My comment text”')).toBeInTheDocument()

    const links = screen.getAllByRole('link', { name: /View post/ })
    expect(links[0]).toHaveAttribute('href', '/p/post-1')
    expect(links[1]).toHaveAttribute('href', '/p/post-2')

    // Filter to Likes only.
    fireEvent.click(screen.getByRole('tab', { name: 'Likes' }))
    expect(screen.getByText('Liked a post')).toBeInTheDocument()
    expect(screen.queryByText('Commented on a post')).not.toBeInTheDocument()

    // Clear activity log.
    fireEvent.click(screen.getByRole('button', { name: 'Clear Log' }))
    await waitFor(() => expect(clearHistory).toHaveBeenCalledOnce())
    expect(await screen.findByText('History cleared.')).toBeInTheDocument()
  })
})
