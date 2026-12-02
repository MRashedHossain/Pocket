// Shown in place of a page's data when loading failed, so an outage doesn't
// look like "no data".
export default function LoadError({ onRetry, what = 'this page' }) {
  return (
    <div className="card load-error" role="alert">
      <div>
        <strong>Couldn’t load {what}.</strong>
        <div style={{ fontSize: 14, color: '#6f6880', marginTop: 2 }}>Check your connection and try again.</div>
      </div>
      <button type="button" className="btn-ghost" onClick={onRetry}>Retry</button>
    </div>
  )
}
