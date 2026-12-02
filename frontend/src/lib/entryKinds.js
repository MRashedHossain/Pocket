// Income and expenses are the same thing with different words: a dated
// amount in a category. Everything that differs between them lives here, so
// EntryListPage and EntryModal stay one component each.
export const METHODS = ['Cash', 'bKash', 'Card', 'Bank transfer']

export const ENTRY_KINDS = {
  expense: {
    kind: 'expense',
    path: '/expenses',
    catsPath: '/expense-categories',
    idPrefix: 'exp',
    heading: 'Expenses',
    noun: ['expense', 'expenses'],
    countNoun: ['expense', 'expenses'],
    deleteNoun: 'expense',
    catLabel: 'Category',
    filterLabel: 'Filter by category',
    allCats: 'All categories',
    addLabel: '+ Add expense',
    totalLabel: 'Total Spent',
    emptyIn: cat => `in ${cat} `,
    emptyAll: 'No expenses',
    pickCat: 'Pick a category',
    notePlaceholder: 'What was it for?',
    titleNew: 'Log an expense',
    titleEdit: 'Edit expense',
    updated: 'Expense updated',
    deleted: 'Expense deleted',
    hasMethod: true,
    // The last category and method used, so a repeat entry takes one field.
    rememberKey: 'pocket:lastExpense',
    colorFallback: 0,
    amountClass: '',
    minWidth: 580,
    loadWhat: 'your expenses',
  },
  income: {
    kind: 'income',
    path: '/income',
    catsPath: '/income/categories',
    idPrefix: 'inc',
    heading: 'Income',
    noun: ['income entry', 'income entries'],
    countNoun: ['payment', 'payments'],
    deleteNoun: 'income entry',
    catLabel: 'Source',
    filterLabel: 'Filter by source',
    allCats: 'All sources',
    addLabel: '+ Add income',
    totalLabel: 'Total Earned',
    emptyIn: cat => `from ${cat} `,
    emptyAll: 'No income',
    pickCat: 'Pick a source',
    notePlaceholder: 'What was this?',
    titleNew: 'Log income',
    titleEdit: 'Edit income',
    updated: 'Income updated',
    deleted: 'Income deleted',
    hasMethod: false,
    rememberKey: null,
    colorFallback: 2,
    amountClass: 'amount-in',
    minWidth: 480,
    loadWhat: 'your income',
  },
}

export const plural = (n, [one, many]) => `${n} ${n === 1 ? one : many}`

// The fields the API takes for a new entry of this kind.
export function entryPayload(cfg, e) {
  const p = { date: e.date, category: e.category, amount: Number(e.amount), note: e.note || '' }
  if (cfg.hasMethod) p.method = e.method || ''
  return p
}
