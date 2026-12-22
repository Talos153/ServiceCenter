package handlers

import (
	"html/template"
	"net/http"
	"strings"

	"service-center/internal/middleware"
	"service-center/internal/models"
	"service-center/internal/repository"
)

type HistoryHandler struct {
	repo *repository.OrderRepo
	tpl  *template.Template
}

func NewHistoryHandler(repo *repository.OrderRepo) *HistoryHandler {
	return &HistoryHandler{
		repo: repo,
		tpl:  parseTpl("web/templates/orders_history.html"),
	}
}

func (h *HistoryHandler) List(w http.ResponseWriter, r *http.Request) {
	u, _ := middleware.GetUser(r.Context())
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	sortBy := r.URL.Query().Get("sort")
	sortDir := r.URL.Query().Get("dir")
	page := currentPage(r)
	
	if sortBy == "" {
		sortBy = "id"
	}
	if sortDir == "" {
		sortDir = "desc"
	}
	
	var all []repository.OrderListItem
	var err error
	
	if u.Role == models.RoleTechnician {
		all, err = h.repo.ListDoneByAssigneeFiltered(r.Context(), u.UserID, search, sortBy, sortDir)
	} else {
		all, err = h.repo.ListAllDoneFiltered(r.Context(), search, sortBy, sortDir)
	}
	
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	
	items, totalPages := paginateSimple(all, page, 20)
	
	render(w, h.tpl, map[string]any{
		"User": u, "Orders": items,
		"Search": search, "Sort": sortBy, "Dir": sortDir,
		"Active": "history",
		"Page":   page, "Pages": totalPages,
		"Prev": page - 1, "Next": page + 1,
		"Msg": r.URL.Query().Get("msg"),
	})
}

func paginateSimple[T any](list []T, page, perPage int) ([]T, int) {
	total := len(list)
	pages := (total + perPage - 1) / perPage
	if pages < 1 {
		pages = 1
	}
	if page > pages {
		page = pages
	}
	start := (page - 1) * perPage
	end := start + perPage
	if start > total {
		start = total
	}
	if end > total {
		end = total
	}
	return list[start:end], pages
}