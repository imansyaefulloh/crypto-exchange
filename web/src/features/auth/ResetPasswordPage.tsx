import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Link } from 'react-router'
import { Button, ButtonLink, ErrorMessage, FormPage, TextField } from '../../components/form'
import { checkPassword, resetPassword } from './api'
import { BackToLogin } from './BackToLogin'
import { useLinkToken } from './useLinkToken'

export function ResetPasswordPage() {
  const token = useLinkToken()
  const [password, setPassword] = useState('')
  const [again, setAgain] = useState('')
  const [problem, setProblem] = useState<string | null>(null)
  const queryClient = useQueryClient()
  const submit = useMutation({
    mutationFn: resetPassword,
    // A reset ends every session, including one in this browser.
    onSuccess: () => {
      queryClient.setQueryData(['session'], null)
    },
  })

  if (submit.isSuccess) {
    return (
      <FormPage title="Password changed" icon="done" intro="You have been logged out everywhere. Log in with your new password.">
        <ButtonLink to="/login">Log in</ButtonLink>
      </FormPage>
    )
  }

  if (!token) {
    return (
      <FormPage title="This link is incomplete" icon="broken" intro="A part of it is missing. Copy the whole address from the email, or get a new one.">
        <ButtonLink to="/forgot-password">Request a new link</ButtonLink>
        <BackToLogin />
      </FormPage>
    )
  }
  return (
    <FormPage title="Choose a new password" icon="key" intro="Afterwards, you will be logged out everywhere.">
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault()
          // Nobody can see what they type here, so a mistake would lock them out.
          const found = checkPassword(password) ?? (password === again ? null : 'The two passwords are not the same.')
          setProblem(found)
          if (!found) submit.mutate({ token, password })
        }}
      >
        <ErrorMessage error={problem ?? submit.error?.message} />
        <TextField
          label="New password"
          type="password"
          autoComplete="new-password"
          hint="At least 10 characters"
          value={password}
          onChange={(e) => {
            setPassword(e.target.value)
          }}
        />
        <TextField
          label="Confirm new password"
          type="password"
          autoComplete="new-password"
          value={again}
          onChange={(e) => {
            setAgain(e.target.value)
          }}
        />
        <Button busy={submit.isPending} className="h-11 w-full">
          Change password
        </Button>
      </form>
      {submit.isError && (
        <p className="text-center text-sm">
          <Link to="/forgot-password" className="text-accent underline underline-offset-2 hover:no-underline">
            Request a new link
          </Link>
        </p>
      )}
    </FormPage>
  )
}
