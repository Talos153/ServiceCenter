package handlers

import (
	"errors"
	"html/template"
	"net/http"
	"time"

	"service-center/internal/auth"
	"service-center/internal/middleware"
	"service-center/internal/service"
)

type AuthHandler struct {
	svc      *service.AuthService
	sessions *auth.SessionStore
	tpl      *template.Template
}

func NewAuthHandler(svc *service.AuthService, sessions *auth.SessionStore) *AuthHandler {
	return &AuthHandler{
		svc:      svc,
		sessions: sessions,
		tpl:      parseTpl("web/templates/login.html"),
	}
}

func (h *AuthHandler) LoginForm(w http.ResponseWriter, r *http.Request) {
	render(w, h.tpl, map[string]any{"Error": ""})
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	username := r.FormValue("username")
	password := r.FormValue("password")

	if username == "" || password == "" {
		w.WriteHeader(http.StatusBadRequest)
		render(w, h.tpl, map[string]any{"Error": "Логин и пароль обязательны"})
		return
	}

	u, err := h.svc.Login(r.Context(), username, password)
	if err != nil {
		if errors.Is(err, service.ErrInvalidCredentials) {
			w.WriteHeader(http.StatusUnauthorized)
			render(w, h.tpl, map[string]any{"Error": "Неверный логин или пароль"})
			return
		}
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	sid, err := h.sessions.Create(u.ID, u.Username, u.Role, u.FullName)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     middleware.SessionCookieName,
		Value:    sid,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Secure:   false,
		Expires:  time.Now().Add(24 * time.Hour),
	})

	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(middleware.SessionCookieName)
	if err == nil {
		h.sessions.Delete(c.Value)
	}
	http.SetCookie(w, &http.Cookie{
		Name:     middleware.SessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		MaxAge:   -1,
	})
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}