import { Link } from 'react-router'

export function BackToLogin() {
  return (
    <p className="text-center text-sm">
      <Link to="/login" className="inline-flex min-h-6 items-center gap-1.5 text-muted hover:text-slate-100">
        <svg aria-hidden="true" viewBox="0 0 12 12" className="size-3 fill-none stroke-current" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round">
          <path d="M7.500 2.500 4 6l3.500 3.500" />
        </svg>
        Back to log in
      </Link>
    </p>
  )
}
