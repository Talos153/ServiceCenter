package handlers

import (
	"html/template"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"service-center/internal/middleware"
	"service-center/internal/models"
	"service-center/internal/repository"
)

type DeviceHandler struct {
	repo     *repository.DeviceRepo
	clientRp *repository.ClientRepo
	tplForm  *template.Template
}

func NewDeviceHandler(repo *repository.DeviceRepo, clientRp *repository.ClientRepo) *DeviceHandler {
	return &DeviceHandler{
		repo:     repo,
		clientRp: clientRp,
		tplForm: parseTpl("web/templates/devices_form.html"),
	}
}

func (h *DeviceHandler) NewForm(w http.ResponseWriter, r *http.Request) {
	clientID, err := strconv.ParseInt(chi.URLParam(r, "clientID"), 10, 64)
	if err != nil {
		http.Error(w, "bad client id", http.StatusBadRequest)
		return
	}
	u, _ := middleware.GetUser(r.Context())
	h.tplForm.Execute(w, map[string]any{
		"User":     u,
		"Device":   models.Device{ClientID: clientID},
		"ClientID": clientID,
		"Active":   "clients",
	})
}

func (h *DeviceHandler) Save(w http.ResponseWriter, r *http.Request) {
	clientID, err := strconv.ParseInt(chi.URLParam(r, "clientID"), 10, 64)
	if err != nil {
		http.Error(w, "bad client id", http.StatusBadRequest)
		return
	}
	_ = r.ParseForm()
	d := &models.Device{
		ClientID: clientID,
		Kind:     r.FormValue("kind"),
		Brand:    r.FormValue("brand"),
		Model:    r.FormValue("model"),
		Serial:   r.FormValue("serial"),
		Notes:    r.FormValue("notes"),
	}
	if err := h.repo.Create(r.Context(), d); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/clients/"+strconv.FormatInt(clientID, 10), http.StatusSeeOther)
}

func (h *DeviceHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		http.Error(w, "bad id", http.StatusBadRequest)
		return
	}
	d, err := h.repo.GetByID(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	_ = h.repo.Delete(r.Context(), id)
	http.Redirect(w, r, "/clients/"+strconv.FormatInt(d.ClientID, 10), http.StatusSeeOther)
}