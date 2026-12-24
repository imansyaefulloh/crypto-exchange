import { FormPage } from '../../components/form'
import { useSession } from './useSession'

export function AccountPage() {
  const { data: user } = useSession()
  return (
    <FormPage title="Your account">
      <p className="break-words">{user?.email}</p>
      <p className={`w-fit rounded-full px-2.5 py-0.5 text-sm ${user?.verified ? 'bg-buy/10 text-buy' : 'bg-accent/10 text-accent'}`}>{user?.verified ? 'Email verified' : 'Email not verified yet'}</p>
    </FormPage>
  )
}
