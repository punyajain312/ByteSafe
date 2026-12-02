package handlers

import (
	"database/sql"
	"net/http"
)

type StatsHandler struct {
	DB *sql.DB
}

func NewStatsHandler(db *sql.DB) *StatsHandler {
	return &StatsHandler{DB: db}
}

// GET /stats   how much storage deduplication saves for the caller.
//
// total_size  = what the caller's files would take if every upload was stored
// unique_size = what they actually take: each distinct blob counted once
func (h *StatsHandler) GetStats(w http.ResponseWriter, r *http.Request) {
	userID, ok := callerID(w, r)
	if !ok {
		return
	}

	var totalFiles int
	var totalSize, uniqueSize int64
	err := h.DB.QueryRow(`
        SELECT
            (SELECT COUNT(*) FROM files WHERE user_id = $1),
            (SELECT COALESCE(SUM(size), 0) FROM files WHERE user_id = $1),
            (SELECT COALESCE(SUM(size), 0) FROM file_blobs
              WHERE id IN (SELECT blob_id FROM files WHERE user_id = $1))
    `, userID).Scan(&totalFiles, &totalSize, &uniqueSize)
	if err != nil {
		writeError(w, "stats", err)
		return
	}

	saved := totalSize - uniqueSize
	savedPercent := 0.0
	if totalSize > 0 {
		savedPercent = float64(saved) / float64(totalSize) * 100
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"total_files":     totalFiles,
		"total_size":      totalSize,
		"unique_size":     uniqueSize,
		"savings":         saved,
		"savings_percent": savedPercent,
	})
}
