package models

import "strings"


type AuditEntry struct {
	ID        int64
	UserID    *int64
	Username  string
	Action    string
	Entity    string
	EntityID  *int64
	Details   string
	CreatedAt string
}

func ActionLabel(action string) string {
	switch action {
	case "create":
		return "Создание"
	case "update":
		return "Изменение"
	case "delete":
		return "Удаление"
	case "accept":
		return "Принятие заказа"
	case "done":
		return "Завершение заказа"
	case "add_part":
		return "Добавление детали"
	case "add_service":
		return "Добавление услуги"
	}
	return action
}

func EntityLabel(entity string) string {
	switch entity {
	case "client":
		return "Клиент"
	case "order":
		return "Заказ"
	case "part":
		return "Деталь"
	case "service":
		return "Услуга"
	case "user":
		return "Пользователь"
	}
	return entity
}

func DetailsLabel(details string) string {
	if details == "" {
		return ""
	}
	repl := strings.NewReplacer(
		"status=new", "статус: Принят",
		"status=in_progress", "статус: В работе",
		"status=done", "статус: Готов",
		"status=canceled", "статус: Отменён",
	)
	return repl.Replace(details)
}