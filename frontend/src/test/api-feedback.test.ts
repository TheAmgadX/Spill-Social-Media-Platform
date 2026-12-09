import { afterEach, describe, expect, it, vi } from 'vitest'
import { api, setAccessToken } from '../services/api'
import type { FeedbackInput, FeedbackResponse } from '../types'

afterEach(() => {
  vi.restoreAllMocks()
  setAccessToken(null)
})

describe('feedback API', () => {
  it('posts the typed feedback payload and returns the backend response', async () => {
    const input: FeedbackInput = {
      category: 'Feature Idea',
      message: 'Please add a saved posts view.',
    }
    const response: FeedbackResponse = {
      id: 'feedback-id',
      category: input.category,
      message: input.message,
      createdAt: '2026-01-01T00:00:00Z',
    }
    const fetchMock = vi.fn<typeof fetch>().mockResolvedValue(new Response(JSON.stringify(response), {
      status: 201,
      headers: { 'Content-Type': 'application/json' },
    }))
    vi.stubGlobal('fetch', fetchMock)
    setAccessToken('access-token')

    await expect(api.submitFeedback(input)).resolves.toEqual(response)

    expect(fetchMock).toHaveBeenCalledOnce()
    expect(fetchMock).toHaveBeenCalledWith('/api/v1/feedback', expect.objectContaining({
      method: 'POST',
      body: JSON.stringify(input),
    }))
    const request = fetchMock.mock.calls[0]?.[1]
    expect(new Headers(request?.headers).get('Authorization')).toBe('Bearer access-token')
  })
})
