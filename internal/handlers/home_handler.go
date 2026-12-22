package handlers

import (
	"html/template"
	"net/http"

	"service-center/internal/middleware"
	"service-center/internal/models"
	"service-center/internal/repository"
)

type HomeHandler struct {
	tpl       *template.Template
	orderRepo *repository.OrderRepo
	auditRepo *repository.AuditRepo
}

func NewHomeHandler(orderRepo *repository.OrderRepo, auditRepo *repository.AuditRepo) *HomeHandler {
	return &HomeHandler{
		tpl:       parseTpl("web/templates/home.html"),
		orderRepo: orderRepo,
		auditRepo: auditRepo,
	}
}

func (h *HomeHandler) Index(w http.ResponseWriter, r *http.Request) {
	u, _ := middleware.GetUser(r.Context())
	var myOrders, activeOrders, history []repository.OrderListItem
	
	if u.Role == models.RoleTechnician {
		myOrders, _ = h.orderRepo.ListActiveByAssignee(r.Context(), u.UserID)
		history, _ = h.orderRepo.ListDoneByAssignee(r.Context(), u.UserID)
	}
	if u.Role == models.RoleAdmin || u.Role == models.RoleManager {
		activeOrders, _ = h.orderRepo.ListActive(r.Context())
		history, _ = h.orderRepo.ListAllDone(r.Context())
	}
	
	if len(history) > 5 {
		history = history[:5]
	}
	
	var recent []models.AuditEntry
	if u.Role == models.RoleAdmin {
		recent, _ = h.auditRepo.List(r.Context(), 10)
	}
	
	data := map[string]any{
		"User":         u,
		"Recent":       recent,
		"IsAdmin":      u.Role == models.RoleAdmin,
		"IsTech":       u.Role == models.RoleTechnician,
		"IsManager":    u.Role == models.RoleManager || u.Role == models.RoleAdmin,
		"MyOrders":     myOrders,
		"ActiveOrders": activeOrders,
		"History":      history,
		"Active":       "home",
		"Msg":          r.URL.Query().Get("msg"),
	}
	render(w, h.tpl, data)
}