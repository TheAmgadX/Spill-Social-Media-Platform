import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import App from '../App'
import { PostCard, PostContent } from '../components/PostCard'
import { api, setAccessToken } from '../services/api'
import { AuthContext, type AuthContextValue } from '../services/auth-context'
import { MemoryRouter } from 'react-router-dom'
import { subscribePostChanges } from '../services/post-sync'
import type { Post, PrivateUser, PublicUser, Share } from '../types'

const currentUser: PrivateUser = {
  id: 'viewer-id',
  username: 'viewer',
  displayName: 'Viewer',
  email: 'viewer@example.com',
  birthdate: '1990-01-01',
  avatarUrl: null,
  role: 'user',
  followerCount: 6,
  followingCount: 1,
  createdAt: '2026-01-01T00:00:00Z',
}

const targetUser: PublicUser = {
  id: 'target-id',
  username: 'target',
  displayName: 'Target',
  avatarUrl: null,
  role: 'user',
  followerCount: 3,
  followingCount: 4,
  createdAt: '2026-01-01T00:00:00Z',
}

const post: Post = {
  id: 'post-id',
  authorId: targetUser.id,
  author: targetUser,
  body: 'A post to share',
  likeCount: 0,
  commentCount: 0,
  shareCount: 0,
  liked: false,
  createdAt: '2026-01-01T00:00:00Z',
}

const page = <T,>(data: T[]) => ({
  data,
  pagination: { nextCursor: null, limit: 20, hasMore: false },
})

const authValue: AuthContextValue = {
  user: null,
  loading: false,
  notice: null,
  establishSession: vi.fn(),
  updateCurrentUser: vi.fn(),
  signOut: vi.fn(),
  dismissNotice: vi.fn(),
}

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  setAccessToken(null)
  window.history.replaceState({}, '', '/')
})

describe('follow and share synchronization', () => {
  it('updates both users’ follow counters from the confirmed follow state', async () => {
    window.history.replaceState({}, '', '/u/target')
    vi.spyOn(api, 'refresh').mockResolvedValue('test-token')
    vi.spyOn(api, 'getMe').mockResolvedValue(currentUser)
    vi.spyOn(api, 'getProfile').mockResolvedValue(targetUser)
    vi.spyOn(api, 'getFollowers').mockResolvedValue(page([]))
    vi.spyOn(api, 'getUserPosts').mockResolvedValue(page([]))
    const follow = vi.spyOn(api, 'follow').mockImplementation(async (_id, following) => ({ following }))

    render(<App />)

    const followButton = await screen.findByRole('button', { name: 'Follow' })
    fireEvent.click(followButton)

    await screen.findByRole('button', { name: 'Unfollow profile' })
    expect(follow).toHaveBeenCalledTimes(1)
    expect(follow).toHaveBeenLastCalledWith(targetUser.id, true)
    expect(screen.getByRole('button', { name: 'View followers' })).toHaveTextContent('4')
    expect(screen.getByText('2', { selector: 'strong' })).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Unfollow profile' }))

    await screen.findByRole('button', { name: 'Follow' })
    expect(follow).toHaveBeenLastCalledWith(targetUser.id, false)
    expect(screen.getByRole('button', { name: 'View followers' })).toHaveTextContent('3')
    expect(screen.getByText('1', { selector: 'strong' })).toBeInTheDocument()
  })

  it('keeps follow counters unchanged and shows an error when the request fails', async () => {
    window.history.replaceState({}, '', '/u/target')
    vi.spyOn(api, 'refresh').mockResolvedValue('test-token')
    vi.spyOn(api, 'getMe').mockResolvedValue(currentUser)
    vi.spyOn(api, 'getProfile').mockResolvedValue(targetUser)
    vi.spyOn(api, 'getFollowers').mockResolvedValue(page([]))
    vi.spyOn(api, 'getUserPosts').mockResolvedValue(page([]))
    vi.spyOn(api, 'follow').mockRejectedValue(new Error('Network unavailable'))

    render(<App />)

    fireEvent.click(await screen.findByRole('button', { name: 'Follow' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('Network unavailable')
    expect(screen.getByRole('button', { name: 'Follow' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'View followers' })).toHaveTextContent('3')
    expect(screen.getByText('1', { selector: 'strong' })).toBeInTheDocument()
  })

  it('refreshes the canonical post after sharing and broadcasts its updated count', async () => {
    const shareResponse: Share = {
      id: 'share-id',
      userId: currentUser.id,
      postId: post.id,
      quote: null,
      createdAt: '2026-01-02T00:00:00Z',
    }
    const refreshedPost = { ...post, shareCount: 1 }
    const share = vi.spyOn(api, 'sharePost').mockResolvedValue(shareResponse)
    const getPost = vi.spyOn(api, 'getPost').mockResolvedValue(refreshedPost)
    const onChange = vi.fn()
    const listener = vi.fn()
    const unsubscribe = subscribePostChanges(listener)

    render(
      <AuthContext.Provider value={authValue}>
        <MemoryRouter>
          <PostCard post={post} onChange={onChange} />
        </MemoryRouter>
      </AuthContext.Provider>,
    )

    fireEvent.click(screen.getByRole('button', { name: 'Share' }))
    fireEvent.click(screen.getByRole('button', { name: 'Share post' }))

    await waitFor(() => expect(onChange).toHaveBeenCalledWith(refreshedPost))
    expect(share).toHaveBeenCalledWith(post.id, '')
    expect(getPost).toHaveBeenCalledWith(post.id)
    expect(listener).toHaveBeenCalledWith({ type: 'updated', post: refreshedPost })
    unsubscribe()
  })

  it('does not change the share count when the share request fails', async () => {
    const share = vi.spyOn(api, 'sharePost').mockRejectedValue(new Error('Share unavailable'))
    const getPost = vi.spyOn(api, 'getPost')
    const onChange = vi.fn()

    render(
      <AuthContext.Provider value={authValue}>
        <MemoryRouter>
          <PostCard post={post} onChange={onChange} />
        </MemoryRouter>
      </AuthContext.Provider>,
    )

    fireEvent.click(screen.getByRole('button', { name: 'Share' }))
    fireEvent.click(screen.getByRole('button', { name: 'Share post' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('Share unavailable')
    expect(share).toHaveBeenCalledTimes(1)
    expect(getPost).not.toHaveBeenCalled()
    expect(onChange).not.toHaveBeenCalled()
    expect(screen.getByText('0 shares')).toBeInTheDocument()
  })
})

describe('shared post content', () => {
  it('renders empty or missing attachments without throwing or leaving empty media markup', () => {
    const { container, rerender } = render(<PostContent post={{ body: '', assets: [] }} />)

    expect(container.querySelector('.post-body, .post-images')).not.toBeInTheDocument()
    rerender(<PostContent post={{ body: '', assets: undefined }} />)
    expect(container.querySelector('.post-body, .post-images')).not.toBeInTheDocument()
  })
})
