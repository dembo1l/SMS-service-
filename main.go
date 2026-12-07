package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"time"

	"smsparser/adapters"
	"smsparser/application"
)

type config struct {
	Address      string `json:"address"`
	MaxTextChars int    `json:"max_text_chars"`
	MaxBodyBytes int64  `json:"max_body_bytes"`
	HTTPTimeout  string `json:"http_timeout"`
}

func loadConfig(path string) (config, time.Duration, error) {
	var cfg config
	if path == "" {
		return cfg, 0, errors.New("укажите файл настроек: -config config.json")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, 0, fmt.Errorf("прочитать настройки: %w", err)
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, 0, fmt.Errorf("разобрать настройки: %w", err)
	}
	timeout, err := time.ParseDuration(cfg.HTTPTimeout)
	if err != nil || timeout <= 0 {
		return cfg, 0, errors.New("http_timeout должен быть положительным временем, например 5s")
	}
	if cfg.Address == "" || cfg.MaxTextChars <= 0 || cfg.MaxBodyBytes <= 0 {
		return cfg, 0, errors.New("задайте address и положительные max_text_chars и max_body_bytes")
	}
	return cfg, timeout, nil
}

func newServiceHandler(cfg config, journal io.Writer) http.Handler {
	parser := application.ParseSMS{Model: adapters.RuleBasedModel{}}
	return adapters.NewHTTPHandler(
		parser, adapters.NewTechnicalLogger(journal), &adapters.Metrics{},
		cfg.MaxTextChars, cfg.MaxBodyBytes,
	)
}

func run(configPath string) error {
	cfg, timeout, err := loadConfig(configPath)
	if err != nil {
		return err
	}
	server := http.Server{
		Addr:              cfg.Address,
		Handler:           newServiceHandler(cfg, os.Stdout),
		ReadHeaderTimeout: timeout,
		ReadTimeout:       timeout,
		WriteTimeout:      timeout,
	}
	log.Printf("Сервис запускается на http://%s", cfg.Address)
	return server.ListenAndServe()
}

func main() {
	configPath := flag.String("config", "", "путь к JSON-файлу с настройками")
	flag.Parse()
	if err := run(*configPath); err != nil {
		log.Fatal(err)
	}
}
