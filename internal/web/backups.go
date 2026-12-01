package web

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"

	"github.com/eldius/mineserver-manager/internal/minecraft"
)

// backupFilePattern matches backup file names of the given instance, e.g.
// "my-server_2026-11-30_19-00-01_backup.zip". Being fully anchored it
// also rejects path separators and traversal attempts.
func backupFilePattern(instanceName string) *regexp.Regexp {
	return regexp.MustCompile(
		`^` + regexp.QuoteMeta(instanceName) +
			`_[0-9]{4}-[0-9]{2}-[0-9]{2}_[0-9]{2}-[0-9]{2}-[0-9]{2}_backup\.zip$`,
	)
}

type backupFileResponse struct {
	File      string    `json:"file"`
	Timestamp time.Time `json:"timestamp"`
	Size      int64     `json:"size"`
}

// listBackups answers GET /instances/{id}/backups with the instance's
// backup files stored in the home folder, newest first.
func (h *instanceHandler) listBackups(w http.ResponseWriter, r *http.Request) {
	if !h.requireRepo(w) {
		return
	}
	inst, _, ok := h.findInstance(w, r)
	if !ok {
		return
	}

	backups, err := minecraft.NewBackupService().ListBackups(r.Context(), h.sb.BackupsDir(), inst.Name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("listing backups: %v", err))
		return
	}
	slices.Reverse(backups)

	res := make([]backupFileResponse, 0, len(backups))
	for _, b := range backups {
		res = append(res, backupFileResponse{
			File:      filepath.Base(b.Path),
			Timestamp: b.Timestamp,
			Size:      b.Size,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"backups": res})
}

// downloadBackup answers GET /instances/{id}/backups/{file}/download
// serving a backup zip from inside the home folder.
func (h *instanceHandler) downloadBackup(w http.ResponseWriter, r *http.Request) {
	if !h.requireRepo(w) {
		return
	}
	inst, _, ok := h.findInstance(w, r)
	if !ok {
		return
	}

	file := r.PathValue("file")
	if !backupFilePattern(inst.Name).MatchString(file) {
		writeError(w, http.StatusNotFound, "backup not found")
		return
	}
	abs, err := h.sb.Resolve(filepath.Join("backups", file))
	if err != nil {
		writeError(w, http.StatusNotFound, "backup not found")
		return
	}
	st, err := os.Stat(abs)
	if err != nil || st.IsDir() {
		writeError(w, http.StatusNotFound, "backup not found")
		return
	}

	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", file))
	http.ServeFile(w, r, abs)
}
