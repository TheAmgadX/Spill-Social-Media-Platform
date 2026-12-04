import { createContext } from 'react'

export type ThemePreference = 'system' | 'light' | 'dark'
export type ResolvedTheme = Exclude<ThemePreference, 'system'>

export interface ThemeContextValue {
  preference: ThemePreference
  resolvedTheme: ResolvedTheme
  storageError: string | null
  setPreference: (preference: ThemePreference) => void
}

export const ThemeContext = createContext<ThemeContextValue | null>(null)
