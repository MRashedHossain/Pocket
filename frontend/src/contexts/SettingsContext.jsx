import { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react'
import api from '../api/client'
import { fmtMoney } from '../lib/format'

export const DEFAULT_SETTINGS = {
  currencySymbol: '৳', density: 'Comfortable', showTrend: true, autoOpenAddExpense: true,
  notifyBudget: true, notifyIou: true, pushSystem: false,
}

const SettingsContext = createContext({
  settings: DEFAULT_SETTINGS, loaded: true, save: async () => {}, money: n => fmtMoney(n),
})

// Loads the user's settings once for the signed-in app and applies the ones
// that change the whole UI (density). If loading fails the defaults are used,
// so a settings hiccup never blocks the app.
export function SettingsProvider({ children }) {
  const [settings, setSettings] = useState(DEFAULT_SETTINGS)
  const [loaded, setLoaded] = useState(false)

  useEffect(() => {
    let alive = true
    api.get('/settings')
      .then(r => { if (alive) setSettings(s => ({ ...s, ...r.data })) })
      .catch(() => {})
      .finally(() => { if (alive) setLoaded(true) })
    return () => { alive = false }
  }, [])

  useEffect(() => {
    document.body.classList.toggle('density-compact', settings.density === 'Compact')
    return () => document.body.classList.remove('density-compact')
  }, [settings.density])

  // save PATCHes the given fields and adopts the server's answer.
  const save = useCallback(async patch => {
    const r = await api.patch('/settings', patch)
    setSettings(s => ({ ...s, ...r.data }))
    return r.data
  }, [])

  const value = useMemo(() => ({
    settings, loaded, save,
    money: n => fmtMoney(n, settings.currencySymbol),
  }), [settings, loaded, save])

  return <SettingsContext.Provider value={value}>{children}</SettingsContext.Provider>
}

export const useSettings = () => useContext(SettingsContext)
