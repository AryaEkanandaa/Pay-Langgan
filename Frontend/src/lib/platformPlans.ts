import type { AdminPlatformPlan, AdminPlatformPlanInput } from './api'

export const PLAN_PRICE_MIN = 10_000
export const PLAN_PRICE_MAX = 100_000_000
export const PLAN_TRIAL_MAX = 60
export const PLAN_FEATURES_MAX = 12
export const PLAN_FEATURE_LENGTH_MAX = 120

export interface PlanForm {
  name: string
  price: string
  trialDays: string
  /** One landing page point per line. */
  features: string
  active: boolean
}

/** The form for a plan. A scheduled price is the price being edited. */
export function planForm(plan: AdminPlatformPlan): PlanForm {
  return {
    name: plan.name,
    price: String(plan.pending_price ?? plan.monthly_price),
    trialDays: String(plan.trial_days),
    features: plan.landing_features.join('\n'),
    active: plan.active,
  }
}

/** "300.000", "Rp 300000" → 300000; NaN when there is no number. */
export function parseRupiah(value: string): number {
  const digits = value.replace(/[^\d]/g, '')
  return digits ? Number(digits) : Number.NaN
}

/** The input to send, or the first problem with the form. */
export function planInput(form: PlanForm): { input: AdminPlatformPlanInput; error: null } | { input: null; error: string } {
  const name = form.name.trim()
  if (!name || [...name].length > 100) return { input: null, error: 'Nama paket wajib diisi (maksimal 100 karakter).' }
  const price = parseRupiah(form.price)
  if (!Number.isFinite(price) || price < PLAN_PRICE_MIN || price > PLAN_PRICE_MAX || price % 1000 !== 0) {
    return { input: null, error: 'Harga harus antara Rp10.000 dan Rp100.000.000 dan kelipatan Rp1.000.' }
  }
  const trial = Number(form.trialDays)
  if (!/^\d+$/.test(form.trialDays.trim()) || trial > PLAN_TRIAL_MAX) return { input: null, error: `Masa coba harus 0–${PLAN_TRIAL_MAX} hari.` }
  const features = form.features.split('\n').map((line) => line.trim().replace(/\s+/g, ' ')).filter(Boolean)
  if (features.length > PLAN_FEATURES_MAX || features.some((line) => [...line].length > PLAN_FEATURE_LENGTH_MAX)) {
    return { input: null, error: `Poin landing page maksimal ${PLAN_FEATURES_MAX}, masing-masing 1–${PLAN_FEATURE_LENGTH_MAX} karakter.` }
  }
  return { input: { name, monthly_price: price, trial_days: trial, landing_features: features, active: form.active }, error: null }
}

export type PriceChange = 'none' | 'schedule' | 'cancel_schedule'

/** What saving does to the price: nothing, schedule a new one, or drop the scheduled one. */
export function priceChange(plan: Pick<AdminPlatformPlan, 'monthly_price' | 'pending_price'>, price: number): PriceChange {
  if (price === plan.monthly_price) return plan.pending_price != null ? 'cancel_schedule' : 'none'
  return price === plan.pending_price ? 'none' : 'schedule'
}

/** Businesses on the plan told about a price change: every one but the inactive. */
export function planBusinessCount(plan: Pick<AdminPlatformPlan, 'businesses'>): number {
  const b = plan.businesses
  return b.trialing + b.active + b.past_due + b.cancelled
}
