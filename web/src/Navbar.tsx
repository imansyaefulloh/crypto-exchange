import { useEffect, useRef, useState, type ReactNode } from 'react'
import { Link, NavLink } from 'react-router'
import { ErrorMessage } from './components/form'
import { useLogout, useSession, type User } from './features/auth/useSession'

/** Stays at the top while the page scrolls. The menus of the drawing tools have the same z-index and come later, so they cover it. */
export function Navbar() {
  const { data: user, isPending } = useSession()
  return (
    <header className="sticky top-0 z-30 border-b border-line bg-panel text-sm">
      <nav aria-label="Main" className="flex h-11 items-center gap-1 px-3 sm:gap-2 sm:px-4">
        <Link to="/" className="mr-1 flex h-8 items-center gap-2 rounded text-base font-semibold whitespace-nowrap sm:mr-4">
          <Logo />
          {/* A phone has only room for the logo, but a screen reader still says the name. */}
          <span className="max-md:sr-only">
            Crypto Exchange <span className="font-normal text-muted">Simulation</span>
          </span>
        </Link>
        <Section to="/trade">Trade</Section>
        {user && (
          <>
            <Section to="/wallet">Wallet</Section>
            <Section to="/history">History</Section>
          </>
        )}
        <div className="ml-auto flex h-full items-center gap-1 sm:gap-2">
          {/* Until we know who it is, nothing is shown that could be wrong. */}
          {!isPending && (user ? <AccountMenu user={user} /> : <Visitor />)}
        </div>
      </nav>
    </header>
  )
}

/** A link as high as the bar, with a line below the current one. */
function Section({ to, children }: { to: string; children: ReactNode }) {
  return (
    <NavLink
      to={to}
      className={({ isActive }) =>
        `relative flex h-full items-center px-2 font-medium whitespace-nowrap -outline-offset-2 transition-colors after:absolute after:inset-x-2 after:bottom-0 after:h-0.5 after:rounded-t-full sm:px-3 sm:after:inset-x-3 ${
          isActive ? 'text-slate-100 after:bg-accent' : 'text-muted hover:text-slate-100'
        }`
      }
    >
      {children}
    </NavLink>
  )
}

function Visitor() {
  return (
    <>
      <Section to="/login">Log in</Section>
      <NavLink
        to="/register"
        className="flex h-8 items-center rounded-md bg-accent px-3 font-semibold whitespace-nowrap text-black transition hover:brightness-110"
      >
        Create account
      </NavLink>
    </>
  )
}

const ITEM = 'flex h-9 w-full items-center gap-3 px-4 text-left text-slate-300 -outline-offset-2 hover:bg-line hover:text-slate-100'

function AccountMenu({ user }: { user: User }) {
  const [open, setOpen] = useState(false)
  const box = useRef<HTMLDivElement>(null)
  const opener = useRef<HTMLButtonElement>(null)
  const logout = useLogout()

  function close() {
    setOpen(false)
    opener.current?.focus()
  }

  useEffect(() => {
    if (!open) return
    const outside = (event: Event) => {
      if (!box.current?.contains(event.target as Node)) setOpen(false)
    }
    document.addEventListener('pointerdown', outside)
    document.addEventListener('focusin', outside)
    return () => {
      document.removeEventListener('pointerdown', outside)
      document.removeEventListener('focusin', outside)
    }
  }, [open])

  return (
    <div
      ref={box}
      className="relative"
      onKeyDown={(event) => {
        if (open && event.key === 'Escape') close()
      }}
    >
      <button
        ref={opener}
        type="button"
        aria-label="Your account"
        aria-expanded={open}
        className={`flex h-9 items-center gap-1.5 rounded-md px-1.5 transition-colors hover:bg-line hover:text-slate-100 ${open ? 'bg-line text-slate-100' : 'text-muted'}`}
        onClick={() => {
          setOpen(!open)
        }}
      >
        <span aria-hidden="true" className="grid size-6 place-items-center rounded-full bg-accent text-xs font-semibold text-black uppercase">
          {user.email[0]}
        </span>
        <svg aria-hidden="true" viewBox="0 0 12 12" className={`size-3 fill-none stroke-current transition-transform ${open ? 'rotate-180' : ''}`} strokeWidth="1.5">
          <path d="m2.5 4.5 3.5 3.5 3.5-3.5" />
        </svg>
      </button>
      {open && (
        <div className="absolute top-full right-0 mt-1.5 w-64 rounded-lg border border-line bg-panel py-1 shadow-xl shadow-black/50">
          <div className="mb-1 border-b border-line px-4 py-3">
            <p className="text-xs text-muted">Logged in as</p>
            <p className="truncate font-medium" title={user.email}>
              {user.email}
            </p>
          </div>
          <NavLink to="/account" className={ITEM} onClick={close}>
            <Icon path="M10 10a3 3 0 1 0 0-6 3 3 0 0 0 0 6zM4 16.5c.6-2.6 3-4 6-4s5.4 1.4 6 4" />
            Account
          </NavLink>
          {user.admin && (
            <NavLink to="/admin" className={ITEM} onClick={close}>
              <Icon path="M3 6.500h6M13 6.500h4M3 13.500h4M11 13.500h6M11 4.500v4M9 11.500v4" />
              Admin
            </NavLink>
          )}
          <button
            type="button"
            className={`${ITEM} disabled:opacity-50`}
            disabled={logout.isPending}
            onClick={() => {
              logout.mutate()
            }}
          >
            <Icon path="M8 4H4v12h4M8 10h9M13.5 6.5 17 10l-3.5 3.5" />
            Log out
          </button>
          {logout.error && (
            <div className="p-2">
              <ErrorMessage error={logout.error.message} />
            </div>
          )}
        </div>
      )}
    </div>
  )
}

function Icon({ path }: { path: string }) {
  return (
    <svg aria-hidden="true" viewBox="0 0 20 20" className="size-4 shrink-0 fill-none stroke-current" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round">
      <path d={path} />
    </svg>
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
