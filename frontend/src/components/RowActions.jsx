// RowActions is the Edit / Delete pair on every list row and card. `name`
// finishes the accessible labels ("Edit Food budget", "Delete Food budget").
// Extra buttons (e.g. "Pay") go in `children`, before Edit.
//
// variant:
//   row     table rows; on a phone the Edit button covers the row and Delete
//           moves into the edit form (see .entry-row in index.css)
//   card    the top-right corner of an entity card
//   inline  small bordered buttons inside a nested table
const WRAPPERS = {
  row: ['span', 'row-actions'],
  card: ['div', 'entity-card-actions'],
  inline: ['span', 'contrib-actions'],
}

export default function RowActions({ name, onEdit, onDelete, variant = 'row', children }) {
  const [Tag, className] = WRAPPERS[variant] || WRAPPERS.row
  return (
    <Tag className={className}>
      {children}
      {onEdit && <button type="button" className="act-edit" aria-label={`Edit ${name}`} onClick={onEdit}>Edit</button>}
      {onDelete && <button type="button" className="act-del" aria-label={`Delete ${name}`} onClick={onDelete}>Delete</button>}
    </Tag>
  )
}

// RowAction is an extra button for RowActions' children, styled like Edit.
export function RowAction({ label, onClick, children }) {
  return <button type="button" className="act-edit" aria-label={label} onClick={onClick}>{children}</button>
}
