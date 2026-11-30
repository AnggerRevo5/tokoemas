package services

import (
	"bytes"
	"testing"

	"toko-emas/models"
)

func TestWarnaLaporan(t *testing.T) {
	if WarnaLaporanHex(WarnaIn) != "#FDE2E2" || WarnaLaporanHex(WarnaJual) != "#DCEBFF" || WarnaLaporanHex(WarnaPenadah) != "#FFF4C2" {
		t.Error("warna in/jual/penadah salah")
	}
	if WarnaLaporanHex("") != "" || WarnaLaporanHex("tidakada") != "" {
		t.Error("warna kosong atau tak dikenal harus string kosong")
	}
	// progress tidak boleh memakai warna yang sama dengan in/out
	for _, w := range []string{WarnaCuci, WarnaLebur, WarnaService} {
		if w == WarnaIn || w == WarnaJual || w == WarnaPenadah {
			t.Errorf("warna progress %s bentrok dengan in/out", w)
		}
	}
}

func TestPDFLaporanBerwarna(t *testing.T) {
	tb := models.TabelLaporan{
		Kode: "x", Judul: "Uji", Kolom: []string{"Jenis", "Pcs", "Berat (g)"}, Tipe: []string{"teks", "angka", "gram"},
		Baris: [][]interface{}{{"a", 1.0, 2.5}, {"b", 2.0, 3.0}, {"TOTAL", 3.0, 5.5}},
		Warna: []string{WarnaIn, WarnaJual, WarnaPenadah}, Tebal: []int{2},
	}
	var buf bytes.Buffer
	if err := BuatPDF("2026-12-01", "2026-12-01", "uji", []models.TabelLaporan{tb}).Output(&buf); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(buf.Bytes(), []byte("%PDF")) {
		t.Error("bukan PDF")
	}
}

func TestPDFPapanKolomBarisBaru(t *testing.T) {
	tb := models.TabelLaporan{
		Kode: "progress_cuci", Judul: "Progress Cuci",
		Kolom: []string{"Tanggal", "Di antrean (2)", "Dikirim ke pencuci (1)"}, Tipe: []string{"teks", "teks", "teks"},
		Baris: [][]interface{}{
			{"30/11/2026", "BRG-0201 cincin 18K - 2.5 g\nBRG-0202 gelang 16K - 3 g", "BRG-0120 kalung 17K - 4 g (Pak Adip)"},
			{"Tanpa tanggal", nil, nil},
			{"Total berat", "5.5 g", "4 g"},
		},
		Warna: []string{WarnaCuci, WarnaCuci, WarnaCuci}, Tebal: []int{2},
	}
	var buf bytes.Buffer
	if err := BuatPDF("2026-11-30", "2026-11-30", "uji", []models.TabelLaporan{tb}).Output(&buf); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(buf.Bytes(), []byte("%PDF")) {
		t.Error("bukan PDF")
	}
}

func TestKodeLokasi(t *testing.T) {
	cases := map[string]string{
		"Kepanjen": "KPJ", "Toko Kepanjen": "KPJ", "Mall Dinoyo": "DNY", "Back Office": "BO", "BO": "BO",
		"Pecinan": "PCN", "": "?",
	}
	for in, want := range cases {
		if got := KodeLokasi(in); got != want {
			t.Errorf("KodeLokasi(%q) = %q, seharusnya %q", in, got, want)
		}
	}
}

func TestDenganAsal(t *testing.T) {
	k := kueriPapan{sql: "SELECT 1 FROM items i WHERE i.x = ? ORDER BY i.id", args: []interface{}{"a"}}
	if g := denganAsal(k, "", "i.origin_location_id"); g.sql != k.sql || len(g.args) != 1 {
		t.Error("tanpa lokasi query tidak boleh berubah")
	}
	g := denganAsal(k, "3", "i.origin_location_id")
	want := "SELECT 1 FROM items i WHERE i.x = ? AND i.origin_location_id = ? ORDER BY i.id"
	if g.sql != want || len(g.args) != 2 || g.args[0] != "a" || g.args[1] != "3" {
		t.Errorf("hasil salah: %q %v", g.sql, g.args)
	}
	if len(k.args) != 1 {
		t.Error("argumen asli tidak boleh berubah")
	}
}
