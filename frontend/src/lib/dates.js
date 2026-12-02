// Calendar dates in the user's local timezone.
//
// Never use `new Date().toISOString().slice(0, 10)` for "today": toISOString is
// UTC, so in Bangladesh (UTC+6) it returns yesterday between 00:00 and 05:59.

const pad = n => String(n).padStart(2, '0')

// "YYYY-MM-DD" for the local calendar day of `d` (default: now).
export function todayISO(d = new Date()) {
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
}

// "YYYY-MM" for the local calendar month of `d` (default: now).
export function thisMonthISO(d = new Date()) {
  return todayISO(d).slice(0, 7)
}
