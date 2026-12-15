import type { DashboardOverview } from '@/types/api'
import { request } from './http'

export function fetchDashboard() {
  return request<DashboardOverview>({ url: '/admin/dashboard', method: 'get' })
}
