package handlers

import (
	"net/http"
	"net/url"
	"strings"
)

func redirectWithMsg(w http.ResponseWriter, r *http.Request, path, msg string) {
	if msg == "" {
		http.Redirect(w, r, path, http.StatusSeeOther)
		return
	}
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	http.Redirect(w, r, path+sep+"msg="+url.QueryEscape(msg), http.StatusSeeOther)
}