import { useMutation } from '@tanstack/react-query'
import { useState } from 'react'
import { Button, ButtonLink, ErrorMessage, FormPage, TextField } from '../../components/form'
import { resendVerification, verifyEmail } from './api'
import { BackToLogin } from './BackToLogin'
import { Address, CheckEmail } from './CheckEmail'
import { useLinkToken } from './useLinkToken'

export function VerifyEmailPage() {
  const token = useLinkToken()
  const verify = useMutation({ mutationFn: verifyEmail })

  if (verify.isSuccess) {
    return (
      <FormPage title="Your email is verified" icon="done" intro="Everything is ready. Log in, deposit play money, and open your first position.">
        <ButtonLink to="/login">Log in</ButtonLink>
      </FormPage>
    )
  }
  if (!token || verify.isError) return <ResendForm error={verify.error?.message} />
  return (
    <FormPage title="Verify your email" icon="mail" intro="One click to go. Then you can deposit play money and start trading.">
      <Button
        type="button"
        busy={verify.isPending}
        onClick={() => {
          verify.mutate(token)
        }}
        className="h-11 w-full"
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
      <CheckEmail onChange={resend.reset}>
        If <Address>{email}</Address> still needs to be verified, we have sent a new link to it. It works for 24 hours.
      </CheckEmail>
    )
  }
  return (
    <FormPage title="Get a new link" icon="mail" intro="Enter the email that you registered with. We will send you a new link to verify it.">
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
        <Button busy={resend.isPending} className="h-11 w-full">
          Send a new link
        </Button>
      </form>
      <BackToLogin />
    </FormPage>
  )
}
