import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import App from '../App'
import { PostCard, PostContent } from '../components/PostCard'
import { api, setAccessToken } from '../services/api'
import { AuthContext, type AuthContextValue } from '../services/auth-context'
import { MemoryRouter } from 'react-router-dom'
import { subscribePostChanges } from '../services/post-sync'
import type { Post, PrivateUser, PublicUser } from '../types'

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

function deferred<T>() {
  let resolve!: (value: T) => void
  const promise = new Promise<T>((resolvePromise) => {
    resolve = resolvePromise
  })
  return { promise, resolve }
}

function renderPostCardAs(user: PrivateUser | null, onHidden = vi.fn()) {
  return render(
    <AuthContext.Provider value={{ ...authValue, user }}>
      <MemoryRouter>
        <PostCard post={post} onChange={vi.fn()} onHidden={onHidden} />
      </MemoryRouter>
    </AuthContext.Provider>,
  )
}

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  setAccessToken(null)
  window.history.replaceState({}, '', '/')
})

describe('follow and share synchronization', () => {
  it('lets an authenticated non-author hide a post without exposing edit or delete', async () => {
    const hidePost = vi.spyOn(api, 'hidePost').mockResolvedValue()
    const onHidden = vi.fn()
    renderPostCardAs(currentUser, onHidden)

    fireEvent.click(screen.getByRole('button', { name: 'Hide' }))

    await waitFor(() => expect(hidePost).toHaveBeenCalledOnce())
    expect(hidePost).toHaveBeenCalledWith(post.id)
    expect(onHidden).toHaveBeenCalledWith(post.id)
    expect(screen.queryByRole('button', { name: 'Edit' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Delete' })).not.toBeInTheDocument()
  })

  it('does not expose Hide to an unauthenticated user', () => {
    renderPostCardAs(null)

    expect(screen.queryByRole('button', { name: 'Hide' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Edit' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Delete' })).not.toBeInTheDocument()
  })

  it('prevents duplicate hide requests and shows loading and success states', async () => {
    const pending = deferred<void>()
    const hidePost = vi.spyOn(api, 'hidePost').mockReturnValue(pending.promise)
    const onHidden = vi.fn()
    renderPostCardAs(currentUser, onHidden)

    fireEvent.click(screen.getByRole('button', { name: 'Hide' }))
    expect(screen.getByRole('button', { name: 'Hiding…' })).toBeDisabled()
    fireEvent.click(screen.getByRole('button', { name: 'Hiding…' }))
    expect(hidePost).toHaveBeenCalledOnce()

    await act(async () => {
      pending.resolve(undefined)
      await pending.promise
    })
    expect(onHidden).toHaveBeenCalledWith(post.id)
  })

  it('shows hide errors and allows retrying', async () => {
    const hidePost = vi.spyOn(api, 'hidePost').mockRejectedValue(new Error('Hide unavailable'))
    renderPostCardAs(currentUser)

    fireEvent.click(screen.getByRole('button', { name: 'Hide' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('Hide unavailable')
    expect(hidePost).toHaveBeenCalledOnce()
    expect(screen.getByRole('button', { name: 'Hide' })).toBeEnabled()
  })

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

  it('creates a plain repost, broadcasts the new post, and refreshes the original share count', async () => {
    const createdRepost: Post = {
      id: 'repost-id',
      authorId: currentUser.id,
      author: currentUser,
      body: '',
      likeCount: 0,
      commentCount: 0,
      shareCount: 0,
      liked: false,
      repostedFromPostId: post.id,
      repostedFromPost: post,
      createdAt: '2026-01-02T00:00:00Z',
    }
    const refreshedPost = { ...post, shareCount: 1 }
    const repost = vi.spyOn(api, 'repostPost').mockResolvedValue(createdRepost)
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
    const dialog = screen.getByRole('dialog')
    fireEvent.click(dialog.querySelector('button.button--primary')!)

    await waitFor(() => expect(onChange).toHaveBeenCalledWith(refreshedPost))
    expect(repost).toHaveBeenCalledWith(post.id, '')
    expect(getPost).toHaveBeenCalledWith(post.id)
    expect(listener).toHaveBeenCalledWith({ type: 'created', post: createdRepost })
    expect(listener).toHaveBeenCalledWith({ type: 'updated', post: refreshedPost })
    unsubscribe()
  })

  it('creates a quote repost with text and broadcasts both the new post and updated count', async () => {
    const createdQuote: Post = {
      id: 'quote-repost-id',
      authorId: currentUser.id,
      author: currentUser,
      body: 'Worth reading',
      likeCount: 0,
      commentCount: 0,
      shareCount: 0,
      liked: false,
      repostedFromPostId: post.id,
      repostedFromPost: post,
      createdAt: '2026-01-02T00:00:00Z',
    }
    const refreshedPost = { ...post, shareCount: 1 }
    const repost = vi.spyOn(api, 'repostPost').mockResolvedValue(createdQuote)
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
    fireEvent.change(screen.getByLabelText('Quote (optional)'), { target: { value: '  Worth reading  ' } })
    fireEvent.click(screen.getByRole('button', { name: 'Quote repost' }))

    await waitFor(() => expect(onChange).toHaveBeenCalledWith(refreshedPost))
    expect(repost).toHaveBeenCalledWith(post.id, 'Worth reading')
    expect(getPost).toHaveBeenCalledWith(post.id)
    expect(listener).toHaveBeenCalledWith({ type: 'created', post: createdQuote })
    expect(listener).toHaveBeenCalledWith({ type: 'updated', post: refreshedPost })
    unsubscribe()
  })

  it('renders plain reposts with an X-style repost banner and quote reposts with an embedded card', () => {
    const plainRepost: Post = {
      id: 'plain-repost-id',
      authorId: currentUser.id,
      author: currentUser,
      body: '',
      likeCount: 0,
      commentCount: 0,
      shareCount: 0,
      liked: false,
      repostedFromPostId: post.id,
      repostedFromPost: post,
      createdAt: '2026-01-02T00:00:00Z',
    }
    const { rerender } = render(
      <AuthContext.Provider value={{ ...authValue, user: currentUser }}>
        <MemoryRouter>
          <PostCard post={plainRepost} onChange={vi.fn()} />
        </MemoryRouter>
      </AuthContext.Provider>,
    )

    expect(screen.getByText('reposted')).toBeInTheDocument()
    expect(screen.getByText('Viewer')).toBeInTheDocument()
    expect(screen.getByText('Target')).toBeInTheDocument()
    expect(screen.getByText('A post to share')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Edit' })).not.toBeInTheDocument()

    const quoteRepost: Post = {
      ...plainRepost,
      id: 'quote-repost-id',
      body: 'Adding my note',
    }
    rerender(
      <AuthContext.Provider value={{ ...authValue, user: currentUser }}>
        <MemoryRouter>
          <PostCard post={quoteRepost} onChange={vi.fn()} />
        </MemoryRouter>
      </AuthContext.Provider>,
    )

    expect(screen.queryByText('reposted')).not.toBeInTheDocument()
    expect(screen.getByText('Adding my note')).toBeInTheDocument()
    expect(screen.getByText('A post to share')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'View post' })).toHaveAttribute('href', `/p/${post.id}`)
    expect(screen.getByRole('button', { name: 'Edit' })).toBeInTheDocument()
  })

  it('does not change the share count when the repost request fails', async () => {
    const repost = vi.spyOn(api, 'repostPost').mockRejectedValue(new Error('Repost unavailable'))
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
    const dialog = screen.getByRole('dialog')
    fireEvent.click(dialog.querySelector('button.button--primary')!)

    expect(await screen.findByRole('alert')).toHaveTextContent('Repost unavailable')
    expect(repost).toHaveBeenCalledTimes(1)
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
