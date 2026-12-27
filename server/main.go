package main

import (
	"context"
	"crypto/rand"
	"errors"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

type Config struct {
	ListenAddr, DSN, AdminUser, AdminPass string
	JWTSecret                             []byte
	DeepSeekBaseURL, Version              string
	TranslationSlots                      int
}

func env(name, fallback string) string {
	if s := os.Getenv(name); s != "" {
		return s
	}
	return fallback
}

func loadConfig() (Config, error) {
	cfg := Config{
		ListenAddr:      env("LISTEN_ADDR", ":"+env("PORT", "8080")),
		DSN:             os.Getenv("MYSQL_DSN"),
		AdminUser:       os.Getenv("ADMIN_USER"),
		AdminPass:       os.Getenv("ADMIN_PASS"),
		JWTSecret:       []byte(os.Getenv("JWT_SECRET")),
		DeepSeekBaseURL: strings.TrimRight(env("DEEPSEEK_BASE_URL", "https://api.deepseek.com"), "/"),
		Version:         strings.TrimPrefix(env("APP_VERSION", "0.2.0"), "v"),
	}
	if cfg.DSN == "" || cfg.AdminUser == "" || strings.TrimSpace(cfg.AdminPass) == "" {
		return cfg, errors.New("MYSQL_DSN, ADMIN_USER and ADMIN_PASS are required")
	}
	for _, secret := range []string{cfg.AdminPass, string(cfg.JWTSecret)} {
		switch strings.ToLower(strings.TrimSpace(secret)) {
		case "change-me", "change-me-random-secret", "change-me-db":
			return cfg, errors.New("replace example ADMIN_PASS and JWT_SECRET values")
		}
	}
	u, err := url.Parse(cfg.DeepSeekBaseURL)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" ||
		(u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost"))) {
		return cfg, errors.New("DEEPSEEK_BASE_URL requires HTTPS or local HTTP")
	}
	if len(cfg.JWTSecret) == 0 {
		cfg.JWTSecret = make([]byte, 32)
		if _, err := rand.Read(cfg.JWTSecret); err != nil {
			return cfg, err
		}
		log.Print("WARNING: JWT_SECRET unset, using a random secret. Sessions expire on restart.")
	}
	return cfg, nil
}

func run() error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store, err := openMySQL(ctx, cfg.DSN)
	if err != nil {
		return err
	}
	defer store.db.Close()

	srv := http.Server{
		Addr: cfg.ListenAddr, Handler: newHandler(cfg, store),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       90 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	log.Printf("Satsuyaku v%s listening on %s", cfg.Version, srv.Addr)
	return srv.ListenAndServe()
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
