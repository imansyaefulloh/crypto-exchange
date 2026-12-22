import { Link, Outlet, Route, Routes } from 'react-router'
import { FormPage } from './components/form'
import { RegisterPage } from './features/auth/RegisterPage'
import { VerifyEmailPage } from './features/auth/VerifyEmailPage'
import { HomePage } from './HomePage'

export function AppRoutes() {
  return (
    <Routes>
      <Route element={<Layout />}>
        <Route index element={<HomePage />} />
        <Route path="register" element={<RegisterPage />} />
        <Route path="verify-email" element={<VerifyEmailPage />} />
        <Route path="*" element={<NotFoundPage />} />
      </Route>
    </Routes>
  )
}

function Layout() {
  return (
    <>
      <p role="note" className="bg-accent px-4 py-1 text-center text-sm font-medium text-black">
        Prices and money here are simulated. Nothing on this site is real.
      </p>
      <header className="flex items-center justify-between border-b border-line bg-panel px-4 py-3">
        <Link to="/" className="font-semibold">
          Crypto Exchange Simulation
        </Link>
        <nav>
          <Link to="/register" className="text-accent">
            Create account
          </Link>
        </nav>
      </header>
      <main className="px-4 pb-10">
        <Outlet />
      </main>
    </>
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
