import { useMutation } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { Link } from 'react-router'
import { Button, ErrorMessage, FormPage, TextField } from '../../components/form'
import { checkPassword, register } from './api'

export function RegisterPage() {
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [problem, setProblem] = useState<string | null>(null)
  const submit = useMutation({ mutationFn: register })

  function onSubmit(event: FormEvent) {
    event.preventDefault()
    const found = checkPassword(password)
    setProblem(found)
    if (!found) submit.mutate({ email, password })
  }

  if (submit.isSuccess) {
    return (
      <FormPage title="Check your email">
        <p>We have sent a link to {email}. Open it to verify your account.</p>
        <p className="text-sm text-muted">
          Nothing there? Look in your spam folder, or{' '}
          <Link to="/verify-email" className="text-accent underline">
            request a new link
          </Link>
          .
        </p>
      </FormPage>
    )
  }

  return (
    <FormPage title="Create an account">
      <form onSubmit={onSubmit} noValidate className="space-y-4">
        <ErrorMessage error={problem ?? submit.error?.message} />
        <TextField
          label="Email"
          type="email"
          autoComplete="email"
          value={email}
          onChange={(e) => {
            setEmail(e.target.value)
          }}
        />
        <TextField
          label="Password"
          type="password"
          autoComplete="new-password"
          hint="At least 10 characters"
          value={password}
          onChange={(e) => {
            setPassword(e.target.value)
          }}
        />
        <Button busy={submit.isPending} className="w-full">
          Create account
        </Button>
      </form>
      <p className="text-sm text-muted">
        Already have an account?{' '}
        <Link to="/login" className="text-accent underline">
          Log in
        </Link>
      </p>
    </FormPage>
  )
}
