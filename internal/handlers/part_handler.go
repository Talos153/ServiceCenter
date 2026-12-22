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

var partCategories = []string{
	"Экраны", "Аккумуляторы", "Корпуса", "Клавиатуры", "Материнские платы",
	"Камеры", "Разъёмы", "Динамики", "Прочее",
}

type PartHandler struct {
	repo    *repository.PartRepo
	val     *validator.Validator
	tplList *template.Template
	tplForm *template.Template
}

func NewPartHandler(repo *repository.PartRepo, val *validator.Validator) *PartHandler {
	return &PartHandler{
		repo:    repo,
		val:     val,
		tplList: parseTpl("web/templates/parts_list.html"),
		tplForm: parseTpl("web/templates/parts_form.html"),
	}
}

func (h *PartHandler) List(w http.ResponseWriter, r *http.Request) {
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	category := strings.TrimSpace(r.URL.Query().Get("category"))
	sortBy := r.URL.Query().Get("sort")
	sortDir := r.URL.Query().Get("dir")
	if sortBy == "" {
		sortBy = "id"
	}
	if sortDir == "" {
		sortDir = "asc"
	}
	all, err := h.repo.List(r.Context(), search, category, sortBy, sortDir)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	items, page, pages := paginate(all, currentPage(r), 20)
	u, _ := middleware.GetUser(r.Context())
	render(w, h.tplList, map[string]any{
		"User": u, "Parts": items, "Active": "parts",
		"Search": search, "Category": category,
		"Sort": sortBy, "Dir": sortDir,
		"Categories": partCategories,
		"CanEdit":    u.Role != models.RoleTechnician,
		"Page": page, "Pages": pages,
		"Prev": page - 1, "Next": page + 1,
		"Msg": r.URL.Query().Get("msg"),
	})
}

func (h *PartHandler) NewForm(w http.ResponseWriter, r *http.Request) {
	u, _ := middleware.GetUser(r.Context())
	h.tplForm.Execute(w, map[string]any{
		"User": u, "Part": models.Part{}, "IsNew": true,
		"Categories": partCategories, "Error": "", "Active": "parts",
	})
}

func (h *PartHandler) EditForm(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		http.Error(w, "bad id", http.StatusBadRequest)
		return
	}
	p, err := h.repo.GetByID(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	u, _ := middleware.GetUser(r.Context())
	h.tplForm.Execute(w, map[string]any{
		"User": u, "Part": p, "IsNew": false,
		"Categories": partCategories, "Error": "", "Active": "parts",
	})
}

func (h *PartHandler) Save(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	price, _ := strconv.ParseFloat(strings.ReplaceAll(r.FormValue("price"), ",", "."), 64)
	quantity, _ := strconv.Atoi(r.FormValue("quantity"))
	p := &models.Part{
		Name:     strings.TrimSpace(r.FormValue("name")),
		SKU:      strings.TrimSpace(r.FormValue("sku")),
		Category: strings.TrimSpace(r.FormValue("category")),
		Quantity: quantity,
		Price:    price,
	}
	idStr := chi.URLParam(r, "id")
	var editID int64
	if idStr != "" {
		editID, _ = strconv.ParseInt(idStr, 10, 64)
		p.ID = editID
	}
	if err := h.val.ValidatePart(p.Name, p.SKU, p.Price, p.Quantity); err != nil {
		h.renderFormError(w, r, p, editID == 0, err.Error())
		return
	}
	exists, err := h.repo.ExistsByNameOrSKU(r.Context(), p.Name, p.SKU, editID)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if exists {
		h.renderFormError(w, r, p, editID == 0, "Такая деталь уже есть на складе (совпадает название или артикул)")
		return
	}
	if editID == 0 {
		if err := h.repo.Create(r.Context(), p); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
	} else {
		if err := h.repo.Update(r.Context(), p); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
	}
	redirectWithMsg(w, r, "/parts", "Деталь сохранена")
}

func (h *PartHandler) renderFormError(w http.ResponseWriter, r *http.Request, p *models.Part, isNew bool, msg string) {
	u, _ := middleware.GetUser(r.Context())
	w.WriteHeader(http.StatusBadRequest)
	h.tplForm.Execute(w, map[string]any{
		"User": u, "Part": p, "IsNew": isNew,
		"Categories": partCategories, "Error": msg, "Active": "parts",
	})
}

func (h *PartHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		http.Error(w, "bad id", http.StatusBadRequest)
		return
	}
	if err := h.repo.Delete(r.Context(), id); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	redirectWithMsg(w, r, "/parts", "Деталь удалена")
}

func (h *PartHandler) AdjustQuantity(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		http.Error(w, "bad id", http.StatusBadRequest)
		return
	}
	delta, _ := strconv.Atoi(r.FormValue("delta"))
	if delta == 0 {
		http.Redirect(w, r, "/parts", http.StatusSeeOther)
		return
	}
	if err := h.repo.AddQuantity(r.Context(), id, delta); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	redirectWithMsg(w, r, "/parts", "Количество изменено")
}