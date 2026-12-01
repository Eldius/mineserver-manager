package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
)

const (
	serverPropertiesFile = "server.properties"
	// maxPropertiesSize caps the accepted server.properties content
	// (the real file is a few KiB of key=value pairs).
	maxPropertiesSize = 1 << 20 // 1 MiB
)

// getProperties answers GET /instances/{id}/properties with the raw
// content of the instance's server.properties.
func (h *instanceHandler) getProperties(w http.ResponseWriter, r *http.Request) {
	if !h.requireRepo(w) {
		return
	}
	_, dir, ok := h.findInstance(w, r)
	if !ok {
		return
	}
	data, err := os.ReadFile(filepath.Join(dir, serverPropertiesFile))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeError(w, http.StatusNotFound, fmt.Sprintf("instance has no %s", serverPropertiesFile))
		} else {
			writeError(w, http.StatusInternalServerError, fmt.Sprintf("reading %s: %v", serverPropertiesFile, err))
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"content": string(data)})
}

type updatePropertiesRequest struct {
	Content string `json:"content"`
}

// updateProperties answers PUT /instances/{id}/properties replacing the
// instance's server.properties (atomically, via a temp file + rename in
// the instance folder). Changes only take effect on the server after a
// restart.
func (h *instanceHandler) updateProperties(w http.ResponseWriter, r *http.Request) {
	if !h.requireRepo(w) {
		return
	}
	var req updatePropertiesRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxPropertiesSize)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	_, dir, ok := h.findInstance(w, r)
	if !ok {
		return
	}

	tmp, err := os.CreateTemp(dir, ".server.properties-*")
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("writing %s: %v", serverPropertiesFile, err))
		return
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.WriteString(req.Content); err != nil {
		_ = tmp.Close()
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("writing %s: %v", serverPropertiesFile, err))
		return
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("writing %s: %v", serverPropertiesFile, err))
		return
	}
	if err := tmp.Close(); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("writing %s: %v", serverPropertiesFile, err))
		return
	}
	if err := os.Rename(tmp.Name(), filepath.Join(dir, serverPropertiesFile)); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("writing %s: %v", serverPropertiesFile, err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
