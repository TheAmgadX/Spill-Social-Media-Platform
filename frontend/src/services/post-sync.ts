import type { Post } from '../types'

export type PostChange =
  | { type: 'created'; post: Post }
  | { type: 'updated'; post: Post }
  | { type: 'deleted'; postId: string }

const listeners = new Set<(change: PostChange) => void>()

export function subscribePostChanges(listener: (change: PostChange) => void): () => void {
  listeners.add(listener)
  return () => listeners.delete(listener)
}

export function publishPostChange(change: PostChange): void {
  listeners.forEach((listener) => listener(change))
}
