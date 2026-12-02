// Colour palette for categories, budgets and projects. One list so the same
// category keeps the same swatch on every page.
export const COLORS = ['#ff6a4d', '#7b5cf0', '#0fb3a3', '#f9a825', '#2f9bff', '#ff5fa2', '#7fc244']

// Over-limit budgets and other warnings.
export const DANGER = '#ff6a4d'

// colorAt(i) cycles through COLORS; `start` shifts the first colour (projects
// start on violet so the first pot doesn't look like a warning).
export const colorAt = (i, start = 0) => COLORS[((i + start) % COLORS.length + COLORS.length) % COLORS.length]

// The colour for a category name, by its position in the category list, or
// the `fallback` index when it isn't in the list.
export function categoryColor(cats, name, fallback = 0) {
  const i = cats.findIndex(c => c.name === name)
  return colorAt(i < 0 ? fallback : i)
}
