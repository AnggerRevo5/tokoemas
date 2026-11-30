import { useState, useEffect, useCallback } from 'react'
import { api } from '../services/api'
import { hariIni, awalBulan } from '../utils/format'
import Pesan from '../components/common/Pesan'
import BarisKosong from '../components/common/BarisKosong'

const JENIS = [
  ['', 'Semua'],
  ['cuci', 'Cuci'],
  ['lebur', 'Lebur'],
  ['service', 'Service'],
  ['talangan', 'Talangan'],
]
const LABEL_JENIS = { cuci: 'Cuci', lebur: 'Lebur', service: 'Service', talangan: 'Talangan' }
// warna per jenis: cuci biru, lebur oranye, service hijau, talangan abu-abu
const KELAS_JENIS = { cuci: 'tag info', lebur: 'tag warn', service: 'tag in', talangan: 'tag gray' }

const waktuTeks = (w) => new Date(w).toLocaleString('id-ID', { dateStyle: 'short', timeStyle: 'short' })

// Riwayat PJ: semua aksi cuci, lebur, service, dan talangan, terbaru di atas.
export default function RiwayatPJ() {
  const [jenis, setJenis] = useState('')
  const [dari, setDari] = useState(awalBulan())
  const [sampai, setSampai] = useState(hariIni())
  const [rows, setRows] = useState([])
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(false)

  const muat = useCallback(() => {
    const p = new URLSearchParams()
    if (jenis) p.set('jenis', jenis)
    if (dari) p.set('dari', dari)
    if (sampai) p.set('sampai', sampai)
    setLoading(true)
    api(`/riwayat-pj?${p.toString()}`)
      .then((d) => {
        setRows(d)
        setError('')
      })
      .catch((e) => setError(e.message))
      .finally(() => setLoading(false))
  }, [jenis, dari, sampai])

  useEffect(() => {
    muat()
  }, [muat])

  return (
    <>
      <Pesan error={error} onTutup={() => setError('')} />
      <div className="card">
        <div className="form-grid">
          <div>
            <label>Jenis</label>
            <select value={jenis} onChange={(e) => setJenis(e.target.value)}>
              {JENIS.map(([k, l]) => <option key={k} value={k}>{l}</option>)}
            </select>
          </div>
          <div>
            <label>Dari tanggal</label>
            <input type="date" value={dari} onChange={(e) => setDari(e.target.value)} />
          </div>
          <div>
            <label>Sampai tanggal</label>
            <input type="date" value={sampai} onChange={(e) => setSampai(e.target.value)} />
          </div>
        </div>
        <p className="muted">Riwayat proses cuci, lebur, service, dan talangan beserta siapa yang mengerjakannya. Maksimal 500 catatan terbaru.</p>
      </div>
      <div className="card table-wrap" style={{ marginTop: 16 }}>
        <table>
          <thead>
            <tr>
              <th>Waktu</th>
              <th>Jenis</th>
              <th>Aksi</th>
              <th>Rujukan</th>
              <th>Keterangan</th>
              <th>Oleh</th>
            </tr>
          </thead>
          <tbody>
            {rows.length === 0 && <BarisKosong kolom={6}>{loading ? 'Memuat...' : 'Belum ada riwayat pada periode ini'}</BarisKosong>}
            {rows.map((r) => (
              <tr key={r.id}>
                <td>{waktuTeks(r.waktu)}</td>
                <td><span className={KELAS_JENIS[r.jenis] || 'tag gray'}>{LABEL_JENIS[r.jenis] || r.jenis}</span></td>
                <td>{r.aksi}</td>
                <td>#{r.ref}</td>
                <td>{r.detail || '-'}</td>
                <td>{r.oleh || '-'}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </>
  )
}
