package controllers

import (
	"database/sql"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"toko-emas/middleware"
	"toko-emas/services"
	"toko-emas/utils"
)

// BarangKeteranganReq adalah payload untuk BarangKeterangan.
type BarangKeteranganReq struct {
	Note string `json:"note" binding:"max=200"`
}

// BarangKeterangan: mengubah keterangan (note) satu barang saja; kolom lain tidak tersentuh.
// Akun cabang hanya boleh untuk barang yang ada di tokonya, berasal dari tokonya, atau sedang dikirim ke tokonya.
// Perubahan tercatat di audit dengan keterangan lama dan baru.
func BarangKeterangan(db *sql.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		cl, ok := middleware.HanyaPeran(c, "cabang", "super_admin")
		if !ok {
			return
		}
		id, ok := utils.IDParam(c)
		if !ok {
			return
		}
		var req BarangKeteranganReq
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "keterangan maksimal 200 karakter"})
			return
		}
		note := strings.TrimSpace(req.Note)

		tx, err := db.Begin()
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		defer tx.Rollback()

		var lama string
		var lok, asal, tujuan int
		err = tx.QueryRow(
			`SELECT IFNULL(note,''), location_id, origin_location_id, IFNULL(kirim_ke_location_id,0)
			 FROM items WHERE id = ? AND is_void = FALSE FOR UPDATE`, id).Scan(&lama, &lok, &asal, &tujuan)
		if err == sql.ErrNoRows {
			c.JSON(http.StatusNotFound, gin.H{"error": "barang tidak ditemukan"})
			return
		}
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		if cl.Role == "cabang" && lok != cl.LocationID && asal != cl.LocationID && tujuan != cl.LocationID {
			c.JSON(http.StatusForbidden, gin.H{"error": "barang ini bukan milik toko Anda"})
			return
		}
		if note == lama {
			c.JSON(http.StatusOK, gin.H{"message": "keterangan tidak berubah"})
			return
		}
		if _, err := tx.Exec("UPDATE items SET note = ? WHERE id = ?", utils.StrNull(note), id); err != nil {
			utils.Gagal(c, err)
			return
		}
		services.CatatPerubahan(tx, middleware.Meta(c), "barang_keterangan", "items", int64(id),
			gin.H{"note": lama}, gin.H{"note": note})
		if err := tx.Commit(); err != nil {
			utils.Gagal(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"message": "keterangan disimpan"})
	}
}
