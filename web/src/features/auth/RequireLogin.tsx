import { useMutation } from '@tanstack/react-query'
import { Navigate, Outlet, useLocation } from 'react-router'
import { ErrorMessage } from '../../components/form'
import { resendVerification } from './api'
import { useSession } from './useSession'

/** Wraps private pages. The API still checks every request itself. */
export function RequireLogin() {
  const session = useSession()
  const location = useLocation()

  if (session.isPending) return <p className="mt-10 text-center text-muted">Loading…</p>
  if (session.isError) {
    return (
      <div className="mx-auto mt-10 max-w-sm">
        <ErrorMessage error={session.error.message} />
      </div>
    )
  }
  if (!session.data) return <Navigate to="/login" replace state={{ from: location.pathname }} />
  return (
    <>
      {!session.data.verified && <VerifyReminder email={session.data.email} />}
      <Outlet />
    </>
  )
}

function VerifyReminder({ email }: { email: string }) {
  const resend = useMutation({ mutationFn: resendVerification })
  return (
    <div role="status" className="mx-auto mt-4 max-w-2xl rounded-lg border border-accent/40 bg-accent/10 px-4 py-3 text-sm">
      {resend.isSuccess ? (
        <p>We have sent a new link to {email}.</p>
      ) : (
        <p className="flex flex-wrap items-center justify-between gap-x-4 gap-y-1">
          Verify your email to deposit and trade.
          <button
            type="button"
            className="font-medium text-accent underline underline-offset-2 hover:no-underline disabled:opacity-60"
            disabled={resend.isPending}
            onClick={() => {
              resend.mutate(email)
            }}
          >
            Send the link again
          </button>
        </p>
      )}
      <ErrorMessage error={resend.error?.message} />
    </div>
  )
}
