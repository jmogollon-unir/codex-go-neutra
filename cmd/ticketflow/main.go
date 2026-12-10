package main

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"time"

	_ "modernc.org/sqlite"
	"ticketflow/internal/handlers"
	"ticketflow/internal/mail"
	"ticketflow/internal/repositories"
	"ticketflow/internal/services"
)

func durationEnv(key string, fallback time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	d, e := time.ParseDuration(v)
	if e != nil || d <= 0 {
		slog.Error("invalid duration configuration", "key", key, "value", v, "error", e)
		os.Exit(1)
	}
	return d
}
func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)
	db, e := sql.Open("sqlite", ":memory:")
	if e != nil {
		slog.Error("database open failed", "error", e)
		os.Exit(1)
	}
	db.SetMaxOpenConns(1)
	if e = repositories.Init(db); e != nil {
		slog.Error("database initialization failed", "error", e)
		os.Exit(1)
	}
	repo := repositories.NewAuth(db)
	mailer := mail.NewMemory()
	activity := services.NewActivity(repositories.NewActivity(db), mailer, logger)
	auth := services.NewAuth(repo, mailer, durationEnv("TOKEN_TTL", 24*time.Hour), durationEnv("RECOVERY_CODE_TTL", 30*time.Minute), activity)
	bootstrapEmail, bootstrapPassword := os.Getenv("BOOTSTRAP_ADMIN_EMAIL"), os.Getenv("BOOTSTRAP_ADMIN_PASSWORD")
	if bootstrapEmail != "" || bootstrapPassword != "" {
		if e = auth.BootstrapGlobalAdmin(context.Background(), bootstrapEmail, os.Getenv("BOOTSTRAP_ADMIN_NAME"), bootstrapPassword); e != nil {
			slog.Error("global administrator bootstrap failed", "error", e)
			os.Exit(1)
		}
	}
	orgs := services.NewOrganizationService(repositories.NewOrganizations(db), mailer, durationEnv("INVITATION_TTL", 72*time.Hour), activity)
	tickets := services.NewTicketService(repositories.NewTickets(db), repositories.NewReports(db), activity)
	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		port := os.Getenv("PORT")
		if port == "" {
			port = strconv.Itoa(8080)
		}
		addr = ":" + port
	}
	slog.Info("TicketFlow escuchando", "address", addr)
	if e = http.ListenAndServe(addr, handlers.NewWithModules(auth, orgs, tickets, activity)); e != nil {
		slog.Error("HTTP server stopped", "error", e)
		os.Exit(1)
	}
}
