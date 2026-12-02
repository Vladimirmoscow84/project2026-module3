// Score-only backend for lessons 02–04; session primitives are supplied.
package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/term"
)

type App struct {
	DB       *sql.DB
	Sessions *Sessions
	Score    func(resume, vacancy string) int
}

func (a *App) calculateScore(resume, vacancy string) int {
	if a.Score == nil {
		panic("score dependency is not configured")
	}
	return a.Score(resume, vacancy)
}

func CheckPassword(hash string, value string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(value)) == nil
}
func openDB() (*sql.DB, error) {
	config, err := pgx.ParseConfig("")
	if err != nil {
		return nil, fmt.Errorf("database configuration invalid")
	}
	config.Host = "db"
	config.Port = 5432
	config.User = os.Getenv("POSTGRES_USER")
	config.Password = os.Getenv("POSTGRES_PASSWORD")
	config.Database = os.Getenv("POSTGRES_DB")
	config.TLSConfig = nil
	config.Fallbacks = nil
	if config.User == "" || config.Password == "" || config.Database == "" {
		return nil, fmt.Errorf("required database configuration is missing")
	}
	db := stdlib.OpenDB(*config)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("database unavailable")
	}
	return db, nil
}
func seed(db *sql.DB) error {
	password := os.Getenv("SEED_PASSWORD")
	if password == "" {
		if !term.IsTerminal(int(os.Stdin.Fd())) {
			return fmt.Errorf("interactive terminal required")
		}
		fmt.Print("Set local training password (12–72 bytes, hidden): ")
		value, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Println()
		if err != nil {
			return fmt.Errorf("input unavailable")
		}
		password = string(value)
		clear(value)
	}
	if len(password) < 12 || len(password) > 72 {
		return fmt.Errorf("training password length invalid")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hashing failed")
	}
	for _, email := range []string{"learner-a@example.invalid", "learner-b@example.invalid"} {
		if _, err := db.Exec(`INSERT INTO users(email, password_hash) VALUES($1,$2)
            ON CONFLICT(email) DO UPDATE SET password_hash=EXCLUDED.password_hash`, email, string(hash)); err != nil {
			return fmt.Errorf("seed failed")
		}
	}
	log.Print("training users prepared; password value was not printed")
	return nil
}
func main() {
	db, err := openDB()
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if len(os.Args) > 1 && os.Args[1] == "seed" {
		if err := seed(db); err != nil {
			log.Fatal(err)
		}
		fmt.Println("Training users prepared; no values printed.")
		return
	}
	app := &App{DB: db, Sessions: NewSessions(), Score: scoreResume}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", app.handleHealth)
	mux.HandleFunc("POST /api/v1/auth/login", app.handleLogin)
	mux.HandleFunc("GET /api/v1/me", app.handleMe)
	mux.HandleFunc("POST /api/v1/auth/logout", app.handleLogout)
	mux.HandleFunc("POST /api/v1/analyses", app.handleCreateAnalysis)
	mux.HandleFunc("GET /api/v1/analyses", app.handleListAnalyses)
	mux.HandleFunc("GET /api/v1/analyses/{analysis_id}", app.handleGetAnalysis)
	server := &http.Server{Addr: ":8080", Handler: mux, ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 10 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 60 * time.Second}
	log.Print("score-only API listening")
	log.Fatal(server.ListenAndServe())
}
