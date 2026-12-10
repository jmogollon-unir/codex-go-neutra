package main

import (
	"database/sql"
	"log"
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
		log.Fatalf("%s debe ser una duración positiva", key)
	}
	return d
}
func main() {
	db, e := sql.Open("sqlite", ":memory:")
	if e != nil {
		log.Fatal(e)
	}
	db.SetMaxOpenConns(1)
	if e = repositories.Init(db); e != nil {
		log.Fatal(e)
	}
	repo := repositories.NewAuth(db)
	mailer := mail.NewMemory()
	auth := services.NewAuth(repo, mailer, durationEnv("TOKEN_TTL", 24*time.Hour), durationEnv("RECOVERY_CODE_TTL", 30*time.Minute))
	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		port := os.Getenv("PORT")
		if port == "" {
			port = strconv.Itoa(8080)
		}
		addr = ":" + port
	}
	log.Printf("TicketFlow escuchando en %s", addr)
	log.Fatal(http.ListenAndServe(addr, handlers.New(auth)))
}
