package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"

	"service-center/internal/auth"
	"service-center/internal/config"
	"service-center/internal/database"
	"service-center/internal/handlers"
	"service-center/internal/middleware"
	"service-center/internal/models"
	"service-center/internal/repository"
	"service-center/internal/service"
	"service-center/internal/validator"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		slog.Error("config load failed", "err", err)
		os.Exit(1)
	}

	db, err := database.Connect(cfg)
	if err != nil {
		slog.Error("db connect failed", "err", err)
		os.Exit(1)
	}
	defer db.Close()
	slog.Info("connected to database", "path", cfg.DBPath)

	if err := database.Migrate(db, "migrations"); err != nil {
		slog.Error("migrate failed", "err", err)
		os.Exit(1)
	}
	slog.Info("migrations applied")

	userRepo := repository.NewUserRepo(db)
	clientRepo := repository.NewClientRepo(db)
	deviceRepo := repository.NewDeviceRepo(db)
	orderRepo := repository.NewOrderRepo(db)
	auditRepo := repository.NewAuditRepo(db)
	partRepo := repository.NewPartRepo(db)
	serviceRepo := repository.NewServiceRepo(db)

	authSvc := service.NewAuthService(userRepo)
	sessions := auth.NewSessionStore(db, 24*time.Hour)

	val := validator.New()

	authH := handlers.NewAuthHandler(authSvc, sessions)
	homeH := handlers.NewHomeHandler(orderRepo, auditRepo)
	clientH := handlers.NewClientHandler(clientRepo, deviceRepo, orderRepo, auditRepo, val)
	deviceH := handlers.NewDeviceHandler(deviceRepo, clientRepo)
	orderH := handlers.NewOrderHandler(orderRepo, clientRepo, deviceRepo, userRepo, serviceRepo, partRepo, auditRepo)
	userH := handlers.NewUserHandler(userRepo)
	partH := handlers.NewPartHandler(partRepo, val)
	serviceH := handlers.NewServiceHandler(serviceRepo, val)
	auditH := handlers.NewAuditHandler(auditRepo)
	historyH := handlers.NewHistoryHandler(orderRepo)

	loginLimiter := middleware.NewRateLimiter(5, 5*time.Minute)

	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Auth(sessions))
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	r.Handle("/static/*", http.StripPrefix("/static/", http.FileServer(http.Dir("web/static"))))
	r.Get("/login", authH.LoginForm)
	r.Post("/login", loginLimiter.Wrap(authH.Login))
	r.Get("/logout", authH.Logout)

	r.Group(func(pr chi.Router) {
		pr.Use(middleware.RequireAuth)

		pr.Get("/", homeH.Index)
		pr.Get("/orders/history", historyH.List)
		pr.Get("/api/clients/{clientID}/devices", orderH.DevicesByClient)

		pr.Route("/clients", func(cr chi.Router) {
			cr.Use(middleware.RequireNotRole(models.RoleTechnician))
			cr.Get("/", clientH.List)
			cr.Get("/new", clientH.NewForm)
			cr.Post("/", clientH.Save)
			cr.Get("/{id}", clientH.View)
			cr.Get("/{id}/edit", clientH.EditForm)
			cr.Post("/{id}", clientH.Save)
			cr.Post("/{id}/delete", clientH.Delete)
			cr.Get("/{clientID}/devices/new", deviceH.NewForm)
			cr.Post("/{clientID}/devices", deviceH.Save)
		})

		pr.Group(func(cr chi.Router) {
			cr.Use(middleware.RequireNotRole(models.RoleTechnician))
			cr.Post("/devices/{id}/delete", deviceH.Delete)
		})

		pr.Route("/orders", func(or chi.Router) {
			or.Get("/", orderH.List)
			or.Post("/", orderH.Save)
			or.Get("/{id}", orderH.View)
			or.Post("/{id}/delete", orderH.Delete)
			or.Post("/{id}/accept", orderH.Accept)
			or.Post("/{id}/done", orderH.MarkDone)
			or.Post("/{id}/parts", orderH.AddPart)
			or.Post("/{id}/parts/remove", orderH.RemovePart)
			or.Post("/{id}/services", orderH.AddService)
			or.Post("/{id}/services/remove", orderH.RemoveService)
			or.Post("/{id}/cancel", orderH.Cancel)

			or.Group(func(er chi.Router) {
				er.Use(middleware.RequireNotRole(models.RoleTechnician))
				er.Get("/new", orderH.NewForm)
				er.Get("/{id}/edit", orderH.EditForm)
				er.Post("/{id}", orderH.Save)
			})
		})

		pr.Route("/parts", func(prt chi.Router) {
			prt.Get("/", partH.List)
			prt.Get("/new", partH.NewForm)
			prt.Post("/", partH.Save)
			prt.Get("/{id}/edit", partH.EditForm)
			prt.Post("/{id}", partH.Save)
			prt.Post("/{id}/delete", partH.Delete)
			prt.Post("/{id}/adjust", partH.AdjustQuantity)
		})

		pr.Route("/services", func(sr chi.Router) {
			sr.Get("/", serviceH.List)
			sr.Get("/new", serviceH.NewForm)
			sr.Post("/", serviceH.Save)
			sr.Get("/{id}/edit", serviceH.EditForm)
			sr.Post("/{id}", serviceH.Save)
			sr.Post("/{id}/delete", serviceH.Delete)
		})

		pr.Group(func(ar chi.Router) {
			ar.Use(middleware.RequireRole(models.RoleAdmin))
			ar.Get("/audit", auditH.List)

			ar.Route("/users", func(ur chi.Router) {
				ur.Get("/", userH.List)
				ur.Get("/new", userH.NewForm)
				ur.Post("/", userH.Save)
				ur.Get("/{id}/edit", userH.EditForm)
				ur.Post("/{id}", userH.Save)
				ur.Post("/{id}/delete", userH.Delete)
			})
		})
	})

	srv := &http.Server{
		Addr:              ":" + cfg.AppPort,
		Handler:           r,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		slog.Info("server started", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server error", "err", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
	slog.Info("server stopped")
}