import { afterEach, describe, expect, it, vi } from 'vitest'
import { api, setAccessToken } from '../services/api'
import type { PrivateUser, UpdateMeInput } from '../types'

const updatedUser: PrivateUser = {
  id: 'user-id',
  username: 'updated_user',
  email: 'user@example.com',
  displayName: 'Updated User',
  birthdate: '1990-01-01',
  bio: 'A new biography',
  avatarUrl: null,
  coverColor: '#65704f',
  coverUrl: null,
  role: 'user',
  followerCount: 1,
  followingCount: 2,
  createdAt: '2026-01-01T00:00:00Z',
}

afterEach(() => {
  vi.restoreAllMocks()
  setAccessToken(null)
})

describe('profile update API', () => {
  it('sends supported changed profile fields and returns the private user response', async () => {
    const input: UpdateMeInput = {
      username: 'updated_user',
      displayName: 'Updated User',
      bio: 'A new biography',
      coverColor: '#65704f',
      avatarAssetId: '11111111-1111-4111-8111-111111111111',
    }
    const fetchMock = vi.fn<typeof fetch>().mockResolvedValue(new Response(JSON.stringify(updatedUser), {
      status: 200,
      headers: { 'Content-Type': 'application/json' },
    }))
    vi.stubGlobal('fetch', fetchMock)
    setAccessToken('access-token')

    await expect(api.updateMe(input)).resolves.toEqual(updatedUser)

    expect(fetchMock).toHaveBeenCalledOnce()
    expect(fetchMock).toHaveBeenCalledWith('/api/v1/me', expect.objectContaining({
      method: 'PATCH',
      body: JSON.stringify(input),
    }))
    const request = fetchMock.mock.calls[0]?.[1]
    expect(new Headers(request?.headers).get('Authorization')).toBe('Bearer access-token')
  })

  it('preserves explicit nulls for clearing fields while omitting unchanged fields', async () => {
    const input: UpdateMeInput = {
      bio: null,
      coverAssetId: '22222222-2222-4222-8222-222222222222',
      avatarAssetId: null,
    }
    const clearedUser: PrivateUser = {
      ...updatedUser,
      bio: null,
      coverColor: null,
      coverUrl: 'https://example.test/cover.png',
      avatarUrl: null,
    }
    const fetchMock = vi.fn<typeof fetch>().mockResolvedValue(new Response(JSON.stringify(clearedUser), {
      status: 200,
      headers: { 'Content-Type': 'application/json' },
    }))
    vi.stubGlobal('fetch', fetchMock)

    await expect(api.updateMe(input)).resolves.toEqual(clearedUser)

    expect(fetchMock).toHaveBeenCalledWith('/api/v1/me', expect.objectContaining({
      method: 'PATCH',
      body: '{"bio":null,"coverAssetId":"22222222-2222-4222-8222-222222222222","avatarAssetId":null}',
    }))
  })
})
