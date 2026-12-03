import type { UserDTO } from '../../lib/api'

/** "4 anggota" or "3 anggota aktif, 1 nonaktif". */
export function memberCountLabel(members: UserDTO[]) {
  const inactive = members.filter(member => member.active === false).length
  return inactive ? `${members.length - inactive} anggota aktif, ${inactive} nonaktif` : `${members.length} anggota`
}
