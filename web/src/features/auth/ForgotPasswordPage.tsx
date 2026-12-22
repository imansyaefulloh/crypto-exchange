import { useMutation } from '@tanstack/react-query'
import { useState } from 'react'
import { Button, ErrorMessage, FormPage, TextField } from '../../components/form'
import { requestPasswordReset } from './api'

export function ForgotPasswordPage() {
  const [email, setEmail] = useState('')
  const submit = useMutation({ mutationFn: requestPasswordReset })

  if (submit.isSuccess) {
    return (
      <FormPage title="Check your email">
        <p>If {email} has an account, we have sent a link to it. The link works for 30 minutes.</p>
      </FormPage>
    )
  }
  return (
    <FormPage title="Reset your password">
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
        <Button busy={submit.isPending} className="w-full">
          Send a reset link
        </Button>
      </form>
    </FormPage>
  )
}
