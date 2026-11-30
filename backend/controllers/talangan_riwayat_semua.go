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
	ID         int       `json:"id"`
	Waktu      time.Time `json:"waktu"`
	TalanganID int       `json:"talangan_id"`
	Arah       string    `json:"arah"`
	Dari       string    `json:"dari"`
	Ke         string    `json:"ke"`
	Catatan    string    `json:"catatan"`
	Oleh       string    `json:"oleh"`
	Nama       string    `json:"nama_barang"`
	Berat      float64   `json:"berat"`
	Kadar      string    `json:"kadar"`
	Harga      int64     `json:"harga_beli"`
	BP         string    `json:"bp"`
}

// TalanganRiwayatSemua: log perpindahan status semua catatan talangan (terbaru di atas).
// Filter: dari, sampai (tanggal), arah (MASUK|KELUAR), bp_id, q (nama barang, BP, atau catatan), limit.
// Akun cabang hanya melihat catatan tokonya sendiri.
func TalanganRiwayatSemua(db *sql.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		cl := c.MustGet("claims").(*models.Claims)
		if cl.Role != "cabang" && cl.Role != "owner" && cl.Role != "pj" && cl.Role != "super_admin" {
			c.JSON(http.StatusForbidden, gin.H{"error": "tidak punya akses"})
			return
		}
		q := `SELECT s.id, s.waktu, t.id, t.arah, s.dari, s.ke, IFNULL(s.catatan,''), IFNULL(u.username,''),
		        t.nama_barang, t.berat, IFNULL(t.kadar,''), CAST(t.harga_beli AS SIGNED), bp.nama
		      FROM talangan_status_log s
		      JOIN talangan_barang t ON t.id = s.talangan_id
		      JOIN bp_cabang bp ON bp.id = t.cabang_pemilik_id
		      LEFT JOIN users u ON u.id = s.oleh
		      WHERE 1=1`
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
			q += " AND (t.nama_barang LIKE ? OR bp.nama LIKE ? OR s.catatan LIKE ?)"
			like := "%" + v + "%"
			args = append(args, like, like, like)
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
			if err := rows.Scan(&b.ID, &w, &b.TalanganID, &b.Arah, &b.Dari, &b.Ke, &b.Catatan, &b.Oleh,
				&b.Nama, &b.Berat, &b.Kadar, &b.Harga, &b.BP); err != nil {
				utils.Gagal(c, err)
				return
			}
			b.Waktu = w.Time
			hasil = append(hasil, b)
		}
		c.JSON(http.StatusOK, hasil)
	}
}
