import { useState, useEffect, useCallback } from 'react'
import { api } from '../services/api'
import { rupiah, gram, hariIni, awalBulan } from '../utils/format'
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

// Riwayat Talangan: barang talangan yang sudah LUNAS, satu baris per barang. Yang masih berproses dipantau di menu Talangan.
const LABEL_ARAH = {
  MASUK: ['Barang BP yang kita kembalikan', 'tag info'],
  KELUAR: ['Barang kita yang kita ambil dari BP', 'tag in'],
}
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
                <label>Jenis barang</label>
                <select value={arah} onChange={(e) => setArah(e.target.value)}>
                  <option value="">Semua</option>
                  <option value="MASUK">Barang BP yang diantar</option>
                  <option value="KELUAR">Barang kita yang kembali</option>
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
                <label>Cari barang atau BP</label>
                <input value={cari} onChange={(e) => setCari(e.target.value)} placeholder="Contoh: cincin" />
              </div>
            </div>
          </div>
          <div className="total-bar">
            <span>Barang lunas: <b className="utama">{rows.length}</b></span>
          </div>
        </div>

        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th>Lunas pada</th>
                <th>Jenis</th>
                <th>Barang</th>
                <th>BP</th>
                <th className="num">Berat</th>
                <th className="num">Harga beli</th>
                <th>Penukaran</th>
                <th>Oleh</th>
              </tr>
            </thead>
            <tbody>
              {rows.length === 0 && <BarisKosong kolom="8">Belum ada barang talangan yang lunas</BarisKosong>}
              {rows.map((r) => (
                <tr key={r.talangan_id}>
                  <td>{waktuTeks(r.waktu)}</td>
                  <td><span className={LABEL_ARAH[r.arah][1]}>{LABEL_ARAH[r.arah][0]}</span></td>
                  <td>{r.nama_barang} {r.kadar}</td>
                  <td>{r.bp}</td>
                  <td className="num">{gram(r.berat)} g</td>
                  <td className="num">{rupiah(r.harga_beli)}</td>
                  <td>{r.tukar_id > 0 ? `#${r.tukar_id}` : '-'}</td>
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
