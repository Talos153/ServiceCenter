package handlers

import (
	"context"
	"html/template"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"service-center/internal/middleware"
	"service-center/internal/models"
	"service-center/internal/repository"
)

var deviceKinds = []string{
	"Телефон", "Смартфон", "Ноутбук", "Компьютер", "Планшет",
	"Телевизор", "Монитор", "Принтер", "Наушники", "Колонка", "Другое",
}

type OrderHandler struct {
	repo      *repository.OrderRepo
	clientRp  *repository.ClientRepo
	deviceRp  *repository.DeviceRepo
	userRepo  *repository.UserRepo
	serviceRp *repository.ServiceRepo
	partRp    *repository.PartRepo
	auditRp   *repository.AuditRepo
	tplList   *template.Template
	tplForm   *template.Template
	tplView   *template.Template
}

func NewOrderHandler(
	repo *repository.OrderRepo,
	clientRp *repository.ClientRepo,
	deviceRp *repository.DeviceRepo,
	userRepo *repository.UserRepo,
	serviceRp *repository.ServiceRepo,
	partRp *repository.PartRepo,
	auditRp *repository.AuditRepo,
) *OrderHandler {
	return &OrderHandler{
		repo: repo, clientRp: clientRp, deviceRp: deviceRp, userRepo: userRepo,
		serviceRp: serviceRp, partRp: partRp, auditRp: auditRp,
		tplList: parseTpl("web/templates/orders_list.html"),
		tplForm: parseTpl("web/templates/orders_form.html"),
		tplView: parseTpl("web/templates/orders_view.html"),
	}
}

func (h *OrderHandler) audit(r *http.Request, action string, entityID int64, details string) {
	u, _ := middleware.GetUser(r.Context())
	uid := u.UserID
	h.auditRp.Log(r.Context(), &uid, u.Username, action, "order", &entityID, details)
}

type orderFilterVM struct {
	Status   string
	Statuses []string
	Mine     bool
	IsAdmin  bool
}

func allStatuses() []string {
	return []string{models.OrderNew, models.OrderInProgress, models.OrderDone, models.OrderCanceled}
}

func (h *OrderHandler) List(w http.ResponseWriter, r *http.Request) {
	u, _ := middleware.GetUser(r.Context())
	status := r.URL.Query().Get("status")
	sortBy := r.URL.Query().Get("sort")
	sortDir := r.URL.Query().Get("dir")
	page := currentPage(r)
	
	if sortBy == "" {
		sortBy = "id"
	}
	if sortDir == "" {
		sortDir = "desc"
	}
	
	var restrictAssignee *int64
	onlyUnassignedOrMine := false
	if u.Role == models.RoleTechnician {
		onlyUnassignedOrMine = true
		status = models.OrderNew
	}
	
	all, total, err := h.repo.ListPaginated(r.Context(), status, restrictAssignee, onlyUnassignedOrMine, u.UserID, sortBy, sortDir, page, 20)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	
	pages := (total + 20 - 1) / 20
	if pages < 1 {
		pages = 1
	}
	
	render(w, h.tplList, map[string]any{
		"User": u, "Orders": all,
		"Filter": orderFilterVM{Status: status, IsAdmin: u.Role == models.RoleAdmin || u.Role == models.RoleManager, Statuses: allStatuses()},
		"Sort": sortBy, "Dir": sortDir,
		"CanCreate": u.Role == models.RoleAdmin || u.Role == models.RoleManager,
		"Active":    "orders",
		"Page":      page, "Pages": pages,
		"Prev": page - 1, "Next": page + 1,
		"Msg": r.URL.Query().Get("msg"),
	})
}

func (h *OrderHandler) NewForm(w http.ResponseWriter, r *http.Request) {
	u, _ := middleware.GetUser(r.Context())
	if u.Role == models.RoleTechnician {
		http.Error(w, "доступ запрещён", http.StatusForbidden)
		return
	}
	clients, _ := h.clientRp.List(r.Context())
	services, _ := h.serviceRp.ListAll(r.Context())
	parts, _ := h.partRp.ListAll(r.Context())

	preClient := r.URL.Query().Get("client_id")

	render(w, h.tplForm, map[string]any{
		"User": u, "IsNew": true,
		"Order":   models.Order{Status: models.OrderNew},
		"Clients": clients, "Services": services, "Parts": parts,
		"DeviceKinds":     deviceKinds,
		"Statuses":        allStatuses(),
		"PreClient":       preClient,
		"CurrentUserID":   u.UserID,
		"CurrentUserName": u.FullName,
		"Error":           "",
		"Active":          "orders",
	})
}

func (h *OrderHandler) EditForm(w http.ResponseWriter, r *http.Request) {
	u, _ := middleware.GetUser(r.Context())
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		http.Error(w, "bad id", http.StatusBadRequest)
		return
	}
	o, err := h.repo.GetByID(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if o.Status == models.OrderDone {
		http.Redirect(w, r, "/orders/"+strconv.FormatInt(id, 10)+"?err=Заказ+завершён", http.StatusSeeOther)
		return
	}
	if u.Role == models.RoleTechnician {
		if o.AssigneeID == nil || *o.AssigneeID != u.UserID {
			http.Error(w, "доступ запрещён", http.StatusForbidden)
			return
		}
	}
	services, _ := h.serviceRp.ListAll(r.Context())
	clients, _ := h.clientRp.List(r.Context())
	parts, _ := h.partRp.ListAll(r.Context())

	render(w, h.tplForm, map[string]any{
		"User": u, "IsNew": false, "Order": o,
		"Clients": clients, "Services": services, "Parts": parts,
		"DeviceKinds":     deviceKinds,
		"Statuses":        allStatuses(),
		"CurrentUserID":   u.UserID,
		"CurrentUserName": u.FullName,
		"Error":           "",
		"Active":          "orders",
	})
}

func (h *OrderHandler) Save(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	u, _ := middleware.GetUser(r.Context())

	idStr := chi.URLParam(r, "id")
	if idStr != "" {
		editID, _ := strconv.ParseInt(idStr, 10, 64)
		o, err := h.repo.GetByID(r.Context(), editID)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if o.Status == models.OrderDone {
			redirectWithMsg(w, r, "/orders/"+strconv.FormatInt(o.ID, 10), "Заказ создан")
			return
		}
		if u.Role == models.RoleTechnician && (o.AssigneeID == nil || *o.AssigneeID != u.UserID) {
			http.Error(w, "доступ запрещён", http.StatusForbidden)
			return
		}
		o.Description = strings.TrimSpace(r.FormValue("description"))
		_ = h.repo.Update(r.Context(), o)
			redirectWithMsg(w, r, "/orders/"+strconv.FormatInt(editID, 10), "Заказ сохранён")
		return
	}

	clientID, _ := strconv.ParseInt(r.FormValue("client_id"), 10, 64)
	newClientName := strings.TrimSpace(r.FormValue("new_client_name"))
	newClientPhone := strings.TrimSpace(r.FormValue("new_client_phone"))
	newClientAddress := strings.TrimSpace(r.FormValue("new_client_address"))

	deviceKind := strings.TrimSpace(r.FormValue("device_kind"))
	deviceBrand := strings.TrimSpace(r.FormValue("device_brand"))
	deviceModel := strings.TrimSpace(r.FormValue("device_model"))
	deviceSerial := strings.TrimSpace(r.FormValue("device_serial"))
	description := strings.TrimSpace(r.FormValue("description"))

	serviceNames := r.Form["service_name"]
	partNames := r.Form["replace_part"]

	var cleanedServices []string
	for _, s := range serviceNames {
		s = strings.TrimSpace(s)
		if s != "" {
			cleanedServices = append(cleanedServices, s)
		}
	}
	var cleanedParts []string
	for _, p := range partNames {
		p = strings.TrimSpace(p)
		if p != "" {
			cleanedParts = append(cleanedParts, p)
		}
	}

	if clientID == 0 && (newClientName == "" || newClientPhone == "") {
		h.renderFormError(w, r, "Необходимо выбрать клиента или указать ФИО и телефон нового клиента")
		return
	}
	if deviceKind == "" {
		h.renderFormError(w, r, "Укажите тип устройства")
		return
	}
	if description == "" {
		h.renderFormError(w, r, "Укажите причину поломки")
		return
	}
	if len(cleanedServices) == 0 {
		h.renderFormError(w, r, "Укажите хотя бы одну услугу")
		return
	}

	if clientID == 0 {
		c := &models.Client{FullName: newClientName, Phone: newClientPhone, Address: newClientAddress}
		if err := h.clientRp.Create(r.Context(), c); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		clientID = c.ID
	}

	dev := &models.Device{ClientID: clientID, Kind: deviceKind, Brand: deviceBrand, Model: deviceModel, Serial: deviceSerial}
	if err := h.deviceRp.Create(r.Context(), dev); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	var svcList []*models.Service
	for _, name := range cleanedServices {
		svc, err := h.serviceRp.FindByName(r.Context(), name)
		if err != nil {
			s := &models.Service{Name: name, Price: 0}
			if err := h.serviceRp.Create(r.Context(), s); err != nil {
				http.Error(w, "internal error", http.StatusInternalServerError)
				return
			}
			svc = s
		}
		svcList = append(svcList, svc)
	}

	allParts, _ := h.partRp.ListAll(r.Context())
	var partList []*models.Part
	for _, name := range cleanedParts {
		var found *models.Part
		for i := range allParts {
			if strings.EqualFold(allParts[i].Name, name) {
				found = &allParts[i]
				break
			}
		}
		if found != nil && found.Quantity < 1 {
			h.renderFormError(w, r, "Недостаточно деталей на складе: "+found.Name)
			return
		}
		partList = append(partList, found)
	}

	total := 0.0
	for _, s := range svcList {
		total += s.Price
	}
	for _, p := range partList {
		if p != nil {
			total += p.Price
		}
	}

	uid := u.UserID
	var firstSvcID *int64
	if len(svcList) > 0 {
		v := svcList[0].ID
		firstSvcID = &v
	}

	o := &models.Order{
		ClientID:    clientID,
		DeviceID:    dev.ID,
		AcceptedBy:  &uid,
		ServiceID:   firstSvcID,
		ServiceName: "",
		ReplacePart: "",
		Description: description,
		Status:      models.OrderNew,
		Price:       total,
		TotalPrice:  total,
	}
	if err := h.repo.Create(r.Context(), o); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	for _, s := range svcList {
		if err := h.repo.AddService(r.Context(), &models.OrderService{
			OrderID: o.ID, ServiceID: s.ID, Price: s.Price,
		}); err != nil {
			http.Error(w, "add service error: "+err.Error(), http.StatusInternalServerError)
			return
		}
	}

	for _, p := range partList {
		if p == nil {
			continue
		}
		if err := h.partRp.AddToOrder(r.Context(), &models.OrderPart{
			OrderID: o.ID, PartID: p.ID, Quantity: 1, Price: p.Price,
		}); err != nil {
			http.Error(w, "add part error: "+err.Error(), http.StatusInternalServerError)
			return
		}
		_ = h.partRp.DecreaseQuantity(r.Context(), p.ID, 1)
	}

	h.audit(r, "create", o.ID, description)
	http.Redirect(w, r, "/orders/"+strconv.FormatInt(o.ID, 10), http.StatusSeeOther)
}

func (h *OrderHandler) renderFormError(w http.ResponseWriter, r *http.Request, msg string) {
	u, _ := middleware.GetUser(r.Context())
	clients, _ := h.clientRp.List(r.Context())
	services, _ := h.serviceRp.ListAll(r.Context())
	parts, _ := h.partRp.ListAll(r.Context())
	w.WriteHeader(http.StatusBadRequest)
	render(w, h.tplForm, map[string]any{
		"User": u, "IsNew": true, "Order": models.Order{Status: models.OrderNew},
		"Clients": clients, "Services": services, "Parts": parts,
		"DeviceKinds": deviceKinds,
		"Statuses":    allStatuses(), "Error": msg,
		"CurrentUserID":   u.UserID,
		"CurrentUserName": u.FullName,
		"Active":          "orders",
	})
}

func (h *OrderHandler) View(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		http.Error(w, "bad id", http.StatusBadRequest)
		return
	}
	o, err := h.repo.GetByID(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	u, _ := middleware.GetUser(r.Context())

	if u.Role == models.RoleTechnician {
		if o.AssigneeID != nil && *o.AssigneeID != u.UserID {
			http.Error(w, "доступ запрещён", http.StatusForbidden)
			return
		}
	}

	client, _ := h.clientRp.GetByID(r.Context(), o.ClientID)
	device, _ := h.deviceRp.GetByID(r.Context(), o.DeviceID)
	orderParts, _ := h.partRp.ListOrderParts(r.Context(), id)
	orderServices, _ := h.repo.ListOrderServices(r.Context(), id)
	allParts, _ := h.partRp.ListAll(r.Context())
	allServices, _ := h.serviceRp.ListAll(r.Context())

	var assigneeName, acceptedName string
	if o.AssigneeID != nil {
		if usr, err := h.userRepo.GetByID(r.Context(), *o.AssigneeID); err == nil {
			assigneeName = usr.FullName
		}
	}
	if o.AcceptedBy != nil {
		if usr, err := h.userRepo.GetByID(r.Context(), *o.AcceptedBy); err == nil {
			acceptedName = usr.FullName
		}
	}

	isDone := o.Status == models.OrderDone
	isTech := u.Role == models.RoleTechnician
	isStaff := u.Role == models.RoleAdmin || u.Role == models.RoleManager
	ownsOrder := isTech && o.AssigneeID != nil && *o.AssigneeID == u.UserID

	canTake := !isDone && isTech && o.AssigneeID == nil
	canFinish := !isDone && ownsOrder && o.Status == models.OrderInProgress
	canEdit := !isDone && (isStaff || ownsOrder)
	canModifyParts := !isDone && ownsOrder
	canModifyServices := !isDone && ownsOrder
	canDelete := !isDone && isStaff
	canCancel := !isDone && o.Status != models.OrderCanceled &&
		(u.Role == models.RoleAdmin || (isTech && o.AssigneeID != nil && *o.AssigneeID == u.UserID))

	render(w, h.tplView, map[string]any{
		"User": u, "Order": o, "Client": client, "Device": device,
		"AssigneeName": assigneeName, "AcceptedName": acceptedName,
		"OrderParts": orderParts, "Parts": allParts,
		"OrderServices": orderServices, "Services": allServices,
		"CanTake": canTake, "CanFinish": canFinish,
		"CanEdit": canEdit, "CanDelete": canDelete,
		"IsDone":         isDone,
		"CanModifyParts": canModifyParts, "CanModifyServices": canModifyServices,
		"Error":  r.URL.Query().Get("err"),
		"Active": "orders",
		"Msg": r.URL.Query().Get("msg"),
		"CanCancel": canCancel,
	})
}

func (h *OrderHandler) Delete(w http.ResponseWriter, r *http.Request) {
	u, _ := middleware.GetUser(r.Context())
	if u.Role == models.RoleTechnician {
		http.Error(w, "доступ запрещён", http.StatusForbidden)
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		http.Error(w, "bad id", http.StatusBadRequest)
		return
	}
	_ = h.repo.Delete(r.Context(), id)
	h.audit(r, "delete", id, "")
	redirectWithMsg(w, r, "/orders", "Заказ удалён")
}

func (h *OrderHandler) DevicesByClient(w http.ResponseWriter, r *http.Request) {
	clientID, err := strconv.ParseInt(chi.URLParam(r, "clientID"), 10, 64)
	if err != nil {
		http.Error(w, "bad client id", http.StatusBadRequest)
		return
	}
	devices, err := h.deviceRp.ListByClient(r.Context(), clientID)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte("["))
	for i, d := range devices {
		if i > 0 {
			w.Write([]byte(","))
		}
		label := d.Kind + " " + d.Brand + " " + d.Model
		w.Write([]byte(`{"id":` + strconv.FormatInt(d.ID, 10) + `,"label":"` + jsonEscape(label) + `"}`))
	}
	w.Write([]byte("]"))
}

func jsonEscape(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return s
}

func (h *OrderHandler) Accept(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		http.Error(w, "bad id", http.StatusBadRequest)
		return
	}
	u, _ := middleware.GetUser(r.Context())
	if u.Role != models.RoleTechnician {
		http.Error(w, "взять заказ может только мастер", http.StatusForbidden)
		return
	}
	o, err := h.repo.GetByID(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if o.Status == models.OrderDone {
		http.Error(w, "заказ завершён", http.StatusBadRequest)
		return
	}
	if o.AssigneeID != nil {
		http.Error(w, "заказ уже принят", http.StatusBadRequest)
		return
	}
	uid := u.UserID
	o.AssigneeID = &uid
	o.Status = models.OrderInProgress
	if err := h.repo.Update(r.Context(), o); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	h.audit(r, "accept", id, u.FullName)
	redirectWithMsg(w, r, "/orders/"+strconv.FormatInt(id, 10), "Заказ принят")
}

func (h *OrderHandler) MarkDone(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		http.Error(w, "bad id", http.StatusBadRequest)
		return
	}
	u, _ := middleware.GetUser(r.Context())
	if u.Role != models.RoleTechnician {
		http.Error(w, "завершить может только мастер", http.StatusForbidden)
		return
	}
	o, err := h.repo.GetByID(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if o.AssigneeID == nil || *o.AssigneeID != u.UserID {
		http.Error(w, "завершить может только мастер, взявший заказ", http.StatusForbidden)
		return
	}
	if o.Status != models.OrderInProgress {
		http.Error(w, "заказ не в работе", http.StatusBadRequest)
		return
	}
	o.Status = models.OrderDone
	if err := h.repo.Update(r.Context(), o); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	h.audit(r, "done", id, "")
	redirectWithMsg(w, r, "/orders/"+strconv.FormatInt(id, 10), "Заказ завершён")
}

func (h *OrderHandler) recalc(ctx context.Context, orderID int64) {
	total := 0.0
	svcs, _ := h.repo.ListOrderServices(ctx, orderID)
	for _, s := range svcs {
		total += s.Price
	}
	ops, _ := h.partRp.ListOrderParts(ctx, orderID)
	for _, p := range ops {
		total += p.Price * float64(p.Quantity)
	}
	_ = h.repo.UpdateTotals(ctx, orderID, total)
}

func (h *OrderHandler) AddPart(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		http.Error(w, "bad id", http.StatusBadRequest)
		return
	}
	o, err := h.repo.GetByID(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	u, _ := middleware.GetUser(r.Context())
	if o.Status == models.OrderDone || o.Status == models.OrderCanceled {
		redirectWithMsg(w, r, "/orders/"+strconv.FormatInt(id, 10), "Заказ закрыт")
		return
	}
	if u.Role != models.RoleTechnician || o.AssigneeID == nil || *o.AssigneeID != u.UserID {
		http.Error(w, "доступ запрещён", http.StatusForbidden)
		return
	}

	_ = r.ParseForm()
	partID, _ := strconv.ParseInt(r.FormValue("part_id"), 10, 64)
	qty, _ := strconv.Atoi(r.FormValue("quantity"))
	if qty <= 0 {
		qty = 1
	}

	part, err := h.partRp.GetByID(r.Context(), partID)
	if err != nil {
		redirectWithMsg(w, r, "/orders/"+strconv.FormatInt(id, 10), "Деталь не найдена")
		return
	}

	existing, _ := h.partRp.ListOrderParts(r.Context(), id)
	for _, op := range existing {
		if op.PartID == partID {
			redirectWithMsg(w, r, "/orders/"+strconv.FormatInt(id, 10), "Такая деталь уже добавлена")
			return
		}
	}

	if part.Quantity < qty {
		redirectWithMsg(w, r, "/orders/"+strconv.FormatInt(id, 10), "Недостаточно деталей на складе")
		return
	}

	op := &models.OrderPart{OrderID: id, PartID: partID, Quantity: qty, Price: part.Price}
	if err := h.partRp.AddToOrder(r.Context(), op); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	_ = h.partRp.DecreaseQuantity(r.Context(), partID, qty)
	h.recalc(r.Context(), id)
	h.audit(r, "add_part", id, part.Name+" x"+strconv.Itoa(qty))
	redirectWithMsg(w, r, "/orders/"+strconv.FormatInt(id, 10), "Деталь добавлена")
}

func (h *OrderHandler) AddService(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		http.Error(w, "bad id", http.StatusBadRequest)
		return
	}
	o, err := h.repo.GetByID(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	u, _ := middleware.GetUser(r.Context())
	if o.Status == models.OrderDone || o.Status == models.OrderCanceled {
		redirectWithMsg(w, r, "/orders/"+strconv.FormatInt(id, 10), "Заказ закрыт")
		return
	}
	if u.Role != models.RoleTechnician || o.AssigneeID == nil || *o.AssigneeID != u.UserID {
		http.Error(w, "доступ запрещён", http.StatusForbidden)
		return
	}

	_ = r.ParseForm()
	serviceID, _ := strconv.ParseInt(r.FormValue("service_id"), 10, 64)
	svc, err := h.serviceRp.GetByID(r.Context(), serviceID)
	if err != nil {
		redirectWithMsg(w, r, "/orders/"+strconv.FormatInt(id, 10), "Услуга не найдена")
		return
	}

	existing, _ := h.repo.ListOrderServices(r.Context(), id)
	for _, os := range existing {
		if os.ServiceID == serviceID {
			redirectWithMsg(w, r, "/orders/"+strconv.FormatInt(id, 10), "Такая услуга уже добавлена")
			return
		}
	}

	_ = h.repo.AddService(r.Context(), &models.OrderService{OrderID: id, ServiceID: svc.ID, Price: svc.Price})
	h.recalc(r.Context(), id)
	redirectWithMsg(w, r, "/orders/"+strconv.FormatInt(id, 10), "Услуга добавлена")
}

func (h *OrderHandler) RemovePart(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		http.Error(w, "bad id", http.StatusBadRequest)
		return
	}
	orderPartID, _ := strconv.ParseInt(r.URL.Query().Get("opid"), 10, 64)
	if orderPartID == 0 {
		orderPartID, _ = strconv.ParseInt(r.FormValue("opid"), 10, 64)
	}
	o, err := h.repo.GetByID(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	u, _ := middleware.GetUser(r.Context())
	if o.Status == models.OrderDone || o.Status == models.OrderCanceled {
		redirectWithMsg(w, r, "/orders/"+strconv.FormatInt(id, 10), "Заказ закрыт")
		return
	}
	if u.Role != models.RoleTechnician || o.AssigneeID == nil || *o.AssigneeID != u.UserID {
		http.Error(w, "доступ запрещён", http.StatusForbidden)
		return
	}

	orderParts, _ := h.partRp.ListOrderParts(r.Context(), id)
	for _, op := range orderParts {
		if op.ID == orderPartID {
			_ = h.partRp.AddQuantity(r.Context(), op.PartID, op.Quantity)
			break
		}
	}
	_ = h.partRp.RemoveFromOrder(r.Context(), orderPartID)
	h.recalc(r.Context(), id)
	redirectWithMsg(w, r, "/orders/"+strconv.FormatInt(id, 10), "Деталь убрана")
}

func (h *OrderHandler) RemoveService(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		http.Error(w, "bad id", http.StatusBadRequest)
		return
	}
	orderServiceID, _ := strconv.ParseInt(r.URL.Query().Get("osid"), 10, 64)
	if orderServiceID == 0 {
		orderServiceID, _ = strconv.ParseInt(r.FormValue("osid"), 10, 64)
	}
	o, err := h.repo.GetByID(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	u, _ := middleware.GetUser(r.Context())
	if o.Status == models.OrderDone || o.Status == models.OrderCanceled {
		redirectWithMsg(w, r, "/orders/"+strconv.FormatInt(id, 10), "Заказ закрыт")
		return
	}
	if u.Role != models.RoleTechnician || o.AssigneeID == nil || *o.AssigneeID != u.UserID {
		http.Error(w, "доступ запрещён", http.StatusForbidden)
		return
	}

	_ = h.repo.RemoveService(r.Context(), orderServiceID)
	h.recalc(r.Context(), id)
	redirectWithMsg(w, r, "/orders/"+strconv.FormatInt(id, 10), "Услуга убрана")
}

func (h *OrderHandler) renderEditError(w http.ResponseWriter, r *http.Request, orderID int64, msg string) {
	u, _ := middleware.GetUser(r.Context())
	o, _ := h.repo.GetByID(r.Context(), orderID)
	clients, _ := h.clientRp.List(r.Context())
	services, _ := h.serviceRp.ListAll(r.Context())
	parts, _ := h.partRp.ListAll(r.Context())
	w.WriteHeader(http.StatusBadRequest)
	render(w, h.tplForm, map[string]any{
		"User": u, "IsNew": false, "Order": o,
		"Clients": clients, "Services": services, "Parts": parts,
		"DeviceKinds": deviceKinds,
		"Statuses":    allStatuses(), "Error": msg,
		"CurrentUserID":   u.UserID,
		"CurrentUserName": u.FullName,
		"Active":          "orders",
	})
}

func (h *OrderHandler) Cancel(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		http.Error(w, "bad id", http.StatusBadRequest)
		return
	}
	u, _ := middleware.GetUser(r.Context())
	o, err := h.repo.GetByID(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if o.Status == models.OrderDone || o.Status == models.OrderCanceled {
		redirectWithMsg(w, r, "/orders/"+strconv.FormatInt(id, 10), "Заказ нельзя отменить")
		return
	}
	if u.Role != models.RoleAdmin && (o.AssigneeID == nil || *o.AssigneeID != u.UserID) {
		http.Error(w, "отменить может только мастер, взявший заказ, или админ", http.StatusForbidden)
		return
	}
	_ = r.ParseForm()
	reason := strings.TrimSpace(r.FormValue("reason"))
	if reason == "" {
		redirectWithMsg(w, r, "/orders/"+strconv.FormatInt(id, 10), "Укажите причину отмены")
		return
	}
	o.Status = models.OrderCanceled
	o.CancelReason = reason
	if err := h.repo.Update(r.Context(), o); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	h.audit(r, "cancel", id, reason)
	redirectWithMsg(w, r, "/orders/"+strconv.FormatInt(id, 10), "Заказ отменён")

}
