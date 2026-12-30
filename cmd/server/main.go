package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"personal-finance/internal/account"
	"personal-finance/internal/auth"
	"personal-finance/internal/category"
	"personal-finance/internal/dashboard"
	"personal-finance/internal/database"
	"personal-finance/internal/handler"
	"personal-finance/internal/report"
	"personal-finance/internal/transaction"
)

func main() {
	hashPass := flag.String("hash-password", "", "Generate bcrypt password hash for OWNER_PASSWORD_HASH and exit")
	flag.Parse()

	if *hashPass != "" {
		hashed, err := auth.HashPassword(*hashPass)
		if err != nil {
			log.Fatalf("gagal membuat hash password: %v", err)
		}
		fmt.Println(hashed)
		return
	}

	loadDotEnv(".env")

	port := envOr("PORT", "8080")
	dbPath := envOr("DATABASE_PATH", "./data/finote.db")
	migrationsDir := envOr("MIGRATIONS_DIR", "./migrations")

	db, err := database.Open(dbPath)
	if err != nil {
		log.Fatalf("gagal membuka database: %v", err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			log.Printf("error menutup database: %v", err)
		}
	}()

	if err := database.Migrate(db, migrationsDir); err != nil {
		log.Fatalf("gagal menjalankan migrasi: %v", err)
	}

	authMgr, err := auth.NewFromEnv()
	if err != nil {
		log.Fatalf("gagal menginisialisasi autentikasi: %v", err)
	}

	accSvc := account.NewService(db)
	catSvc := category.NewService(db)
	txSvc := transaction.NewService(db)
	dashSvc := dashboard.NewService(db, accSvc, txSvc)
	repSvc := report.NewService(db, txSvc)

	h := &handler.Handler{
		Auth:         authMgr,
		Accounts:     accSvc,
		Categories:   catSvc,
		Transactions: txSvc,
		Dashboard:    dashSvc,
		Reports:      repSvc,
	}

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Compress(5))

	h.Routes(r)

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("Finote berjalan di http://localhost:%s (db=%s)", port, dbPath)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-errCh:
		log.Fatalf("server error: %v", err)
	case sig := <-quit:
		log.Printf("menerima sinyal %s, menghentikan server...", sig)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			log.Fatalf("graceful shutdown gagal: %v", err)
		}
		log.Println("server berhenti dengan bersih.")
	}
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

// loadDotEnv membaca file .env sederhana jika ada, tanpa menimpa env yang sudah diset OS/Docker.
func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		if k != "" && os.Getenv(k) == "" {
			_ = os.Setenv(k, v)
		}
	}
}
