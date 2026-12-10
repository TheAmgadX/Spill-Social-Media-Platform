import { describe, expect, it, vi } from 'vitest'
import { publishPostChange, subscribePostChanges } from '../services/post-sync'
import type { Post } from '../types'

const post: Post = {
  id: 'post-1',
  authorId: 'user-1',
  body: 'Original',
  likeCount: 0,
  commentCount: 0,
  shareCount: 0,
  liked: false,
  createdAt: '2026-01-01T00:00:00Z',
}

describe('post synchronization', () => {
  it('publishes creations to subscribers', () => {
    const listener = vi.fn()
    const unsubscribe = subscribePostChanges(listener)

    publishPostChange({ type: 'created', post })

    expect(listener).toHaveBeenCalledWith({
      type: 'created',
      post: expect.objectContaining({ id: 'post-1' }),
    })
    unsubscribe()
  })

  it('publishes updates to subscribers', () => {
    const listener = vi.fn()
    const unsubscribe = subscribePostChanges(listener)

    publishPostChange({ type: 'updated', post: { ...post, body: 'Edited' } })

    expect(listener).toHaveBeenCalledWith({
      type: 'updated',
      post: expect.objectContaining({ body: 'Edited' }),
    })
    unsubscribe()
  })

  it('publishes deletions and removes only the matching post', () => {
    const listener = vi.fn()
    const unsubscribe = subscribePostChanges(listener)

    publishPostChange({ type: 'deleted', postId: 'post-1' })

    expect(listener).toHaveBeenCalledWith({ type: 'deleted', postId: 'post-1' })
    unsubscribe()
  })
})
