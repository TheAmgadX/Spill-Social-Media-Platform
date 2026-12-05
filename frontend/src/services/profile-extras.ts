import type { Post, PublicUser } from '../types'

/*
 * Profile extras that the backend does not have yet (bio, cover, block, hide,
 * deleted-post restore, activity history, feedback).
 *
 * For now each function stores its data in this browser (localStorage), scoped
 * to the signed-in user. Every function is marked with the endpoint Amgad is
 * adding, so replacing it later only means swapping the body for an api call.
 */

const PREFIX = 'spill:extras:'

function read<T>(userId: string, key: string, fallback: T): T {
  try {
    const raw = window.localStorage.getItem(`${PREFIX}${userId}:${key}`)
    return raw ? (JSON.parse(raw) as T) : fallback
  } catch {
    return fallback
  }
}

function write<T>(userId: string, key: string, value: T): void {
  try {
    window.localStorage.setItem(`${PREFIX}${userId}:${key}`, JSON.stringify(value))
  } catch {
    // Storage can be full or disabled; the page keeps working without saving.
  }
}

export type CoverPreset = 'rose-dusk' | 'olive-garden' | 'warm-latte' | 'berry-night'
export type AvatarStyle = 'initials' | 'purple-person' | 'olive-person'

export const COVER_PRESETS: { id: CoverPreset; label: string; swatch: string }[] = [
  { id: 'rose-dusk', label: 'Rose Dusk', swatch: 'swatch-rose' },
  { id: 'olive-garden', label: 'Olive Mist', swatch: 'swatch-olive' },
  { id: 'warm-latte', label: 'Warm Latte', swatch: 'swatch-latte' },
  { id: 'berry-night', label: 'Berry Ink', swatch: 'swatch-berry' },
]

export interface ProfileExtras {
  bio: string
  coverPreset: CoverPreset
  coverImage: string | null
  avatarStyle: AvatarStyle
  avatarImage: string | null
}

const DEFAULT_EXTRAS: ProfileExtras = {
  bio: '',
  coverPreset: 'rose-dusk',
  coverImage: null,
  avatarStyle: 'initials',
  avatarImage: null,
}

export interface HistoryEntry {
  id: string
  text: string
  at: string
}

export interface DeletedPostEntry {
  post: Post
  deletedAt: string
}

// TODO(api): bio + cover come back on GET /me and are saved with PATCH /me.
export function getProfileExtras(userId: string): ProfileExtras {
  return { ...DEFAULT_EXTRAS, ...read<Partial<ProfileExtras>>(userId, 'profile', {}) }
}

export function saveProfileExtras(userId: string, extras: ProfileExtras): boolean {
  try {
    window.localStorage.setItem(`${PREFIX}${userId}:profile`, JSON.stringify(extras))
  } catch {
    return false // usually an uploaded picture that is too large for browser storage
  }
  logActivity(userId, 'Updated profile')
  return true
}

// TODO(api): GET /me/blocked, PUT /users/{id}/block, DELETE /users/{id}/block.
export function getBlocked(userId: string): PublicUser[] {
  return read<PublicUser[]>(userId, 'blocked', [])
}

export function blockUser(userId: string, target: PublicUser): void {
  const current = getBlocked(userId)
  if (current.some((user) => user.id === target.id)) return
  write(userId, 'blocked', [target, ...current])
  logActivity(userId, `Blocked @${target.username}`)
}

export function unblockUser(userId: string, targetId: string): void {
  const current = getBlocked(userId)
  const target = current.find((user) => user.id === targetId)
  write(userId, 'blocked', current.filter((user) => user.id !== targetId))
  if (target) logActivity(userId, `Unblocked @${target.username}`)
}

// TODO(api): GET /me/hidden-posts, PUT/DELETE /posts/{id}/hide.
export function getHiddenPosts(userId: string): Post[] {
  return read<Post[]>(userId, 'hidden', [])
}

export function hidePost(userId: string, post: Post): void {
  const current = getHiddenPosts(userId)
  if (current.some((item) => item.id === post.id)) return
  write(userId, 'hidden', [post, ...current])
  logActivity(userId, 'Hid a post')
}

export function unhidePost(userId: string, postId: string): void {
  write(userId, 'hidden', getHiddenPosts(userId).filter((post) => post.id !== postId))
  logActivity(userId, 'Showed a hidden post again')
}

// TODO(api): GET /me/deleted-posts and POST /posts/{id}/restore.
export function getDeletedPosts(userId: string): DeletedPostEntry[] {
  return read<DeletedPostEntry[]>(userId, 'deleted', [])
}

export function rememberDeletedPost(userId: string, post: Post): void {
  const current = getDeletedPosts(userId).filter((entry) => entry.post.id !== post.id)
  write(userId, 'deleted', [{ post, deletedAt: new Date().toISOString() }, ...current])
  logActivity(userId, 'Deleted a post')
}

export function forgetDeletedPost(userId: string, postId: string): void {
  write(userId, 'deleted', getDeletedPosts(userId).filter((entry) => entry.post.id !== postId))
}

// TODO(api): GET /me/activity and DELETE /me/activity.
export function getActivity(userId: string): HistoryEntry[] {
  return read<HistoryEntry[]>(userId, 'activity', [])
}

export function logActivity(userId: string, text: string): void {
  const entry: HistoryEntry = { id: `${Date.now()}-${Math.random().toString(36).slice(2, 7)}`, text, at: new Date().toISOString() }
  write(userId, 'activity', [entry, ...getActivity(userId)].slice(0, 100))
}

export function clearActivity(userId: string): void {
  write(userId, 'activity', [])
}

// TODO(api): POST /feedback with { type, message }.
export async function sendFeedback(userId: string, input: { type: string; message: string }): Promise<void> {
  const current = read<{ type: string; message: string; at: string }[]>(userId, 'feedback', [])
  write(userId, 'feedback', [{ ...input, at: new Date().toISOString() }, ...current].slice(0, 20))
  logActivity(userId, 'Sent feedback')
}

// A post is editable for one hour after it was created.
export const EDIT_WINDOW_MS = 60 * 60 * 1000

export function canEditPost(post: Pick<Post, 'createdAt'>, now: number = Date.now()): boolean {
  const created = Date.parse(post.createdAt)
  return Number.isFinite(created) && now - created <= EDIT_WINDOW_MS
}
