import { useMutation } from '@tanstack/react-query'
import { useState } from 'react'
import { Link } from 'react-router'
import { Button, ErrorMessage, FormPage, TextField } from '../../components/form'
import { resendVerification, verifyEmail } from './api'
import { useLinkToken } from './useLinkToken'

export function VerifyEmailPage() {
  const token = useLinkToken()
  const verify = useMutation({ mutationFn: verifyEmail })

  if (verify.isSuccess) {
    return (
      <FormPage title="Your email is verified">
        <p>
          You can now{' '}
          <Link to="/login" className="text-accent underline">
            log in
          </Link>{' '}
          and start trading.
        </p>
      </FormPage>
    )
  }
  if (!token || verify.isError) return <ResendForm error={verify.error?.message} />
  return (
    <FormPage title="Verify your email">
      <Button
        type="button"
        busy={verify.isPending}
        onClick={() => {
          verify.mutate(token)
        }}
        className="w-full"
      >
        Verify my email
      </Button>
    </FormPage>
  )
}

function ResendForm({ error }: { error?: string }) {
  const [email, setEmail] = useState('')
  const resend = useMutation({ mutationFn: resendVerification })

  if (resend.isSuccess) {
    return (
      <FormPage title="Check your email">
        <p>If {email} still needs to be verified, we have sent a new link to it.</p>
      </FormPage>
    )
  }
  return (
    <FormPage title="Get a new link">
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault()
          resend.mutate(email)
        }}
      >
        <ErrorMessage error={resend.error?.message ?? error} />
        <TextField
          label="Email"
          type="email"
          autoComplete="email"
          value={email}
          onChange={(e) => {
            setEmail(e.target.value)
          }}
        />
        <Button busy={resend.isPending} className="w-full">
          Send a new link
        </Button>
      </form>
    </FormPage>
  )
}
