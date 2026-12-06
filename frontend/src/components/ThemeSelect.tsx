import type { ThemePreference } from '../services/theme-context'
import { useTheme } from '../services/useTheme'

export function ThemeSelect() {
  const { preference, setPreference, storageError } = useTheme()

  return (
    <div className="theme-picker">
      <label className="sr-only" htmlFor="theme-preference">Appearance</label>
      <select
        id="theme-preference"
        aria-label="Appearance"
        value={preference}
        onChange={(event) => {
          const value = event.currentTarget.value
          if (value === 'system' || value === 'light' || value === 'dark') {
            setPreference(value satisfies ThemePreference)
          }
        }}
      >
        <option value="system">System</option>
        <option value="light">Light</option>
        <option value="dark">Dark</option>
      </select>
      {storageError && <small className="theme-storage-error" role="status">{storageError}</small>}
    </div>
  )
}
