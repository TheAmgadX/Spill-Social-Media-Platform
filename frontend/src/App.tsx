import { useCallback, useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react'
import {
  BrowserRouter,
  Link,
  NavLink,
  Route,
  Routes,
  useLocation,
  useMatch,
  useNavigate,
  useParams,
} from 'react-router-dom'
import { ActivityPage } from './components/ActivityLogView'
import { Avatar } from './components/Avatar'
import { Icon } from './components/Icon'
import { NotificationsPage } from './components/NotificationsPage'
import { PostCard } from './components/PostCard'
import { ProfileSwitch } from './components/ProfileHub'
import { ProfileLayout, type ProfileSection } from './components/ProfileLayout'
import { ProfileAccountRow, ProfileSecondaryPage } from './components/ProfileSecondaryPage'
import { api } from './services/api'
import { AuthProvider } from './services/auth'
import { ThemeProvider } from './services/theme'
import { useAuth } from './services/useAuth'
import type { Asset, Comment, Post, PrivateUser, PublicUser, SearchResultPage, VerifyResponse } from './types'
import { publishPostChange, subscribePostChanges } from './services/post-sync'

interface StreamState<T> {
  items: T[]
  cursor: string | null
  hasMore: boolean
  loading: boolean
  error: string | null
}

type HomeFeedSource = 'following' | 'own'

interface HomeFeedSourceState {
  itemsLoaded: boolean
  cursor: string | null
  hasMore: boolean
  loading: boolean
  error: string | null
}

interface HomeFeedState {
  items: Post[]
  sources: Record<HomeFeedSource, HomeFeedSourceState>
}

const HOME_FEED_SOURCES: HomeFeedSource[] = ['following', 'own']

function emptyStream<T>(): StreamState<T> {
  return { items: [], cursor: null, hasMore: false, loading: true, error: null }
}

function emptyHomeFeedSource(): HomeFeedSourceState {
  return { itemsLoaded: false, cursor: null, hasMore: true, loading: false, error: null }
}

function emptyHomeFeed(): HomeFeedState {
  return {
    items: [],
    sources: {
      following: emptyHomeFeedSource(),
      own: emptyHomeFeedSource(),
    },
  }
}

function mergeUnique<T extends { id: string }>(existing: T[], incoming: T[]): T[] {
  const known = new Set(existing.map((item) => item.id))
  const additions = incoming.filter((item) => {
    if (known.has(item.id)) return false
    known.add(item.id)
    return true
  })
  return [...existing, ...additions]
}

function sortPosts(posts: Post[]): Post[] {
  return [...posts].sort((left, right) => {
    const timeDifference = Date.parse(right.createdAt) - Date.parse(left.createdAt)
    if (Number.isFinite(timeDifference) && timeDifference !== 0) return timeDifference
    if (left.id === right.id) return 0
    return left.id > right.id ? -1 : 1
  })
}

function mergeSortedPosts(existing: Post[], incoming: Post[]): Post[] {
  return sortPosts(mergeUnique(existing, incoming))
}

function messageOf(error: unknown, fallback: string): string {
  return error instanceof Error ? error.message : fallback
}

function SpillSymbol({ size }: { size: number }) {
  return (
    <span className="spill-symbol-slot" style={{ width: size, height: size }} aria-hidden="true">
      <span className="wordmark-dot" style={{ transform: `scale(${size / 18})` }} />
    </span>
  )
}

function AppFrame() {
  const { user, loading, notice, dismissNotice } = useAuth()
  const location = useLocation()
  const profileRoute = useMatch('/u/:username')
  const profilePath = user ? `/u/${encodeURIComponent(user.username)}` : ''
  const isOwnProfilePath = Boolean(user && profileRoute?.params.username?.toLowerCase() === user.username.toLowerCase())
  const accountRoute = isOwnProfilePath ? new URLSearchParams(location.search).get('account') : null
  const settingsActive = accountRoute === 'settings'
  const historyActive = accountRoute === 'history'
  const accountRouteActive = settingsActive || historyActive
  const routeKey = `${location.pathname}${location.search}`
  const [accountExpansion, setAccountExpansion] = useState<{ routeKey: string; expanded: boolean } | null>(null)
  const accountExpanded = accountExpansion?.routeKey === routeKey
    ? accountExpansion.expanded
    : accountRouteActive
  const [mobileMenuOpen, setMobileMenuOpen] = useState(false)
  const [mobileAccountExpansion, setMobileAccountExpansion] = useState<{ routeKey: string; expanded: boolean } | null>(null)
  const mobileAccountExpanded = mobileAccountExpansion?.routeKey === routeKey
    ? mobileAccountExpansion.expanded
    : accountRouteActive
  const mobileMenuToggle = useRef<HTMLButtonElement>(null)
  const [unreadNotifications, setUnreadNotifications] = useState(0)
  const userId = user?.id
  const accountHref = `${profilePath}?account=settings`
  const historyHref = `${profilePath}?account=history`
  const aboutHref = `${accountHref}&settings=about`
  const contactHref = `${accountHref}&settings=contact`
  const aboutActive = settingsActive && new URLSearchParams(location.search).get('settings') === 'about'
  const contactActive = settingsActive && new URLSearchParams(location.search).get('settings') === 'contact'

  useEffect(() => {
    if (!userId) return undefined
    let cancelled = false
    api.getUnreadNotificationCount()
      .then((res) => {
        if (!cancelled && typeof res?.unreadCount === 'number') {
          setUnreadNotifications(res.unreadCount)
        }
      })
      .catch(() => {
        // Unread badge sync is best-effort.
      })
    return () => {
      cancelled = true
    }
  }, [userId, location.pathname])

  function setAccountMenuExpanded(expanded: boolean) {
    setAccountExpansion({ routeKey, expanded })
    setMobileAccountExpansion({ routeKey, expanded })
  }

  function closeMobileMenu() {
    setMobileMenuOpen(false)
  }

  if (loading) {
    return <main className="boot-screen"><span className="spinner" />Restoring your session…</main>
  }
  if (!user) return <AuthPage bootNotice={notice} />

  return (
    <div className="app-shell">
      <header className="mobile-header">
        <Link to="/" className="wordmark"><span className="wordmark-dot" />spill</Link>
        <div className="mobile-header-actions">
          <Link to={profilePath} aria-label="Your profile"><Avatar user={user} size="small" /></Link>
          <button
            ref={mobileMenuToggle}
            type="button"
            className="icon-button mobile-account-toggle"
            aria-label="More account links"
            aria-expanded={mobileMenuOpen}
            aria-controls="mobile-account-menu"
            onClick={() => setMobileMenuOpen((open) => !open)}
          >
            <Icon name="more-horizontal" size={20} />
          </button>
          {mobileMenuOpen && (
            <nav
              className="mobile-account-menu"
              id="mobile-account-menu"
              aria-label="Mobile account links"
              onKeyDown={(event) => {
                if (event.key === 'Escape') {
                  closeMobileMenu()
                  mobileMenuToggle.current?.focus()
                }
              }}
            >
              <button
                type="button"
                className="mobile-menu-section-toggle"
                aria-expanded={mobileAccountExpanded}
                aria-controls="mobile-account-submenu"
                onClick={() => setMobileAccountExpansion({ routeKey, expanded: !mobileAccountExpanded })}
              >
                <Icon name="settings" size={17} />
                <span>Account Management</span>
                <Icon name="chevron-down" size={15} />
              </button>
              <div id="mobile-account-submenu" className="mobile-account-submenu" hidden={!mobileAccountExpanded}>
                <Link to={accountHref} aria-current={settingsActive ? 'page' : undefined} onClick={() => { setAccountMenuExpanded(true); closeMobileMenu() }}>Settings</Link>
                <Link to={historyHref} aria-current={historyActive ? 'page' : undefined} onClick={() => { setAccountMenuExpanded(true); closeMobileMenu() }}>History</Link>
              </div>
              <div className="mobile-menu-divider" />
              <Link to={aboutHref} aria-current={aboutActive ? 'page' : undefined} onClick={closeMobileMenu}><Icon name="info" size={16} />About Us</Link>
              <Link to={contactHref} aria-current={contactActive ? 'page' : undefined} onClick={closeMobileMenu}><Icon name="mail" size={16} />Contact Us</Link>
              <div className="mobile-menu-divider" />
              <div className="mobile-menu-logout"><span>Sign out</span><SignOutButton /></div>
            </nav>
          )}
        </div>
      </header>
      <aside className="side-rail" aria-label="Sidebar">
        <Link to="/" className="wordmark sidebar-brand"><span className="wordmark-dot" />spill</Link>
        <div className="sidebar-nav-scroll" role="region" aria-label="Sidebar navigation">
          <nav className="primary-nav" aria-label="Main navigation">
            <span className="sidebar-section-label">Main</span>
            <NavLink to="/" end className={({ isActive }) => `nav-item ${isActive ? 'is-active' : ''}`}><Icon name="home" size={18} /><span>Home</span></NavLink>
            <NavLink to="/search" end className={({ isActive }) => `nav-item ${isActive ? 'is-active' : ''}`}><Icon name="compass" size={18} /><span>Explore</span></NavLink>
            <NavLink to="/notifications" end className={({ isActive }) => `nav-item ${isActive ? 'is-active' : ''}`}>
              <Icon name="bell" size={18} />
              <span>Notifications</span>
              {unreadNotifications > 0 && (
                <span className="nav-badge" aria-label={`${unreadNotifications} unread notifications`}>
                  {unreadNotifications > 99 ? '99+' : unreadNotifications}
                </span>
              )}
            </NavLink>
            <NavLink to="/activity" end className={({ isActive }) => `nav-item ${isActive ? 'is-active' : ''}`}><Icon name="activity" size={18} /><span>Activity</span></NavLink>
          </nav>
          <section className="sidebar-account" aria-labelledby="sidebar-account-heading">
            <span id="sidebar-account-heading" className="sidebar-section-label">Account</span>
            <nav aria-label="Account navigation">
              <Link to={profilePath} className={`nav-item ${isOwnProfilePath && !accountRouteActive ? 'is-active' : ''}`} aria-current={isOwnProfilePath && !accountRouteActive ? 'page' : undefined}>
                <Icon name="user" size={18} /><span>Profile</span>
              </Link>
              <button
                type="button"
                className={`nav-item account-menu-toggle ${accountRouteActive ? 'is-active' : ''}`}
                aria-expanded={accountExpanded}
                aria-controls="sidebar-account-submenu"
                onClick={() => setAccountMenuExpanded(!accountExpanded)}
              >
                <Icon name="settings" size={18} />
                <span>Account Management</span>
                <Icon className="account-menu-chevron" name="chevron-down" size={15} />
              </button>
              <div id="sidebar-account-submenu" className="account-subnav" role="group" aria-label="Account management options" hidden={!accountExpanded}>
                <Link to={accountHref} className={`nav-item ${settingsActive ? 'is-active' : ''}`} aria-current={settingsActive ? 'page' : undefined} onClick={() => setAccountMenuExpanded(true)}>Settings</Link>
                <Link to={historyHref} className={`nav-item ${historyActive ? 'is-active' : ''}`} aria-current={historyActive ? 'page' : undefined} onClick={() => setAccountMenuExpanded(true)}>History</Link>
              </div>
            </nav>
          </section>
        </div>
        <div className="sidebar-footer-area">
          <p className="rail-note">A little more signal.<br />A little less noise.</p>
          <nav className="sidebar-footer" aria-label="Sidebar footer">
            <Link to={aboutHref} className={`sidebar-footer-link ${aboutActive ? 'is-active' : ''}`} aria-current={aboutActive ? 'page' : undefined}><Icon name="info" size={15} /><span>About Us</span></Link>
            <Link to={contactHref} className={`sidebar-footer-link ${contactActive ? 'is-active' : ''}`} aria-current={contactActive ? 'page' : undefined}><Icon name="mail" size={15} /><span>Contact Us</span></Link>
          </nav>
        </div>
        <div className="rail-profile" role="group" aria-label="Signed-in account">
          <Avatar user={user} size="small" />
          <span className="rail-profile-copy"><strong>{user.displayName}</strong><small>@{user.username}</small></span>
          <SignOutButton />
        </div>
      </aside>

      <div className="workspace">
        {notice && (
          <div className="session-notice" role="status">
            <span>{notice}</span>
            <button type="button" className="icon-button" aria-label="Dismiss notice" onClick={dismissNotice}><Icon name="close" size={17} /></button>
          </div>
        )}
        <Routes>
          <Route path="/" element={<HomePage />} />
          <Route path="/search" element={<SearchPage />} />
          <Route path="/notifications" element={<NotificationsPage unreadCount={unreadNotifications} onUnreadCountChange={setUnreadNotifications} />} />
          <Route path="/activity" element={<ActivityPage />} />
          <Route path="/u/:username" element={<ProfileSwitch fallback={<ProfilePage />} />} />
          <Route path="/p/:postId" element={<PostDetailPage />} />
          <Route path="*" element={<NotFoundPage />} />
        </Routes>
      </div>

      <aside className="right-rail">
        <div className="right-card account-card">
          <div className="right-card-heading">Your corner</div>
          <div className="account-summary">
            <Avatar user={user} size="large" />
            <div><strong>{user.displayName}</strong><small>@{user.username}</small></div>
          </div>
          <div className="account-stats">
            <span><strong>{user.followerCount}</strong> followers</span>
            <span><strong>{user.followingCount}</strong> following</span>
          </div>
          <Link className="text-link" to={`/u/${encodeURIComponent(user.username)}`}>View your profile <Icon name="arrow-right" size={15} /></Link>
        </div>
        <div className="right-card about-card">
          <div className="about-mark"><SpillSymbol size={18} /></div>
          <p>Make room for the things worth saying.</p>
          <small>Spill · a social space for your point of view</small>
        </div>
        <footer className="rail-footer">Your words, your space. <span>© Spill</span></footer>
      </aside>

      <nav className="mobile-nav" aria-label="Mobile navigation">
        <NavLink to="/" end aria-label="Home"><Icon name="home" /></NavLink>
        <NavLink to="/search" end aria-label="Explore"><Icon name="compass" /></NavLink>
        <NavLink to="/notifications" end aria-label="Notifications" className={({ isActive }) => `mobile-nav-notifications ${isActive ? 'active' : ''}`}>
          <Icon name="bell" />
          {unreadNotifications > 0 && <span className="mobile-nav-badge" aria-hidden="true">{unreadNotifications > 9 ? '9+' : unreadNotifications}</span>}
        </NavLink>
        <NavLink to="/activity" end aria-label="Activity"><Icon name="activity" /></NavLink>
        <NavLink to={`/u/${encodeURIComponent(user.username)}`} aria-label="Profile"><Icon name="user" /></NavLink>
      </nav>
    </div>
  )
}

function SignOutButton() {
  const { signOut } = useAuth()
  const navigate = useNavigate()
  const [error, setError] = useState<string | null>(null)

  async function logout() {
    setError(null)
    try {
      await signOut()
      navigate('/')
    } catch (reason) {
      setError(messageOf(reason, 'Could not complete sign out.'))
    }
  }

  return (
    <>
      <button type="button" className="icon-button signout-button" onClick={() => void logout()} aria-label="Sign out" title="Sign out">
        <Icon name="logout" size={18} />
      </button>
      {error && <span className="sr-only" role="alert">{error}</span>}
    </>
  )
}

function AuthPage({ bootNotice }: { bootNotice: string | null }) {
  const { establishSession } = useAuth()
  const [step, setStep] = useState<'email' | 'code' | 'signup'>('email')
  const [email, setEmail] = useState('')
  const [code, setCode] = useState('')
  const [signupToken, setSignupToken] = useState('')
  const [displayName, setDisplayName] = useState('')
  const [username, setUsername] = useState('')
  const [birthdate, setBirthdate] = useState('')
  const [notice, setNotice] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(bootNotice)
  const [busy, setBusy] = useState(false)

  async function requestCode(event?: FormEvent) {
    event?.preventDefault()
    setBusy(true)
    setError(null)
    try {
      const response = await api.requestCode(email.trim())
      setError(null)
      setNotice(response.message ?? 'If the email is valid, a login code has been sent.')
      setStep('code')
    } catch (reason) {
      setError(messageOf(reason, 'Could not request a sign-in code.'))
    } finally {
      setBusy(false)
    }
  }

  async function verifyCode(event: FormEvent) {
    event.preventDefault()
    setBusy(true)
    setError(null)
    try {
      const result: VerifyResponse = await api.verifyCode(email.trim(), code.trim())
      if (result.action === 'signup') {
        const token = result.signupToken ?? result.signup_token
        if (!token) throw new Error('Verification succeeded but the signup token is missing.')
        setSignupToken(token)
        setStep('signup')
      } else {
        const token = result.accessToken ?? result.access_token
        if (!token) throw new Error('Sign-in succeeded but the access token is missing.')
        await establishSession(token)
      }
    } catch (reason) {
      setError(messageOf(reason, 'Could not verify the code.'))
    } finally {
      setBusy(false)
    }
  }

  async function finishSignup(event: FormEvent) {
    event.preventDefault()
    setBusy(true)
    setError(null)
    try {
      const tokens = await api.signup(signupToken, { username: username.trim(), displayName: displayName.trim(), birthdate })
      const token = tokens.accessToken ?? tokens.access_token
      if (!token) throw new Error('Your account was created but the access token is missing.')
      await establishSession(token)
    } catch (reason) {
      setError(messageOf(reason, 'Could not complete registration.'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <main className="auth-page">
      <section className="auth-art" aria-label="Spill introduction">
        <Link to="/" className="wordmark wordmark--light"><span className="wordmark-dot" />spill</Link>
        <div className="art-copy">
          <span className="eyebrow eyebrow--light">A place for your point of view</span>
          <h1>Say what<br /><em>you mean.</em></h1>
          <p>Find your people. Share the thought that won't leave you alone.</p>
          <div className="art-stamp"><span>SPILL</span><small>EST. HERE & NOW</small></div>
        </div>
        <div className="art-foot"><span>For the curious, the candid, the in-between.</span><span>01 — 01</span></div>
        <span className="art-orbit art-orbit--one" />
        <span className="art-orbit art-orbit--two" />
      </section>

      <section className="auth-panel">
        <div className="auth-panel-top"><span>Already a member?</span><span className="auth-status"><SpillSymbol size={9} /><small>Open for conversation</small></span></div>
        <div className="auth-form-wrap">
          <span className="eyebrow">WELCOME TO SPILL</span>
          <h2>{step === 'email' ? 'A fresh start.' : step === 'code' ? 'Check your inbox.' : 'Make it yours.'}</h2>
          <p className="auth-intro">
            {step === 'email' && 'Sign in or create an account with your email. No password to remember.'}
            {step === 'code' && `We sent a one-time code to ${email}.`}
            {step === 'signup' && 'One last step before you find your people.'}
          </p>

          {notice && <div className="form-notice" role="status">{notice}</div>}
          {error && <div className="form-error" role="alert">{error}</div>}

          {step === 'email' && (
            <form className="auth-form" onSubmit={(event) => void requestCode(event)}>
              <label>Email address<input type="email" autoComplete="email" value={email} onChange={(event) => setEmail(event.target.value)} required maxLength={254} placeholder="you@example.com" /></label>
              <button className="button button--primary button--wide" disabled={busy}>{busy ? 'Sending code…' : 'Continue with email'} <Icon name="arrow-right" size={17} /></button>
              <p className="auth-legal">By continuing, you agree to keep it thoughtful and kind.</p>
            </form>
          )}

          {step === 'code' && (
            <form className="auth-form" onSubmit={(event) => void verifyCode(event)}>
              <label>Six-digit code<input className="otp-input" inputMode="numeric" autoComplete="one-time-code" pattern="[0-9]{6}" maxLength={6} value={code} onChange={(event) => setCode(event.target.value.replace(/\D/g, '').slice(0, 6))} required placeholder="000000" /></label>
              <button className="button button--primary button--wide" disabled={busy || code.length !== 6}>{busy ? 'Verifying…' : 'Verify code'} <Icon name="arrow-right" size={17} /></button>
              <div className="auth-secondary"><button type="button" className="text-button" onClick={() => { setStep('email'); setNotice(null); setError(null) }}>Use a different email</button><button type="button" className="text-button" disabled={busy} onClick={() => void requestCode()}>Send a new code</button></div>
            </form>
          )}

          {step === 'signup' && (
            <form className="auth-form" onSubmit={(event) => void finishSignup(event)}>
              <label>Display name<input value={displayName} onChange={(event) => setDisplayName(event.target.value)} required maxLength={50} /></label>
              <label>Username<div className="input-prefix"><span>@</span><input value={username} onChange={(event) => setUsername(event.target.value.toLowerCase().replace(/[^a-z0-9_]/g, '').slice(0, 20))} required minLength={3} maxLength={20} pattern="[a-z0-9_]{3,20}" /></div></label>
              <label>Birth date<input type="date" value={birthdate} onChange={(event) => setBirthdate(event.target.value)} required /></label>
              <button className="button button--primary button--wide" disabled={busy}>{busy ? 'Creating account…' : 'Create my account'} <Icon name="arrow-right" size={17} /></button>
            </form>
          )}
        </div>
        <div className="auth-panel-foot"><span>Good conversations start somewhere.</span><span>© Spill Social</span></div>
      </section>
    </main>
  )
}

function PageHeader({ eyebrow, title, trailing }: { eyebrow?: string; title: string; trailing?: ReactNode }) {
  return (
    <header className="page-header">
      <div>{eyebrow && <span className="eyebrow">{eyebrow}</span>}<h1>{title}</h1></div>
      {trailing}
    </header>
  )
}

function HomePage() {
  const { user } = useAuth()
  const [feed, setFeed] = useState<HomeFeedState>(emptyHomeFeed)
  const sourceStateRef = useRef(feed.sources)
  const inFlightSourcesRef = useRef(new Set<HomeFeedSource>())
  const sourceRequestIds = useRef<Record<HomeFeedSource, number>>({ following: 0, own: 0 })
  const seenCursors = useRef<Record<HomeFeedSource, Set<string>>>({
    following: new Set(),
    own: new Set(),
  })
  const deletedPostIdsRef = useRef(new Set<string>())
  const hiddenPostIdsRef = useRef(new Set<string>())
  const mountedRef = useRef(false)
  const feedGeneration = useRef(0)
  const userId = user?.id

  const loadSource = useCallback(async (source: HomeFeedSource, retry = false) => {
    if (!userId || inFlightSourcesRef.current.has(source)) return

    const sourceState = sourceStateRef.current[source]
    if (sourceState.itemsLoaded && !sourceState.hasMore) return
    if (sourceState.error && !retry) return

    const cursor = sourceState.itemsLoaded ? sourceState.cursor : null
    const generation = feedGeneration.current
    const requestId = ++sourceRequestIds.current[source]
    inFlightSourcesRef.current.add(source)
    const loadingState = { ...sourceState, loading: true, error: null }
    sourceStateRef.current = { ...sourceStateRef.current, [source]: loadingState }
    setFeed((current) => ({
      ...current,
      sources: { ...current.sources, [source]: loadingState },
    }))

    try {
      const page = source === 'following'
        ? await api.getFeed(cursor)
        : await api.getUserPosts(userId, cursor)
      if (generation !== feedGeneration.current || sourceRequestIds.current[source] !== requestId) return
      if (cursor !== null) seenCursors.current[source].add(cursor)
      const nextCursor = page.pagination.nextCursor
      const hasMore = Boolean(
        page.pagination.hasMore
        && nextCursor
        && !seenCursors.current[source].has(nextCursor),
      )
      const nextSourceState: HomeFeedSourceState = {
        itemsLoaded: true,
        cursor: hasMore ? nextCursor : null,
        hasMore,
        loading: false,
        error: null,
      }
      sourceStateRef.current = { ...sourceStateRef.current, [source]: nextSourceState }
      if (mountedRef.current) {
        const newPosts = page.data.filter((post) => (
          !deletedPostIdsRef.current.has(post.id) && !hiddenPostIdsRef.current.has(post.id)
        ))
        setFeed((current) => ({
          items: mergeSortedPosts(current.items, newPosts),
          sources: { ...current.sources, [source]: nextSourceState },
        }))
      }
    } catch (reason) {
      if (generation !== feedGeneration.current || sourceRequestIds.current[source] !== requestId) return
      const error = messageOf(
        reason,
        source === 'following' ? 'Could not load your following feed.' : 'Could not load your posts.',
      )
      const failedSourceState = { ...sourceStateRef.current[source], loading: false, error }
      sourceStateRef.current = { ...sourceStateRef.current, [source]: failedSourceState }
      if (mountedRef.current) {
        setFeed((current) => ({
          ...current,
          sources: { ...current.sources, [source]: failedSourceState },
        }))
      }
    } finally {
      if (generation === feedGeneration.current && sourceRequestIds.current[source] === requestId) {
        inFlightSourcesRef.current.delete(source)
      }
    }
  }, [userId])

  useEffect(() => {
    feedGeneration.current += 1
    sourceRequestIds.current = { following: 0, own: 0 }
    inFlightSourcesRef.current.clear()
    seenCursors.current = { following: new Set(), own: new Set() }
    deletedPostIdsRef.current.clear()
    hiddenPostIdsRef.current.clear()
    sourceStateRef.current = emptyHomeFeed().sources
    setFeed(emptyHomeFeed())
    mountedRef.current = true
    void loadSource('following')
    void loadSource('own')
    return () => {
      mountedRef.current = false
      feedGeneration.current += 1
    }
  }, [loadSource])

  useEffect(() => subscribePostChanges((change) => {
    if (change.type === 'created') {
      deletedPostIdsRef.current.delete(change.post.id)
      hiddenPostIdsRef.current.delete(change.post.id)
      setFeed((current) => ({
        ...current,
        items: mergeSortedPosts([change.post], current.items),
      }))
    } else if (change.type === 'updated') {
      setFeed((current) => ({
        ...current,
        items: current.items.map((item) => item.id === change.post.id ? change.post : item),
      }))
    } else {
      deletedPostIdsRef.current.add(change.postId)
      setFeed((current) => ({
        ...current,
        items: current.items.filter((item) => item.id !== change.postId),
      }))
    }
  }), [])

  const retryFailedSources = useCallback(() => {
    HOME_FEED_SOURCES.forEach((source) => {
      if (sourceStateRef.current[source].error) void loadSource(source, true)
    })
  }, [loadSource])

  const loadMoreSources = useCallback(() => {
    HOME_FEED_SOURCES.forEach((source) => {
      const sourceState = sourceStateRef.current[source]
      if (sourceState.itemsLoaded && sourceState.hasMore && !sourceState.error && !sourceState.loading) {
        void loadSource(source)
      }
    })
  }, [loadSource])

  return (
    <main className="page-content">
      <PageHeader eyebrow="YOUR DAILY READ" title="Home" trailing={<span className="date-stamp">{new Date().toLocaleDateString(undefined, { weekday: 'short', month: 'short', day: 'numeric' })}</span>} />
      <PostComposer user={user} onCreated={(post) => setFeed((current) => ({
        ...current,
        items: mergeSortedPosts([post], current.items),
      }))} />

      <section className="feed-section" aria-labelledby="feed-heading">
        <div className="section-heading">
          <div><span className="eyebrow">YOUR CIRCLE AND YOUR WORDS</span><h2 id="feed-heading">Your feed</h2></div>
          <span className="section-mark"><Icon name="users" size={18} /></span>
        </div>
        <HomeFeedContent
          feed={feed}
          onRetry={retryFailedSources}
          onLoadMore={loadMoreSources}
          onPostChange={(post) => setFeed((current) => ({
            ...current,
            items: current.items.map((item) => item.id === post.id ? post : item),
          }))}
          onPostHidden={(postId) => {
            hiddenPostIdsRef.current.add(postId)
            setFeed((current) => ({
              ...current,
              items: current.items.filter((item) => item.id !== postId),
            }))
          }}
        />
      </section>
    </main>
  )
}

function HomeFeedContent({
  feed,
  onRetry,
  onLoadMore,
  onPostChange,
  onPostHidden,
}: {
  feed: HomeFeedState
  onRetry: () => void
  onLoadMore: () => void
  onPostChange: (post: Post) => void
  onPostHidden: (postId: string) => void
}) {
  const sentinelRef = useRef<HTMLDivElement>(null)
  const sources = HOME_FEED_SOURCES.map((source) => ({
    name: source === 'following' ? 'followed users’ posts' : 'your posts',
    state: feed.sources[source],
  }))
  const errors = sources.filter(({ state }) => state.error)
  const isLoading = sources.some(({ state }) => state.loading)
  const isInitialLoading = sources.some(({ state }) => !state.itemsLoaded && !state.error)
  const canLoadMore = sources.some(({ state }) => (
    state.itemsLoaded && state.hasMore && !state.loading && !state.error
  ))

  useEffect(() => {
    const sentinel = sentinelRef.current
    if (!sentinel || !canLoadMore || typeof IntersectionObserver === 'undefined') return

    const observer = new IntersectionObserver((entries) => {
      if (entries.some((entry) => entry.isIntersecting)) onLoadMore()
    }, { rootMargin: '300px 0px' })
    observer.observe(sentinel)
    return () => observer.disconnect()
  }, [
    canLoadMore,
    feed.items.length,
    feed.sources.following.cursor,
    feed.sources.own.cursor,
    onLoadMore,
  ])

  if (!feed.items.length && isInitialLoading) return <LoadingBlock label="Gathering the latest…" />
  if (!feed.items.length && errors.length) {
    return (
      <>
        {errors.map(({ name, state }) => (
          <ErrorBlock
            key={name}
            message={`Could not load ${name}: ${state.error}`}
            onRetry={onRetry}
          />
        ))}
      </>
    )
  }
  if (!feed.items.length) {
    return <EmptyBlock title="A little quiet here." copy="When you or people you follow share a thought, it will find its way here." />
  }

  return (
    <>
      {errors.map(({ name, state }) => (
        <ErrorBlock
          key={name}
          message={`Could not load ${name}: ${state.error}`}
          onRetry={onRetry}
          compact
        />
      ))}
      <div className="post-list">
        {feed.items.map((post) => <PostCard key={post.id} post={post} onChange={onPostChange} onHidden={onPostHidden} />)}
      </div>
      {isLoading && <LoadingBlock label="Gathering more posts…" />}
      {canLoadMore && <div ref={sentinelRef} aria-hidden="true" style={{ height: 1 }} />}
    </>
  )
}

function StreamContent({
  stream,
  onRetry,
  onMore,
  emptyTitle,
  emptyCopy,
  onPostChange,
  onPostHidden,
}: {
  stream: StreamState<Post>
  onRetry: () => void
  onMore: () => void
  emptyTitle: string
  emptyCopy: string
  onPostChange: (post: Post) => void
  onPostHidden: (postId: string) => void
}) {
  if (stream.loading && !stream.items.length) return <LoadingBlock label="Gathering the latest…" />
  if (stream.error && !stream.items.length) return <ErrorBlock message={stream.error} onRetry={onRetry} />
  if (!stream.items.length) return <EmptyBlock title={emptyTitle} copy={emptyCopy} />

  return (
    <>
      {stream.error && <ErrorBlock message={stream.error} onRetry={onRetry} compact />}
      <div className="post-list">{stream.items.map((post) => <PostCard key={post.id} post={post} onChange={onPostChange} onHidden={onPostHidden} />)}</div>
      {stream.hasMore && !stream.error && (
        <button type="button" className="button button--quiet load-more" onClick={onMore} disabled={stream.loading}>
          {stream.loading ? 'Loading…' : 'Load more'}
        </button>
      )}
    </>
  )
}

function PostComposer({ user, onCreated }: { user: PrivateUser | null; onCreated: (post: Post) => void }) {
  const [body, setBody] = useState('')
  const [files, setFiles] = useState<File[]>([])
  const [uploaded, setUploaded] = useState<Map<File, Asset>>(() => new Map())
  const [uploading, setUploading] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [progress, setProgress] = useState('')
  const [previews, setPreviews] = useState<Map<File, string>>(() => new Map())

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (!body.trim() && files.length === 0) {
      setError('Write something or add at least one image.')
      return
    }
    setUploading(true)
    setError(null)
    try {
      const assetIds: string[] = []
      for (let index = 0; index < files.length; index += 1) {
        const file = files[index]
        let asset = uploaded.get(file)
        if (!asset) {
          setProgress(`Uploading image ${index + 1} of ${files.length}…`)
          asset = await api.uploadImage(file)
          setUploaded((current) => new Map(current).set(file, asset!))
        }
        assetIds.push(asset.id)
      }
      setProgress('Publishing your post…')
      const post = await api.createPost({ body: body.trim(), ...(assetIds.length ? { assetIds } : {}) })
      onCreated(post)
      setBody('')
      setFiles([])
      setUploaded(new Map())
      previews.forEach((url) => URL.revokeObjectURL(url))
      setPreviews(new Map())
    } catch (reason) {
      setError(messageOf(reason, 'Could not publish this post.'))
    } finally {
      setProgress('')
      setUploading(false)
    }
  }

  const canPublish = Boolean(body.trim()) || files.length > 0

  return (
    <form className="composer-card" onSubmit={(event) => void submit(event)}>
      <div className="composer-top">
        <Avatar user={user} />
        <textarea value={body} onChange={(event) => setBody(event.target.value)} placeholder="What's on your mind?" aria-label="Post text" rows={3} maxLength={2000} />
      </div>
      {files.length > 0 && (
        <div className="composer-files">
          {files.map((file, index) => (
            <span key={`${file.name}-${file.lastModified}-${index}`} className="file-preview">
              {previews.get(file)
                ? <img src={previews.get(file)} alt="" />
                : <Icon name="image" size={15} />}
              <span className="file-preview-name">{file.name}</span>
              {uploaded.has(file) && <span className="file-ready">Ready</span>}
              <button type="button" aria-label={`Remove ${file.name}`} onClick={() => {
                const preview = previews.get(file)
                if (preview) URL.revokeObjectURL(preview)
                setPreviews((current) => {
                  const next = new Map(current)
                  next.delete(file)
                  return next
                })
                setFiles((current) => current.filter((_, fileIndex) => fileIndex !== index))
              }}><Icon name="close" size={14} /></button>
            </span>
          ))}
        </div>
      )}
      {error && <p className="inline-error" role="alert">{error}</p>}
      {progress && <p className="upload-progress" role="status"><span className="spinner spinner--small" />{progress}</p>}
      <div className="composer-actions">
        <label className="attach-button">
          <Icon name="image" size={18} /><span>Add image</span>
          <input
            type="file"
            accept="image/jpeg,image/png,image/webp"
            multiple
            onChange={(event) => {
              const picked = Array.from(event.target.files ?? [])
              if (files.length + picked.length > 4) {
                setError('A post can include up to 4 images. Remove an image before adding more.')
                event.target.value = ''
                return
              }
              setError(null)
              setFiles((current) => [...current, ...picked])
              setPreviews((current) => {
                const next = new Map(current)
                picked.forEach((file) => next.set(file, URL.createObjectURL(file)))
                return next
              })
              event.target.value = ''
            }}
          />
        </label>
        <button type="submit" className="button button--primary button--small" disabled={uploading || !canPublish}>
          {uploading ? 'Working…' : 'Post'} <Icon name="arrow-right" size={16} />
        </button>
      </div>
    </form>
  )
}

function SearchPage() {
  const [query, setQuery] = useState('')
  const [submitted, setSubmitted] = useState('')
  const [type, setType] = useState<'users' | 'posts' | 'comments'>('posts')
  const [result, setResult] = useState<SearchResultPage | null>(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => subscribePostChanges((change) => {
    setResult((current) => {
      if (!current) return current
      if (type !== 'posts') return current
      if (change.type === 'created') return current
      if (change.type === 'deleted') {
        return { ...current, data: current.data.filter((item) => item.id !== change.postId) as SearchResultPage['data'] }
      }
      return {
        ...current,
        data: (current.data as Post[]).map((item) => item.id === change.post.id ? change.post : item) as SearchResultPage['data'],
      }
    })
  }), [type])

  async function search(nextCursor?: string | null) {
    if (!query.trim()) {
      setError('Enter a search term to continue.')
      return
    }
    setLoading(true)
    setError(null)
    try {
      const page = await api.search(query.trim(), type, nextCursor)
      setSubmitted(query.trim())
      setResult((current) => nextCursor && current
        ? { ...page, data: mergeSearchData(current.data, page.data) }
        : page)
    } catch (reason) {
      setError(messageOf(reason, 'Search could not be completed.'))
    } finally {
      setLoading(false)
    }
  }

  function changeType(nextType: 'users' | 'posts' | 'comments') {
    setType(nextType)
    setResult(null)
    setError(null)
  }

  return (
    <main className="page-content">
      <PageHeader eyebrow="FIND YOUR THREAD" title="Search" />
      <form className="search-form" onSubmit={(event) => { event.preventDefault(); void search() }}>
        <Icon name="search" size={21} />
        <input value={query} onChange={(event) => setQuery(event.target.value)} placeholder="Search Spill…" aria-label="Search query" maxLength={200} />
        <button className="button button--primary button--small" type="submit" disabled={loading}>{loading ? 'Searching…' : 'Search'}</button>
      </form>
      <div className="search-tabs" role="tablist" aria-label="Search category">
        {(['posts', 'users', 'comments'] as const).map((category) => (
          <button key={category} type="button" role="tab" aria-selected={type === category} className={type === category ? 'search-tab is-active' : 'search-tab'} onClick={() => changeType(category)} disabled={loading}>
            {category[0].toUpperCase()}{category.slice(1)}
          </button>
        ))}
      </div>
      {error && <ErrorBlock message={error} onRetry={() => void search()} compact={!result} />}
      {loading && !result && <LoadingBlock label="Looking around…" />}
      {result && (
        <section className="search-results">
          <div className="results-caption"><span>RESULTS FOR</span><strong>“{submitted}”</strong></div>
          {!result.data.length ? <EmptyBlock title="No matches yet." copy="Try another phrase or search in a different category." /> : (
            <div className="post-list">
              {type === 'posts' && (result.data as Post[]).map((post) => (
                <PostCard
                  key={post.id}
                  post={post}
                  onChange={(next) => setResult((current) => current
                    ? { ...current, data: (current.data as Post[]).map((item) => item.id === next.id ? next : item) }
                    : current)}
                  onHidden={(postId) => setResult((current) => current && type === 'posts'
                    ? { ...current, data: (current.data as Post[]).filter((item) => item.id !== postId) as SearchResultPage['data'] }
                    : current)}
                />
              ))}
              {type === 'users' && (result.data as PublicUser[]).map((person) => <UserResult key={person.id} user={person} />)}
              {type === 'comments' && (result.data as Comment[]).map((comment) => <CommentResult key={comment.id} comment={comment} />)}
            </div>
          )}
          {result.pagination.hasMore && <button className="button button--quiet load-more" type="button" disabled={loading} onClick={() => void search(result.pagination.nextCursor)}>{loading ? 'Loading…' : 'More results'}</button>}
        </section>
      )}
    </main>
  )
}

function UserResult({ user }: { user: PublicUser }) {
  return (
    <Link className="user-result" to={`/u/${encodeURIComponent(user.username)}`}>
      <Avatar user={user} size="large" />
      <span className="user-result-copy"><strong>{user.displayName}</strong><small>@{user.username}</small></span>
      <span className="user-result-count">{user.followerCount} followers</span>
      <Icon name="arrow-right" size={17} />
    </Link>
  )
}

function UserListPanel({
  profile,
  mode,
  onBack,
}: {
  profile: PublicUser
  mode: 'followers' | 'following'
  onBack: () => void
}) {
  const [stream, setStream] = useState<StreamState<PublicUser>>(emptyStream())
  const requestId = useRef(0)
  const inFlight = useRef(false)
  const failedCursor = useRef<string | null>(null)
  const seenCursors = useRef(new Set<string>())

  const load = useCallback(async (cursor: string | null = null) => {
    if (inFlight.current) return
    const activeRequest = ++requestId.current
    inFlight.current = true
    setStream((current) => ({ ...current, loading: true, error: null }))
    try {
      const page = mode === 'followers'
        ? await api.getFollowers(profile.id, cursor)
        : await api.getFollowing(profile.id, cursor)
      if (requestId.current !== activeRequest) return
      failedCursor.current = null
      if (cursor !== null) seenCursors.current.add(cursor)
      const nextCursor = page.pagination.nextCursor
      const hasMore = Boolean(page.pagination.hasMore && nextCursor && !seenCursors.current.has(nextCursor))
      setStream((current) => ({
        items: cursor !== null ? mergeUnique(current.items, page.data) : page.data,
        cursor: hasMore ? nextCursor : null,
        hasMore,
        loading: false,
        error: null,
      }))
    } catch (reason) {
      if (requestId.current === activeRequest) {
        failedCursor.current = cursor
        setStream((current) => ({
          ...current,
          loading: false,
          error: messageOf(reason, `Could not load ${mode}.`),
        }))
      }
    } finally {
      if (requestId.current === activeRequest) inFlight.current = false
    }
  }, [mode, profile.id])

  useEffect(() => {
    requestId.current += 1
    inFlight.current = false
    failedCursor.current = null
    seenCursors.current.clear()
    setStream(emptyStream())
    void load()
    return () => {
      requestId.current += 1
      inFlight.current = false
    }
  }, [load])

  const retry = useCallback(() => void load(failedCursor.current), [load])
  const loadMore = useCallback(() => void load(stream.cursor), [load, stream.cursor])

  const title = mode === 'followers' ? 'Followers' : 'Following'

  return (
    <ProfileSecondaryPage
      title={title}
      description={mode === 'followers' ? 'People who follow this profile.' : 'Accounts this profile follows.'}
      onBack={onBack}
      className="profile-follow-page"
    >
      {stream.loading && !stream.items.length && <LoadingBlock label={`Loading ${title.toLowerCase()}…`} />}
      {stream.error && <ErrorBlock message={stream.error} onRetry={retry} compact={!!stream.items.length} />}
      {!stream.loading && !stream.error && !stream.items.length && (
        <EmptyBlock title={`No ${title.toLowerCase()} yet.`} copy="This list is currently empty." compact />
      )}
      {!!stream.items.length && (
        <div className="profile-account-list">
          {stream.items.map((user) => (
            <ProfileAccountRow key={user.id} user={user} trailing={<Icon name="arrow-right" size={16} />} />
          ))}
        </div>
      )}
      {stream.hasMore && !stream.error && (
        <button type="button" className="button button--quiet load-more" onClick={loadMore} disabled={stream.loading}>
          {stream.loading ? 'Loading…' : 'Load more'}
        </button>
      )}
    </ProfileSecondaryPage>
  )
}

function CommentResult({ comment }: { comment: Comment }) {
  return (
    <Link className="comment-result" to={`/p/${encodeURIComponent(comment.postId)}`}>
      <div className="comment-result-head"><Avatar user={comment.author} size="small" /><strong>{comment.author?.displayName ?? 'Spill member'}</strong><span>@{comment.author?.username ?? 'unknown'}</span></div>
      <p>{comment.body}</p>
      <small>Open the conversation <Icon name="arrow-right" size={14} /></small>
    </Link>
  )
}

function mergeSearchData(
  existing: SearchResultPage['data'],
  incoming: SearchResultPage['data'],
): SearchResultPage['data'] {
  const known = new Set(existing.map((item) => item.id))
  const additions = incoming.filter((item) => {
    if (known.has(item.id)) return false
    known.add(item.id)
    return true
  })
  return [...existing, ...additions] as SearchResultPage['data']
}

function ProfilePage() {
  const { username = '' } = useParams()
  const { user: currentUser, updateCurrentUser } = useAuth()
  const [profile, setProfile] = useState<PublicUser | null>(null)
  const [posts, setPosts] = useState<StreamState<Post>>(emptyStream())
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [followState, setFollowState] = useState<boolean | null>(null)
  const [followBusy, setFollowBusy] = useState(false)
  const [followChecking, setFollowChecking] = useState(false)
  const [followCheckFailed, setFollowCheckFailed] = useState(false)
  const [followError, setFollowError] = useState<string | null>(null)
  const followRequestInFlight = useRef(false)
  const followCheckInFlight = useRef(false)
  const profileRequestId = useRef(0)
  const postsRequestId = useRef(0)
  const postsInFlight = useRef<{ profileId: string; requestId: number } | null>(null)
  const failedPostCursor = useRef<string | null>(null)
  const seenPostCursors = useRef(new Set<string>())
  const currentUserId = currentUser?.id
  const [activeSection, setActiveSection] = useState<ProfileSection>('posts')
  const [profileRetryKey, setProfileRetryKey] = useState(0)

  const lookupFollowing = useCallback(async (targetUserId: string, viewerId: string) => {
    let cursor: string | null = null
    const seenCursors = new Set<string>()
    while (true) {
      const page = await api.getFollowers(targetUserId, cursor)
      if (page.data.some((candidate) => candidate.id === viewerId)) return true
      const nextCursor = page.pagination.nextCursor
      if (!page.pagination.hasMore || !nextCursor || seenCursors.has(nextCursor)) break
      seenCursors.add(nextCursor)
      cursor = nextCursor
    }
    return false
  }, [])

  useEffect(() => subscribePostChanges((change) => {
    setPosts((current) => {
      if (change.type === 'created') return current
      if (change.type === 'deleted') {
        return { ...current, items: current.items.filter((item) => item.id !== change.postId) }
      }
      return {
        ...current,
        items: current.items.map((item) => item.id === change.post.id ? change.post : item),
      }
    })
  }), [])

  const loadProfilePosts = useCallback(async (
    person: PublicUser,
    cursor: string | null = null,
    isCurrent: () => boolean = () => true,
  ) => {
    if (postsInFlight.current?.profileId === person.id) return
    const activeRequest = ++postsRequestId.current
    postsInFlight.current = { profileId: person.id, requestId: activeRequest }
    setPosts((current) => ({ ...current, loading: true, error: null }))
    try {
      const page = await api.getUserPosts(person.id, cursor)
      if (postsRequestId.current !== activeRequest || !isCurrent()) return
      failedPostCursor.current = null
      if (cursor !== null) seenPostCursors.current.add(cursor)
      const nextCursor = page.pagination.nextCursor
      const hasMore = Boolean(page.pagination.hasMore && nextCursor && !seenPostCursors.current.has(nextCursor))
      setPosts((current) => ({
        items: cursor !== null ? mergeUnique(current.items, page.data) : page.data,
        cursor: hasMore ? nextCursor : null,
        hasMore,
        loading: false,
        error: null,
      }))
    } catch (reason) {
      if (postsRequestId.current === activeRequest && isCurrent()) {
        failedPostCursor.current = cursor
        setPosts((current) => ({ ...current, loading: false, error: messageOf(reason, 'Could not load this profile’s posts.') }))
      }
    } finally {
      if (postsRequestId.current === activeRequest) {
        postsInFlight.current = null
        setPosts((current) => current.loading ? { ...current, loading: false } : current)
      }
    }
  }, [])

  useEffect(() => {
    let active = true
    const activeRequest = ++profileRequestId.current
    postsRequestId.current += 1
    postsInFlight.current = null
    failedPostCursor.current = null
    seenPostCursors.current.clear()
    setLoading(true)
    setError(null)
    setProfile(null)
    setPosts(emptyStream())
    setFollowState(null)
    setFollowCheckFailed(false)
    setFollowChecking(false)
    setFollowError(null)
    setActiveSection('posts')
    api.getProfile(username)
      .then((person) => {
        if (!active || profileRequestId.current !== activeRequest) return
        setProfile(person)
        if (currentUserId && person.id !== currentUserId) {
          setFollowChecking(true)
          void lookupFollowing(person.id, currentUserId)
            .then((following) => {
              if (active && profileRequestId.current === activeRequest) setFollowState(following)
            })
            .catch(() => {
              if (active && profileRequestId.current === activeRequest) {
                setFollowCheckFailed(true)
                setFollowError('Could not check this follow relationship.')
              }
            })
            .finally(() => {
              if (active && profileRequestId.current === activeRequest) setFollowChecking(false)
            })
        } else {
          setFollowState(null)
        }
        void loadProfilePosts(person, null, () => active && profileRequestId.current === activeRequest)
      })
      .catch((reason: unknown) => {
        if (active && profileRequestId.current === activeRequest) setError(messageOf(reason, 'Could not load this profile.'))
      })
      .finally(() => {
        if (active && profileRequestId.current === activeRequest) setLoading(false)
      })
    return () => {
      active = false
      if (profileRequestId.current === activeRequest) profileRequestId.current += 1
      postsRequestId.current += 1
      postsInFlight.current = null
    }
  }, [username, loadProfilePosts, currentUserId, lookupFollowing, profileRetryKey])

  async function retryFollowCheck() {
    if (!profile || !currentUser || followChecking || followCheckInFlight.current) return
    const activeRequest = profileRequestId.current
    followCheckInFlight.current = true
    setFollowChecking(true)
    setFollowCheckFailed(false)
    setFollowError(null)
    try {
      const following = await lookupFollowing(profile.id, currentUser.id)
      if (profileRequestId.current === activeRequest) setFollowState(following)
    } catch (reason) {
      if (profileRequestId.current === activeRequest) {
        setFollowCheckFailed(true)
        setFollowError(messageOf(reason, 'Could not check this follow relationship.'))
      }
    } finally {
      followCheckInFlight.current = false
      if (profileRequestId.current === activeRequest) setFollowChecking(false)
    }
  }

  async function toggleFollow() {
    if (!profile || followState === null || followRequestInFlight.current) return
    const targetProfileId = profile.id
    const actorId = currentUser?.id
    const activeRequest = profileRequestId.current
    const previousState = followState
    followRequestInFlight.current = true
    setFollowBusy(true)
    setFollowError(null)
    try {
      const requestedState = !previousState
      const result = await api.follow(targetProfileId, requestedState)
      const countDelta = result.following === previousState ? 0 : result.following ? 1 : -1
      if (countDelta !== 0) {
        updateCurrentUser((current) => current && current.id === actorId
          ? { ...current, followingCount: Math.max(0, current.followingCount + countDelta) }
          : current)
      }
      if (profileRequestId.current === activeRequest) {
        setFollowState(result.following)
        setProfile((current) => current?.id === targetProfileId
          ? { ...current, followerCount: Math.max(0, current.followerCount + countDelta) }
          : current)
        if (result.following !== requestedState) setFollowError('The follow state did not change as requested.')
      }
    } catch (reason) {
      if (profileRequestId.current === activeRequest) {
        setFollowState(previousState)
        setFollowError(messageOf(reason, 'Could not update follow status.'))
      }
    } finally {
      followRequestInFlight.current = false
      setFollowBusy(false)
    }
  }

  const profileMatchesRoute = profile?.username.toLowerCase() === username.toLowerCase()
  if (loading || (!profileMatchesRoute && !error)) return <main className="page-content"><LoadingBlock label="Opening profile…" /></main>
  if (error || !profileMatchesRoute || !profile) {
    return (
      <main className="page-content">
        <PageHeader title="Profile" />
        <ErrorBlock message={error ?? 'Profile unavailable.'} onRetry={() => setProfileRetryKey((current) => current + 1)} />
      </main>
    )
  }

  return (
    <ProfileLayout
      profile={profile}
      activeSection={activeSection}
      onSectionChange={setActiveSection}
      action={
        <button
          className={`button ${followState ? 'button--quiet' : 'button--primary'}`}
          type="button"
        aria-label={followState ? 'Unfollow profile' : undefined}
          onClick={() => followState === null ? void retryFollowCheck() : void toggleFollow()}
          disabled={followBusy || followChecking}
        >
          {followBusy ? 'Updating…' : followState === null ? followChecking ? 'Checking…' : 'Retry status' : followState ? 'Following' : 'Follow'}
          {followState === false && <Icon name="plus" size={16} />}
        </button>
      }
    >
      {followState === null && !followCheckFailed && <small className="api-limitation">Checking your follow status…</small>}
      {followError && <p className="inline-error" role="alert">{followError}</p>}
      {activeSection === 'posts' && (
        <section className="profile-post-stream" aria-labelledby="profile-posts-heading">
          <h2 id="profile-posts-heading" className="profile-section-heading">Posts</h2>
          <StreamContent
            stream={posts}
            onRetry={() => void loadProfilePosts(profile, failedPostCursor.current)}
            onMore={() => void loadProfilePosts(profile, posts.cursor)}
            emptyTitle="No posts yet."
            emptyCopy="When they share something, it will show up here."
            onPostChange={(post) => setPosts((current) => ({ ...current, items: current.items.map((item) => item.id === post.id ? post : item) }))}
            onPostHidden={(postId) => setPosts((current) => ({
              ...current,
              items: current.items.filter((item) => item.id !== postId),
            }))}
          />
        </section>
      )}
      {activeSection === 'followers' && <UserListPanel key={`${profile.id}-followers`} profile={profile} mode="followers" onBack={() => setActiveSection('posts')} />}
      {activeSection === 'following' && <UserListPanel key={`${profile.id}-following`} profile={profile} mode="following" onBack={() => setActiveSection('posts')} />}
    </ProfileLayout>
  )
}

function PostDetailPage() {
  const { postId = '' } = useParams()
  const navigate = useNavigate()
  const { user } = useAuth()
  const [post, setPost] = useState<Post | null>(null)
  const [postLoading, setPostLoading] = useState(true)
  const [postError, setPostError] = useState<string | null>(null)
  const [comments, setComments] = useState<StreamState<Comment>>(emptyStream())
  const [commentBody, setCommentBody] = useState('')
  const [commentBusy, setCommentBusy] = useState(false)
  const [commentError, setCommentError] = useState<string | null>(null)
  const postRef = useRef(post)
  const routeGeneration = useRef(0)
  const postRequestId = useRef(0)
  const commentsRequestId = useRef(0)
  const commentsInFlight = useRef(false)
  const failedCommentCursor = useRef<string | null>(null)
  const seenCommentCursors = useRef(new Set<string>())

  useEffect(() => { postRef.current = post }, [post])

  useEffect(() => subscribePostChanges((change) => {
    if (change.type === 'deleted' && change.postId === postId) {
      navigate('/', { replace: true })
    } else if (change.type === 'updated' && change.post.id === postId) {
      setPost(change.post)
    }
  }), [navigate, postId])

  const loadPost = useCallback(async (isCurrent: () => boolean = () => true) => {
    const activeRequest = ++postRequestId.current
    setPostLoading(true)
    setPostError(null)
    try {
      const result = await api.getPost(postId)
      if (postRequestId.current === activeRequest && isCurrent()) setPost(result)
    } catch (reason) {
      if (postRequestId.current === activeRequest && isCurrent()) {
        setPostError(messageOf(reason, 'Could not load this post.'))
      }
    } finally {
      if (postRequestId.current === activeRequest && isCurrent()) setPostLoading(false)
    }
  }, [postId])

  const loadComments = useCallback(async (
    cursor: string | null = null,
    isCurrent: () => boolean = () => true,
  ) => {
    if (commentsInFlight.current) return
    const activeRequest = ++commentsRequestId.current
    commentsInFlight.current = true
    setComments((current) => ({ ...current, loading: true, error: null }))
    try {
      const page = await api.getComments(postId, cursor)
      if (commentsRequestId.current !== activeRequest || !isCurrent()) return
      failedCommentCursor.current = null
      if (cursor !== null) seenCommentCursors.current.add(cursor)
      const nextCursor = page.pagination.nextCursor
      const hasMore = Boolean(page.pagination.hasMore && nextCursor && !seenCommentCursors.current.has(nextCursor))
      setComments((current) => ({
        items: cursor !== null ? mergeUnique(current.items, page.data) : page.data,
        cursor: hasMore ? nextCursor : null,
        hasMore,
        loading: false,
        error: null,
      }))
    } catch (reason) {
      if (commentsRequestId.current === activeRequest && isCurrent()) {
        failedCommentCursor.current = cursor
        setComments((current) => ({ ...current, loading: false, error: messageOf(reason, 'Could not load comments.') }))
      }
    } finally {
      if (commentsRequestId.current === activeRequest) commentsInFlight.current = false
    }
  }, [postId])

  useEffect(() => {
    let active = true
    const activeRoute = ++routeGeneration.current
    postRequestId.current += 1
    commentsRequestId.current += 1
    commentsInFlight.current = false
    failedCommentCursor.current = null
    seenCommentCursors.current.clear()
    setPost(null)
    setComments(emptyStream())
    setCommentBody('')
    setCommentError(null)
    setCommentBusy(false)
    void loadPost(() => active)
    void loadComments(null, () => active)
    return () => {
      active = false
      if (routeGeneration.current === activeRoute) routeGeneration.current += 1
      postRequestId.current += 1
      commentsRequestId.current += 1
      commentsInFlight.current = false
    }
  }, [postId, loadComments, loadPost])

  async function addComment(event: FormEvent) {
    event.preventDefault()
    if (commentBusy) return
    if (!commentBody.trim()) {
      setCommentError('Write a comment before sending.')
      return
    }
    setCommentBusy(true)
    setCommentError(null)
    const activeRoute = routeGeneration.current
    try {
      const created = await api.createComment(postId, commentBody.trim())
      if (routeGeneration.current !== activeRoute) return
      setComments((current) => ({ ...current, items: mergeUnique([created], current.items) }))
      const currentPost = postRef.current
      const updatedPost = currentPost ? { ...currentPost, commentCount: currentPost.commentCount + 1 } : null
      if (updatedPost) {
        postRef.current = updatedPost
        setPost(updatedPost)
        publishPostChange({ type: 'updated', post: updatedPost })
      }
      setCommentBody('')
    } catch (reason) {
      if (routeGeneration.current === activeRoute) setCommentError(messageOf(reason, 'Could not add your comment.'))
    } finally {
      if (routeGeneration.current === activeRoute) setCommentBusy(false)
    }
  }

  async function removeComment(commentId: string): Promise<boolean> {
    const activeRoute = routeGeneration.current
    try {
      await api.deleteComment(commentId)
      if (routeGeneration.current !== activeRoute) return true
      setComments((current) => ({ ...current, items: current.items.filter((item) => item.id !== commentId) }))
      const currentPost = postRef.current
      const updatedPost = currentPost ? { ...currentPost, commentCount: Math.max(0, currentPost.commentCount - 1) } : null
      if (updatedPost) {
        postRef.current = updatedPost
        setPost(updatedPost)
        publishPostChange({ type: 'updated', post: updatedPost })
      }
      return true
    } catch (reason) {
      if (routeGeneration.current === activeRoute) setCommentError(messageOf(reason, 'Could not delete the comment.'))
      return false
    }
  }

  const currentPost = post?.id === postId ? post : null

  return (
    <main className="page-content">
      <PageHeader eyebrow="THE CONVERSATION" title="Post details" trailing={<Link to="/" className="back-link"><Icon name="arrow-left" size={16} /> Back home</Link>} />
      {(postLoading || (!currentPost && !postError)) && <LoadingBlock label="Opening the conversation…" />}
      {!postLoading && postError && <ErrorBlock message={postError} onRetry={() => void loadPost()} />}
      {currentPost && <PostCard post={currentPost} onChange={(next) => {
        postRef.current = next
        setPost(next)
      }} onHidden={() => navigate('/')} />}

      {currentPost && (
        <section className="comments-section">
          <div className="section-heading"><div><span className="eyebrow">ADD YOUR VOICE</span><h2>Comments <span className="count-badge">{currentPost.commentCount}</span></h2></div></div>
          <form className="comment-composer" onSubmit={(event) => void addComment(event)}>
            <Avatar user={user} size="small" />
            <input
              value={commentBody}
              onChange={(event) => setCommentBody(event.target.value.slice(0, 1000))}
              maxLength={1000}
              placeholder="Leave a thoughtful comment…"
              aria-label="Comment text"
            />
            <button className="send-button" type="submit" disabled={commentBusy || !commentBody.trim()} aria-label="Send comment"><Icon name="send" size={18} /></button>
          </form>
          {commentError && <p className="inline-error" role="alert">{commentError}</p>}
          {comments.loading && !comments.items.length && <LoadingBlock label="Loading comments…" />}
          {comments.error && <ErrorBlock message={comments.error} onRetry={() => void loadComments(failedCommentCursor.current)} compact={!comments.items.length} />}
          {!comments.loading && !comments.error && !comments.items.length && <EmptyBlock title="Start the conversation." copy="No comments here yet. Leave the first one." compact />}
          <div className="comment-list">
            {comments.items.map((comment) => (
              <CommentCard key={comment.id} comment={comment} canDelete={comment.authorId === user?.id || user?.role === 'admin'} onDelete={() => removeComment(comment.id)} />
            ))}
          </div>
          {comments.hasMore && !comments.error && <button className="button button--quiet load-more" type="button" disabled={comments.loading} onClick={() => void loadComments(comments.cursor)}>{comments.loading ? 'Loading…' : 'More comments'}</button>}
        </section>
      )}
    </main>
  )
}

function CommentCard({ comment, canDelete, onDelete }: { comment: Comment; canDelete: boolean; onDelete: () => Promise<boolean> }) {
  const [deleteOpen, setDeleteOpen] = useState(false)
  const [busy, setBusy] = useState(false)

  async function confirmDelete() {
    if (busy) return
    setBusy(true)
    if (await onDelete()) setDeleteOpen(false)
    setBusy(false)
  }

  return (
    <>
      <article className="comment-card">
        <Avatar user={comment.author} size="small" />
        <div className="comment-content">
          <div className="comment-author"><strong>{comment.author?.displayName ?? 'Spill member'}</strong><span>@{comment.author?.username ?? 'unknown'}</span><time>{new Date(comment.createdAt).toLocaleDateString()}</time></div>
          <p>{comment.body}</p>
        </div>
        {canDelete && <button className="text-button comment-delete" type="button" onClick={() => setDeleteOpen(true)}>Delete</button>}
      </article>
      {deleteOpen && (
        <div className="modal-backdrop" role="presentation" onMouseDown={(event) => {
          if (event.target === event.currentTarget && !busy) setDeleteOpen(false)
        }}>
          <section className="dialog-card" role="alertdialog" aria-modal="true" aria-labelledby={`delete-comment-title-${comment.id}`}>
            <div className="dialog-head">
              <h2 id={`delete-comment-title-${comment.id}`}>Delete this comment?</h2>
              <button type="button" className="icon-button" aria-label="Close delete dialog" onClick={() => setDeleteOpen(false)} disabled={busy}><Icon name="close" /></button>
            </div>
            <p className="muted-copy">This comment will be removed and cannot be restored.</p>
            <div className="dialog-actions">
              <button type="button" className="button button--quiet" onClick={() => setDeleteOpen(false)} disabled={busy}>Cancel</button>
              <button type="button" className="button button--danger" onClick={() => void confirmDelete()} disabled={busy}>
                {busy ? 'Deleting…' : 'Delete comment'}
              </button>
            </div>
          </section>
        </div>
      )}
    </>
  )
}

function LoadingBlock({ label }: { label: string }) {
  return <div className="state-card state-card--loading"><span className="spinner" /><span>{label}</span></div>
}

function EmptyBlock({ title, copy, compact = false }: { title: string; copy: string; compact?: boolean }) {
  return (
    <div className={`state-card state-card--empty ${compact ? 'state-card--compact' : ''}`}>
      <span className="empty-mark"><SpillSymbol size={18} /></span>
      <strong>{title}</strong><p>{copy}</p>
    </div>
  )
}

function ErrorBlock({ message, onRetry, compact = false }: { message: string; onRetry: () => void; compact?: boolean }) {
  return (
    <div className={`state-card state-card--error ${compact ? 'state-card--compact' : ''}`} role="alert">
      <strong>That didn’t load.</strong><p>{message}</p>
      <button type="button" className="text-button" onClick={onRetry}>Try again</button>
    </div>
  )
}

function NotFoundPage() {
  return <main className="page-content"><PageHeader eyebrow="404 / LOST IN THOUGHT" title="That page spilled." /><EmptyBlock title="We couldn't find that page." copy="It may have moved, or the link may be incomplete." /><Link className="button button--primary" to="/">Back to home</Link></main>
}

export default function App() {
  return (
    <ThemeProvider>
      <BrowserRouter>
        <AuthProvider>
          <AppFrame />
        </AuthProvider>
      </BrowserRouter>
    </ThemeProvider>
  )
}
