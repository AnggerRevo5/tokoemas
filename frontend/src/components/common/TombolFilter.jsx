import { SlidersHorizontal } from 'lucide-react'

// Tombol "Filter" yang membuka atau menutup panel filter tambahan; angka menunjukkan jumlah filter tambahan yang aktif.
export default function TombolFilter({ buka, onUbah, jumlah = 0 }) {
  return (
    <button type="button" className="mini" aria-expanded={buka} onClick={() => onUbah(!buka)} style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
      <SlidersHorizontal size={14} aria-hidden="true" />
      Filter{jumlah > 0 ? ` (${jumlah})` : ''}
    </button>
  )
}
