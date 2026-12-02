package controllers

import (
	"database/sql"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/gin-gonic/gin"

	"toko-emas/middleware"
	"toko-emas/models"
	"toko-emas/services"
	"toko-emas/utils"
)

func LeburKembali(db *sql.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		cl, ok := middleware.HanyaPJ(c)
		if !ok {
			return
		}
		id, ok := utils.IDParam(c)
		if !ok {
			return
		}
		var req models.LeburKembaliRequest
		if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Reason) == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "alasan wajib diisi"})
			return
		}
		alasan := strings.TrimSpace(req.Reason)
		tgl, ok := utils.ParseTanggal(c, req.Date)
		if !ok {
			return
		}

		tx, err := db.Begin()
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		defer tx.Rollback()

		var status string
		var isVoid bool
		err = tx.QueryRow("SELECT status, is_void FROM melt_batches WHERE id = ? FOR UPDATE", id).Scan(&status, &isVoid)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "lebur tidak ditemukan"})
			return
		}
		if isVoid || status == "batal" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "lebur sudah dibatalkan"})
			return
		}
		if status != "proses" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "barang sudah dilebur, tidak bisa dikembalikan. Kalau salah input, gunakan Batalkan langkah"})
			return
		}

		ids, err := services.AmbilIDs(tx, "SELECT id FROM items WHERE melt_id = ? AND jenis <> 'hasil_lebur' AND status = 'lebur' AND is_void = FALSE FOR UPDATE", id)
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		if len(ids) == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "tidak ada barang dalam proses lebur"})
			return
		}
		for _, itemID := range ids {
			if _, err := tx.Exec(
				`UPDATE items SET melt_id = NULL, belum_sampai = FALSE, belum_sampai_note = NULL WHERE id = ?`, itemID,
			); err != nil {
				utils.Gagal(c, err)
				return
			}
			// kembali ke antrean lebur (status tetap 'lebur'); ke back office hanya lewat tarik dari antrean
			if _, err := tx.Exec(
				`INSERT INTO melt_queue_items (item_id, queued_date, note, queued_by) VALUES (?,?,?,?)
				 ON DUPLICATE KEY UPDATE queued_date = VALUES(queued_date), note = VALUES(note), queued_by = VALUES(queued_by)`,
				itemID, tgl, utils.BatasTeks(fmt.Sprintf("Batal lebur #%d: %s", id, alasan), 200), cl.UserID,
			); err != nil {
				utils.Gagal(c, err)
				return
			}
		}
		if _, err := tx.Exec(
			"UPDATE melt_batches SET status = 'batal', cancel_reason = ?, cancelled_by = ?, cancelled_date = ? WHERE id = ?",
			utils.BatasTeks(alasan, 250), cl.UserID, tgl, id,
		); err != nil {
			utils.Gagal(c, err)
			return
		}
		services.CatatAudit(tx, middleware.Meta(c), "lebur_batal_kembali", "melt_batches", int64(id), gin.H{"alasan": alasan, "dikembalikan": len(ids)})

		if err := tx.Commit(); err != nil {
			utils.Gagal(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"message": fmt.Sprintf("lebur #%d dibatalkan, %d barang kembali ke antrean lebur", id, len(ids)),
		})
	}
}

// ---------- OWNER: KONFIRMASI BARANG KEMBALI DARI PJ ----------

// bahanBatchLebur: bahan barang sumber batch lebur ("emas" bila tidak terbaca).
func bahanBatchLebur(tx *sql.Tx, batchID int) string {
	var bahan string
	if err := tx.QueryRow("SELECT bahan FROM items WHERE melt_id = ? AND jenis <> 'hasil_lebur' LIMIT 1", batchID).Scan(&bahan); err != nil || bahan == "" {
		return "emas"
	}
	return bahan
}

// wariskanBahanBatch: hasil lebur (leburan kotor, cukim) berbahan sama dengan barang sumbernya, supaya perak tidak tercatat sebagai emas.
func wariskanBahanBatch(tx *sql.Tx, batchID int, itemID int64) error {
	if bahanBatchLebur(tx, batchID) != "perak" {
		return nil
	}
	_, err := tx.Exec("UPDATE items SET bahan = 'perak' WHERE id = ?", itemID)
	return err
}

func LeburMulai(db *sql.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		cl, ok := middleware.HanyaAdminOwner(c)
		if !ok {
			return
		}
		var req models.LeburMulaiRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "data tidak valid"})
			return
		}
		tgl, ok := utils.ParseTanggal(c, req.StartDate)
		if !ok {
			return
		}
		boID, err := services.IDBackOffice(db)
		if err != nil {
			utils.Gagal(c, err)
			return
		}

		tx, err := db.Begin()
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		defer tx.Rollback()

		items, ok := barangDiBO(c, tx, req.ItemIDs, boID)
		if !ok {
			return
		}
		if err := services.TolakLebur(items); err != nil {
			balasKesalahan(c, err)
			return
		}
		note := strings.TrimSpace(req.Note)
		ids := services.Kunci(items)
		for _, it := range items {
			if _, err := tx.Exec("UPDATE items SET status = 'lebur', melt_id = NULL WHERE id = ?", it.ID); err != nil {
				utils.Gagal(c, err)
				return
			}
			if _, err := tx.Exec(
				`INSERT INTO melt_queue_items (item_id, queued_date, note, queued_by) VALUES (?,?,?,?)`,
				it.ID, tgl, note, cl.UserID,
			); err != nil {
				utils.Gagal(c, err)
				return
			}
			services.CatatAudit(tx, middleware.Meta(c), "lebur_antre", "melt_queue_items", int64(it.ID), gin.H{
				"queued_date": tgl, "note": note,
			})
		}

		if err := tx.Commit(); err != nil {
			utils.Gagal(c, err)
			return
		}
		c.JSON(http.StatusCreated, gin.H{
			"message": fmt.Sprintf("%d barang masuk antrean lebur untuk dikelompokkan PJ", len(ids)),
		})
	}
}

func LeburAntrian(db *sql.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		if _, ok := middleware.HanyaPeran(c, "pj", "owner", "super_admin"); !ok {
			return
		}
		rows, err := db.Query(`
			SELECT i.id, IFNULL(i.item_no,''), i.item_name, IFNULL(i.karat,''), i.weight_gram,
			       i.harga_beli, i.origin_location_id, o.name, q.queued_date, q.note
			FROM melt_queue_items q
			JOIN items i ON i.id = q.item_id
			JOIN locations o ON o.id = i.origin_location_id
			WHERE i.is_void = FALSE AND i.status = 'lebur' AND i.melt_id IS NULL
			ORDER BY q.queued_date, q.created_at, i.id`)
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		defer rows.Close()
		out := []models.LeburAntrianRow{}
		for rows.Next() {
			var r models.LeburAntrianRow
			if err := rows.Scan(&r.ID, &r.ItemNo, &r.ItemName, &r.Karat, &r.WeightGram,
				&r.HargaBeli, &r.AsalID, &r.Asal, &r.QueuedDate, &r.Note); err != nil {
				utils.Gagal(c, err)
				return
			}
			out = append(out, r)
		}
		if err := rows.Err(); err != nil {
			utils.Gagal(c, err)
			return
		}
		c.JSON(http.StatusOK, out)
	}
}

func LeburAntrianBatal(db *sql.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		_, ok := middleware.HanyaPeran(c, "pj", "owner", "super_admin")
		if !ok {
			return
		}
		var req models.LeburAntrianBatalRequest
		if err := c.ShouldBindJSON(&req); err != nil || len(req.ItemIDs) == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "pilih minimal satu barang antrean"})
			return
		}
		if len(req.ItemIDs) > 300 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "maksimal 300 barang sekali proses"})
			return
		}
		ids, args, ok := leburIDsUnik(c, req.ItemIDs)
		if !ok {
			return
		}
		tx, err := db.Begin()
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		defer tx.Rollback()

		items, err := services.AmbilBarang(tx, ids)
		if err != nil {
			balasKesalahan(c, err)
			return
		}
		rows, err := tx.Query(
			`SELECT q.item_id FROM melt_queue_items q
			 JOIN items i ON i.id = q.item_id
			 WHERE q.item_id IN (`+utils.Placeholders(len(args))+`)
			   AND i.status = 'lebur' AND i.melt_id IS NULL AND i.is_void = FALSE
			 ORDER BY q.item_id FOR UPDATE`, args...)
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		queued := map[int]bool{}
		for rows.Next() {
			var id int
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				utils.Gagal(c, err)
				return
			}
			queued[id] = true
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			utils.Gagal(c, err)
			return
		}
		rows.Close()
		if len(queued) != len(ids) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "ada barang yang bukan lagi dalam antrean lebur"})
			return
		}
		for _, id := range ids {
			it := items[id]
			if it.Status != "lebur" {
				c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("%s tidak lagi menunggu proses lebur", it.Name)})
				return
			}
			result, err := tx.Exec(
				"UPDATE items SET status = 'tersedia' WHERE id = ? AND status = 'lebur' AND melt_id IS NULL", id)
			if err != nil {
				utils.Gagal(c, err)
				return
			}
			n, err := result.RowsAffected()
			if err != nil || n != 1 {
				utils.Gagal(c, fmt.Errorf("barang %s tidak berhasil ditarik dari antrean lebur", it.Name))
				return
			}
			result, err = tx.Exec("DELETE FROM melt_queue_items WHERE item_id = ?", id)
			if err != nil {
				utils.Gagal(c, err)
				return
			}
			n, err = result.RowsAffected()
			if err != nil || n != 1 {
				utils.Gagal(c, fmt.Errorf("barang %s tidak berhasil dihapus dari antrean lebur", it.Name))
				return
			}
			services.CatatAudit(tx, middleware.Meta(c), "lebur_antre_batal", "items", int64(id), gin.H{"status": "tersedia"})
		}
		if err := tx.Commit(); err != nil {
			utils.Gagal(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"message": fmt.Sprintf("%d barang ditarik dari antrean lebur dan kembali tersedia", len(ids))})
	}
}

func LeburBuatBatch(db *sql.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		cl, ok := middleware.HanyaPJ(c)
		if !ok {
			return
		}
		var req models.LeburBuatBatchRequest
		if err := c.ShouldBindJSON(&req); err != nil || len(req.ItemIDs) == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "pilih minimal satu barang untuk membentuk batch"})
			return
		}
		if len(req.ItemIDs) > 300 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "maksimal 300 barang dalam satu batch"})
			return
		}
		ids, args, ok := leburIDsUnik(c, req.ItemIDs)
		if !ok {
			return
		}
		tgl, ok := utils.ParseTanggal(c, req.StartDate)
		if !ok {
			return
		}
		boID, err := services.IDBackOffice(db)
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		tx, err := db.Begin()
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		defer tx.Rollback()

		items, err := services.AmbilBarang(tx, ids)
		if err != nil {
			balasKesalahan(c, err)
			return
		}
		if err := services.TolakLebur(items); err != nil {
			balasKesalahan(c, err)
			return
		}
		rows, err := tx.Query(
			`SELECT q.item_id, q.note, i.harga_beli, i.bahan FROM melt_queue_items q
			 JOIN items i ON i.id = q.item_id
			 WHERE q.item_id IN (`+utils.Placeholders(len(args))+`)
			   AND i.is_void = FALSE AND i.status = 'lebur' AND i.melt_id IS NULL
			 ORDER BY q.item_id FOR UPDATE`, args...)
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		type antrian struct {
			Note  string
			Harga float64
			Bahan string
		}
		queued := map[int]antrian{}
		for rows.Next() {
			var id int
			var q antrian
			if err := rows.Scan(&id, &q.Note, &q.Harga, &q.Bahan); err != nil {
				rows.Close()
				utils.Gagal(c, err)
				return
			}
			queued[id] = q
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			utils.Gagal(c, err)
			return
		}
		rows.Close()
		if len(queued) != len(ids) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "ada barang yang tidak lagi dalam antrean lebur"})
			return
		}

		var modal, berat float64
		catatan := map[string]bool{}
		bahanBatch := queued[ids[0]].Bahan
		for _, id := range ids {
			it := items[id]
			if it.Status != "lebur" || it.Location != boID || services.TanpaGram(it.Jenis) {
				c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("%s tidak memenuhi syarat untuk dibentuk menjadi batch", it.Name)})
				return
			}
			if queued[id].Bahan != bahanBatch {
				c.JSON(http.StatusBadRequest, gin.H{"error": "emas dan perak tidak boleh dilebur dalam satu batch; pisahkan menurut bahannya"})
				return
			}
			modal += queued[id].Harga
			berat += it.Weight
			if note := strings.TrimSpace(queued[id].Note); note != "" {
				catatan[note] = true
			}
		}
		note := strings.TrimSpace(req.Note)
		if note != "" {
			catatan[note] = true
		}
		notes := make([]string, 0, len(catatan))
		for n := range catatan {
			notes = append(notes, n)
		}
		sort.Strings(notes)
		catatanBatch := utils.BatasTeks(strings.Join(notes, "; "), 200)

		res, err := tx.Exec(
			`INSERT INTO melt_batches (start_date, status, item_count, source_weight, modal, note, created_by)
			 VALUES (?, 'proses', ?, ?, ?, ?, ?)`,
			tgl, len(ids), berat, modal, sql.NullString{String: catatanBatch, Valid: catatanBatch != ""}, cl.UserID,
		)
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		batchID, err := res.LastInsertId()
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		for _, id := range ids {
			it := items[id]
			if _, err := tx.Exec(services.SQLStokItem, boID, "out", "lebur", it.Name, it.Weight, it.Karat,
				fmt.Sprintf("Masuk proses lebur #%d", batchID), tgl, cl.UserID, it.ID); err != nil {
				utils.Gagal(c, err)
				return
			}
			result, err := tx.Exec(
				"UPDATE items SET melt_id = ? WHERE id = ? AND status = 'lebur' AND melt_id IS NULL", batchID, id)
			if err != nil {
				utils.Gagal(c, err)
				return
			}
			n, err := result.RowsAffected()
			if err != nil || n != 1 {
				utils.Gagal(c, fmt.Errorf("barang %s tidak berhasil dimasukkan ke batch", it.Name))
				return
			}
			result, err = tx.Exec("DELETE FROM melt_queue_items WHERE item_id = ?", id)
			if err != nil {
				utils.Gagal(c, err)
				return
			}
			n, err = result.RowsAffected()
			if err != nil || n != 1 {
				utils.Gagal(c, fmt.Errorf("barang %s tidak berhasil dikeluarkan dari antrean lebur", it.Name))
				return
			}
		}
		services.CatatAudit(tx, middleware.Meta(c), "lebur_mulai", "melt_batches", batchID, gin.H{
			"jumlah": len(ids), "berat": berat, "modal": modal, "items": ids,
		})
		if err := tx.Commit(); err != nil {
			utils.Gagal(c, err)
			return
		}
		c.JSON(http.StatusCreated, gin.H{
			"id": batchID, "message": fmt.Sprintf("%d barang masuk proses lebur sebagai batch #%d", len(ids), batchID),
		})
	}
}

func leburIDsUnik(c *gin.Context, itemIDs []int) ([]int, []interface{}, bool) {
	ids := make([]int, 0, len(itemIDs))
	args := make([]interface{}, 0, len(itemIDs))
	seen := make(map[int]bool, len(itemIDs))
	for _, id := range itemIDs {
		if id <= 0 || seen[id] {
			c.JSON(http.StatusBadRequest, gin.H{"error": "daftar barang tidak valid atau mengandung duplikat"})
			return nil, nil, false
		}
		seen[id] = true
		ids = append(ids, id)
		args = append(args, id)
	}
	return ids, args, true
}

// ---------- 2. PJ: BERAT SETELAH POTONG DAN LEBURAN KOTOR ----------

func LeburCatatLeburan(db *sql.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		cl, ok := middleware.HanyaPJ(c)
		if !ok {
			return
		}
		id, ok := utils.IDParam(c)
		if !ok {
			return
		}
		var req models.LeburCatatLeburanRequest
		if err := c.ShouldBindJSON(&req); err != nil || req.CutWeight <= 0 || req.LeburanWeight <= 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "isi berat setelah dipotong dan berat leburan kotor"})
			return
		}
		tgl, ok := utils.ParseTanggal(c, req.Date)
		if !ok {
			return
		}
		boID, err := services.IDBackOffice(db)
		if err != nil {
			utils.Gagal(c, err)
			return
		}

		tx, err := db.Begin()
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		defer tx.Rollback()

		var status string
		var isVoid bool
		var source, modal float64
		err = tx.QueryRow("SELECT status, is_void, source_weight, modal FROM melt_batches WHERE id = ? FOR UPDATE", id).
			Scan(&status, &isVoid, &source, &modal)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "lebur tidak ditemukan"})
			return
		}
		if isVoid || status != "proses" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "langkah ini sudah dicatat atau lebur dibatalkan"})
			return
		}
		if req.CutWeight > source+0.0005 {
			c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("berat setelah dipotong tidak boleh lebih dari berat awal (%.3f g)", source)})
			return
		}
		if req.LeburanWeight > req.CutWeight+0.0005 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "berat leburan kotor tidak boleh lebih dari berat setelah dipotong"})
			return
		}

		note := strings.TrimSpace(req.Note)
		itemID, err := services.BuatItemHasil(tx, "Leburan kotor", sql.NullString{}, req.LeburanWeight, boID, tgl, note,
			cl.UserID, "kotor", modal, int64(id), "leburan_kotor")
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		if err := wariskanBahanBatch(tx, id, itemID); err != nil {
			utils.Gagal(c, err)
			return
		}
		if _, err := tx.Exec(
			`UPDATE melt_batches SET status = 'leburan_kotor', cut_weight = ?, cut_note = ?, leburan_weight = ?,
			        leburan_date = ?, leburan_by = ?, leburan_item_id = ? WHERE id = ?`,
			req.CutWeight, sql.NullString{String: note, Valid: note != ""}, req.LeburanWeight, tgl, cl.UserID, itemID, id,
		); err != nil {
			utils.Gagal(c, err)
			return
		}
		services.CatatAudit(tx, middleware.Meta(c), "leburan_kotor", "melt_batches", int64(id), req)

		if err := tx.Commit(); err != nil {
			utils.Gagal(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"message": "leburan kotor dicatat, masuk stok back office"})
	}
}

// ---------- 3. PJ: CUKIM (HASIL PEMURNIAN) ----------

func LeburCatatCukim(db *sql.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		cl, ok := middleware.HanyaPJ(c)
		if !ok {
			return
		}
		id, ok := utils.IDParam(c)
		if !ok {
			return
		}
		var req models.LeburCatatCukimRequest
		if err := c.ShouldBindJSON(&req); err != nil || req.CukimWeight <= 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "isi berat cukim"})
			return
		}
		tgl, ok := utils.ParseTanggal(c, req.Date)
		if !ok {
			return
		}
		boID, err := services.IDBackOffice(db)
		if err != nil {
			utils.Gagal(c, err)
			return
		}

		tx, err := db.Begin()
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		defer tx.Rollback()

		var status string
		var isVoid bool
		var leburan, modal float64
		var leburanItem sql.NullInt64
		err = tx.QueryRow("SELECT status, is_void, leburan_weight, modal, leburan_item_id FROM melt_batches WHERE id = ? FOR UPDATE", id).
			Scan(&status, &isVoid, &leburan, &modal, &leburanItem)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "lebur tidak ditemukan"})
			return
		}
		if isVoid || status != "leburan_kotor" || !leburanItem.Valid {
			c.JSON(http.StatusBadRequest, gin.H{"error": "catat leburan kotor dulu, atau langkah ini sudah dicatat"})
			return
		}
		if req.CukimWeight > leburan+0.0005 {
			c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("berat cukim tidak boleh lebih dari leburan kotor (%.3f g)", leburan)})
			return
		}

		// kadar cukim: emas 1K-24K, perak 925 atau 999; boleh kosong
		karat := sql.NullString{}
		if k := strings.TrimSpace(req.Karat); k != "" {
			if bahanBatchLebur(tx, id) == "perak" {
				if k != "925" && k != "999" {
					c.JSON(http.StatusBadRequest, gin.H{"error": "kadar perak harus 925 atau 999"})
					return
				}
				karat = sql.NullString{String: k, Valid: true}
			} else {
				nk, ok := utils.NormalKarat(k)
				if !ok {
					c.JSON(http.StatusBadRequest, gin.H{"error": "kadar harus 1K sampai 24K"})
					return
				}
				karat = sql.NullString{String: nk, Valid: true}
			}
		}

		note := strings.TrimSpace(req.Note)
		if _, err := tx.Exec(services.SQLStokItem, boID, "out", "murnikan", "Leburan kotor", leburan, "",
			"Dimurnikan jadi cukim", tgl, cl.UserID, leburanItem.Int64); err != nil {
			utils.Gagal(c, err)
			return
		}
		if _, err := tx.Exec("UPDATE items SET status = 'lebur' WHERE id = ?", leburanItem.Int64); err != nil {
			utils.Gagal(c, err)
			return
		}
		cukimID, err := services.BuatItemHasil(tx, "Cukim", karat, req.CukimWeight, boID, tgl, note,
			cl.UserID, "bersih", modal, int64(id), "cukim")
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		if err := wariskanBahanBatch(tx, id, cukimID); err != nil {
			utils.Gagal(c, err)
			return
		}
		if _, err := tx.Exec(
			`UPDATE melt_batches SET status = 'cukim', cukim_weight = ?, cukim_karat = ?, cukim_date = ?,
			        cukim_by = ?, cukim_item_id = ? WHERE id = ?`,
			req.CukimWeight, karat, tgl, cl.UserID, cukimID, id,
		); err != nil {
			utils.Gagal(c, err)
			return
		}
		services.CatatAudit(tx, middleware.Meta(c), "cukim", "melt_batches", int64(id), req)

		if err := tx.Commit(); err != nil {
			utils.Gagal(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"message": "cukim dicatat, siap dijual ke penadah"})
	}
}

// ---------- BATALKAN LANGKAH TERAKHIR (PJ atau Super Admin) ----------

func LeburUndo(db *sql.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		cl, ok := middleware.HanyaPeran(c, "pj", "super_admin")
		if !ok {
			return
		}
		id, ok := utils.IDParam(c)
		if !ok {
			return
		}
		reason, ok := utils.BacaAlasan(c)
		if !ok {
			return
		}

		tx, err := db.Begin()
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		defer tx.Rollback()

		var status string
		var isVoid bool
		var leburanItem, cukimItem sql.NullInt64
		err = tx.QueryRow("SELECT status, is_void, leburan_item_id, cukim_item_id FROM melt_batches WHERE id = ? FOR UPDATE", id).
			Scan(&status, &isVoid, &leburanItem, &cukimItem)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "lebur tidak ditemukan"})
			return
		}
		if isVoid {
			c.JSON(http.StatusBadRequest, gin.H{"error": "lebur sudah dibatalkan"})
			return
		}

		msg := ""
		switch status {
		case "terjual":
			c.JSON(http.StatusBadRequest, gin.H{"error": "batalkan penjualan ke penadah dulu"})
			return

		case "cukim":
			if !cukimItem.Valid || !leburanItem.Valid {
				c.JSON(http.StatusBadRequest, gin.H{"error": "data cukim tidak lengkap"})
				return
			}
			tx.Exec("UPDATE stock_movements SET is_void = TRUE, void_reason = ? WHERE item_id = ? AND is_void = FALSE", reason, cukimItem.Int64)
			tx.Exec("UPDATE items SET is_void = TRUE, void_reason = ? WHERE id = ?", reason, cukimItem.Int64)
			tx.Exec(`UPDATE stock_movements SET is_void = TRUE, void_reason = ?
			         WHERE item_id = ? AND category = 'murnikan' AND direction = 'out' AND is_void = FALSE`, reason, leburanItem.Int64)
			tx.Exec("UPDATE items SET status = 'hasil' WHERE id = ?", leburanItem.Int64)
			tx.Exec(`UPDATE melt_batches SET status = 'leburan_kotor', cukim_weight = NULL, cukim_karat = NULL,
			         cukim_date = NULL, cukim_by = NULL, cukim_item_id = NULL WHERE id = ?`, id)
			msg = "langkah cukim dibatalkan, kembali ke tahap leburan kotor"

		case "leburan_kotor":
			if !leburanItem.Valid {
				c.JSON(http.StatusBadRequest, gin.H{"error": "data leburan tidak lengkap"})
				return
			}
			tx.Exec("UPDATE stock_movements SET is_void = TRUE, void_reason = ? WHERE item_id = ? AND is_void = FALSE", reason, leburanItem.Int64)
			tx.Exec("UPDATE items SET is_void = TRUE, void_reason = ? WHERE id = ?", reason, leburanItem.Int64)
			tx.Exec(`UPDATE melt_batches SET status = 'proses', cut_weight = NULL, cut_note = NULL, leburan_weight = NULL,
			         leburan_date = NULL, leburan_by = NULL, leburan_item_id = NULL WHERE id = ?`, id)
			msg = "langkah leburan kotor dibatalkan, kembali ke tahap proses lebur"

		case "proses":
			ids, err := services.AmbilIDs(tx, "SELECT id FROM items WHERE melt_id = ? AND jenis <> 'hasil_lebur' AND status = 'lebur' FOR UPDATE", id)
			if err != nil {
				utils.Gagal(c, err)
				return
			}
			for _, itemID := range ids {
				tx.Exec(`UPDATE stock_movements SET is_void = TRUE, void_reason = ?
				         WHERE item_id = ? AND category = 'lebur' AND direction = 'out' AND is_void = FALSE
				         ORDER BY id DESC LIMIT 1`, reason, itemID)
				tx.Exec("UPDATE items SET melt_id = NULL, belum_sampai = FALSE, belum_sampai_note = NULL WHERE id = ?", itemID)
				// kembali ke antrean lebur (status tetap 'lebur'); ke back office hanya lewat tarik dari antrean
				if _, err := tx.Exec(
					`INSERT INTO melt_queue_items (item_id, queued_date, note, queued_by) VALUES (?,CURDATE(),?,?)
					 ON DUPLICATE KEY UPDATE queued_date = VALUES(queued_date), note = VALUES(note), queued_by = VALUES(queued_by)`,
					itemID, utils.BatasTeks(fmt.Sprintf("Batal lebur #%d: %s", id, reason), 200), cl.UserID,
				); err != nil {
					utils.Gagal(c, err)
					return
				}
			}
			tx.Exec("UPDATE melt_batches SET is_void = TRUE, void_reason = ? WHERE id = ?", reason, id)
			msg = fmt.Sprintf("lebur dibatalkan, %d barang kembali ke antrean lebur", len(ids))
		}

		services.CatatAudit(tx, middleware.Meta(c), "lebur_undo", "melt_batches", int64(id), gin.H{"dari_tahap": status, "alasan": reason})
		if err := tx.Commit(); err != nil {
			utils.Gagal(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"message": msg})
	}
}

// ---------- DAFTAR LEBUR ----------

func LeburList(db *sql.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		if _, ok := middleware.BolehLihatLebur(c); !ok {
			return
		}
		if !utils.TanggalOpsional(c, "from", "to") {
			return
		}
		q := `SELECT b.id, b.start_date, b.status, b.item_count, b.source_weight, b.modal,
		             b.cut_weight, b.leburan_weight, b.cukim_weight, IFNULL(b.cukim_karat,''),
		             IFNULL(b.note,''), IFNULL(b.cut_note,''), b.leburan_date, b.cukim_date,
		             IFNULL(u1.username,''), IFNULL(u2.username,''),
		             IFNULL((SELECT GROUP_CONCAT(CONCAT(i.item_name,' ',IFNULL(i.karat,''),' ',i.weight_gram,'g') SEPARATOR '; ')
		                     FROM items i WHERE i.melt_id = b.id AND i.jenis <> 'hasil_lebur'),''),
		             ps.sale_total, IFNULL(ps.penadah_name,''), ps.sale_date
		      FROM melt_batches b
		      LEFT JOIN users u1 ON u1.id = b.leburan_by
		      LEFT JOIN users u2 ON u2.id = b.cukim_by
		      LEFT JOIN items ci ON ci.id = b.cukim_item_id
		      LEFT JOIN penadah_sales ps ON ps.id = ci.sale_id AND ps.is_void = FALSE
		      WHERE b.is_void = FALSE`
		switch c.Query("status") {
		case "terjual":
			q += " AND b.status = 'terjual'"
		case "batal":
			q += " AND b.status = 'batal'"
		case "semua":
		default:
			q += " AND b.status NOT IN ('terjual','batal')"
		}
		args := []interface{}{}
		// filter barang (nama, kadar, berat, asal) bekerja lewat barang di dalam batch
		if sy, sa := syaratBarang(c, "i", "i.weight_gram", "i.origin_location_id", true); sy != "" {
			q += " AND EXISTS (SELECT 1 FROM items i WHERE i.melt_id = b.id AND i.jenis <> 'hasil_lebur'" + sy + ")"
			args = append(args, sa...)
		}
		if sy, sa := syaratTanggal(c, "b.start_date"); sy != "" {
			q += sy
			args = append(args, sa...)
		}
		if sy, sa := syaratOrang(c, "u1.username", "u2.username"); sy != "" {
			q += sy
			args = append(args, sa...)
		}
		q += " ORDER BY b.id DESC LIMIT 200"

		rows, err := db.Query(q, args...)
		if err != nil {
			utils.Gagal(c, err)
			return
		}
		defer rows.Close()

		out := []models.LeburListRow{}
		for rows.Next() {
			var r models.LeburListRow
			var cut, leb, cuk, sale sql.NullFloat64
			var lebDate, cukDate, saleDate sql.NullTime
			if err := rows.Scan(&r.ID, &r.StartDate, &r.Status, &r.ItemCount, &r.SourceWeight, &r.Modal,
				&cut, &leb, &cuk, &r.CukimKarat, &r.Note, &r.CutNote, &lebDate, &cukDate,
				&r.LeburanBy, &r.CukimBy, &r.Barang, &sale, &r.Penadah, &saleDate); err != nil {
				utils.Gagal(c, err)
				return
			}
			r.CutWeight, r.LeburanWeight, r.CukimWeight = utils.PtrFloat(cut), utils.PtrFloat(leb), utils.PtrFloat(cuk)
			r.LeburanDate, r.CukimDate, r.SaleDate = utils.PtrTime(lebDate), utils.PtrTime(cukDate), utils.PtrTime(saleDate)
			r.SaleTotal = utils.PtrFloat(sale)
			if sale.Valid {
				u := sale.Float64 - r.Modal
				r.Untung = &u
			}
			if cuk.Valid {
				s := r.SourceWeight - cuk.Float64
				r.Susut = &s
			}
			r.Items = []models.LeburItemRow{}
			out = append(out, r)
		}
		if err := isiBarangLebur(db, out, c, c.Query("tampilkan_semua") == "true"); err != nil {
			utils.Gagal(c, err)
			return
		}
		c.JSON(http.StatusOK, out)
	}
}

// isiBarangLebur: isi daftar barang (nomor, nama, karat, berat, asal) untuk tiap batch lebur.
func isiBarangLebur(db *sql.DB, batches []models.LeburListRow, c *gin.Context, tampilkanSemua bool) error {
	if len(batches) == 0 {
		return nil
	}
	idx, args := map[int]int{}, []interface{}{}
	for n, b := range batches {
		idx[b.ID] = n
		args = append(args, b.ID)
	}
	syarat, argsBarang := "", []interface{}{}
	if !tampilkanSemua {
		syarat, argsBarang = syaratBarang(c, "i", "i.weight_gram", "i.origin_location_id", true)
	}
	args = append(args, argsBarang...)
	rows, err := db.Query(
		`SELECT i.melt_id, i.id, IFNULL(i.item_no,''), i.item_name, IFNULL(i.karat,''), i.weight_gram, o.name
		 FROM items i JOIN locations o ON o.id = i.origin_location_id
		 WHERE i.jenis <> 'hasil_lebur' AND i.melt_id IN (`+utils.Placeholders(len(idx))+`)`+syarat+` ORDER BY i.id`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var batch int
		var it models.LeburItemRow
		if err := rows.Scan(&batch, &it.ID, &it.ItemNo, &it.ItemName, &it.Karat, &it.WeightGram, &it.Asal); err != nil {
			return err
		}
		batches[idx[batch]].Items = append(batches[idx[batch]].Items, it)
	}
	return rows.Err()
}

// ---------- BARANG SIAP DIJUAL KE PENADAH ----------
