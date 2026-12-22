import { FormPage } from '../../components/form'
import { useSession } from './useSession'

export function AccountPage() {
  const { data: user } = useSession()
  return (
    <FormPage title="Your account">
      <p className="break-words">{user?.email}</p>
      <p className="text-sm text-muted">{user?.verified ? 'Email verified' : 'Email not verified yet'}</p>
    </FormPage>
  )
}
