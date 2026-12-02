import { lazy, Suspense } from 'react'
import { Routes, Route, Navigate } from 'react-router-dom'
import { useAuth } from './contexts/AuthContext'
import Layout from './components/Layout'
import Login from './pages/Login'
import Register from './pages/Register'
import './landing' // capture the landing path before any navigation

// Lazy-loaded: these pull in the authenticated app and are only needed once a
// user is signed in, so the public login/register screen doesn't pay for them.
const Dashboard = lazy(() => import('./pages/Dashboard'))
// Expenses and Income are one page component with a different `kind`.
const EntryListPage = lazy(() => import('./pages/EntryListPage'))
const Budgets = lazy(() => import('./pages/Budgets'))
const Accounts = lazy(() => import('./pages/Accounts'))
const Debts = lazy(() => import('./pages/Debts'))
const Projects = lazy(() => import('./pages/Projects'))
const Settings = lazy(() => import('./pages/Settings'))
const AdminUsers = lazy(() => import('./pages/admin/AdminUsers'))
const AdminAudit = lazy(() => import('./pages/admin/AdminAudit'))
const AdminAnnouncements = lazy(() => import('./pages/admin/AdminAnnouncements'))
// Public: opened from an admin-made reset link while signed out.
const ResetPassword = lazy(() => import('./pages/ResetPassword'))

function PrivateRoute({ children }) {
  const { user, loading } = useAuth()
  if (loading) return <div className="flex items-center justify-center h-screen text-gray-500">Loading…</div>
  return user ? children : <Navigate to="/login" replace />
}

// Hides the admin page from everyone else. The server is the real guard: its
// admin API answers 404 to non-admins.
function AdminRoute({ children }) {
  const { user } = useAuth()
  return user?.role === 'admin' ? children : <Navigate to="/dashboard" replace />
}

export default function App() {
  return (
    <Suspense fallback={<div className="flex items-center justify-center h-screen text-gray-500">Loading…</div>}>
      <Routes>
        <Route path="/login" element={<Login />} />
        <Route path="/register" element={<Register />} />
        <Route path="/reset-password/:token" element={<ResetPassword />} />
        <Route path="/" element={<PrivateRoute><Layout /></PrivateRoute>}>
          <Route index element={<Navigate to="/dashboard" replace />} />
          <Route path="dashboard" element={<Dashboard />} />
          <Route path="expenses" element={<EntryListPage key="expense" kind="expense" />} />
          <Route path="income" element={<EntryListPage key="income" kind="income" />} />
          <Route path="budgets" element={<Budgets />} />
          <Route path="accounts" element={<Accounts />} />
          <Route path="debts" element={<Debts />} />
          <Route path="projects" element={<Projects />} />
          <Route path="settings" element={<Settings />} />
          <Route path="admin" element={<AdminRoute><AdminUsers /></AdminRoute>} />
          <Route path="admin/audit" element={<AdminRoute><AdminAudit /></AdminRoute>} />
          <Route path="admin/announcements" element={<AdminRoute><AdminAnnouncements /></AdminRoute>} />
        </Route>
      </Routes>
    </Suspense>
  )
}
