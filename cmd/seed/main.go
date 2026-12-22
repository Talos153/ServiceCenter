package main

import (
	"context"
	"log"
	"os"

	"service-center/internal/auth"
	"service-center/internal/config"
	"service-center/internal/database"
	"service-center/internal/models"
	"service-center/internal/repository"
)

func main() {
	cfg, _ := config.Load()
	db, err := database.Connect(cfg)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	if err := database.Migrate(db, "migrations"); err != nil {
		log.Fatal(err)
	}

	repo := repository.NewUserRepo(db)

	username := os.Getenv("ADMIN_USERNAME")
	password := os.Getenv("ADMIN_PASSWORD")
	fullName := os.Getenv("ADMIN_NAME")
	if username == "" || password == "" {
		log.Fatal("set ADMIN_USERNAME and ADMIN_PASSWORD")
	}
	if fullName == "" {
		fullName = "Administrator"
	}

	hash, err := auth.HashPassword(password)
	if err != nil {
		log.Fatal(err)
	}

	u := &models.User{
		Username:     username,
		PasswordHash: hash,
		FullName:     fullName,
		Role:         models.RoleAdmin,
		IsActive:     true,
	}
	if err := repo.Create(context.Background(), u); err != nil {
		log.Fatal(err)
	}
	log.Printf("admin created: id=%d username=%s", u.ID, u.Username)
}