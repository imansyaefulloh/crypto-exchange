import { useState } from 'react'
import { Link, Navigate, useLocation } from 'react-router'
import { Button, ErrorMessage, FormPage, TextField } from '../../components/form'
import { useLogin, useSession } from './useSession'

export function LoginPage() {
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const session = useSession()
  const login = useLogin()
  const location = useLocation()

  if (session.data) {
    const from = (location.state as { from?: string } | null)?.from
    return <Navigate to={from ?? '/account'} replace />
  }

  return (
    <FormPage title="Log in">
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault()
          login.mutate({ email, password })
        }}
      >
        <ErrorMessage error={login.error?.message} />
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
          autoComplete="current-password"
          value={password}
          onChange={(e) => {
            setPassword(e.target.value)
          }}
        />
        <Button busy={login.isPending} className="h-11 w-full">
          Log in
        </Button>
      </form>
      <p className="text-sm">
        <Link to="/forgot-password" className="text-accent underline">
          Forgot your password?
        </Link>
      </p>
      <p className="text-sm text-muted">
        New here?{' '}
        <Link to="/register" className="text-accent underline">
          Create an account
        </Link>
      </p>
    </FormPage>
  )
}
