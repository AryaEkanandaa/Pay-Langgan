import { Component, type ErrorInfo, type ReactNode } from 'react'
import { useLocation } from 'react-router-dom'
import { buttonClass } from '../ui/buttonStyles'

interface Props {
  children: ReactNode
  /** Changing this value clears the error, for example the current path. */
  resetKey?: string
}

interface State {
  error: Error | null
  resetKey?: string
}

function isChunkLoadError(error: Error) {
  return /dynamically imported module|Importing a module script failed|error loading dynamically imported module/i.test(error.message)
}

/**
 * Shows a message instead of a blank page when a page crashes while
 * rendering. Navigating to another page clears the error.
 */
class ErrorBoundary extends Component<Props, State> {
  state: State = { error: null, resetKey: this.props.resetKey }

  static getDerivedStateFromError(error: Error): Partial<State> {
    return { error }
  }

  static getDerivedStateFromProps(props: Props, state: State): Partial<State> | null {
    if (props.resetKey !== state.resetKey) return { error: null, resetKey: props.resetKey }
    return null
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    console.error('Halaman gagal ditampilkan', error, info.componentStack)
  }

  render() {
    const { error } = this.state
    if (!error) return this.props.children
    const outdated = isChunkLoadError(error)
    return (
      <div role="alert" className="flex min-h-[50vh] flex-col items-center justify-center gap-3 p-6 text-center">
        <h1 className="text-lg font-semibold">
          {outdated ? 'Versi aplikasi telah diperbarui' : 'Terjadi kesalahan saat menampilkan halaman'}
        </h1>
        <p className="max-w-md text-sm opacity-70">
          {outdated
            ? 'Muat ulang halaman untuk memakai versi terbaru.'
            : 'Coba muat ulang halaman. Jika masalah berlanjut, hubungi admin.'}
        </p>
        <button
          type="button"
          onClick={() => window.location.reload()}
          className={buttonClass()}
        >
          Muat ulang
        </button>
      </div>
    )
  }
}

/** Error boundary that clears the error when the user navigates elsewhere. */
export default function RoutedErrorBoundary({ children }: { children: ReactNode }) {
  const { pathname } = useLocation()
  return <ErrorBoundary resetKey={pathname}>{children}</ErrorBoundary>
}
