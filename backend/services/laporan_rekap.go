package services

import (
	"database/sql"
	"fmt"
	"time"

	"toko-emas/models"
)

// Warna baris laporan rekap. In (masuk) merah, out jual biru, out ke penadah kuning.
// Progress produksi memakai warna lain: cuci hijau, lebur ungu, service abu-abu.
const (
	WarnaIn      = "merah"
	WarnaJual    = "biru"
	WarnaPenadah = "kuning"
	WarnaCuci    = "hijau"
	WarnaLebur   = "ungu"
	WarnaService = "abu"
)

// kelompokRekap: kelompok in/out pada laporan rekap barang, dihitung dari gerak stok.
//
//	beli      : in, beli barang dari customer
//	talangan  : in, barang talangan masuk BO dan barang kita dari BP
//	jual      : out, jual atau laku
//	penadah   : out, dilempar ke penadah
const sqlKelompokRekap = `CASE
	WHEN m.direction = 'in'  AND m.category = 'beli_customer' THEN 'beli'
	WHEN m.direction = 'in'  AND m.category IN ('talangan','talangan_keluar') THEN 'talangan'
	WHEN m.direction = 'out' AND m.category IN ('laku','jual') THEN 'jual'
	WHEN m.direction = 'out' AND m.category = 'jual_penadah' THEN 'penadah'
	END`

const sqlSyaratRekap = ` AND ((m.direction = 'in' AND m.category IN ('beli_customer','talangan','talangan_keluar'))
	OR (m.direction = 'out' AND m.category IN ('laku','jual','jual_penadah')))`

var labelKelompokRekap = map[string]string{
	"beli":     "IN - Beli barang dari customer",
	"talangan": "IN - Barang talangan",
	"jual":     "OUT - Jual barang",
	"penadah":  "OUT - Dilempar ke penadah",
}

var warnaKelompokRekap = map[string]string{
	"beli": WarnaIn, "talangan": WarnaIn, "jual": WarnaJual, "penadah": WarnaPenadah,
}

var urutanKelompokRekap = []string{"beli", "talangan", "jual", "penadah"}

// WarnaLaporanRGB dan WarnaLaporanHex: warna latar baris (terang, agar teks tetap terbaca saat dicetak).
var WarnaLaporanRGB = map[string][3]int{
	WarnaIn: {253, 226, 226}, WarnaJual: {220, 235, 255}, WarnaPenadah: {255, 244, 194},
	WarnaCuci: {221, 243, 228}, WarnaLebur: {235, 223, 247}, WarnaService: {233, 236, 239},
}

func WarnaLaporanHex(nama string) string {
	c, ok := WarnaLaporanRGB[nama]
	if !ok {
		return ""
	}
	return fmt.Sprintf("#%02X%02X%02X", c[0], c[1], c[2])
}

type totalRekap struct {
	pcs   float64
	berat float64
}

func tambahTotal(m map[string]*totalRekap, kel string, pcs, berat float64) {
	t := m[kel]
	if t == nil {
		t = &totalRekap{}
		m[kel] = t
	}
	t.pcs += pcs
	t.berat += berat
}

// TabelHarianBarang: rincian barang in dan out per kejadian (cocok untuk satu hari), berwarna per jenis, dengan total per jenis.
func TabelHarianBarang(db *sql.DB, dari, sampai, loc string) (models.TabelLaporan, error) {
	t := models.TabelLaporan{
		Kode:  "harian_barang",
		Judul: "Barang In dan Out (rincian harian)",
		Kolom: []string{"Tanggal", "Jenis", "Lokasi", "Barang", "Kadar", "Pcs", "Berat (g)", "Catatan"},
		Tipe:  []string{"teks", "teks", "teks", "teks", "teks", "angka", "gram", "teks"},
	}
	q := `SELECT m.transaction_date, ` + sqlKelompokRekap + `, l.name, m.item_name, IFNULL(m.karat,''), m.qty, m.weight_gram * m.qty, IFNULL(m.note,'')
	      FROM stock_movements m JOIN locations l ON l.id = m.location_id
	      WHERE m.is_void = FALSE AND m.transaction_date BETWEEN ? AND ?` + sqlSyaratRekap
	args := []interface{}{dari, sampai}
	if loc != "" {
		q += " AND m.location_id = ?"
		args = append(args, loc)
	}
	q += " ORDER BY m.transaction_date, m.id"
	rows, err := db.Query(q, args...)
	if err != nil {
		return t, err
	}
	defer rows.Close()

	total := map[string]*totalRekap{}
	for rows.Next() {
		var tgl time.Time
		var kel, lok, nama, karat, note string
		var qty, berat float64
		if err := rows.Scan(&tgl, &kel, &lok, &nama, &karat, &qty, &berat, &note); err != nil {
			return t, err
		}
		tambahTotal(total, kel, qty, berat)
		t.Baris = append(t.Baris, []interface{}{fmtTgl(tgl), labelKelompokRekap[kel], lok, nama, karat, qty, berat, note})
		t.Warna = append(t.Warna, warnaKelompokRekap[kel])
	}
	if err := rows.Err(); err != nil {
		return t, err
	}
	tambahBarisTotalRekap(&t, total)
	return t, nil
}

// tambahBarisTotalRekap menambah baris total per jenis in/out (tebal, berwarna) ke tabel.
func tambahBarisTotalRekap(t *models.TabelLaporan, total map[string]*totalRekap) {
	var masuk, keluar totalRekap
	for _, kel := range urutanKelompokRekap {
		tt := total[kel]
		if tt == nil {
			tt = &totalRekap{}
		}
		if warnaKelompokRekap[kel] == WarnaIn {
			masuk.pcs += tt.pcs
			masuk.berat += tt.berat
		} else {
			keluar.pcs += tt.pcs
			keluar.berat += tt.berat
		}
		isiBarisTotal(t, "TOTAL "+labelKelompokRekap[kel], tt, warnaKelompokRekap[kel])
	}
	isiBarisTotal(t, "TOTAL IN (semua)", &masuk, WarnaIn)
	isiBarisTotal(t, "TOTAL OUT (semua)", &keluar, WarnaJual)
}

func isiBarisTotal(t *models.TabelLaporan, label string, tt *totalRekap, warna string) {
	b := make([]interface{}, len(t.Kolom))
	b[0] = label
	// kolom pcs dan berat dicari dari tipe: "angka" lalu "gram"
	for j, tp := range t.Tipe {
		switch tp {
		case "angka":
			b[j] = tt.pcs
		case "gram":
			b[j] = tt.berat
		}
	}
	t.Baris = append(t.Baris, b)
	t.Warna = append(t.Warna, warna)
	t.Tebal = append(t.Tebal, len(t.Baris)-1)
}

// TabelBulananBarang: rekap per tanggal dan jenis (pcs dan berat), berwarna, dengan total per jenis untuk seluruh periode.
func TabelBulananBarang(db *sql.DB, dari, sampai, loc string) (models.TabelLaporan, error) {
	t := models.TabelLaporan{
		Kode:  "bulanan_barang",
		Judul: "Barang In dan Out (rekap per hari)",
		Kolom: []string{"Tanggal", "Jenis", "Pcs", "Berat (g)"},
		Tipe:  []string{"teks", "teks", "angka", "gram"},
	}
	q := `SELECT m.transaction_date, ` + sqlKelompokRekap + ` AS kel, SUM(m.qty), SUM(m.weight_gram * m.qty)
	      FROM stock_movements m
	      WHERE m.is_void = FALSE AND m.transaction_date BETWEEN ? AND ?` + sqlSyaratRekap
	args := []interface{}{dari, sampai}
	if loc != "" {
		q += " AND m.location_id = ?"
		args = append(args, loc)
	}
	q += " GROUP BY m.transaction_date, kel ORDER BY m.transaction_date, FIELD(kel,'beli','talangan','jual','penadah')"
	rows, err := db.Query(q, args...)
	if err != nil {
		return t, err
	}
	defer rows.Close()

	total := map[string]*totalRekap{}
	for rows.Next() {
		var tgl time.Time
		var kel string
		var pcs, berat float64
		if err := rows.Scan(&tgl, &kel, &pcs, &berat); err != nil {
			return t, err
		}
		tambahTotal(total, kel, pcs, berat)
		t.Baris = append(t.Baris, []interface{}{fmtTgl(tgl), labelKelompokRekap[kel], pcs, berat})
		t.Warna = append(t.Warna, warnaKelompokRekap[kel])
	}
	if err := rows.Err(); err != nil {
		return t, err
	}
	tambahBarisTotalRekap(&t, total)
	return t, nil
}

type tahapProgress struct {
	kelompok, warna, tahap, sql string
	args                        int // jumlah parameter tanggal (dari, sampai) yang dibutuhkan: 0 atau 2
}

// TabelProgressProduksi: progress cuci, lebur, dan service. Baris "saat ini" adalah kondisi sekarang;
// baris "periode" menghitung kejadian pada rentang tanggal.
func TabelProgressProduksi(db *sql.DB, dari, sampai string) (models.TabelLaporan, error) {
	t := models.TabelLaporan{
		Kode:  "progress_produksi",
		Judul: "Progress Cuci, Lebur, dan Service",
		Kolom: []string{"Proses", "Tahap", "Pcs", "Berat (g)"},
		Tipe:  []string{"teks", "teks", "angka", "gram"},
	}
	tahap := []tahapProgress{
		{"Cuci", WarnaCuci, "Di antrean (saat ini)",
			`SELECT COUNT(*), IFNULL(SUM(i.weight_gram),0) FROM washing_queue_items q JOIN items i ON i.id = q.item_id
			 WHERE i.is_void = FALSE AND i.status = 'cuci' AND i.washing_job_id IS NULL`, 0},
		{"Cuci", WarnaCuci, "Sedang di pencuci (saat ini)",
			`SELECT COUNT(*), IFNULL(SUM(IFNULL(x.weight_before, i.weight_gram)),0) FROM items i
			 JOIN washing_jobs w ON w.id = i.washing_job_id AND w.is_void = FALSE
			 LEFT JOIN washing_job_items x ON x.job_id = w.id AND x.item_id = i.id
			 WHERE i.is_void = FALSE AND i.status = 'cuci' AND x.weight_before IS NOT NULL`, 0},
		{"Cuci", WarnaCuci, "Dikirim ke pencuci (periode)",
			`SELECT COUNT(*), IFNULL(SUM(x.weight_before),0) FROM washing_job_items x
			 JOIN washing_jobs w ON w.id = x.job_id AND w.is_void = FALSE
			 WHERE x.sent_date BETWEEN ? AND ?`, 2},
		{"Cuci", WarnaCuci, "Selesai dan diterima back office (periode)",
			`SELECT IFNULL(SUM(m.qty),0), IFNULL(SUM(m.weight_gram * m.qty),0) FROM stock_movements m
			 WHERE m.is_void = FALSE AND m.category = 'cucian' AND m.transaction_date BETWEEN ? AND ?`, 2},

		{"Lebur", WarnaLebur, "Di antrean (saat ini)",
			`SELECT COUNT(*), IFNULL(SUM(i.weight_gram),0) FROM melt_queue_items q JOIN items i ON i.id = q.item_id
			 WHERE i.is_void = FALSE AND i.status = 'lebur' AND i.melt_id IS NULL`, 0},
		{"Lebur", WarnaLebur, "Sedang dilebur (saat ini)",
			`SELECT IFNULL(SUM(item_count),0), IFNULL(SUM(source_weight),0) FROM melt_batches WHERE is_void = FALSE AND status = 'proses'`, 0},
		{"Lebur", WarnaLebur, "Batch lebur dimulai (periode)",
			`SELECT IFNULL(SUM(item_count),0), IFNULL(SUM(source_weight),0) FROM melt_batches
			 WHERE is_void = FALSE AND start_date BETWEEN ? AND ?`, 2},
		{"Lebur", WarnaLebur, "Leburan kotor dicatat (periode)",
			`SELECT COUNT(*), IFNULL(SUM(leburan_weight),0) FROM melt_batches
			 WHERE is_void = FALSE AND leburan_date BETWEEN ? AND ?`, 2},
		{"Lebur", WarnaLebur, "Cukim dicatat (periode)",
			`SELECT COUNT(*), IFNULL(SUM(cukim_weight),0) FROM melt_batches
			 WHERE is_void = FALSE AND cukim_date BETWEEN ? AND ?`, 2},

		{"Service", WarnaService, "Masih berjalan (saat ini)",
			`SELECT COUNT(*), IFNULL(SUM(weight_gram),0) FROM service_jobs WHERE is_void = FALSE AND status <> 'diambil'`, 0},
		{"Service", WarnaService, "Diterima dari pelanggan (periode)", sqlServicePeriode("received_date"), 2},
		{"Service", WarnaService, "Dikirim ke back office (periode)", sqlServicePeriode("sent_bo_date"), 2},
		{"Service", WarnaService, "Diterima back office (periode)", sqlServicePeriode("arrived_bo_date"), 2},
		{"Service", WarnaService, "Mulai diservis (periode)", sqlServicePeriode("service_start_date"), 2},
		{"Service", WarnaService, "Selesai diservis (periode)", sqlServicePeriode("service_end_date"), 2},
		{"Service", WarnaService, "Kembali ke back office (periode)", sqlServicePeriode("returned_bo_date"), 2},
		{"Service", WarnaService, "Diambil pelanggan (periode)", sqlServicePeriode("pickup_date"), 2},
	}
	for _, p := range tahap {
		var pcs, berat float64
		var args []interface{}
		if p.args == 2 {
			args = []interface{}{dari, sampai}
		}
		if err := db.QueryRow(p.sql, args...).Scan(&pcs, &berat); err != nil {
			return t, fmt.Errorf("progress %s %s: %w", p.kelompok, p.tahap, err)
		}
		t.Baris = append(t.Baris, []interface{}{p.kelompok, p.tahap, pcs, berat})
		t.Warna = append(t.Warna, p.warna)
	}
	return t, nil
}

func sqlServicePeriode(kolom string) string {
	return `SELECT COUNT(*), IFNULL(SUM(weight_gram),0) FROM service_jobs WHERE is_void = FALSE AND ` + kolom + ` BETWEEN ? AND ?`
}
