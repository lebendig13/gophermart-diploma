package config

import (
	"flag"
	"log"
	"os"
	"strings"

	"github.com/caarlos0/env/v11"
)

const DefaultSecretKey = "gophermart-default-secret"

type ServerConfig struct {
	RunAddress           string `env:"RUN_ADDRESS"`
	DatabaseURI          string `env:"DATABASE_URI"`
	AccrualSystemAddress string `env:"ACCRUAL_SYSTEM_ADDRESS"`
	SecretKey            string `env:"SECRET_KEY"`
}

func GetServerConfig() ServerConfig {
	cfg, err := Parse(os.Args[1:])
	if err != nil {
		log.Fatalf("Invalid configuration: %v", err)
	}
	return cfg
}

func Parse(args []string) (ServerConfig, error) {
	var cfg ServerConfig
	fs := flag.NewFlagSet("gophermart", flag.ContinueOnError)
	fs.StringVar(&cfg.RunAddress, "a", "localhost:8080", "address and port to run server")
	fs.StringVar(&cfg.DatabaseURI, "d", "", "database connection string")
	fs.StringVar(&cfg.AccrualSystemAddress, "r", "", "accrual system address")
	fs.StringVar(&cfg.SecretKey, "s", "", "jwt secret key")
	if err := fs.Parse(args); err != nil {
		return ServerConfig{}, err
	}

	if err := env.Parse(&cfg); err != nil {
		return ServerConfig{}, err
	}

	if cfg.SecretKey == "" {
		cfg.SecretKey = DefaultSecretKey
	}

	cfg.AccrualSystemAddress = NormalizeURL(cfg.AccrualSystemAddress)
	return cfg, nil
}

// NormalizeURL добавляет схему http:// к адресу без схемы и убирает завершающий слэш
func NormalizeURL(addr string) string {
	addr = strings.TrimRight(strings.TrimSpace(addr), "/")
	if addr == "" {
		return ""
	}
	if !strings.HasPrefix(addr, "http://") && !strings.HasPrefix(addr, "https://") {
		addr = "http://" + addr
	}
	return addr
}
