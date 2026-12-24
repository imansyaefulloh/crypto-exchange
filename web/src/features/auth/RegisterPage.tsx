import { useMutation } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { Link } from 'react-router'
import { Button, ErrorMessage, FormPage, TextField } from '../../components/form'
import { checkPassword, register } from './api'
import { Address, CheckEmail } from './CheckEmail'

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
      <CheckEmail onChange={submit.reset} newLink="/verify-email">
        We have sent a link to <Address>{email}</Address>. Open it to verify your account. It works for 24 hours.
      </CheckEmail>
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
        <Button busy={submit.isPending} className="h-11 w-full">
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
