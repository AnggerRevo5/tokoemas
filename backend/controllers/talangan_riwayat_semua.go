package controllers

import (
	"database/sql"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"toko-emas/models"
	"toko-emas/utils"
)

type barisRiwayatTalangan struct {
	TalanganID int       `json:"talangan_id"`
	Waktu      time.Time `json:"waktu"` // saat barang menjadi LUNAS
	Arah       string    `json:"arah"`
	Nama       string    `json:"nama_barang"`
	Berat      float64   `json:"berat"`
	Kadar      string    `json:"kadar"`
	Harga      int64     `json:"harga_beli"`
	BP         string    `json:"bp"`
	TukarID    int       `json:"tukar_id"`
	Oleh       string    `json:"oleh"`
}

// TalanganRiwayatSemua: riwayat talangan yang sudah selesai, satu baris per barang (status LUNAS), terbaru di atas.
// Barang yang masih berproses tidak tampil di sini (dipantau di menu Talangan).
// Filter: dari, sampai (tanggal lunas), arah (MASUK = barang BP yang diantar, KELUAR = barang kita yang kembali), bp_id, q.
// Akun cabang hanya melihat catatan tokonya sendiri.
func TalanganRiwayatSemua(db *sql.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		cl := c.MustGet("claims").(*models.Claims)
		if cl.Role != "cabang" && cl.Role != "owner" && cl.Role != "pj" && cl.Role != "super_admin" {
			c.JSON(http.StatusForbidden, gin.H{"error": "tidak punya akses"})
			return
		}
		q := `SELECT t.id, s.waktu, t.arah, t.nama_barang, t.berat, IFNULL(t.kadar,''), CAST(t.harga_beli AS SIGNED),
		        bp.nama, IFNULL(t.tukar_id,0), IFNULL(u.username,'')
		      FROM talangan_barang t
		      JOIN bp_cabang bp ON bp.id = t.cabang_pemilik_id
		      JOIN talangan_status_log s ON s.id = (SELECT MAX(s2.id) FROM talangan_status_log s2 WHERE s2.talangan_id = t.id AND s2.ke = 'LUNAS')
		      LEFT JOIN users u ON u.id = s.oleh
		      WHERE t.status = 'LUNAS'`
		args := []interface{}{}
		if cl.Role == "cabang" {
			q += " AND t.toko_input_id = ?"
			args = append(args, cl.LocationID)
		}
		if v := c.Query("dari"); v != "" {
			q += " AND s.waktu >= ?"
			args = append(args, v)
		}
		if v := c.Query("sampai"); v != "" {
			q += " AND s.waktu < DATE_ADD(?, INTERVAL 1 DAY)"
			args = append(args, v)
		}
		if v := c.Query("arah"); v == "MASUK" || v == "KELUAR" {
			q += " AND t.arah = ?"
			args = append(args, v)
		}
		if v := c.Query("bp_id"); v != "" {
			q += " AND t.cabang_pemilik_id = ?"
			args = append(args, v)
		}
		if v := c.Query("q"); v != "" {
			q += " AND (t.nama_barang LIKE ? OR bp.nama LIKE ?)"
			like := "%" + v + "%"
			args = append(args, like, like)
		}
		q += " ORDER BY s.id DESC LIMIT 500"
		rows, err := db.Query(q, args...)
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		defer rows.Close()
		hasil := []barisRiwayatTalangan{}
		for rows.Next() {
			var b barisRiwayatTalangan
			var w sql.NullTime
			if err := rows.Scan(&b.TalanganID, &w, &b.Arah, &b.Nama, &b.Berat, &b.Kadar, &b.Harga, &b.BP, &b.TukarID, &b.Oleh); err != nil {
				utils.Gagal(c, err)
				return
			}
			b.Waktu = w.Time
			hasil = append(hasil, b)
		}
		c.JSON(http.StatusOK, hasil)
	}
}
