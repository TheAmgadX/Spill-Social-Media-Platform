import { useCallback, useEffect, useLayoutEffect, useMemo, useState, type ReactNode } from 'react'
import { ThemeContext, type ResolvedTheme, type ThemePreference } from './theme-context'

const STORAGE_KEY = 'spill-theme'
const THEME_COLORS: Record<ResolvedTheme, string> = {
  light: '#F5F2EB',
  dark: '#191A17',
}

function isThemePreference(value: string | null): value is ThemePreference {
  return value === 'system' || value === 'light' || value === 'dark'
}

function readInitialPreference(): { preference: ThemePreference; storageError: string | null } {
  try {
    const stored = window.localStorage.getItem(STORAGE_KEY)
    return {
      preference: isThemePreference(stored) ? stored : 'system',
      storageError: null,
    }
  } catch {
    return {
      preference: 'system',
      storageError: 'Theme preference storage is unavailable; using System for this visit.',
    }
  }
}

function getSystemTheme(): ResolvedTheme {
  return typeof window.matchMedia === 'function'
    && window.matchMedia('(prefers-color-scheme: dark)').matches
    ? 'dark'
    : 'light'
}

export function ThemeProvider({ children }: { children: ReactNode }) {
  const [initial] = useState(readInitialPreference)
  const [preference, setPreferenceState] = useState(initial.preference)
  const [storageError, setStorageError] = useState<string | null>(initial.storageError)
  const [systemTheme, setSystemTheme] = useState<ResolvedTheme>(getSystemTheme)
  const resolvedTheme = preference === 'system' ? systemTheme : preference

  const setPreference = useCallback((nextPreference: ThemePreference) => {
    setPreferenceState(nextPreference)
    try {
      window.localStorage.setItem(STORAGE_KEY, nextPreference)
      setStorageError(null)
    } catch {
      setStorageError('Theme changed for this visit, but the preference could not be saved.')
    }
  }, [])

  useEffect(() => {
    if (typeof window.matchMedia !== 'function') return

    const mediaQuery = window.matchMedia('(prefers-color-scheme: dark)')
    const updateSystemTheme = (event: MediaQueryListEvent) => {
      setSystemTheme(event.matches ? 'dark' : 'light')
    }
    mediaQuery.addEventListener('change', updateSystemTheme)
    return () => mediaQuery.removeEventListener('change', updateSystemTheme)
  }, [])

  useLayoutEffect(() => {
    const root = document.documentElement
    root.dataset.theme = resolvedTheme
    root.dataset.themePreference = preference
    root.style.colorScheme = resolvedTheme

    const themeColor = document.querySelector<HTMLMetaElement>('meta[name="theme-color"]')
    if (themeColor) themeColor.content = THEME_COLORS[resolvedTheme]
  }, [preference, resolvedTheme])

  const value = useMemo(
    () => ({ preference, resolvedTheme, storageError, setPreference }),
    [preference, resolvedTheme, storageError, setPreference],
  )

  return <ThemeContext.Provider value={value}>{children}</ThemeContext.Provider>
}
