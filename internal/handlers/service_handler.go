package handlers

import (
	"html/template"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"service-center/internal/middleware"
	"service-center/internal/models"
	"service-center/internal/repository"
	"service-center/internal/validator"
)

type ServiceHandler struct {
	repo    *repository.ServiceRepo
	val     *validator.Validator
	tplList *template.Template
	tplForm *template.Template
}

func NewServiceHandler(repo *repository.ServiceRepo, val *validator.Validator) *ServiceHandler {
	return &ServiceHandler{
		repo:    repo,
		val:     val,
		tplList: parseTpl("web/templates/services_list.html"),
		tplForm: parseTpl("web/templates/services_form.html"),
	}
}

func (h *ServiceHandler) List(w http.ResponseWriter, r *http.Request) {
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	sortBy := r.URL.Query().Get("sort")
	sortDir := r.URL.Query().Get("dir")
	if sortBy == "" {
		sortBy = "id"
	}
	if sortDir == "" {
		sortDir = "asc"
	}
	all, err := h.repo.List(r.Context(), search, sortBy, sortDir)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	items, page, pages := paginate(all, currentPage(r), 20)
	u, _ := middleware.GetUser(r.Context())
	render(w, h.tplList, map[string]any{
		"User": u, "Services": items, "Active": "services",
		"Search": search, "Sort": sortBy, "Dir": sortDir,
		"CanEdit": u.Role != models.RoleTechnician,
		"Page": page, "Pages": pages,
		"Prev": page - 1, "Next": page + 1,
		"Msg": r.URL.Query().Get("msg"),
	})
}

func (h *ServiceHandler) NewForm(w http.ResponseWriter, r *http.Request) {
	u, _ := middleware.GetUser(r.Context())
	h.tplForm.Execute(w, map[string]any{"User": u, "Service": models.Service{}, "IsNew": true, "Error": "", "Active": "services"})
}

func (h *ServiceHandler) EditForm(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		http.Error(w, "bad id", http.StatusBadRequest)
		return
	}
	s, err := h.repo.GetByID(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	u, _ := middleware.GetUser(r.Context())
	h.tplForm.Execute(w, map[string]any{"User": u, "Service": s, "IsNew": false, "Error": "", "Active": "services"})
}

func (h *ServiceHandler) Save(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	price, _ := strconv.ParseFloat(strings.ReplaceAll(r.FormValue("price"), ",", "."), 64)
	s := &models.Service{
		Name:        strings.TrimSpace(r.FormValue("name")),
		Description: r.FormValue("description"),
		Price:       price,
	}
	if err := h.val.ValidateService(s.Name, s.Price); err != nil {
		h.renderFormError(w, r, s, r.URL.Path == "/services", err.Error())
		return
	}
	idStr := chi.URLParam(r, "id")
	var editID int64
	if idStr != "" {
		editID, _ = strconv.ParseInt(idStr, 10, 64)
		s.ID = editID
	}
	exists, err := h.repo.ExistsByName(r.Context(), s.Name, editID)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if exists {
		h.renderFormError(w, r, s, editID == 0, "Услуга с таким названием уже существует")
		return
	}
	if editID == 0 {
		if err := h.repo.Create(r.Context(), s); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		redirectWithMsg(w, r, "/services", "Услуга создана")
	} else {
		if err := h.repo.Update(r.Context(), s); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		redirectWithMsg(w, r, "/services", "Услуга сохранена")
	}
}

func (h *ServiceHandler) renderFormError(w http.ResponseWriter, r *http.Request, s *models.Service, isNew bool, msg string) {
	u, _ := middleware.GetUser(r.Context())
	w.WriteHeader(http.StatusBadRequest)
	h.tplForm.Execute(w, map[string]any{"User": u, "Service": s, "IsNew": isNew, "Error": msg, "Active": "services"})
}

func (h *ServiceHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		http.Error(w, "bad id", http.StatusBadRequest)
		return
	}
	if err := h.repo.Delete(r.Context(), id); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	redirectWithMsg(w, r, "/services", "Услуга удалена")
}