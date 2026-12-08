import { useCallback, useEffect, useState } from 'react'
import { useAuth } from '../context/AuthContext'
import { ApiError, listAddOns, listAll, listPlans, listProducts, listServices, type AddOn, type Plan, type Product, type Service } from '../lib/api'

export interface CatalogData {
  services: Service[]
  products: Product[]
  plans: Plan[]
  addOns: AddOn[]
}

/** The whole catalog (archived items included), for the overview and the table pages. */
export function useCatalogData() {
  const { auth } = useAuth()
  const token = auth?.token
  const [data, setData] = useState<CatalogData | null>(null)
  const [error, setError] = useState<string | null>(null)

  const reload = useCallback(async () => {
    if (!token) return
    try {
      const [services, products, plans, addOns] = await Promise.all([
        listAll(token, listServices),
        listAll(token, listProducts),
        listAll(token, listPlans),
        listAll(token, listAddOns),
      ])
      setData({ services, products, plans, addOns })
      setError(null)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Gagal memuat katalog.')
    }
  }, [token])

  useEffect(() => {
    void reload()
  }, [reload])

  return { data, error, reload }
}
