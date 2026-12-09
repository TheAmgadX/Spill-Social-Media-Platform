import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import App from '../App'
import { api, setAccessToken } from '../services/api'
import type { Asset, FeedbackResponse, HistoryEntry, Page, Post, PrivateUser, PublicUser } from '../types'

const viewer: PrivateUser = {
  id: 'viewer-id',
  username: 'viewer',
  displayName: 'Viewer',
  email: 'viewer@example.com',
  birthdate: '1990-01-01',
  avatarUrl: null,
  bio: 'A readable profile biography.',
  coverColor: '#bd4d65',
  role: 'user',
  followerCount: 6,
  followingCount: 2,
  createdAt: '2026-01-01T00:00:00Z',
}

const target: PublicUser = {
  id: 'target-id',
  username: 'target',
  displayName: 'Target',
  avatarUrl: null,
  bio: 'A public profile biography.',
  coverColor: '#65704f',
  role: 'user',
  followerCount: 3,
  followingCount: 4,
  createdAt: '2026-01-01T00:00:00Z',
}

const friend: PublicUser = {
  id: 'friend-id',
  username: 'friend',
  displayName: 'Friend',
  avatarUrl: null,
  role: 'user',
  followerCount: 0,
  followingCount: 0,
  createdAt: '2026-01-01T00:00:00Z',
}

const asset: Asset = {
  id: 'asset-id',
  url: 'https://example.test/profile-photo.webp',
  mimeType: 'image/webp',
  sizeBytes: 1200,
  status: 'ready',
}

function makePost(author: PublicUser): Post {
  return {
    id: `${author.id}-post`,
    authorId: author.id,
    author,
    body: `${author.displayName}'s profile post`,
    assets: [asset],
    likeCount: 2,
    commentCount: 1,
    shareCount: 0,
    liked: false,
    createdAt: new Date().toISOString(),
  }
}

function page<T>(data: T[]): Page<T> {
  return { data, pagination: { nextCursor: null, limit: 20, hasMore: false } }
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

function openProfile(
  path: string,
  profile: PublicUser,
  options: { posts?: Promise<Page<Post>>; hiddenPosts?: Promise<Page<Post>> } = {},
) {
  window.history.replaceState({}, '', path)
  vi.spyOn(api, 'refresh').mockResolvedValue('test-token')
  vi.spyOn(api, 'getMe').mockResolvedValue(viewer)
  vi.spyOn(api, 'getProfile').mockResolvedValue(profile)
  vi.spyOn(api, 'getUserPosts').mockReturnValue(options.posts ?? Promise.resolve(page([makePost(profile)])))
  vi.spyOn(api, 'getFollowers').mockResolvedValue(page([friend]))
  vi.spyOn(api, 'getFollowing').mockResolvedValue(page([friend]))
  vi.spyOn(api, 'getHiddenPosts').mockReturnValue(options.hiddenPosts ?? Promise.resolve(page([])))
  return render(<App />)
}

async function openContactUs() {
  vi.spyOn(api, 'getDeletedPosts').mockResolvedValue(page([]))
  openProfile('/u/viewer', viewer)
  await screen.findByRole('heading', { name: viewer.displayName, level: 1 })
  fireEvent.click(screen.getByRole('link', { name: 'Contact Us' }))
  await screen.findByRole('heading', { name: 'Get in Touch' })
}

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  setAccessToken(null)
  window.history.replaceState({}, '', '/')
})

describe('shared profile layout', () => {
  it.each([
    { path: '/u/viewer', profile: viewer, own: true },
    { path: '/u/target', profile: target, own: false },
  ])('uses the same profile sections for $path', async ({ path, profile, own }) => {
    openProfile(path, profile)

    await screen.findByRole('heading', { name: profile.displayName, level: 1 })
    const sections = screen.getByRole('navigation', { name: 'Profile sections' })
    expect(sections).toHaveTextContent('Posts')
    expect(sections).toHaveTextContent('Followers')
    expect(sections).toHaveTextContent('Following')
    expect(screen.getByRole('button', { name: 'View followers' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'View following' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Posts' })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /\d+ posts/i })).not.toBeInTheDocument()
    expect(screen.getByRole('navigation', { name: 'Account navigation' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Account Management' })).toHaveAttribute('aria-expanded', 'false')

    if (own) {
      expect(screen.getByRole('button', { name: /edit profile/i })).toBeInTheDocument()
      expect(screen.queryByRole('navigation', { name: 'Account management options' })).not.toBeInTheDocument()
      expect(screen.queryByRole('button', { name: /follow$/i })).not.toBeInTheDocument()
    } else {
      expect(await screen.findByRole('button', { name: 'Follow' })).toBeInTheDocument()
      expect(screen.queryByRole('button', { name: /edit profile/i })).not.toBeInTheDocument()
    }

    fireEvent.click(screen.getByRole('button', { name: 'View followers' }))
    await screen.findByRole('heading', { name: 'Followers' })
    expect(await screen.findByText('Friend')).toBeInTheDocument()
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'View following' }))
    await screen.findByRole('heading', { name: 'Following' })
    await waitFor(() => expect(screen.getByText('Friend')).toBeInTheDocument())
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Back to posts' }))
    expect(await screen.findByText(`${profile.displayName}'s profile post`)).toBeInTheDocument()
  })

  it('preserves the Home, Explore, and own Profile destinations in the sidebar', async () => {
    openProfile('/u/viewer', viewer)
    await screen.findByRole('heading', { name: viewer.displayName, level: 1 })

    const sidebar = screen.getByRole('complementary', { name: 'Sidebar' })
    const mainNavigation = screen.getByRole('navigation', { name: 'Main navigation' })
    expect(within(mainNavigation).getByRole('link', { name: 'Home' })).toHaveAttribute('href', '/')
    expect(within(mainNavigation).getByRole('link', { name: 'Explore' })).toHaveAttribute('href', '/search')
    const accountNavigation = within(sidebar).getByRole('navigation', { name: 'Account navigation' })
    const profileLink = within(accountNavigation).getByRole('link', { name: 'Profile' })
    expect(profileLink).toHaveAttribute('href', '/u/viewer')
  })

  it('keeps brand, footer, and user account outside the scrollable navigation region', async () => {
    openProfile('/u/viewer', viewer)
    await screen.findByRole('heading', { name: viewer.displayName, level: 1 })

    const sidebar = screen.getByRole('complementary', { name: 'Sidebar' })
    const brand = within(sidebar).getByRole('link', { name: 'spill' })
    const navigation = within(sidebar).getByRole('region', { name: 'Sidebar navigation' })
    const footer = within(sidebar).getByRole('navigation', { name: 'Sidebar footer' })
    const account = within(sidebar).getByRole('group', { name: 'Signed-in account' })

    expect(brand).toHaveClass('sidebar-brand')
    expect(brand).not.toHaveTextContent('A little more signal')
    expect(navigation).toHaveClass('sidebar-nav-scroll')
    expect(navigation).toContainElement(screen.getByRole('navigation', { name: 'Main navigation' }))
    expect(navigation).toContainElement(screen.getByRole('navigation', { name: 'Account navigation' }))
    expect(navigation).not.toContainElement(footer)
    expect(footer).toHaveClass('sidebar-footer')
    expect(footer.parentElement).toHaveClass('sidebar-footer-area')
    expect(within(footer).getByRole('link', { name: 'About Us' })).toBeInTheDocument()
    expect(within(footer).getByRole('link', { name: 'Contact Us' })).toBeInTheDocument()
    expect(account).toHaveClass('rail-profile')
    expect(within(account).getByText('Viewer')).toBeInTheDocument()
    expect(within(account).getByText('@viewer')).toBeInTheDocument()
    expect(within(account).getByRole('button', { name: 'Sign out' })).toBeInTheDocument()
    expect(navigation).not.toContainElement(account)
  })

  it('keeps sign out working from the fixed user account area', async () => {
    const logout = vi.spyOn(api, 'logout').mockResolvedValue()
    openProfile('/u/viewer', viewer)
    await screen.findByRole('heading', { name: viewer.displayName, level: 1 })

    const account = screen.getByRole('group', { name: 'Signed-in account' })
    fireEvent.click(within(account).getByRole('button', { name: 'Sign out' }))

    await waitFor(() => expect(logout).toHaveBeenCalledOnce())
    expect(await screen.findByRole('heading', { name: 'A fresh start.' })).toBeInTheDocument()
  })

  it('renders own posts with the shared feed card and preserves profile hide controls', async () => {
    openProfile('/u/viewer', viewer)

    await screen.findByRole('heading', { name: viewer.displayName, level: 1 })
    expect(await screen.findByAltText('Attached to post')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Like' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Share' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Edit' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Delete' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Hide' })).toBeInTheDocument()
  })

  it('renders own posts while the optional hidden-post request is pending', async () => {
    const hiddenRequest = deferred<Page<Post>>()
    openProfile('/u/viewer', viewer, { hiddenPosts: hiddenRequest.promise })
    const body = makePost(viewer).body

    expect(await screen.findByText(body)).toBeInTheDocument()
    expect(screen.getByText('Checking hidden posts…')).toBeInTheDocument()

    await act(async () => {
      hiddenRequest.resolve(page([]))
      await hiddenRequest.promise
    })
    expect(screen.queryByText('Checking hidden posts…')).not.toBeInTheDocument()
    expect(screen.getByText(body)).toBeInTheDocument()
  })

  it('unhides a post from the hidden-posts list and restores it to the profile list', async () => {
    const hiddenPost = makePost(viewer)
    const unhidePost = vi.spyOn(api, 'unhidePost').mockResolvedValue()
    openProfile('/u/viewer?account=settings&settings=hidden', viewer, {
      hiddenPosts: Promise.resolve(page([hiddenPost])),
    })

    await screen.findByRole('heading', { name: 'Hidden From Feed' })
    expect(await screen.findByText(hiddenPost.body)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Unhide' }))

    await waitFor(() => {
      expect(unhidePost).toHaveBeenCalledWith(hiddenPost.id)
      expect(screen.queryByText(hiddenPost.body)).not.toBeInTheDocument()
    })

    fireEvent.click(screen.getByRole('button', { name: 'Posts' }))
    expect(await screen.findByText(hiddenPost.body)).toBeInTheDocument()
  })

  it('keeps valid own posts visible and reports hidden-post request failure independently', async () => {
    const hiddenRequest = deferred<Page<Post>>()
    openProfile('/u/viewer', viewer, { hiddenPosts: hiddenRequest.promise })
    const body = makePost(viewer).body

    expect(await screen.findByText(body)).toBeInTheDocument()
    await act(async () => {
      hiddenRequest.reject(new Error('Hidden list unavailable'))
      await hiddenRequest.promise.catch(() => undefined)
    })
    expect(await screen.findByRole('alert')).toHaveTextContent('Hidden list unavailable')
    expect(screen.queryByText('No posts yet')).not.toBeInTheDocument()
    expect(screen.getByText(body)).toBeInTheDocument()
  })

  it('renders image attachments in the public profile PostCard', async () => {
    openProfile('/u/target', target)

    await screen.findByRole('heading', { name: target.displayName, level: 1 })
    expect(await screen.findByAltText('Attached to post')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Like' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Share' })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Edit' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Delete' })).not.toBeInTheDocument()
  })

  it('deduplicates public follower pages and stops when the API repeats a cursor', async () => {
    openProfile('/u/target', target)
    const getFollowers = vi.spyOn(api, 'getFollowers').mockImplementation(async () => ({
      ...page([friend]),
      pagination: { nextCursor: 'repeated-cursor', limit: 20, hasMore: true },
    }))

    fireEvent.click(await screen.findByRole('button', { name: 'View followers' }))
    await screen.findByRole('link', { name: /Friend/ })
    fireEvent.click(screen.getByRole('button', { name: 'Load more' }))

    await waitFor(() => expect(getFollowers).toHaveBeenCalledWith(target.id, 'repeated-cursor'))
    expect(screen.getAllByRole('link', { name: /Friend/ })).toHaveLength(1)
    expect(screen.queryByRole('button', { name: 'Load more' })).not.toBeInTheDocument()
  })

  it('retries a failed profile-post page from the same cursor without dropping loaded posts', async () => {
    window.history.replaceState({}, '', '/u/target')
    vi.spyOn(api, 'refresh').mockResolvedValue('test-token')
    vi.spyOn(api, 'getMe').mockResolvedValue(viewer)
    vi.spyOn(api, 'getProfile').mockResolvedValue(target)
    const firstPost = makePost(target)
    const nextPost = { ...makePost(target), id: 'target-next-post', body: 'Recovered profile post' }
    const getUserPosts = vi.spyOn(api, 'getUserPosts')
      .mockResolvedValueOnce({
        ...page([firstPost]),
        pagination: { nextCursor: 'profile-cursor', limit: 20, hasMore: true },
      })
      .mockRejectedValueOnce(new Error('Network unavailable'))
      .mockResolvedValueOnce(page([nextPost]))
    vi.spyOn(api, 'getFollowers').mockResolvedValue(page([]))
    vi.spyOn(api, 'getHiddenPosts').mockResolvedValue(page([]))

    render(<App />)

    expect(await screen.findByText(firstPost.body)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Load more' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Network unavailable')
    expect(screen.getByText(firstPost.body)).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Try again' }))
    expect(await screen.findByText('Recovered profile post')).toBeInTheDocument()
    expect(getUserPosts).toHaveBeenNthCalledWith(2, target.id, 'profile-cursor')
    expect(getUserPosts).toHaveBeenNthCalledWith(3, target.id, 'profile-cursor')
    expect(screen.getByText(firstPost.body)).toBeInTheDocument()
  })

  it('does not change own-profile follow counts when following a follower fails', async () => {
    openProfile('/u/viewer', viewer)
    vi.spyOn(api, 'getFollowing').mockResolvedValue(page([]))
    const follow = vi.spyOn(api, 'follow').mockRejectedValue(new Error('Network unavailable'))

    fireEvent.click(await screen.findByRole('button', { name: 'View followers' }))
    const followBack = await screen.findByRole('button', { name: 'Follow back' })
    fireEvent.click(followBack)

    expect(await screen.findByRole('alert')).toHaveTextContent('Network unavailable')
    expect(screen.getByRole('button', { name: 'View following' })).toHaveTextContent('2')
    expect(follow).toHaveBeenCalledWith(friend.id, true)
    expect(screen.getByRole('button', { name: 'Follow back' })).toBeInTheDocument()
  })

  it('keeps deleted posts visible when the backend restore request fails', async () => {
    const deletedPost = makePost(viewer)
    vi.spyOn(api, 'getDeletedPosts').mockResolvedValue(page([deletedPost]))
    vi.spyOn(api, 'restorePost').mockRejectedValue(new Error('Restore unavailable'))

    openProfile('/u/viewer', viewer)
    fireEvent.click(await screen.findByRole('button', { name: 'Account Management' }))
    fireEvent.click(screen.getByRole('link', { name: 'Settings' }))
    expect(screen.getByRole('link', { name: 'Settings' })).toHaveAttribute('aria-current', 'page')
    fireEvent.click(screen.getByRole('button', { name: 'Deleted Posts' }))
    await screen.findByText(deletedPost.body)
    fireEvent.click(screen.getByRole('button', { name: 'Restore' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('Restore unavailable')
    expect(screen.getByText(deletedPost.body)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Restore' })).toBeInTheDocument()
    expect(screen.queryByText('Post restored.')).not.toBeInTheDocument()
  })

  it('does not clear local History when the backend clear request fails', async () => {
    const entry: HistoryEntry = {
      id: 'history-id',
      action: 'like',
      entityType: 'post',
      entityId: 'post-id',
      createdAt: '2026-01-01T00:00:00Z',
    }
    vi.spyOn(api, 'getHistory').mockResolvedValue(page([entry]))
    vi.spyOn(api, 'clearHistory').mockRejectedValue(new Error('History unavailable'))
    vi.spyOn(window, 'confirm').mockReturnValue(true)

    openProfile('/u/viewer?account=history', viewer)
    expect(await screen.findByText('Liked a post')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'History' })).toHaveAttribute('aria-current', 'page')
    fireEvent.click(screen.getByRole('button', { name: 'Clear Log' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('History unavailable')
    expect(screen.getByText('Liked a post')).toBeInTheDocument()
    expect(screen.queryByText('History cleared.')).not.toBeInTheDocument()
  })

  it('expands Account Management for direct History navigation and allows collapsing it', async () => {
    vi.spyOn(api, 'getDeletedPosts').mockResolvedValue(page([]))
    vi.spyOn(api, 'getHistory').mockResolvedValue(page([]))
    openProfile('/u/viewer?account=history', viewer)

    await screen.findByRole('heading', { name: 'Activity Log', level: 3 })
    const accountToggle = screen.getByRole('button', { name: 'Account Management' })
    expect(accountToggle).toHaveAttribute('aria-expanded', 'true')
    const history = screen.getByRole('link', { name: 'History' })
    expect(history).toHaveAttribute('aria-current', 'page')
    expect(history).toHaveClass('is-active')

    fireEvent.click(accountToggle)
    expect(accountToggle).toHaveAttribute('aria-expanded', 'false')
    expect(screen.queryByRole('link', { name: 'History' })).not.toBeInTheDocument()
    fireEvent.click(accountToggle)
    expect(screen.getByRole('link', { name: 'History' })).toBeInTheDocument()
  })

  it('keeps About Us and Contact Us available from the sidebar footer', async () => {
    vi.spyOn(api, 'getDeletedPosts').mockResolvedValue(page([]))
    const submitFeedback = vi.spyOn(api, 'submitFeedback').mockResolvedValue({
      id: 'feedback-id',
      category: 'Feature Idea',
      message: 'A feature idea',
      createdAt: '2026-01-01T00:00:00Z',
    })
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(null)
    openProfile('/u/viewer', viewer)
    await screen.findByRole('heading', { name: viewer.displayName, level: 1 })
    const footer = screen.getByRole('navigation', { name: 'Sidebar footer' })

    fireEvent.click(within(footer).getByRole('link', { name: 'About Us' }))
    expect(await screen.findByRole('heading', { name: 'About Us' })).toBeInTheDocument()
    expect(within(footer).getByRole('link', { name: 'About Us' })).toHaveAttribute('aria-current', 'page')
    expect(window.location.search).toContain('settings=about')

    fireEvent.click(screen.getByRole('link', { name: 'Settings' }))
    await screen.findByRole('button', { name: 'Deleted Posts' })
    await waitFor(() => expect(window.location.search).not.toContain('settings=about'))

    fireEvent.click(within(footer).getByRole('link', { name: 'Contact Us' }))
    expect(await screen.findByRole('heading', { name: 'Get in Touch' })).toBeInTheDocument()
    expect(window.location.search).toContain('settings=contact')
    fireEvent.change(screen.getByLabelText('Your message'), { target: { value: '  A feature idea  ' } })
    fireEvent.click(screen.getByRole('button', { name: 'Send Message' }))
    expect(await screen.findByRole('status')).toHaveTextContent('Your message has been sent.')
    expect(submitFeedback).toHaveBeenCalledWith({ category: 'Feature Idea', message: 'A feature idea' })
    expect(screen.getByLabelText('Your message')).toHaveValue('')
    expect(screen.queryByText(/backend does not expose a feedback endpoint/i)).not.toBeInTheDocument()
  })

  it('validates trimmed feedback fields before submitting', async () => {
    const submitFeedback = vi.spyOn(api, 'submitFeedback')
    await openContactUs()

    fireEvent.change(screen.getByLabelText('Your message'), { target: { value: '   ' } })
    fireEvent.click(screen.getByRole('button', { name: 'Send Message' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('write a message before sending')
    expect(submitFeedback).not.toHaveBeenCalled()
  })

  it('prevents duplicate submissions while showing loading and success states', async () => {
    const pending = deferred<FeedbackResponse>()
    const submitFeedback = vi.spyOn(api, 'submitFeedback').mockReturnValue(pending.promise)
    await openContactUs()
    fireEvent.change(screen.getByLabelText('Your message'), { target: { value: 'A feature idea' } })
    const form = screen.getByLabelText('Your message').closest('form')
    expect(form).not.toBeNull()

    fireEvent.submit(form!)
    fireEvent.submit(form!)

    expect(submitFeedback).toHaveBeenCalledOnce()
    expect(submitFeedback).toHaveBeenCalledWith({ category: 'Feature Idea', message: 'A feature idea' })
    expect(screen.getByRole('button', { name: 'Sending…' })).toBeDisabled()

    await act(async () => {
      pending.resolve({
        id: 'feedback-id',
        category: 'Feature Idea',
        message: 'A feature idea',
        createdAt: '2026-01-01T00:00:00Z',
      })
      await pending.promise
    })

    expect(await screen.findByRole('status')).toHaveTextContent('Your message has been sent.')
    expect(screen.getByRole('button', { name: 'Send Message' })).toBeEnabled()
  })

  it('shows backend submission errors and allows retrying', async () => {
    vi.spyOn(api, 'submitFeedback').mockRejectedValue(new Error('Feedback is temporarily unavailable.'))
    await openContactUs()
    fireEvent.change(screen.getByLabelText('Your message'), { target: { value: 'A feature idea' } })
    fireEvent.click(screen.getByRole('button', { name: 'Send Message' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('Feedback is temporarily unavailable.')
    expect(screen.getByRole('button', { name: 'Send Message' })).toBeEnabled()
  })

  it('provides account and footer links from the mobile header menu', async () => {
    vi.spyOn(api, 'getDeletedPosts').mockResolvedValue(page([]))
    openProfile('/u/viewer', viewer)
    await screen.findByRole('heading', { name: viewer.displayName, level: 1 })
    const toggle = screen.getByRole('button', { name: 'More account links' })
    expect(toggle).toHaveAttribute('aria-expanded', 'false')
    fireEvent.click(toggle)

    let menu = screen.getByRole('navigation', { name: 'Mobile account links' })
    const accountToggle = within(menu).getByRole('button', { name: 'Account Management' })
    expect(accountToggle).toHaveAttribute('aria-expanded', 'false')
    fireEvent.click(accountToggle)
    expect(within(menu).getByRole('link', { name: 'Settings' })).toBeInTheDocument()
    expect(within(menu).getByRole('link', { name: 'History' })).toBeInTheDocument()
    expect(within(menu).getByRole('link', { name: 'About Us' })).toBeInTheDocument()
    expect(within(menu).getByRole('link', { name: 'Contact Us' })).toBeInTheDocument()
    expect(within(menu).getByRole('button', { name: 'Sign out' })).toBeInTheDocument()

    fireEvent.keyDown(menu, { key: 'Escape' })
    expect(screen.queryByRole('navigation', { name: 'Mobile account links' })).not.toBeInTheDocument()
    expect(toggle).toHaveFocus()
    fireEvent.click(toggle)
    menu = screen.getByRole('navigation', { name: 'Mobile account links' })
    fireEvent.click(within(menu).getByRole('link', { name: 'Settings' }))
    expect(await screen.findByRole('button', { name: 'Deleted Posts' })).toBeInTheDocument()
    expect(toggle).toHaveAttribute('aria-expanded', 'false')
  })

  it('uploads a selected cover image and saves its asset ID', async () => {
    const updatedViewer = { ...viewer, coverColor: null, coverUrl: asset.url }
    const uploadImage = vi.spyOn(api, 'uploadImage').mockResolvedValue(asset)
    const updateMe = vi.spyOn(api, 'updateMe').mockResolvedValue(updatedViewer)
    openProfile('/u/viewer', viewer)
    fireEvent.click(await screen.findByRole('button', { name: /edit profile/i }))
    const cover = new File(['cover'], 'cover.webp', { type: 'image/webp' })
    fireEvent.change(screen.getByLabelText('Upload Cover'), { target: { files: [cover] } })

    expect(screen.getByRole('status')).toHaveTextContent('Press Save Changes to upload it')
    fireEvent.click(screen.getByRole('button', { name: 'Save Changes' }))

    await waitFor(() => expect(uploadImage).toHaveBeenCalledWith(cover, 'post_image'))
    await waitFor(() => expect(updateMe).toHaveBeenCalledWith({ coverAssetId: asset.id }))
    expect(await screen.findByRole('status')).toHaveTextContent('Profile changes saved.')
    await waitFor(() => expect(document.querySelector('.profile-layout-cover')).toHaveStyle({
      backgroundImage: `url(${asset.url})`,
    }))
  })

  it('saves profile details and a selected cover color, then reflects the response', async () => {
    const updatedViewer = {
      ...viewer,
      username: 'updated_viewer',
      displayName: 'Updated Viewer',
      bio: 'Updated biography',
      coverColor: '#65704f',
    }
    const updateMe = vi.spyOn(api, 'updateMe').mockResolvedValue(updatedViewer)
    openProfile('/u/viewer', viewer)
    fireEvent.click(await screen.findByRole('button', { name: /edit profile/i }))
    fireEvent.change(screen.getByLabelText('Display Name'), { target: { value: 'Updated Viewer' } })
    fireEvent.change(screen.getByLabelText('Username (@handle)'), { target: { value: 'updated_viewer' } })
    fireEvent.change(screen.getByRole('textbox', { name: 'Bio' }), { target: { value: 'Updated biography' } })
    fireEvent.click(screen.getByRole('button', { name: 'Olive Mist' }))
    fireEvent.click(screen.getByRole('button', { name: 'Save Changes' }))

    await waitFor(() => expect(updateMe).toHaveBeenCalledWith({
      username: 'updated_viewer',
      displayName: 'Updated Viewer',
      bio: 'Updated biography',
      coverColor: '#65704f',
    }))
    expect(await screen.findByRole('heading', { name: 'Updated Viewer', level: 1 })).toBeInTheDocument()
    expect(screen.getByText('Updated biography')).toBeInTheDocument()
    expect(screen.getAllByText('@updated_viewer').length).toBeGreaterThan(0)
  })

  it('sends null to clear the bio and existing cover, omitting unchanged fields', async () => {
    const updatedViewer = { ...viewer, bio: null, coverColor: null }
    const updateMe = vi.spyOn(api, 'updateMe').mockResolvedValue(updatedViewer)
    openProfile('/u/viewer', viewer)
    fireEvent.click(await screen.findByRole('button', { name: /edit profile/i }))
    fireEvent.change(screen.getByRole('textbox', { name: 'Bio' }), { target: { value: '' } })
    fireEvent.click(screen.getByRole('button', { name: 'Remove cover' }))
    fireEvent.click(screen.getByRole('button', { name: 'Save Changes' }))

    await waitFor(() => expect(updateMe).toHaveBeenCalledWith({
      bio: null,
      coverColor: null,
    }))
    expect(await screen.findByRole('status')).toHaveTextContent('Profile changes saved.')
  })

  it('opens Edit Profile as a keyboard-accessible dialog and restores focus when closed', async () => {
    openProfile('/u/viewer', viewer)
    const editButton = await screen.findByRole('button', { name: /edit profile/i })
    editButton.focus()
    fireEvent.click(editButton)

    const dialog = screen.getByRole('dialog', { name: 'Edit Profile' })
    expect(dialog).toHaveAttribute('aria-modal', 'true')
    expect(screen.getByRole('button', { name: 'Save Changes' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Cancel' })).toBeInTheDocument()
    const closeButton = screen.getByRole('button', { name: 'Close edit profile dialog' })
    const saveButton = screen.getByRole('button', { name: 'Save Changes' })
    expect(closeButton).toHaveFocus()
    fireEvent.keyDown(closeButton, { key: 'Tab', shiftKey: true })
    expect(saveButton).toHaveFocus()
    fireEvent.keyDown(saveButton, { key: 'Tab' })
    expect(closeButton).toHaveFocus()

    fireEvent.keyDown(dialog, { key: 'Escape' })
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    expect(editButton).toHaveFocus()

    editButton.focus()
    fireEvent.click(editButton)
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    expect(editButton).toHaveFocus()
  })

  it('saves supported profile changes from the Edit Profile dialog', async () => {
    const updateMe = vi.spyOn(api, 'updateMe').mockResolvedValue({ ...viewer, displayName: 'Updated Viewer' })
    openProfile('/u/viewer', viewer)
    fireEvent.click(await screen.findByRole('button', { name: /edit profile/i }))
    fireEvent.change(screen.getByLabelText('Display Name'), { target: { value: 'Updated Viewer' } })
    fireEvent.click(screen.getByRole('button', { name: 'Save Changes' }))

    await waitFor(() => expect(updateMe).toHaveBeenCalledWith({ displayName: 'Updated Viewer' }))
    expect(within(screen.getByRole('dialog')).getByRole('status')).toHaveTextContent('Profile changes saved.')
  })
})
