import { createContext, useContext } from 'react'

/** True while the business's PayLanggan account is inactive: data can be viewed, not changed. */
export const PlatformReadOnlyContext = createContext(false)

export const READ_ONLY_HINT = 'Akun PayLanggan tidak aktif: data hanya bisa dilihat.'

export function useReadOnly() {
  return useContext(PlatformReadOnlyContext)
}
