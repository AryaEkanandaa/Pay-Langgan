import { formatDate } from '../../lib/format'

export function billingDate(value: string | null | undefined) {
  return formatDate(value)
}
