import type { ReactNode } from 'react'
import { Link } from 'react-router'
import { FormPage } from '../../components/form'
import { BackToLogin } from './BackToLogin'

const ACTION = 'inline-flex min-h-6 items-center text-accent underline underline-offset-2 hover:no-underline'

/** The page after we have sent a link, with help for when it doesn't arrive. */
export function CheckEmail({ children, onChange, newLink }: { children: ReactNode; onChange: () => void; newLink?: string }) {
  return (
    <FormPage title="Check your email" icon="mail" intro={children}>
      <div className="rounded-md bg-surface p-4 text-sm text-muted">
        <p>Nothing there after a minute? Look in your spam folder, and check that the address is right.</p>
        <p className="mt-2 flex flex-wrap gap-x-5 gap-y-1">
          {newLink && (
            <Link to={newLink} className={ACTION}>
              Request a new link
            </Link>
          )}
          <button type="button" className={ACTION} onClick={onChange}>
            Use a different email
          </button>
        </p>
      </div>
      <BackToLogin />
    </FormPage>
  )
}

export const Address = ({ children }: { children: string }) => <strong className="font-medium text-slate-100">{children}</strong>
