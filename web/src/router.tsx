import { Link, Navigate, Outlet, Route, Routes } from 'react-router'
import { FormPage } from './components/form'
import { AdminPage } from './features/admin/AdminPage'
import { AccountPage } from './features/auth/AccountPage'
import { ForgotPasswordPage } from './features/auth/ForgotPasswordPage'
import { LoginPage } from './features/auth/LoginPage'
import { RegisterPage } from './features/auth/RegisterPage'
import { RequireLogin } from './features/auth/RequireLogin'
import { ResetPasswordPage } from './features/auth/ResetPasswordPage'
import { useLogout, useSession } from './features/auth/useSession'
import { VerifyEmailPage } from './features/auth/VerifyEmailPage'
import { HistoryPage } from './features/history/HistoryPage'
import { LiquidationNotice } from './features/trade/LiquidationNotice'
import { TradePage } from './features/trade/TradePage'
import { WalletPage } from './features/wallet/WalletPage'
import { LiveProvider } from './lib/LiveProvider'
import { HomePage } from './HomePage'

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
      <p role="note" className="bg-accent px-4 py-0.5 text-center text-xs font-medium text-black">
        Prices and money here are simulated. Nothing on this site is real.
      </p>
      <header className="flex flex-wrap items-center justify-between gap-x-6 gap-y-2 border-b border-line bg-panel px-4 py-2 text-sm">
        <div className="flex items-center gap-6">
          <Link to="/" className="flex items-center gap-2 text-base font-semibold">
            <Logo />
            Crypto Exchange Simulation
          </Link>
          <Link to="/trade">Trade</Link>
        </div>
        <Navigation />
      </header>
      {/* A page with data-fill uses all the height that is left. */}
      <main className="grow px-4 pb-10 has-data-fill:flex has-data-fill:flex-col has-data-fill:pb-1">
        <LiquidationNotice />
        <Outlet />
      </main>
    </>
  )
}

/** Two candles, as in a price chart. */
function Logo() {
  return (
    <svg aria-hidden="true" viewBox="0 0 20 20" className="size-5 shrink-0 fill-accent">
      <path d="M5 4h2v3h2v8H7v3H5v-3H3V7h2zM13 1h2v3h2v8h-2v3h-2v-3h-2V4h2z" />
    </svg>
  )
}

function Navigation() {
  const { data: user, isPending } = useSession()
  const logout = useLogout()
  if (isPending) return null
  if (!user) {
    return (
      <nav aria-label="Your account" className="flex items-center gap-4">
        <Link to="/login">Log in</Link>
        <Link to="/register" className="rounded bg-accent px-3 py-1 font-medium text-black">
          Create account
        </Link>
      </nav>
    )
  }
  return (
    <nav aria-label="Your account" className="flex flex-wrap items-center gap-x-4 gap-y-2">
      {user.admin && <Link to="/admin">Admin</Link>}
      <Link to="/wallet">Wallet</Link>
      <Link to="/history">History</Link>
      <Link to="/account" className="max-w-40 truncate text-muted">
        {user.email}
      </Link>
      <button
        type="button"
        disabled={logout.isPending}
        onClick={() => {
          logout.mutate()
        }}
      >
        Log out
      </button>
    </nav>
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
