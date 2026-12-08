import { LayoutGrid, Table2 } from 'lucide-react'
import Tabs from '../../../components/ui/Tabs'
import type { CatalogView } from '../../../lib/catalogTable'

const items = [
  {
    id: 'kartu' as const,
    label: (
      <span className="flex items-center gap-1.5">
        <LayoutGrid size={15} aria-hidden="true" />
        Kartu
      </span>
    ),
  },
  {
    id: 'tabel' as const,
    label: (
      <span className="flex items-center gap-1.5">
        <Table2 size={15} aria-hidden="true" />
        Tabel
      </span>
    ),
  },
]

/** Switches the catalog overview between the card view and one table. */
export default function CatalogViewSwitch({ value, onChange, label = 'Tampilan katalog' }: { value: CatalogView; onChange: (view: CatalogView) => void; label?: string }) {
  return <Tabs items={items} value={value} onChange={onChange} label={label} variant="segmented" />
}
