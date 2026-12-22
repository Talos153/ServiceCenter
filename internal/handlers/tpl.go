package handlers

import (
	"html/template"
	"log"
	"net/http"
	"path/filepath"
	"strconv"

	"service-center/internal/models"
)

var tplFuncs = template.FuncMap{
	"roleLabel":    models.RoleLabel,
	"statusLabel":  models.StatusLabel,
	"actionLabel":  models.ActionLabel,
	"entityLabel":  models.EntityLabel,
	"detailsLabel": models.DetailsLabel,
}

func parseTpl(files ...string) *template.Template {
	if len(files) == 0 {
		panic("parseTpl: no files")
	}
	all := append([]string{"web/templates/header.html"}, files...)
	name := filepath.Base(files[0])
	return template.Must(template.New(name).Funcs(tplFuncs).ParseFiles(all...))
}

func render(w http.ResponseWriter, tpl *template.Template, data any) {
	if err := tpl.Execute(w, data); err != nil {
		log.Printf("template execute error: %v", err)
		http.Error(w, "template error: "+err.Error(), http.StatusInternalServerError)
	}
}

func currentPage(r *http.Request) int {
	p, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if p < 1 {
		p = 1
	}
	return p
}

func paginate[T any](list []T, page, perPage int) ([]T, int, int) {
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
	return list[start:end], page, pages
}