package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"

	"github.com/eldius/mineserver-manager/internal/model"
	"github.com/eldius/mineserver-manager/internal/repository"
)

const (
	usernameRegexStr = `^[A-Za-z0-9][A-Za-z0-9._-]{1,31}$`
	minPasswordLen   = 8
	maxPictureSize   = 5 << 20 // 5 MiB
)

var usernameRegex = regexp.MustCompile(usernameRegexStr)

// pictureExts maps detected image content types to file extensions.
var pictureExts = map[string]string{
	"image/png":  ".png",
	"image/jpeg": ".jpg",
	"image/gif":  ".gif",
	"image/webp": ".webp",
}

type userHandler struct {
	repo repository.Repository
	sb   *Sandbox
}

func (h *userHandler) requireRepo(w http.ResponseWriter) bool {
	if h.repo == nil {
		writeError(w, http.StatusServiceUnavailable, "user repository unavailable")
		return false
	}
	return true
}

// --- admin endpoints ---

// list answers GET /users (admin only) with every user.
func (h *userHandler) list(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r) || !h.requireRepo(w) {
		return
	}
	users, err := h.repo.ListUsers(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("listing users: %v", err))
		return
	}
	res := make([]model.PublicUser, 0, len(users))
	for i := range users {
		res = append(res, users[i].Public())
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": res})
}

type createUserRequest struct {
	Username string `json:"username"`
	Name     string `json:"name"`
	Role     string `json:"role"`
	Password string `json:"password"`
}

// create answers POST /users (admin only), adding a new admin or
// customer user.
func (h *userHandler) create(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r) || !h.requireRepo(w) {
		return
	}
	var req createUserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if !usernameRegex.MatchString(req.Username) {
		writeError(w, http.StatusBadRequest, "invalid username: use letters, digits, '.', '_' or '-' (2-32 chars)")
		return
	}
	if req.Role != model.RoleAdmin && req.Role != model.RoleCustomer {
		writeError(w, http.StatusBadRequest, "invalid role: must be 'admin' or 'customer'")
		return
	}
	if len(req.Password) < minPasswordLen {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("password must be at least %d characters", minPasswordLen))
		return
	}
	if req.Name == "" {
		req.Name = req.Username
	}

	hash, err := hashPassword(req.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	u := model.NewUser(req.Username, req.Name, req.Role, hash)
	if err := h.repo.SaveUser(r.Context(), u); err != nil {
		writeError(w, http.StatusConflict, fmt.Sprintf("creating user (username already taken?): %v", err))
		return
	}
	slog.InfoContext(r.Context(), "user created", "username", u.Username, "role", u.Role, "by", userFrom(r).Username)
	writeJSON(w, http.StatusCreated, u.Public())
}

// delete answers DELETE /users/{id} (admin only). It refuses to delete
// the requesting user or the last remaining admin.
func (h *userHandler) delete(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r) || !h.requireRepo(w) {
		return
	}
	target, err := h.repo.GetUser(r.Context(), r.PathValue("id"))
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "user not found")
		} else {
			writeError(w, http.StatusInternalServerError, fmt.Sprintf("getting user: %v", err))
		}
		return
	}
	caller := userFrom(r)
	if target.ID == caller.ID {
		writeError(w, http.StatusBadRequest, "you cannot delete your own user")
		return
	}
	if target.IsAdmin() {
		admins, err := h.countAdmins(r)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if admins <= 1 {
			writeError(w, http.StatusBadRequest, "cannot delete the last admin user")
			return
		}
	}
	if err := h.repo.DeleteUser(r.Context(), target.ID); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("deleting user: %v", err))
		return
	}
	h.deletePicture(r, target)
	slog.InfoContext(r.Context(), "user deleted", "username", target.Username, "by", caller.Username)
	w.WriteHeader(http.StatusNoContent)
}

func (h *userHandler) countAdmins(r *http.Request) (int, error) {
	users, err := h.repo.ListUsers(r.Context())
	if err != nil {
		return 0, fmt.Errorf("listing users: %v", err)
	}
	n := 0
	for i := range users {
		if users[i].IsAdmin() {
			n++
		}
	}
	return n, nil
}

// --- self-service endpoints ---

// me answers GET /me with the authenticated user's profile.
func (h *userHandler) me(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, userFrom(r).Public())
}

type updateMeRequest struct {
	Name string `json:"name"`
}

// updateMe answers PATCH /me, updating the display name.
func (h *userHandler) updateMe(w http.ResponseWriter, r *http.Request) {
	if !h.requireRepo(w) {
		return
	}
	var req updateMeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Name == "" {
		writeError(w, http.StatusBadRequest, "name cannot be empty")
		return
	}
	u := userFrom(r)
	u.Name = req.Name
	if err := h.repo.UpdateUser(r.Context(), u); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("updating profile: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, u.Public())
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

// changePassword answers PUT /me/password. It requires the current
// password and invalidates all previously issued tokens.
func (h *userHandler) changePassword(w http.ResponseWriter, r *http.Request) {
	if !h.requireRepo(w) {
		return
	}
	var req changePasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if len(req.NewPassword) < minPasswordLen {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("new password must be at least %d characters", minPasswordLen))
		return
	}
	u := userFrom(r)
	if err := checkPassword(u.PasswordHash, req.CurrentPassword); err != nil {
		writeError(w, http.StatusUnauthorized, "current password is wrong")
		return
	}
	hash, err := hashPassword(req.NewPassword)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	u.PasswordHash = hash
	u.TokenVersion++
	if err := h.repo.UpdateUser(r.Context(), u); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("updating password: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "password changed; log in again"})
}

// uploadPicture answers PUT /me/picture with a multipart form ("picture"
// file field), storing the image inside the API home folder.
func (h *userHandler) uploadPicture(w http.ResponseWriter, r *http.Request) {
	if !h.requireRepo(w) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxPictureSize)
	file, _, err := r.FormFile("picture")
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("reading picture (max %d MiB): %v", maxPictureSize>>20, err))
		return
	}
	defer func() { _ = file.Close() }()

	data, err := io.ReadAll(file)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("reading picture: %v", err))
		return
	}
	ext, ok := pictureExts[http.DetectContentType(data)]
	if !ok {
		writeError(w, http.StatusBadRequest, "unsupported image type: use png, jpeg, gif or webp")
		return
	}

	u := userFrom(r)
	rel := filepath.Join("users", u.ID+ext)
	abs, err := h.sb.Resolve(rel)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := os.WriteFile(abs, data, 0o600); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("saving picture: %v", err))
		return
	}
	if u.PicturePath != "" && u.PicturePath != rel {
		h.deletePicture(r, u)
	}
	u.PicturePath = rel
	if err := h.repo.UpdateUser(r.Context(), u); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("updating profile: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, u.Public())
}

// picture answers GET /users/{id}/picture serving the stored image.
func (h *userHandler) picture(w http.ResponseWriter, r *http.Request) {
	if !h.requireRepo(w) {
		return
	}
	u, err := h.repo.GetUser(r.Context(), r.PathValue("id"))
	if err != nil || u.PicturePath == "" {
		writeError(w, http.StatusNotFound, "picture not found")
		return
	}
	abs, err := h.sb.Resolve(u.PicturePath)
	if err != nil {
		writeError(w, http.StatusNotFound, "picture not found")
		return
	}
	if _, err := os.Stat(abs); err != nil {
		writeError(w, http.StatusNotFound, "picture not found")
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=60")
	http.ServeFile(w, r, abs)
}

// deletePicture removes a user's picture file (best effort).
func (h *userHandler) deletePicture(r *http.Request, u *model.User) {
	if u.PicturePath == "" {
		return
	}
	if abs, err := h.sb.Resolve(u.PicturePath); err == nil {
		if err := os.Remove(abs); err != nil && !os.IsNotExist(err) {
			slog.With("error", err).WarnContext(r.Context(), "removing user picture")
		}
	}
}
