package handlers

import (
	"html/template"
	"net/http"
	"strings"

	"service-center/internal/middleware"
	"service-center/internal/repository"
)

type AuditHandler struct {
	repo *repository.AuditRepo
	tpl  *template.Template
}

func NewAuditHandler(repo *repository.AuditRepo) *AuditHandler {
	return &AuditHandler{
		repo: repo,
		tpl:  parseTpl("web/templates/audit_list.html"),
	}
}

func (h *AuditHandler) List(w http.ResponseWriter, r *http.Request) {
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	action := r.URL.Query().Get("action")
	entity := r.URL.Query().Get("entity")

	all, _ := h.repo.ListFiltered(r.Context(), 10000, search, action, entity)
	items, page, pages := paginate(all, currentPage(r), 50)
	u, _ := middleware.GetUser(r.Context())

	render(w, h.tpl, map[string]any{
		"User": u, "Entries": items,
		"Search": search, "Action": action, "Entity": entity,
		"Active": "audit",
		"Page":   page, "Pages": pages,
		"Prev": page - 1, "Next": page + 1,
		"Msg": r.URL.Query().Get("msg"),
	})
}