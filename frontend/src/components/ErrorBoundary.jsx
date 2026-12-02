import { Component } from 'react'

// ErrorBoundary catches a render error in one page (or a page chunk that
// failed to download after a deploy) and shows a small recovery screen
// instead of a blank app. The sidebar and bottom nav stay usable: Layout keys
// the boundary by path, so moving to another page clears the error.
export default class ErrorBoundary extends Component {
  state = { error: null }

  static getDerivedStateFromError(error) {
    return { error }
  }

  componentDidCatch(error, info) {
    console.error('Page crashed:', error, info?.componentStack)
  }

  render() {
    if (!this.state.error) return this.props.children
    return (
      <div className="card crash-screen" role="alert">
        <h1 className="card-h">Something went wrong</h1>
        <p className="muted">This page hit an error. Your data is safe; reloading usually fixes it.</p>
        <button type="button" className="btn-violet" onClick={() => window.location.reload()}>Reload</button>
      </div>
    )
  }
}
