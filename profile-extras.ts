import type { Post } from '../types'

/*
 * Small browser-only helpers for the profile page.
 * Everything that used to live here (bio, cover, block, hide, history, feedback) now goes
 * through the backend API; only the avatar style choice and the 1-hour edit rule stay local.
 */

export type AvatarStyle = 'initials' | 'purple-person' | 'olive-person'

export interface CoverPreset {
  id: string
  label: string
  color: string
  swatch: string
}

// The cover colour is saved on the backend as a #RRGGBB value.
export const COVER_PRESETS: CoverPreset[] = [
  { id: 'rose-dusk', label: 'Rose Dusk', color: '#bd4d65', swatch: 'swatch-rose' },
  { id: 'olive-garden', label: 'Olive Mist', color: '#65704f', swatch: 'swatch-olive' },
  { id: 'warm-latte', label: 'Warm Latte', color: '#b08968', swatch: 'swatch-latte' },
  { id: 'berry-night', label: 'Berry Ink', color: '#5b2a56', swatch: 'swatch-berry' },
]

const STYLE_KEY = 'spill:avatar-style:'

export function getAvatarStyle(userId: string): AvatarStyle {
  try {
    const raw = window.localStorage.getItem(STYLE_KEY + userId)
    return raw === 'purple-person' || raw === 'olive-person' ? raw : 'initials'
  } catch {
    return 'initials'
  }
}

export function saveAvatarStyle(userId: string, style: AvatarStyle): void {
  try {
    window.localStorage.setItem(STYLE_KEY + userId, style)
  } catch {
    // Storage can be full or disabled; the style simply is not remembered.
  }
}

// A post is editable for one hour after it was created.
export const EDIT_WINDOW_MS = 60 * 60 * 1000

export function canEditPost(post: Pick<Post, 'createdAt'>, now: number = Date.now()): boolean {
  const created = Date.parse(post.createdAt)
  return Number.isFinite(created) && now - created <= EDIT_WINDOW_MS
}
