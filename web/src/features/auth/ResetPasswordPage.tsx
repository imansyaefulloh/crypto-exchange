import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Link } from 'react-router'
import { Button, ErrorMessage, FormPage, TextField } from '../../components/form'
import { checkPassword, resetPassword } from './api'
import { useLinkToken } from './useLinkToken'

export function ResetPasswordPage() {
  const token = useLinkToken()
  const [password, setPassword] = useState('')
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
      <FormPage title="Password changed">
        <p>
          You have been logged out everywhere.{' '}
          <Link to="/login" className="text-accent underline">
            Log in with your new password
          </Link>
          .
        </p>
      </FormPage>
    )
  }

  const newLink = (
    <Link to="/forgot-password" className="text-accent underline">
      Request a new link
    </Link>
  )
  if (!token) return <FormPage title="This link is incomplete">{newLink}</FormPage>
  return (
    <FormPage title="Choose a new password">
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault()
          const found = checkPassword(password)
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
        <Button busy={submit.isPending} className="w-full">
          Change password
        </Button>
      </form>
      {submit.isError && newLink}
    </FormPage>
  )
}
