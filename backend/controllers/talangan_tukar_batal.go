package controllers

import (
	"fmt"
	"net/http"
	"time"

	"database/sql"

	"github.com/gin-gonic/gin"

	"toko-emas/middleware"
	"toko-emas/services"
	"toko-emas/utils"
)

// TukarBatal: PJ membatalkan penukaran yang uangnya belum dibayar. Semua barang kembali DI_BO (seperti sebelum ditukar),
// barang BP kembali jadi stok BO, dan baris penukaran dihapus. Jejaknya tetap di audit, log status, dan riwayat stok.
func TukarBatal(db *sql.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		cl, ok := middleware.HanyaPeran(c, "pj", "super_admin")
		if !ok {
			return
		}
		id, ok := utils.IDParam(c)
		if !ok {
			return
		}
		tx, err := db.Begin()
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		defer tx.Rollback()
		t, ok := kunciTukar(c, tx, id)
		if !ok {
			return
		}
		if t.StatusUang != uangBelum {
			konflikUang(c, t, uangBelum)
			return
		}
		boID, ok := idBOTx(c, tx)
		if !ok {
			return
		}
		type butir struct {
			id, stok int
			arah, nama string
		}
		rows, err := tx.Query(
			`SELECT b.id, b.arah, b.nama_barang, IFNULL(b.stok_id,0) FROM talangan_tukar_item i
			 JOIN talangan_barang b ON b.id = i.barang_id WHERE i.tukar_id = ? ORDER BY b.id FOR UPDATE`, id)
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		var list []butir
		for rows.Next() {
			var b butir
			if err := rows.Scan(&b.id, &b.arah, &b.nama, &b.stok); err != nil {
				rows.Close()
				utils.Gagal(c, err)
				return
			}
			list = append(list, b)
		}
		rows.Close()

		tgl := time.Now().Format("2006-01-02")
		for _, b := range list {
			// hanya barang yang masih DIHITUNG di penukaran ini yang boleh dikembalikan
			res, err := tx.Exec("UPDATE talangan_barang SET status = ?, tukar_id = NULL WHERE id = ? AND tukar_id = ? AND status = ?",
				services.StDiBO, b.id, id, services.StDihitung)
			if err != nil {
				utils.Gagal(c, err)
				return
			}
			if n, _ := res.RowsAffected(); n != 1 {
				c.JSON(http.StatusConflict, gin.H{"error": fmt.Sprintf("%s tidak lagi berstatus DIHITUNG, penukaran tidak bisa dibatalkan", b.nama)})
				return
			}
			if err := services.CatatStatus(tx, b.id, services.StDihitung, services.StDiBO, cl.UserID, fmt.Sprintf("penukaran #%d dibatalkan", id)); err != nil {
				utils.Gagal(c, err)
				return
			}
			if b.arah != services.ArahMasuk {
				continue
			}
			if _, err := tx.Exec("UPDATE items SET is_void = FALSE, void_reason = NULL, bp_nama = NULL WHERE id = ?", b.stok); err != nil {
				utils.Gagal(c, err)
				return
			}
			if _, err := tx.Exec(services.SQLStokItem, boID, "in", "talangan_tukar", b.nama, 0, "",
				fmt.Sprintf("Kembali ke stok BO (penukaran #%d dibatalkan)", id), tgl, cl.UserID, b.stok); err != nil {
				utils.Gagal(c, err)
				return
			}
		}
		if _, err := tx.Exec("DELETE FROM talangan_tukar_item WHERE tukar_id = ?", id); err != nil {
			utils.Gagal(c, err)
			return
		}
		if _, err := tx.Exec("DELETE FROM talangan_tukar WHERE id = ?", id); err != nil {
			utils.Gagal(c, err)
			return
		}
		services.CatatAudit(tx, middleware.Meta(c), "talangan_tukar_batal", "talangan_tukar", int64(id),
			gin.H{"bp": t.BP, "saldo": t.Saldo, "jumlah_barang": len(list)})
		if err := tx.Commit(); err != nil {
			utils.Gagal(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"message": fmt.Sprintf("Penukaran #%d dengan %s dibatalkan, %d barang kembali ke talangan", id, t.BP, len(list))})
	}
}
