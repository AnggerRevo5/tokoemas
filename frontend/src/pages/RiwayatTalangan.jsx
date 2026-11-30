import { useState, useEffect, useCallback } from 'react'
import { api } from '../services/api'
import { rupiah, gram, hariIni, awalBulan } from '../utils/format'
import { LABEL_STATUS, KELAS_STATUS } from '../constants/talangan'
import Pesan from '../components/common/Pesan'
import BarisKosong from '../components/common/BarisKosong'
import TombolFilter from '../components/common/TombolFilter'

const waktuTeks = (w) => new Date(w).toLocaleString('id-ID', { dateStyle: 'short', timeStyle: 'short' })
const fmt = (d) => d.toLocaleDateString('en-CA')
const PERIODE = [
  ['Hari ini', () => [hariIni(), hariIni()]],
  ['7 hari', () => [fmt(new Date(Date.now() - 6 * 86400000)), hariIni()]],
  ['Bulan ini', () => [awalBulan(), hariIni()]],
  ['Bulan lalu', () => {
    const n = new Date()
    return [fmt(new Date(n.getFullYear(), n.getMonth() - 1, 1)), fmt(new Date(n.getFullYear(), n.getMonth(), 0))]
  }],
]

// Riwayat Talangan: setiap perpindahan status barang talangan (masuk dan keluar), terbaru di atas.
export default function RiwayatTalangan() {
  const [dari, setDari] = useState(awalBulan())
  const [sampai, setSampai] = useState(hariIni())
  const [arah, setArah] = useState('')
  const [bp, setBp] = useState('')
  const [cari, setCari] = useState('')
  const [q, setQ] = useState('')
  const [bpList, setBpList] = useState([])
  const [rows, setRows] = useState([])
  const [bukaFilter, setBukaFilter] = useState(false)
  const [error, setError] = useState('')

  useEffect(() => {
    api('/talangan/bp').then(setBpList).catch((e) => setError(e.message))
  }, [])

  // pencarian ditunda sebentar supaya tidak memanggil server di tiap ketukan
  useEffect(() => {
    const t = setTimeout(() => setQ(cari), 350)
    return () => clearTimeout(t)
  }, [cari])

  const muat = useCallback(() => {
    const p = new URLSearchParams()
    if (dari) p.set('dari', dari)
    if (sampai) p.set('sampai', sampai)
    if (arah) p.set('arah', arah)
    if (bp) p.set('bp_id', bp)
    if (q) p.set('q', q)
    api(`/talangan/riwayat?${p}`).then(setRows).catch((e) => setError(e.message))
  }, [dari, sampai, arah, bp, q])

  useEffect(() => {
    muat()
  }, [muat])

  const jumlahTambahan = [arah, bp, q].filter(Boolean).length

  return (
    <div>
      <Pesan error={error} />
      <div className="card">
        <h3>Riwayat Talangan</h3>
        <div className="panel-aksi" style={{ marginBottom: 16 }}>
          <div className="form-grid">
            <div>
              <label>Dari tanggal</label>
              <input type="date" value={dari} onChange={(e) => setDari(e.target.value)} />
            </div>
            <div>
              <label>Sampai tanggal</label>
              <input type="date" value={sampai} onChange={(e) => setSampai(e.target.value)} />
            </div>
          </div>
          <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8, alignItems: 'center', marginTop: 12 }}>
            {PERIODE.map(([label, hitung]) => (
              <button key={label} type="button" className="mini" onClick={() => { const [d, s] = hitung(); setDari(d); setSampai(s) }}>
                {label}
              </button>
            ))}
            <TombolFilter buka={bukaFilter} onUbah={setBukaFilter} jumlah={jumlahTambahan} />
            {jumlahTambahan > 0 && (
              <button type="button" className="mini" onClick={() => { setArah(''); setBp(''); setCari('') }}>Reset filter</button>
            )}
          </div>
          <div hidden={!bukaFilter} style={{ marginTop: 12 }}>
            <div className="form-grid">
              <div>
                <label>Arah</label>
                <select value={arah} onChange={(e) => setArah(e.target.value)}>
                  <option value="">Semua</option>
                  <option value="MASUK">Masuk (barang BP)</option>
                  <option value="KELUAR">Keluar (barang kita)</option>
                </select>
              </div>
              <div>
                <label>Cabang BP</label>
                <select value={bp} onChange={(e) => setBp(e.target.value)}>
                  <option value="">Semua</option>
                  {bpList.map((b) => <option key={b.id} value={b.id}>{b.nama}</option>)}
                </select>
              </div>
              <div>
                <label>Cari barang, BP, atau catatan</label>
                <input value={cari} onChange={(e) => setCari(e.target.value)} placeholder="Contoh: cincin" />
              </div>
            </div>
          </div>
          <div className="total-bar">
            <span>Kejadian: <b className="utama">{rows.length}</b></span>
          </div>
        </div>

        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th>Waktu</th>
                <th>Arah</th>
                <th>Barang</th>
                <th>BP</th>
                <th className="num">Berat</th>
                <th className="num">Harga beli</th>
                <th>Status</th>
                <th>Catatan</th>
                <th>Oleh</th>
              </tr>
            </thead>
            <tbody>
              {rows.length === 0 && <BarisKosong kolom="9">Belum ada data</BarisKosong>}
              {rows.map((r) => (
                <tr key={r.id}>
                  <td>{waktuTeks(r.waktu)}</td>
                  <td><span className={r.arah === 'MASUK' ? 'tag in' : 'tag out'}>{r.arah === 'MASUK' ? 'Masuk' : 'Keluar'}</span></td>
                  <td>{r.nama_barang} {r.kadar}</td>
                  <td>{r.bp}</td>
                  <td className="num">{gram(r.berat)} g</td>
                  <td className="num">{rupiah(r.harga_beli)}</td>
                  <td>
                    {r.dari && <span className="muted">{LABEL_STATUS[r.dari] || r.dari} → </span>}
                    <span className={KELAS_STATUS[r.ke] || 'tag gray'}>{LABEL_STATUS[r.ke] || r.ke}</span>
                  </td>
                  <td style={{ whiteSpace: 'normal', minWidth: 160 }}>{r.catatan}</td>
                  <td>{r.oleh}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  )
}
