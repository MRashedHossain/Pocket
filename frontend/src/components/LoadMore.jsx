// "Load more" under a cursor-paginated list.
export default function LoadMore({ onClick, busy, what = 'items' }) {
  return (
    <div className="load-more">
      <button type="button" className="btn-ghost" onClick={onClick} disabled={busy} aria-busy={busy}>
        {busy ? 'Loading…' : `Load more ${what}`}
      </button>
    </div>
  )
}
