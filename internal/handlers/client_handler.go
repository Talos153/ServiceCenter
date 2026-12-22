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

type ClientHandler struct {
	repo     *repository.ClientRepo
	deviceRp *repository.DeviceRepo
	orderRp  *repository.OrderRepo
	auditRp  *repository.AuditRepo
	val      *validator.Validator
	tplList  *template.Template
	tplForm  *template.Template
	tplView  *template.Template
}

func NewClientHandler(repo *repository.ClientRepo, deviceRp *repository.DeviceRepo, orderRp *repository.OrderRepo, auditRp *repository.AuditRepo, val *validator.Validator) *ClientHandler {
	return &ClientHandler{
		repo:     repo,
		deviceRp: deviceRp,
		orderRp:  orderRp,
		auditRp:  auditRp,
		val:      val,
		tplList:  parseTpl("web/templates/clients_list.html"),
		tplForm:  parseTpl("web/templates/clients_form.html"),
		tplView:  parseTpl("web/templates/clients_view.html"),
	}
}

func (h *ClientHandler) audit(r *http.Request, action string, entityID int64, details string) {
	u, _ := middleware.GetUser(r.Context())
	uid := u.UserID
	h.auditRp.Log(r.Context(), &uid, u.Username, action, "client", &entityID, details)
}

func (h *ClientHandler) List(w http.ResponseWriter, r *http.Request) {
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
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	items, page, pages := paginate(all, currentPage(r), 20)
	u, _ := middleware.GetUser(r.Context())
	render(w, h.tplList, map[string]any{
		"User": u, "Clients": items, "Active": "clients",
		"Search": search, "Sort": sortBy, "Dir": sortDir,
		"Page": page, "Pages": pages,
		"Prev": page - 1, "Next": page + 1,
		"Msg": r.URL.Query().Get("msg"),
	})
}

func (h *ClientHandler) NewForm(w http.ResponseWriter, r *http.Request) {
	u, _ := middleware.GetUser(r.Context())
	render(w, h.tplForm, map[string]any{"User": u, "Client": models.Client{}, "IsNew": true, "Error": "", "Active": "clients"})
}

func (h *ClientHandler) EditForm(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		http.Error(w, "bad id", http.StatusBadRequest)
		return
	}
	c, err := h.repo.GetByID(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	u, _ := middleware.GetUser(r.Context())
	render(w, h.tplForm, map[string]any{"User": u, "Client": c, "IsNew": false, "Error": "", "Active": "clients"})
}

func (h *ClientHandler) Save(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	c := &models.Client{
		FullName: strings.TrimSpace(r.FormValue("full_name")),
		Phone:    strings.TrimSpace(r.FormValue("phone")),
		Email:    strings.TrimSpace(r.FormValue("email")),
		Address:  strings.TrimSpace(r.FormValue("address")),
		Comment:  r.FormValue("comment"),
	}
	if err := h.val.ValidateClient(c.FullName, c.Phone); err != nil {
		h.renderFormError(w, r, c, err.Error())
		return
	}
	idStr := chi.URLParam(r, "id")
	if idStr == "" {
		if err := h.repo.Create(r.Context(), c); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		h.audit(r, "create", c.ID, c.FullName)
	} else {
		id, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil {
			http.Error(w, "bad id", http.StatusBadRequest)
			return
		}
		c.ID = id
		if err := h.repo.Update(r.Context(), c); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		h.audit(r, "update", id, c.FullName)
	}
	redirectWithMsg(w, r, "/clients", "Клиент сохранён")
}

func (h *ClientHandler) renderFormError(w http.ResponseWriter, r *http.Request, c *models.Client, msg string) {
	u, _ := middleware.GetUser(r.Context())
	isNew := c.ID == 0
	w.WriteHeader(http.StatusBadRequest)
	render(w, h.tplForm, map[string]any{"User": u, "Client": c, "IsNew": isNew, "Error": msg, "Active": "clients"})
}

func (h *ClientHandler) View(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		http.Error(w, "bad id", http.StatusBadRequest)
		return
	}
	c, err := h.repo.GetByID(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	orders, err := h.orderRp.ListByClientID(r.Context(), id)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	u, _ := middleware.GetUser(r.Context())
	render(w, h.tplView, map[string]any{
		"User": u, "Client": c, "Orders": orders, "Active": "clients",
		"Msg": r.URL.Query().Get("msg"),
	})
}

func (h *ClientHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		http.Error(w, "bad id", http.StatusBadRequest)
		return
	}
	if err := h.repo.Delete(r.Context(), id); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	h.audit(r, "delete", id, "")
	redirectWithMsg(w, r, "/clients", "Клиент удалён")
}