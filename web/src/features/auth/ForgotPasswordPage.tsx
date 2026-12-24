import { useMutation } from '@tanstack/react-query'
import { useState } from 'react'
import { Button, ErrorMessage, FormPage, TextField } from '../../components/form'
import { requestPasswordReset } from './api'
import { BackToLogin } from './BackToLogin'
import { Address, CheckEmail } from './CheckEmail'

export function ForgotPasswordPage() {
  const [email, setEmail] = useState('')
  const submit = useMutation({ mutationFn: requestPasswordReset })

  if (submit.isSuccess) {
    return (
      <CheckEmail onChange={submit.reset}>
        If <Address>{email}</Address> has an account, we have sent a link to it. It works for 30 minutes.
      </CheckEmail>
    )
  }
  return (
    <FormPage title="Reset your password" icon="key" intro="Enter the email of your account. We will send you a link to choose a new password.">
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault()
          submit.mutate(email)
        }}
      >
        <ErrorMessage error={submit.error?.message} />
        <TextField
          label="Email"
          type="email"
          autoComplete="email"
          value={email}
          onChange={(e) => {
            setEmail(e.target.value)
          }}
        />
        <Button busy={submit.isPending} className="h-11 w-full">
          Send a reset link
        </Button>
      </form>
      <BackToLogin />
    </FormPage>
  )
}
