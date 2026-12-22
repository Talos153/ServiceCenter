package handlers

import (
	"html/template"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"service-center/internal/auth"
	"service-center/internal/middleware"
	"service-center/internal/models"
	"service-center/internal/repository"
)

type UserHandler struct {
	repo    *repository.UserRepo
	tplList *template.Template
	tplForm *template.Template
}

func NewUserHandler(repo *repository.UserRepo) *UserHandler {
	return &UserHandler{
		repo:    repo,
		tplList: parseTpl("web/templates/users_list.html"),
		tplForm: parseTpl("web/templates/users_form.html"),
	}
}

func (h *UserHandler) List(w http.ResponseWriter, r *http.Request) {
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	sortBy := r.URL.Query().Get("sort")
	sortDir := r.URL.Query().Get("dir")
	if sortBy == "" {
		sortBy = "id"
	}
	if sortDir == "" {
		sortDir = "asc"
	}
	all, err := h.repo.ListFiltered(r.Context(), search, sortBy, sortDir)
	if err != nil {
		http.Error(w, "internal error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	items, page, pages := paginate(all, currentPage(r), 20)
	u, _ := middleware.GetUser(r.Context())
	render(w, h.tplList, map[string]any{
		"User": u, "Users": items, "Active": "users",
		"Search": search, "Sort": sortBy, "Dir": sortDir,
		"Page": page, "Pages": pages,
		"Prev": page - 1, "Next": page + 1,
		"Msg": r.URL.Query().Get("msg"),
	})
}

func (h *UserHandler) NewForm(w http.ResponseWriter, r *http.Request) {
	u, _ := middleware.GetUser(r.Context())
	h.tplForm.Execute(w, map[string]any{
		"User":    u,
		"IsNew":   true,
		"Editing": models.User{Role: models.RoleTechnician, IsActive: true},
		"Roles":   []string{models.RoleAdmin, models.RoleManager, models.RoleTechnician},
		"Error":   "",
		"Active":  "users",
	})
}

func (h *UserHandler) EditForm(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		http.Error(w, "bad id", http.StatusBadRequest)
		return
	}
	target, err := h.repo.GetByID(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	u, _ := middleware.GetUser(r.Context())
	h.tplForm.Execute(w, map[string]any{
		"User":    u,
		"IsNew":   false,
		"Editing": target,
		"Roles":   []string{models.RoleAdmin, models.RoleManager, models.RoleTechnician},
		"Error":   "",
		"Active":  "users",
	})
}

func (h *UserHandler) Save(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	idStr := chi.URLParam(r, "id")
	fullName := r.FormValue("full_name")
	role := r.FormValue("role")
	isActive := r.FormValue("is_active") == "1"

	if idStr == "" {
		username := r.FormValue("username")
		password := r.FormValue("password")
		if username == "" || password == "" {
			h.renderFormError(w, r, 0, "Логин и пароль обязательны", true, fullName, role, isActive)
			return
		}
		hash, err := auth.HashPassword(password)
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		newUser := &models.User{
			Username:     username,
			PasswordHash: hash,
			FullName:     fullName,
			Role:         role,
			IsActive:     isActive,
		}
		if err := h.repo.Create(r.Context(), newUser); err != nil {
			h.renderFormError(w, r, 0, "Не удалось создать пользователя (возможно, логин занят)", true, fullName, role, isActive)
			return
		}
	    redirectWithMsg(w, r, "/users", "Пользователь сохранён")
		return
	}

	id, _ := strconv.ParseInt(idStr, 10, 64)
	target, err := h.repo.GetByID(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	if target.Role == models.RoleAdmin && (role != models.RoleAdmin || !isActive) {
		n, _ := h.repo.ActiveCount(r.Context())
		if n <= 1 {
			h.renderFormError(w, r, id, "Нельзя понизить/отключить последнего активного администратора", false, fullName, role, isActive)
			return
		}
	}

	target.FullName = fullName
	target.Role = role
	target.IsActive = isActive
	if err := h.repo.Update(r.Context(), target); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	if pw := r.FormValue("password"); pw != "" {
		hash, err := auth.HashPassword(pw)
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if err := h.repo.UpdatePassword(r.Context(), id, hash); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
	}

	http.Redirect(w, r, "/users", http.StatusSeeOther)
}

func (h *UserHandler) renderFormError(w http.ResponseWriter, r *http.Request, id int64, msg string, isNew bool, fullName, role string, isActive bool) {
	u, _ := middleware.GetUser(r.Context())
	w.WriteHeader(http.StatusBadRequest)
	h.tplForm.Execute(w, map[string]any{
		"User":    u,
		"IsNew":   isNew,
		"Editing": models.User{ID: id, FullName: fullName, Role: role, IsActive: isActive},
		"Roles":   []string{models.RoleAdmin, models.RoleManager, models.RoleTechnician},
		"Error":   msg,
		"Active":  "users",
	})
}

func (h *UserHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		http.Error(w, "bad id", http.StatusBadRequest)
		return
	}
	u, _ := middleware.GetUser(r.Context())
	if u.UserID == id {
		http.Error(w, "нельзя удалить самого себя", http.StatusBadRequest)
		return
	}
	target, err := h.repo.GetByID(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if target.Role == models.RoleAdmin {
		n, _ := h.repo.ActiveCount(r.Context())
		if n <= 1 {
			http.Error(w, "нельзя удалить последнего администратора", http.StatusBadRequest)
			return
		}
	}
	_ = h.repo.Delete(r.Context(), id)
	redirectWithMsg(w, r, "/users", "Пользователь удалён")
}
