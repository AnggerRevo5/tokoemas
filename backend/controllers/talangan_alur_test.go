package controllers

import (
	"fmt"
	"net/http"
	"testing"
)

// masukUji mencatat satu talangan MASUK lewat API dan mengembalikan id-nya.
func masukUji(t *testing.T, a akunUji, harga int64) int {
	t.Helper()
	db := dbUji(t)
	r := mesinTalangan(db, "cabang", a.User, a.Toko)
	body := fmt.Sprintf(`{"bp_id":%d,"nama_barang":"Gelang uji","jenis":"perhiasan","karat":"18K","berat":4.5,"harga_beli":%d}`, a.BPID, harga)
	w := panggil(r, "POST", "/talangan", body)
	if w.Code != http.StatusCreated {
		t.Fatalf("buat masuk: %d %s", w.Code, w.Body.String())
	}
	var res struct{ ID int }
	jsonKe(t, w, &res)
	return res.ID
}

func statusTalangan(t *testing.T, id int) string {
	t.Helper()
	db := dbUji(t)
	var s string
	db.QueryRow("SELECT status FROM talangan_barang WHERE id = ?", id).Scan(&s)
	return s
}

func TestTalanganAlurHanyaRoleYangBerhak(t *testing.T) {
	// db nil: penolakan role harus terjadi sebelum menyentuh database
	cek := func(role, path string, harapan int) {
		r := mesinTalangan(nil, role, 1, 1)
		if w := panggil(r, "POST", path, `{}`); w.Code != harapan {
			t.Errorf("%s %s: kode %d, seharusnya %d", role, path, w.Code, harapan)
		}
	}
	cek("cabang", "/talangan/1/kirim-bo", http.StatusForbidden)
	cek("owner", "/talangan/1/kirim-bo", http.StatusForbidden)
	cek("pj", "/talangan/1/terima-bo", http.StatusForbidden)
	cek("cabang", "/talangan/1/terima-bo", http.StatusForbidden)
	cek("cabang", "/talangan/keluar", http.StatusForbidden)
	cek("owner", "/talangan/keluar", http.StatusForbidden)
}

func TestTalanganMasukLangsungDiBO(t *testing.T) {
	db := dbUji(t)
	a := akunDariDB(t, db)
	id := masukUji(t, a, 2000000)
	if s := statusTalangan(t, id); s != "DI_BO" {
		t.Fatalf("status = %s, seharusnya DI_BO", s)
	}
	pj := mesinTalangan(db, "pj", a.User, 0)
	owner := mesinTalangan(db, "owner", a.User, 0)
	// langkah manual lama tidak berlaku lagi
	if w := panggil(pj, "POST", fmt.Sprintf("/talangan/%d/kirim-bo", id), `{}`); w.Code != http.StatusConflict {
		t.Errorf("kirim-bo: kode %d, seharusnya 409", w.Code)
	}
	if w := panggil(owner, "POST", fmt.Sprintf("/talangan/%d/terima-bo", id), `{}`); w.Code != http.StatusConflict {
		t.Errorf("terima-bo: kode %d, seharusnya 409", w.Code)
	}
	var stokID, boItem, tgn int
	var statusItem, kondisi string
	var harga int64
	db.QueryRow("SELECT IFNULL(stok_id,0) FROM talangan_barang WHERE id = ?", id).Scan(&stokID)
	if err := db.QueryRow("SELECT location_id, status, kondisi, CAST(harga_beli AS SIGNED), IFNULL(talangan_id,0) FROM items WHERE id = ?", stokID).
		Scan(&boItem, &statusItem, &kondisi, &harga, &tgn); err != nil {
		t.Fatalf("barang BO tidak dibuat: %v", err)
	}
	if boItem != a.BO || statusItem != "tersedia" || tgn != id || harga != 2000000 {
		t.Errorf("item BO salah: lokasi %d status %s talangan_id %d harga %d", boItem, statusItem, tgn, harga)
	}
	var mv int
	db.QueryRow("SELECT COUNT(*) FROM stock_movements WHERE item_id = ? AND direction='in' AND location_id = ?", stokID, a.BO).Scan(&mv)
	if mv != 1 {
		t.Errorf("gerak stok masuk BO = %d", mv)
	}
	var log int
	db.QueryRow("SELECT COUNT(*) FROM talangan_status_log WHERE talangan_id = ?", id).Scan(&log)
	if log != 3 { // TALANGAN, KIRIM_BO, DI_BO
		t.Errorf("baris log = %d, seharusnya 3", log)
	}
}

func TestTalanganKeluarCreate(t *testing.T) {
	db := dbUji(t)
	a := akunDariDB(t, db)
	id := keluarTercatatUji(t, a, 3000000)
	var arah, status string
	var stokID int
	db.QueryRow("SELECT arah, status, IFNULL(stok_id,0) FROM talangan_barang WHERE id = ?", id).Scan(&arah, &status, &stokID)
	if arah != "KELUAR" || status != "DI_BO" || stokID == 0 {
		t.Fatalf("barang kembali harus langsung masuk stok BO tanpa konfirmasi owner: %s %s stok %d", arah, status, stokID)
	}
	var loc, tgn int
	var st string
	db.QueryRow("SELECT location_id, status, IFNULL(talangan_id,0) FROM items WHERE id = ?", stokID).Scan(&loc, &st, &tgn)
	if loc != a.BO || st != "tersedia" || tgn != 0 {
		t.Errorf("barang kita di BO harus stok biasa: lokasi %d status %s talangan_id %d", loc, st, tgn)
	}
	pj := mesinTalangan(db, "pj", a.User, 0)
	tukar := fmt.Sprintf(`{"bp_id":%d,"masuk_ids":[],"keluar_ids":[%d]}`, a.BPID, id)
	if w := panggil(pj, "POST", "/talangan/tukar", tukar); w.Code != http.StatusCreated {
		t.Errorf("tukar barang keluar: kode %d (%s)", w.Code, w.Body.String())
	}
}

// "sambung ke cuci" dihapus: alur cuci dari BO sudah ada, tidak perlu tombol terpisah di Talangan
func TestEndpointProsesTalanganSudahDihapus(t *testing.T) {
	r := mesinTalangan(nil, "owner", 1, 0)
	if w := panggil(r, "POST", "/talangan/1/proses", `{"jenis":"cuci"}`); w.Code != http.StatusNotFound {
		t.Errorf("kode %d, seharusnya 404", w.Code)
	}
}
