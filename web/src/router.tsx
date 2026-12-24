import { Link, Navigate, Outlet, Route, Routes } from 'react-router'
import { FormPage } from './components/form'
import { AdminPage } from './features/admin/AdminPage'
import { AccountPage } from './features/auth/AccountPage'
import { ForgotPasswordPage } from './features/auth/ForgotPasswordPage'
import { LoginPage } from './features/auth/LoginPage'
import { RegisterPage } from './features/auth/RegisterPage'
import { RequireLogin } from './features/auth/RequireLogin'
import { ResetPasswordPage } from './features/auth/ResetPasswordPage'
import { useSession } from './features/auth/useSession'
import { VerifyEmailPage } from './features/auth/VerifyEmailPage'
import { HistoryPage } from './features/history/HistoryPage'
import { LiquidationNotice } from './features/trade/LiquidationNotice'
import { TradePage } from './features/trade/TradePage'
import { WalletPage } from './features/wallet/WalletPage'
import { LiveProvider } from './lib/LiveProvider'
import { HomePage } from './HomePage'
import { Navbar } from './Navbar'

export function AppRoutes() {
  return (
    <LiveProvider>
      <Routes>
        <Route element={<Layout />}>
          <Route index element={<HomePage />} />
          <Route path="trade" element={<Navigate to="/trade/BTCUSDT-PERP" replace />} />
          <Route path="trade/:symbol" element={<TradePage />} />
          <Route path="login" element={<LoginPage />} />
          <Route path="register" element={<RegisterPage />} />
          <Route path="forgot-password" element={<ForgotPasswordPage />} />
          <Route path="reset-password" element={<ResetPasswordPage />} />
          <Route path="verify-email" element={<VerifyEmailPage />} />
          <Route element={<RequireLogin />}>
            <Route path="wallet" element={<WalletPage />} />
            <Route path="history" element={<Navigate to="/history/orders" replace />} />
            <Route path="history/:list" element={<HistoryPage />} />
            <Route path="account" element={<AccountPage />} />
          </Route>
          <Route path="admin" element={<AdminOnly />} />
          <Route path="*" element={<NotFoundPage />} />
        </Route>
      </Routes>
    </LiveProvider>
  )
}

/** To everybody else, this address looks like any other wrong address. */
function AdminOnly() {
  const session = useSession()
  if (session.isPending) return <p className="mt-10 text-center text-muted">Loading…</p>
  return session.data?.admin ? <AdminPage /> : <NotFoundPage />
}

function Layout() {
  return (
    <>
      <p role="note" className="border-b border-accent/20 bg-accent/10 px-4 py-1 text-center text-xs text-balance text-slate-300">
        <InfoIcon />
        <strong className="font-semibold text-accent">Simulation only.</strong> Prices and balances are made up, and no real money is involved.
      </p>
      <Navbar />
      {/* A page with data-fill uses all the height that is left. */}
      <main className="grow px-4 pb-10 has-data-fill:flex has-data-fill:flex-col has-data-fill:pb-1">
        <LiquidationNotice />
        <Outlet />
      </main>
    </>
  )
}

function InfoIcon() {
  return (
    <svg aria-hidden="true" viewBox="0 0 16 16" className="mr-1.5 inline size-3.5 fill-none stroke-accent align-[-0.2em]" strokeWidth="1.5" strokeLinecap="round">
      <circle cx="8" cy="8" r="6.25" />
      <path d="M8 7.5v3.5M8 5v.01" />
    </svg>
  )
}

function NotFoundPage() {
  return (
    <FormPage title="Page not found">
      <Link to="/" className="text-accent underline">
        Go to the start page
      </Link>
    </FormPage>
  )
}
