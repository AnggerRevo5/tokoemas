package controllers

import (
	"database/sql"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"toko-emas/middleware"
	"toko-emas/services"
	"toko-emas/utils"
)

// CuciLaporanPDF: laporan cuci dalam PDF (template: nama barang, jumlah, kadar, berat, total, rincian kadar muda/tua).
//
//	bagian=antrean: barang di antrean cuci (opsional ids=1,2,3 untuk barang terpilih saja); pencuci belum ada.
//	bagian=proses : barang yang sedang di pencuci, satu lembar per pencuci dan tanggal kirim (opsional job_id).
func CuciLaporanPDF(db *sql.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		cl, ok := middleware.HanyaPeran(c, "pj", "owner", "super_admin")
		if !ok {
			return
		}
		wib, _ := time.LoadLocation("Asia/Jakarta")
		sekarang := time.Now().In(wib)

		var halaman []services.HalamanLaporanCuci
		var nama string
		switch c.Query("bagian") {
		case "antrean":
			q := `SELECT IFNULL(i.item_no,''), i.item_name, IFNULL(i.karat,''), i.weight_gram
			      FROM washing_queue_items q JOIN items i ON i.id = q.item_id
			      WHERE i.is_void = FALSE AND i.status = 'cuci' AND i.washing_job_id IS NULL`
			args := []interface{}{}
			if v := strings.TrimSpace(c.Query("ids")); v != "" {
				var ids []interface{}
				for _, s := range strings.Split(v, ",") {
					n, err := strconv.Atoi(strings.TrimSpace(s))
					if err != nil || n <= 0 {
						c.JSON(http.StatusBadRequest, gin.H{"error": "daftar barang tidak valid"})
						return
					}
					ids = append(ids, n)
				}
				if len(ids) > 500 {
					c.JSON(http.StatusBadRequest, gin.H{"error": "maksimal 500 barang"})
					return
				}
				q += " AND i.id IN (" + utils.Placeholders(len(ids)) + ")"
				args = append(args, ids...)
			}
			q += " ORDER BY q.queued_date, q.created_at, i.id"
			rows, err := db.Query(q, args...)
			if err != nil {
				utils.Gagal(c, err)
				return
			}
			defer rows.Close()
			h := services.HalamanLaporanCuci{Judul: "LAPORAN CUCI (ANTREAN)", Tanggal: sekarang}
			for rows.Next() {
				var no, nm, karat string
				var berat float64
				if err := rows.Scan(&no, &nm, &karat, &berat); err != nil {
					utils.Gagal(c, err)
					return
				}
				h.Baris = append(h.Baris, services.BarisLaporanCuci{Nama: namaBarisCuci(no, nm), Kadar: karat, Jumlah: 1, Berat: berat})
			}
			if len(h.Baris) == 0 {
				c.JSON(http.StatusNotFound, gin.H{"error": "tidak ada barang di antrean cuci"})
				return
			}
			halaman = append(halaman, h)
			nama = "laporan_cuci_antrean_" + sekarang.Format("2006-01-02") + ".pdf"

		case "proses":
			q := `SELECT IFNULL(i.item_no,''), i.item_name, IFNULL(i.karat,''), IFNULL(x.weight_before, i.weight_gram),
			             IF(x.weight_before IS NULL, IFNULL(w.washer_name,''), COALESCE(NULLIF(x.washer_name,''), IFNULL(w.washer_name,''))),
			             IF(x.weight_before IS NULL, w.washer_sent_date, COALESCE(x.sent_date, w.washer_sent_date))
			      FROM items i
			      JOIN washing_jobs w ON w.id = i.washing_job_id
			      LEFT JOIN washing_job_items x ON x.job_id = w.id AND x.item_id = i.id
			      WHERE i.is_void = FALSE AND i.status = 'cuci' AND w.is_void = FALSE
			        AND (x.weight_before IS NOT NULL OR (w.status = 'proses' AND
			             NOT EXISTS (SELECT 1 FROM washing_job_items x0 WHERE x0.job_id = w.id)))`
			args := []interface{}{}
			if v := c.Query("job_id"); v != "" {
				q += " AND w.id = ?"
				args = append(args, v)
			}
			q += " ORDER BY 5, 6, i.id"
			rows, err := db.Query(q, args...)
			if err != nil {
				utils.Gagal(c, err)
				return
			}
			defer rows.Close()
			index := map[string]int{}
			for rows.Next() {
				var no, nm, karat, pencuci string
				var berat float64
				var kirim sql.NullTime
				if err := rows.Scan(&no, &nm, &karat, &berat, &pencuci, &kirim); err != nil {
					utils.Gagal(c, err)
					return
				}
				tgl := sekarang
				kunci := pencuci + "|"
				if kirim.Valid {
					tgl = kirim.Time
					kunci += kirim.Time.Format("2006-01-02")
				}
				i, ada := index[kunci]
				if !ada {
					halaman = append(halaman, services.HalamanLaporanCuci{Judul: "LAPORAN CUCI (PROSES)", Tanggal: tgl, Pencuci: pencuci})
					i = len(halaman) - 1
					index[kunci] = i
				}
				halaman[i].Baris = append(halaman[i].Baris, services.BarisLaporanCuci{Nama: namaBarisCuci(no, nm), Kadar: karat, Jumlah: 1, Berat: berat})
			}
			if len(halaman) == 0 {
				c.JSON(http.StatusNotFound, gin.H{"error": "tidak ada barang yang sedang di pencuci"})
				return
			}
			nama = "laporan_cuci_proses_" + sekarang.Format("2006-01-02") + ".pdf"

		default:
			c.JSON(http.StatusBadRequest, gin.H{"error": "bagian harus antrean atau proses"})
			return
		}

		pdf := services.BuatPDFLaporanCuci(halaman, cl.Username)
		c.Header("Content-Type", "application/pdf")
		c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, nama))
		if err := pdf.Output(c.Writer); err != nil {
			c.Status(http.StatusInternalServerError)
		}
	}
}

func namaBarisCuci(no, nama string) string {
	if no == "" {
		return nama
	}
	return no + " " + nama
}
