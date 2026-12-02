// The path the browser first opened, captured when the app boots (this module is
// imported eagerly from App.jsx, before any client-side navigation happens).
const landingPath = typeof window !== 'undefined' ? window.location.pathname : '/'
const HOME_PATHS = ['/', '/dashboard']

let addExpensePending = HOME_PATHS.includes(landingPath)

// consumeAddExpensePopup reports, once per page load, whether the app was opened
// (or reloaded) on the homepage and should greet the user with the Add expense
// popup. Later in-app visits to Home return false so the popup doesn't nag.
export function consumeAddExpensePopup() {
  const pending = addExpensePending
  addExpensePending = false
  return pending
}

// requestAddExpensePopup arms the popup for the next Dashboard mount. Used
// right after sign-up, so a new account starts on "Log an expense".
export function requestAddExpensePopup() {
  addExpensePending = true
}

// Test-only: reset the flag as if the app had just been loaded at `path`.
export function resetLanding(path) {
  addExpensePending = HOME_PATHS.includes(path)
}
