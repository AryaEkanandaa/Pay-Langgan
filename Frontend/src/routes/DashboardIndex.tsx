import { Navigate, useLocation } from 'react-router-dom'
import { useAuth } from '../context/AuthContext'
import DashboardHome from '../pages/dashboard/DashboardHome'

export default function DashboardIndex() {
  const { auth } = useAuth()
  const location = useLocation()

  // Keep the state so an "access denied" notice survives this second redirect.
  if (auth?.user.role === 'super_admin') return <Navigate to="/dashboard/platform" replace state={location.state} />

  return <DashboardHome />
}
