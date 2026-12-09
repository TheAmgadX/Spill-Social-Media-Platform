import { afterEach, describe, expect, it, vi } from 'vitest'
import { setAccessToken } from '../services/api'

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllEnvs()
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

  it('sends local signed uploads through the Vite proxy in development', async () => {
    vi.stubEnv('DEV', true)
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(new Response(JSON.stringify({
        assetId: 'asset-1',
        presignedPutUrl: 'http://localhost:8080/storage/upload/media/u/user-1/asset-1.png?expires=123&sig=abc',
      }), {
        status: 201,
        headers: { 'Content-Type': 'application/json' },
      }))
      .mockResolvedValueOnce(new Response(null, { status: 200 }))
      .mockResolvedValueOnce(new Response(JSON.stringify({
        assetId: 'asset-1',
        url: 'http://localhost:8080/uploads/media/u/user-1/asset-1.png',
      }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      }))
    vi.stubGlobal('fetch', fetchMock)

    const { api } = await import('../services/api')
    await api.uploadImage(new File(['image'], 'upload.png', { type: 'image/png' }))

    expect(fetchMock.mock.calls[1][0]).toBe('/storage/upload/media/u/user-1/asset-1.png?expires=123&sig=abc')
    expect(fetchMock.mock.calls[2][0]).toBe('/api/v1/assets/asset-1/complete')
  })

  it('leaves non-local signed upload URLs unchanged', async () => {
    vi.stubEnv('DEV', true)
    const signedUrl = 'https://storage.example.test/storage/v1/object/upload/sign/media/asset-1?token=abc'
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(new Response(JSON.stringify({
        assetId: 'asset-1',
        presignedPutUrl: signedUrl,
      }), {
        status: 201,
        headers: { 'Content-Type': 'application/json' },
      }))
      .mockResolvedValueOnce(new Response(null, { status: 200 }))
      .mockResolvedValueOnce(new Response(JSON.stringify({
        assetId: 'asset-1',
        url: 'https://storage.example.test/media/asset-1',
      }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      }))
    vi.stubGlobal('fetch', fetchMock)

    const { api } = await import('../services/api')
    await api.uploadImage(new File(['image'], 'upload.png', { type: 'image/png' }))

    expect(fetchMock.mock.calls[1][0]).toBe(signedUrl)
  })
})
