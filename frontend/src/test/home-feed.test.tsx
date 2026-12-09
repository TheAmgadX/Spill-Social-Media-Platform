import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import App from '../App'
import { api } from '../services/api'
import type { Asset, Page, Post, PrivateUser, PublicUser } from '../types'

const currentUser: PrivateUser = {
  id: 'viewer-id',
  username: 'viewer',
  displayName: 'Viewer',
  email: 'viewer@example.com',
  birthdate: '1990-01-01',
  avatarUrl: null,
  role: 'user',
  followerCount: 0,
  followingCount: 1,
  createdAt: '2026-01-01T00:00:00Z',
}

const followedUser: PublicUser = {
  id: 'followed-id',
  username: 'followed',
  displayName: 'Followed User',
  avatarUrl: null,
  role: 'user',
  followerCount: 1,
  followingCount: 0,
  createdAt: '2026-01-01T00:00:00Z',
}

function makePost(
  id: string,
  author: PublicUser,
  body: string,
  createdAt: string,
): Post {
  return {
    id,
    authorId: author.id,
    author,
    body,
    likeCount: 0,
    commentCount: 0,
    shareCount: 0,
    liked: false,
    createdAt,
  }
}

function page(data: Post[], nextCursor: string | null = null, hasMore = false): Page<Post> {
  return {
    data,
    pagination: { nextCursor, limit: 20, hasMore },
  }
}

function postBodies(): string[] {
  return Array.from(document.querySelectorAll('.post-card .post-body'))
    .map((element) => element.textContent ?? '')
}

function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (reason?: unknown) => void
  const promise = new Promise<T>((resolvePromise, rejectPromise) => {
    resolve = resolvePromise
    reject = rejectPromise
  })
  return { promise, resolve, reject }
}

interface TestObserver {
  callback: IntersectionObserverCallback
  observe: ReturnType<typeof vi.fn>
  disconnect: ReturnType<typeof vi.fn>
  trigger: () => void
}

const observers: TestObserver[] = []

class MockIntersectionObserver {
  readonly observe = vi.fn()
  readonly disconnect = vi.fn()
  private readonly callback: IntersectionObserverCallback

  constructor(callback: IntersectionObserverCallback) {
    this.callback = callback
    observers.push({
      callback,
      observe: this.observe,
      disconnect: this.disconnect,
      trigger: () => this.callback(
        [{ isIntersecting: true } as IntersectionObserverEntry],
        this as unknown as IntersectionObserver,
      ),
    })
  }
}

function renderHome() {
  vi.spyOn(api, 'refresh').mockResolvedValue('test-token')
  vi.spyOn(api, 'getMe').mockResolvedValue(currentUser)
  window.history.replaceState({}, '', '/')
  return render(<App />)
}

beforeEach(() => {
  observers.length = 0
  vi.stubGlobal('IntersectionObserver', MockIntersectionObserver)
})

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
  window.history.replaceState({}, '', '/')
})

describe('unified Home feed', () => {
  it('combines own and followed posts, sorts them, deduplicates, and excludes other sources', async () => {
    const ownPost = makePost('own-post', currentUser, 'My post', '2026-04-04T00:00:00Z')
    const followedPost = makePost('followed-post', followedUser, 'Followed post', '2026-04-03T00:00:00Z')
    const duplicate = makePost('duplicate-post', followedUser, 'Only once', '2026-04-02T00:00:00Z')
    const getFeed = vi.spyOn(api, 'getFeed').mockResolvedValue(page([followedPost, duplicate]))
    const getUserPosts = vi.spyOn(api, 'getUserPosts').mockResolvedValue(page([ownPost, duplicate]))

    renderHome()

    await screen.findByText('My post')
    await screen.findByText('Followed post')
    expect(await screen.findByRole('heading', { name: 'Your feed' })).toBeInTheDocument()
    expect(screen.queryByRole('heading', { name: 'From your circle' })).not.toBeInTheDocument()
    expect(screen.queryByRole('heading', { name: 'Your posts' })).not.toBeInTheDocument()
    expect(postBodies()).toEqual(['My post', 'Followed post', 'Only once'])
    expect(postBodies().filter((body) => body === 'Only once')).toHaveLength(1)
    expect(screen.queryByText('Unfollowed user post')).not.toBeInTheDocument()
    expect(getFeed).toHaveBeenCalledWith(null)
    expect(getUserPosts).toHaveBeenCalledWith(currentUser.id, null)
  })

  it('removes a hidden post from the feed immediately', async () => {
    const followedPost = makePost('followed-post', followedUser, 'Followed post', '2026-04-03T00:00:00Z')
    vi.spyOn(api, 'getFeed').mockResolvedValue(page([followedPost]))
    vi.spyOn(api, 'getUserPosts').mockResolvedValue(page([]))
    const hidePost = vi.spyOn(api, 'hidePost').mockResolvedValue()

    renderHome()

    await screen.findByText('Followed post')
    fireEvent.click(screen.getByRole('button', { name: 'Hide' }))

    await waitFor(() => {
      expect(hidePost).toHaveBeenCalledWith(followedPost.id)
      expect(screen.queryByText('Followed post')).not.toBeInTheDocument()
    })
  })

  it('loads independent cursors from both endpoints and merges later pages without duplicates', async () => {
    const followingFirst = makePost('f-1', followedUser, 'Following first', '2026-05-05T00:00:00Z')
    const followingSecond = makePost('f-2', followedUser, 'Following second', '2026-05-03T00:00:00Z')
    const ownFirst = makePost('o-1', currentUser, 'Own first', '2026-05-04T00:00:00Z')
    const ownSecond = makePost('o-2', currentUser, 'Own second', '2026-05-02T00:00:00Z')
    const getFeed = vi.spyOn(api, 'getFeed').mockImplementation(async (cursor) => (
      cursor === 'following-cursor'
        ? page([followingSecond, followingFirst], null, false)
        : page([followingFirst], 'following-cursor', true)
    ))
    const getUserPosts = vi.spyOn(api, 'getUserPosts').mockImplementation(async (_userId, cursor) => (
      cursor === 'own-cursor'
        ? page([ownSecond, followingFirst], null, false)
        : page([ownFirst], 'own-cursor', true)
    ))

    renderHome()
    await screen.findByText('Own first')
    await screen.findByText('Following first')
    await waitFor(() => expect(observers.length).toBeGreaterThan(0))

    const observer = observers[observers.length - 1]
    act(() => {
      observer.trigger()
      observer.trigger()
    })

    await waitFor(() => {
      expect(getFeed).toHaveBeenCalledTimes(2)
      expect(getUserPosts).toHaveBeenCalledTimes(2)
      expect(screen.getByText('Own second')).toBeInTheDocument()
      expect(screen.getByText('Following second')).toBeInTheDocument()
    })

    expect(getFeed).toHaveBeenNthCalledWith(2, 'following-cursor')
    expect(getUserPosts).toHaveBeenNthCalledWith(2, currentUser.id, 'own-cursor')
    expect(postBodies()).toEqual([
      'Following first',
      'Own first',
      'Following second',
      'Own second',
    ])
    expect(postBodies().filter((body) => body === 'Following first')).toHaveLength(1)
    expect(observers[observers.length - 1].disconnect).toHaveBeenCalled()
  })

  it('retains existing posts and retries a failed source from its unchanged cursor', async () => {
    const followedPost = makePost('f-1', followedUser, 'Existing followed post', '2026-06-02T00:00:00Z')
    const ownPost = makePost('o-1', currentUser, 'Existing own post', '2026-06-01T00:00:00Z')
    const nextPost = makePost('f-2', followedUser, 'Recovered page post', '2026-05-31T00:00:00Z')
    const getFeed = vi.spyOn(api, 'getFeed')
      .mockResolvedValueOnce(page([followedPost], 'retry-cursor', true))
      .mockRejectedValueOnce(new Error('Network unavailable'))
      .mockResolvedValueOnce(page([nextPost]))
    vi.spyOn(api, 'getUserPosts').mockResolvedValue(page([ownPost]))

    renderHome()
    await screen.findByText('Existing followed post')
    await screen.findByText('Existing own post')
    await waitFor(() => expect(observers.length).toBeGreaterThan(0))

    act(() => observers[observers.length - 1].trigger())
    expect(await screen.findByRole('alert')).toHaveTextContent('Network unavailable')
    expect(screen.getByText('Existing followed post')).toBeInTheDocument()
    expect(screen.getByText('Existing own post')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Try again' }))
    await screen.findByText('Recovered page post')

    expect(getFeed).toHaveBeenNthCalledWith(2, 'retry-cursor')
    expect(getFeed).toHaveBeenNthCalledWith(3, 'retry-cursor')
    expect(postBodies()).toEqual(['Existing followed post', 'Existing own post', 'Recovered page post'])
  })

  it('keeps a newly created post when the initial feed requests finish later', async () => {
    const followingRequest = deferred<Page<Post>>()
    const ownRequest = deferred<Page<Post>>()
    const createdPost = makePost('created-post', currentUser, 'Created while loading', '2026-07-02T00:00:00Z')
    const olderPost = makePost('older-post', followedUser, 'Initial page post', '2026-07-01T00:00:00Z')
    vi.spyOn(api, 'getFeed').mockReturnValue(followingRequest.promise)
    vi.spyOn(api, 'getUserPosts').mockReturnValue(ownRequest.promise)
    const createPost = vi.spyOn(api, 'createPost').mockResolvedValue(createdPost)

    renderHome()
    fireEvent.change(await screen.findByRole('textbox', { name: 'Post text' }), {
      target: { value: 'Created while loading' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Post' }))

    await screen.findByText('Created while loading')
    expect(createPost).toHaveBeenCalledWith({ body: 'Created while loading' })
    await act(async () => {
      followingRequest.resolve(page([olderPost]))
      ownRequest.resolve(page([]))
      await Promise.all([followingRequest.promise, ownRequest.promise])
    })

    expect(postBodies()).toEqual(['Created while loading', 'Initial page post'])
  })

  it('publishes an image-only post with its uploaded asset ID', async () => {
    const imageAsset: Asset = {
      id: 'image-asset-id',
      url: 'https://example.test/image.webp',
      mimeType: 'image/webp',
      sizeBytes: 1200,
      status: 'ready',
    }
    const imagePost = { ...makePost('image-post', currentUser, '', '2026-07-03T00:00:00Z'), assets: [imageAsset] }
    vi.spyOn(api, 'getFeed').mockResolvedValue(page([]))
    vi.spyOn(api, 'getUserPosts').mockResolvedValue(page([]))
    const uploadImage = vi.spyOn(api, 'uploadImage').mockResolvedValue(imageAsset)
    const createPost = vi.spyOn(api, 'createPost').mockResolvedValue(imagePost)
    const NativeURL = URL
    class TestURL extends NativeURL {
      static createObjectURL = vi.fn(() => 'blob:test-image')
      static revokeObjectURL = vi.fn()
    }
    vi.stubGlobal('URL', TestURL)

    renderHome()

    await screen.findByRole('button', { name: 'Post' })
    const file = new File(['image'], 'photo.webp', { type: 'image/webp' })
    fireEvent.change(screen.getByLabelText('Add image'), { target: { files: [file] } })

    const postButton = screen.getByRole('button', { name: 'Post' })
    expect(postButton).toBeEnabled()
    fireEvent.click(postButton)

    expect(await screen.findByAltText('Attached to post')).toBeInTheDocument()
    expect(uploadImage).toHaveBeenCalledWith(file)
    expect(createPost).toHaveBeenCalledWith({ body: '', assetIds: [imageAsset.id] })
  })

  it('rejects a post with neither text nor images in both the UI and submit handler', async () => {
    vi.spyOn(api, 'getFeed').mockResolvedValue(page([]))
    vi.spyOn(api, 'getUserPosts').mockResolvedValue(page([]))
    const uploadImage = vi.spyOn(api, 'uploadImage')
    const createPost = vi.spyOn(api, 'createPost')

    const { container } = renderHome()

    expect(await screen.findByRole('button', { name: 'Post' })).toBeDisabled()
    fireEvent.submit(container.querySelector('.composer-card')!)

    expect(await screen.findByRole('alert')).toHaveTextContent('Write something or add at least one image.')
    expect(uploadImage).not.toHaveBeenCalled()
    expect(createPost).not.toHaveBeenCalled()
  })
})
