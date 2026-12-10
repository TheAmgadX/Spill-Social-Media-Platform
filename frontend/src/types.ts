export interface Pagination {
  nextCursor: string | null
  limit: number
  hasMore: boolean
}

export interface Page<T> {
  data: T[]
  pagination: Pagination
}

export interface PublicUser {
  id: string
  username: string
  displayName: string
  avatarUrl: string | null
  role: 'user' | 'admin' | string
  followerCount: number
  followingCount: number
  bio?: string | null
  coverColor?: string | null
  coverUrl?: string | null
  is_following?: boolean
  is_followed_by?: boolean
  createdAt: string
}

export interface PrivateUser extends PublicUser {
  email: string
  birthdate: string
}

export interface UpdateMeInput {
  username?: string
  displayName?: string
  bio?: string | null
  coverColor?: string | null
  coverAssetId?: string | null
  avatarAssetId?: string | null
}

export interface FeedbackInput {
  category: string
  message: string
}

export interface FeedbackResponse {
  id: string
  userId?: string
  category: string
  message: string
  createdAt: string
}

export interface Asset {
  id: string
  url: string
  mimeType: string
  sizeBytes: number
  status: 'pending' | 'ready' | string
}

export interface Post {
  id: string
  authorId: string
  author?: PublicUser
  body: string
  assets?: Asset[]
  likeCount: number
  commentCount: number
  shareCount: number
  liked: boolean | null
  repostedFromPostId?: string | null
  repostedFromPost?: Post | null
  createdAt: string
}

export interface Comment {
  id: string
  postId: string
  authorId: string
  author?: PublicUser
  body: string
  createdAt: string
}

export interface Share {
  id: string
  userId: string
  postId: string
  quote: string | null
  createdAt: string
}

export interface AuthTokens {
  accessToken?: string
  access_token?: string
  refreshToken?: string
  refresh_token?: string
}

export interface VerifyResponse extends AuthTokens {
  action: 'login' | 'signup'
  new_user?: boolean
  signupToken?: string
  signup_token?: string
}

export interface ProblemDetail {
  type?: string
  title?: string
  status?: number
  detail?: string
  requestId?: string
}

export interface SearchResultPage {
  data: PublicUser[] | Post[] | Comment[]
  pagination: Pagination
}

export interface BlockedUser {
  id: string
  username: string
  displayName: string
  bio: string | null
  avatarUrl: string | null
  blockedAt: string
}

export interface HistoryEntry {
  id: string
  action: 'like' | 'comment' | 'repost' | string
  entityType?: string
  entityId?: string
  metadata?: Record<string, unknown>
  postId?: string | null
  postPreview?: string | null
  commentPreview?: string | null
  targetAuthorUsername?: string | null
  targetAuthorDisplayName?: string | null
  createdAt: string
}

export interface NotificationItem {
  id: string
  type: 'like' | 'comment' | 'repost' | 'follow' | string
  actor: PublicUser
  postId?: string | null
  postPreview?: string | null
  commentId?: string | null
  commentPreview?: string | null
  readAt: string | null
  createdAt: string
}
