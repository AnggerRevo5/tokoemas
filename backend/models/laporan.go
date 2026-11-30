package models

type TabelLaporan struct {
	Kode  string          `json:"kode"`
	Judul string          `json:"judul"`
	Kolom []string        `json:"kolom"`
	Tipe  []string        `json:"tipe"`
	Baris [][]interface{} `json:"baris"`
	Tebal []int           `json:"tebal"`
	// Warna: warna latar tiap baris (sejajar dengan Baris; kosong = tanpa warna). Nilai: merah, biru, kuning, hijau, ungu, abu.
	Warna []string `json:"warna,omitempty"`
}
