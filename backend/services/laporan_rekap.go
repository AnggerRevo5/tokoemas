package services

import (
	"database/sql"
	"fmt"
	"sort"
	"strings"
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
		Judul: "Barang IN dan OUT",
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

// itemPapan: satu barang pada papan kolom progress.
type itemPapan struct {
	teks  string
	berat float64
	tgl   string // tanggal masuk ke tahap (YYYY-MM-DD); kosong bila tidak tercatat
}

type kueriPapan struct {
	sql  string
	args []interface{}
}

// ambilItemPapan menjalankan query dengan kolom: no, nama, kadar, berat, tanggal (boleh NULL), keterangan.
func ambilItemPapan(db *sql.DB, k kueriPapan) ([]itemPapan, error) {
	rows, err := db.Query(k.sql, k.args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []itemPapan
	for rows.Next() {
		var no, nama, karat, ket string
		var berat float64
		var tgl sql.NullTime
		if err := rows.Scan(&no, &nama, &karat, &berat, &tgl, &ket); err != nil {
			return nil, err
		}
		teks := nama
		if no != "" {
			teks = no + " " + nama
		}
		if karat != "" {
			teks += " " + karat
		}
		teks += " - " + teksGram(berat)
		if ket != "" {
			teks += " (" + ket + ")"
		}
		tanggal := ""
		if tgl.Valid {
			tanggal = tgl.Time.Format("2006-01-02")
		}
		out = append(out, itemPapan{teks: teks, berat: berat, tgl: tanggal})
	}
	return out, rows.Err()
}

func kumpulkan(db *sql.DB, kueri []kueriPapan) ([]itemPapan, error) {
	var hasil []itemPapan
	for _, k := range kueri {
		x, err := ambilItemPapan(db, k)
		if err != nil {
			return nil, err
		}
		hasil = append(hasil, x...)
	}
	return hasil, nil
}

// papanKolom menyusun tabel "papan kolom": kolom pertama Tanggal, lalu satu kolom per tahap. Tiap baris mewakili satu tanggal
// masuk ke tahap; barang pada tahap dan tanggal itu ditumpuk dalam satu sel (dipisah baris baru). Barang tanpa tanggal masuk ke
// baris "Tanpa tanggal". Header memuat jumlah barang dan baris terakhir memuat total berat per kolom.
func papanKolom(db *sql.DB, kode, judul, warna string, tahap []string, sumber [][]kueriPapan) (models.TabelLaporan, error) {
	t := models.TabelLaporan{Kode: kode, Judul: judul, Kolom: []string{"Tanggal"}, Tipe: []string{"teks"}}
	isi := make([][]itemPapan, len(tahap))
	tanggal := map[string]bool{}
	adaTanpa := false
	for i, nama := range tahap {
		x, err := kumpulkan(db, sumber[i])
		if err != nil {
			return t, fmt.Errorf("tahap %s: %w", nama, err)
		}
		isi[i] = x
		t.Kolom = append(t.Kolom, fmt.Sprintf("%s (%d)", nama, len(x)))
		t.Tipe = append(t.Tipe, "teks")
		for _, it := range x {
			if it.tgl == "" {
				adaTanpa = true
			} else {
				tanggal[it.tgl] = true
			}
		}
	}
	urut := make([]string, 0, len(tanggal))
	for d := range tanggal {
		urut = append(urut, d)
	}
	sort.Strings(urut)
	if adaTanpa {
		urut = append(urut, "")
	}
	for _, d := range urut {
		label := "Tanpa tanggal"
		if d != "" {
			if tt, err := time.Parse("2006-01-02", d); err == nil {
				label = tt.Format("02/01/2006")
			}
		}
		baris := make([]interface{}, len(tahap)+1)
		baris[0] = label
		for i := range tahap {
			var teks []string
			for _, it := range isi[i] {
				if it.tgl == d {
					teks = append(teks, it.teks)
				}
			}
			if len(teks) > 0 {
				baris[i+1] = strings.Join(teks, "\n")
			}
		}
		t.Baris = append(t.Baris, baris)
		t.Warna = append(t.Warna, warna)
	}
	total := make([]interface{}, len(tahap)+1)
	total[0] = "Total berat"
	for i := range tahap {
		var b float64
		for _, it := range isi[i] {
			b += it.berat
		}
		total[i+1] = teksGram(b)
	}
	t.Baris = append(t.Baris, total)
	t.Warna = append(t.Warna, warna)
	t.Tebal = append(t.Tebal, len(t.Baris)-1)
	return t, nil
}

// TabelProgressProduksi: progress cuci, lebur, dan service dalam tiga tabel papan kolom (satu per proses, tahapnya berbeda).
// Barang yang masih berjalan sekarang selalu tampil; barang yang sudah selesai tampil bila selesainya pada periode.
func TabelProgressProduksi(db *sql.DB, dari, sampai string) ([]models.TabelLaporan, error) {
	var hasil []models.TabelLaporan
	for _, buat := range []func(*sql.DB, string, string) (models.TabelLaporan, error){papanCuci, papanLebur, papanService} {
		t, err := buat(db, dari, sampai)
		if err != nil {
			return nil, err
		}
		hasil = append(hasil, t)
	}
	return hasil, nil
}

func papanCuci(db *sql.DB, dari, sampai string) (models.TabelLaporan, error) {
	const sudahKirim = `(x.weight_before IS NOT NULL OR (w.status = 'proses' AND NOT EXISTS (SELECT 1 FROM washing_job_items x0 WHERE x0.job_id = w.id)))`
	const dariJob = ` FROM items i
		JOIN washing_jobs w ON w.id = i.washing_job_id AND w.is_void = FALSE
		LEFT JOIN washing_job_items x ON x.job_id = w.id AND x.item_id = i.id
		WHERE i.is_void = FALSE AND i.status = 'cuci' AND `
	tahap := []string{"Di antrean", "Pekerjaan dibuat (belum dikirim)", "Dikirim ke pencuci (sedang dicuci)", "Selesai"}
	sumber := [][]kueriPapan{
		{{`SELECT IFNULL(i.item_no,''), i.item_name, IFNULL(i.karat,''), i.weight_gram, q.queued_date, ''
		   FROM washing_queue_items q JOIN items i ON i.id = q.item_id
		   WHERE i.is_void = FALSE AND i.status = 'cuci' AND i.washing_job_id IS NULL ORDER BY q.queued_date, i.id`, nil}},
		{{`SELECT IFNULL(i.item_no,''), i.item_name, IFNULL(i.karat,''), i.weight_gram, w.start_date, CONCAT('cuci #', w.id)` +
			dariJob + `NOT ` + sudahKirim + ` ORDER BY w.start_date, i.id`, nil}},
		{{`SELECT IFNULL(i.item_no,''), i.item_name, IFNULL(i.karat,''), IFNULL(x.weight_before, i.weight_gram),
		          IF(x.weight_before IS NULL, w.washer_sent_date, COALESCE(x.sent_date, w.washer_sent_date)),
		          IF(x.weight_before IS NULL, IFNULL(w.washer_name,''), COALESCE(NULLIF(x.washer_name,''), IFNULL(w.washer_name,'')))` +
			dariJob + sudahKirim + ` ORDER BY 5, i.id`, nil}},
		{
			{`SELECT IFNULL(i.item_no,''), i.item_name, IFNULL(i.karat,''), i.weight_gram, NULL, 'menunggu konfirmasi BO'
			   FROM items i WHERE i.is_void = FALSE AND i.status = 'kembali' AND i.kembali_jenis = 'cuci_selesai' ORDER BY i.id`, nil},
			{`SELECT IFNULL(i.item_no,''), i.item_name, IFNULL(i.karat,''), m.weight_gram, m.transaction_date, 'diterima BO'
			   FROM stock_movements m JOIN items i ON i.id = m.item_id
			   WHERE m.is_void = FALSE AND m.category = 'cucian' AND m.transaction_date BETWEEN ? AND ? ORDER BY m.transaction_date, m.id`,
				[]interface{}{dari, sampai}},
		},
	}
	return papanKolom(db, "progress_cuci", "Progress Cuci", WarnaCuci, tahap, sumber)
}

func papanLebur(db *sql.DB, dari, sampai string) (models.TabelLaporan, error) {
	const dariBatch = ` FROM items i JOIN melt_batches b ON b.id = i.melt_id AND b.is_void = FALSE
		WHERE i.is_void = FALSE AND i.jenis <> 'hasil_lebur' AND `
	tahap := []string{"Di antrean", "Sedang dilebur", "Leburan kotor", "Cukim (selesai)"}
	sumber := [][]kueriPapan{
		{{`SELECT IFNULL(i.item_no,''), i.item_name, IFNULL(i.karat,''), i.weight_gram, q.queued_date, ''
		   FROM melt_queue_items q JOIN items i ON i.id = q.item_id
		   WHERE i.is_void = FALSE AND i.status = 'lebur' AND i.melt_id IS NULL ORDER BY q.queued_date, i.id`, nil}},
		{{`SELECT IFNULL(i.item_no,''), i.item_name, IFNULL(i.karat,''), i.weight_gram, b.start_date, CONCAT('batch #', b.id)` +
			dariBatch + `b.status = 'proses' ORDER BY b.start_date, i.id`, nil}},
		{{`SELECT IFNULL(i.item_no,''), i.item_name, IFNULL(i.karat,''), i.weight_gram, b.leburan_date, CONCAT('batch #', b.id)` +
			dariBatch + `b.status = 'leburan_kotor' ORDER BY b.leburan_date, i.id`, nil}},
		{{`SELECT IFNULL(i.item_no,''), i.item_name, IFNULL(i.karat,''), i.weight_gram, b.cukim_date, CONCAT('batch #', b.id)` +
			dariBatch + `b.status IN ('cukim','terjual') AND b.cukim_date BETWEEN ? AND ? ORDER BY b.cukim_date, i.id`,
			[]interface{}{dari, sampai}}},
	}
	return papanKolom(db, "progress_lebur", "Progress Lebur", WarnaLebur, tahap, sumber)
}

func papanService(db *sql.DB, dari, sampai string) (models.TabelLaporan, error) {
	pilih := func(status, kolomTgl string, periode bool) kueriPapan {
		q := `SELECT IFNULL(s.job_no,''), s.item_name, IFNULL(s.karat,''), s.weight_gram, s.` + kolomTgl + `, ''
		      FROM service_jobs s WHERE s.is_void = FALSE AND s.status IN (` + status + `)`
		var args []interface{}
		if periode {
			q += ` AND s.` + kolomTgl + ` BETWEEN ? AND ?`
			args = []interface{}{dari, sampai}
		}
		return kueriPapan{q + ` ORDER BY s.` + kolomTgl + `, s.id`, args}
	}
	tahap := []string{"Diterima (di toko)", "Dikirim ke BO", "Di BO", "Diservis", "Kembali ke BO", "Dioper ke toko / siap diambil", "Diambil pelanggan"}
	sumber := [][]kueriPapan{
		{pilih(`'di_toko'`, "received_date", false)},
		{pilih(`'dikirim_bo'`, "sent_bo_date", false)},
		{pilih(`'di_bo'`, "arrived_bo_date", false)},
		{pilih(`'diproses'`, "service_start_date", false)},
		{pilih(`'kembali_bo','selesai'`, "service_end_date", false)},
		{pilih(`'dikirim_toko','siap_diambil'`, "sent_toko_date", false)},
		{pilih(`'diambil'`, "pickup_date", true)},
	}
	return papanKolom(db, "progress_service", "Progress Service", WarnaService, tahap, sumber)
}
