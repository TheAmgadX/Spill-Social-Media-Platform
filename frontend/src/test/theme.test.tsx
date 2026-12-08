import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import App from '../App'
import { ThemeSelect } from '../components/ThemeSelect'
import { api } from '../services/api'
import { ThemeProvider } from '../services/theme'
import type { Page, Post, PrivateUser } from '../types'

const currentUser: PrivateUser = {
  id: 'viewer-id',
  username: 'viewer',
  displayName: 'Viewer',
  email: 'viewer@example.com',
  birthdate: '1990-01-01',
  avatarUrl: null,
  role: 'user',
  followerCount: 0,
  followingCount: 0,
  createdAt: '2026-01-01T00:00:00Z',
}

const post: Post = {
  id: 'post-id',
  authorId: currentUser.id,
  author: currentUser,
  body: 'A post for theme tests',
  likeCount: 0,
  commentCount: 0,
  shareCount: 0,
  liked: false,
  createdAt: '2026-01-01T00:00:00Z',
}

function page<T>(data: T[]): Page<T> {
  return { data, pagination: { nextCursor: null, limit: 20, hasMore: false } }
}

let setSystemPreference: (prefersDark: boolean) => void

function mockSystemPreference(initiallyDark: boolean) {
  let prefersDark = initiallyDark
  const listeners = new Set<(event: MediaQueryListEvent) => void>()
  const mediaQuery = {
    get matches() { return prefersDark },
    media: '(prefers-color-scheme: dark)',
    onchange: null,
    addEventListener: (_type: string, listener: EventListenerOrEventListenerObject) => {
      if (typeof listener === 'function') listeners.add(listener as (event: MediaQueryListEvent) => void)
    },
    removeEventListener: (_type: string, listener: EventListenerOrEventListenerObject) => {
      if (typeof listener === 'function') listeners.delete(listener as (event: MediaQueryListEvent) => void)
    },
  } as unknown as MediaQueryList

  vi.stubGlobal('matchMedia', vi.fn(() => mediaQuery))
  setSystemPreference = (nextPrefersDark) => {
    prefersDark = nextPrefersDark
    const event = { matches: prefersDark, media: mediaQuery.media } as MediaQueryListEvent
    listeners.forEach((listener) => listener(event))
  }
}

beforeEach(() => {
  window.localStorage.clear()
  mockSystemPreference(false)
  const themeColor = document.createElement('meta')
  themeColor.name = 'theme-color'
  document.head.append(themeColor)
})

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
  window.localStorage.clear()
  document.querySelector('meta[name="theme-color"]')?.remove()
  document.documentElement.removeAttribute('data-theme')
  document.documentElement.removeAttribute('data-theme-preference')
  document.documentElement.style.removeProperty('color-scheme')
  window.history.replaceState({}, '', '/')
})

describe('theme preference', () => {
  it('follows System changes and persists explicit Light, Dark, and System selections', async () => {
    render(<ThemeProvider><ThemeSelect /></ThemeProvider>)

    const selector = screen.getByRole('combobox', { name: 'Appearance' })
    expect(selector).toHaveValue('system')
    expect(document.documentElement).toHaveAttribute('data-theme', 'light')

    act(() => setSystemPreference(true))
    await waitFor(() => expect(document.documentElement).toHaveAttribute('data-theme', 'dark'))

    fireEvent.change(selector, { target: { value: 'light' } })
    expect(window.localStorage.getItem('spill-theme')).toBe('light')
    expect(document.documentElement).toHaveAttribute('data-theme', 'light')

    act(() => setSystemPreference(false))
    expect(document.documentElement).toHaveAttribute('data-theme', 'light')

    fireEvent.change(selector, { target: { value: 'dark' } })
    expect(window.localStorage.getItem('spill-theme')).toBe('dark')
    expect(document.documentElement).toHaveAttribute('data-theme', 'dark')
    expect(document.querySelector('meta[name="theme-color"]')).toHaveAttribute('content', '#191A17')

    fireEvent.change(selector, { target: { value: 'system' } })
    expect(window.localStorage.getItem('spill-theme')).toBe('system')
    expect(document.documentElement).toHaveAttribute('data-theme', 'light')
    act(() => setSystemPreference(true))
    await waitFor(() => expect(document.documentElement).toHaveAttribute('data-theme', 'dark'))
  })

  it.each([
    ['light', '#F5F2EB'],
    ['dark', '#191A17'],
  ] as const)('restores a saved %s preference', (preference, color) => {
    window.localStorage.setItem('spill-theme', preference)

    render(<ThemeProvider><ThemeSelect /></ThemeProvider>)

    expect(screen.getByRole('combobox', { name: 'Appearance' })).toHaveValue(preference)
    expect(document.documentElement).toHaveAttribute('data-theme', preference)
    expect(document.querySelector('meta[name="theme-color"]')).toHaveAttribute('content', color)
  })
})

describe('theme selector availability', () => {
  it.each([
    { path: '/login', heading: 'A fresh start.', authenticated: false },
    { path: '/', heading: 'Your feed', authenticated: true },
    { path: '/search', heading: 'Search', authenticated: true },
    { path: '/p/post-id', heading: 'Post details', authenticated: true },
  ])('does not expose a theme selector on $path', async ({ path, heading, authenticated }) => {
    window.history.replaceState({}, '', path)
    window.localStorage.setItem('spill-theme', 'dark')
    vi.spyOn(api, 'refresh').mockImplementation(authenticated
      ? async () => 'test-token'
      : async () => { throw new Error('No active session') })
    vi.spyOn(api, 'getMe').mockResolvedValue(currentUser)
    vi.spyOn(api, 'getFeed').mockResolvedValue(page([]))
    vi.spyOn(api, 'getUserPosts').mockResolvedValue(page([]))
    vi.spyOn(api, 'getProfile').mockResolvedValue(currentUser)
    vi.spyOn(api, 'getPost').mockResolvedValue(post)
    vi.spyOn(api, 'getComments').mockResolvedValue(page([]))

    render(<App />)

    await screen.findByRole('heading', { name: heading })
    expect(document.documentElement).toHaveAttribute('data-theme', 'dark')
    expect(screen.queryByRole('combobox', { name: 'Appearance' })).not.toBeInTheDocument()
  })

  it('exposes exactly the three theme options only inside Edit Profile', async () => {
    window.history.replaceState({}, '', '/u/viewer')
    vi.spyOn(api, 'refresh').mockResolvedValue('test-token')
    vi.spyOn(api, 'getMe').mockResolvedValue(currentUser)
    vi.spyOn(api, 'getProfile').mockResolvedValue(currentUser)
    vi.spyOn(api, 'getUserPosts').mockResolvedValue(page([]))

    render(<App />)

    await screen.findByRole('heading', { name: 'Viewer' })
    expect(screen.queryByRole('combobox', { name: 'Appearance' })).not.toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Edit profile' }))

    const dialog = screen.getByRole('dialog', { name: 'Edit profile' })
    const selector = screen.getByRole('combobox', { name: 'Appearance' })
    expect(dialog).toContainElement(selector)
    expect(Array.from(selector.querySelectorAll('option')).map((option) => option.value))
      .toEqual(['system', 'light', 'dark'])
    expect(selector).toHaveValue('system')
    fireEvent.change(selector, { target: { value: 'dark' } })
    expect(document.documentElement).toHaveAttribute('data-theme', 'dark')
    expect(window.localStorage.getItem('spill-theme')).toBe('dark')
  })
})
