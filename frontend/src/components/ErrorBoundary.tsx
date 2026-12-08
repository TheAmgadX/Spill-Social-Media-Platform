import { Component, type ErrorInfo, type ReactNode } from 'react'

export class ErrorBoundary extends Component<
  { children: ReactNode },
  { failed: boolean }
> {
  state = { failed: false }

  static getDerivedStateFromError() {
    return { failed: true }
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    console.error('Spill frontend error', error, info.componentStack)
  }

  render() {
    if (this.state.failed) {
      return (
        <main className="boot-screen error-boundary">
          <div>
            <strong>Spill hit a snag.</strong>
            <p>The page could not render. Reload to try again.</p>
            <button
              type="button"
              className="button button--primary"
              onClick={() => window.location.reload()}
            >
              Reload Spill
            </button>
          </div>
        </main>
      )
    }
    return this.props.children
  }
}
