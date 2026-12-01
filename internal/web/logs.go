package web

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	logDefaultLines = 200
	logMaxLines     = 1000
	// logReadWindow caps how much of server.log a single request reads
	// (both the tail window and an incremental chunk).
	logReadWindow = 512 << 10 // 512 KiB
)

type logResponse struct {
	// Offset is the byte offset to pass as ?offset= on the next poll to
	// get only the lines appended since this response.
	Offset int64    `json:"offset"`
	Lines  []string `json:"lines"`
}

// getLogs answers GET /instances/{id}/logs. Without parameters it returns
// the last N lines of the instance's server.log (?lines=, default 200,
// max 1000). With ?offset=<bytes> it returns the chunk appended since
// that offset (incremental tail for polling); when the offset is past
// the end of the file (log rotated/truncated) it falls back to a fresh
// tail, which clients detect by the returned offset moving backwards.
func (h *instanceHandler) getLogs(w http.ResponseWriter, r *http.Request) {
	if !h.requireRepo(w) {
		return
	}
	_, dir, ok := h.findInstance(w, r)
	if !ok {
		return
	}
	path := filepath.Join(dir, serverLogFile)

	if raw := r.URL.Query().Get("offset"); raw != "" {
		offset, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || offset < 0 {
			writeError(w, http.StatusBadRequest, "invalid offset")
			return
		}
		res, err := readLogChunk(path, offset)
		if err != nil {
			writeLogReadError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
		return
	}

	lines := logDefaultLines
	if raw := r.URL.Query().Get("lines"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			writeError(w, http.StatusBadRequest, "invalid lines")
			return
		}
		lines = min(n, logMaxLines)
	}
	res, err := tailLog(path, lines)
	if err != nil {
		writeLogReadError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// writeLogReadError answers 200 with an empty log when the file does not
// exist yet (the server writes it on start), and 500 otherwise.
func writeLogReadError(w http.ResponseWriter, err error) {
	if errors.Is(err, os.ErrNotExist) {
		writeJSON(w, http.StatusOK, logResponse{Offset: 0, Lines: []string{}})
		return
	}
	writeError(w, http.StatusInternalServerError, fmt.Sprintf("reading %s: %v", serverLogFile, err))
}

// tailLog returns the last n lines of path plus the current file size as
// the next poll offset. Only the last logReadWindow bytes are scanned.
func tailLog(path string, n int) (logResponse, error) {
	f, err := os.Open(path)
	if err != nil {
		return logResponse{}, err
	}
	defer func() { _ = f.Close() }()

	st, err := f.Stat()
	if err != nil {
		return logResponse{}, fmt.Errorf("checking log file: %w", err)
	}
	size := st.Size()
	start := int64(0)
	if size > logReadWindow {
		start = size - logReadWindow
	}
	if _, err := f.Seek(start, io.SeekStart); err != nil {
		return logResponse{}, fmt.Errorf("seeking log file: %w", err)
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return logResponse{}, fmt.Errorf("reading log file: %w", err)
	}

	lines := splitLogLines(string(data))
	if start > 0 && len(lines) > 0 {
		lines = lines[1:] // the window may start mid-line
	}
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return logResponse{Offset: size, Lines: lines}, nil
}

// readLogChunk returns up to logReadWindow bytes read from offset on, plus
// the offset of the next unread byte. An offset past the end of the file
// (rotated/truncated log) falls back to a fresh tail.
func readLogChunk(path string, offset int64) (logResponse, error) {
	f, err := os.Open(path)
	if err != nil {
		return logResponse{}, err
	}
	defer func() { _ = f.Close() }()

	st, err := f.Stat()
	if err != nil {
		return logResponse{}, fmt.Errorf("checking log file: %w", err)
	}
	if offset > st.Size() {
		return tailLog(path, logDefaultLines)
	}
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return logResponse{}, fmt.Errorf("seeking log file: %w", err)
	}
	data, err := io.ReadAll(io.LimitReader(f, logReadWindow))
	if err != nil {
		return logResponse{}, fmt.Errorf("reading log file: %w", err)
	}
	return logResponse{
		Offset: offset + int64(len(data)),
		Lines:  splitLogLines(string(data)),
	}, nil
}

// splitLogLines splits s into lines, tolerating a missing trailing
// newline and returning no lines for empty content.
func splitLogLines(s string) []string {
	s = strings.TrimSuffix(s, "\n")
	if s == "" {
		return []string{}
	}
	return strings.Split(s, "\n")
}
