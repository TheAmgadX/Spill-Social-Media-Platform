import { afterEach, describe, expect, it, vi } from 'vitest'
import { setAccessToken } from '../services/api'

afterEach(() => {
  vi.restoreAllMocks()
  setAccessToken(null)
})

describe('API response normalization', () => {
  it('normalizes null feed data to an empty array', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(JSON.stringify({
      data: null,
      pagination: { nextCursor: null, limit: 20, hasMore: false },
    }), {
      status: 200,
      headers: { 'Content-Type': 'application/json' },
    })))

    const { api } = await import('../services/api')
    const page = await api.getFeed()
    expect(page.data).toEqual([])
  })

  it('normalizes missing search data to an empty array', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(JSON.stringify({
      data: null,
      pagination: null,
    }), {
      status: 200,
      headers: { 'Content-Type': 'application/json' },
    })))

    const { api } = await import('../services/api')
    const page = await api.search('spill', 'posts')
    expect(page.data).toEqual([])
    expect(page.pagination.hasMore).toBe(false)
  })
})
