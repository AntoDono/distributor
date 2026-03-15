package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"syscall"

	"golang.org/x/crypto/bcrypt"
	"golang.org/x/crypto/ssh/terminal"
)

type Config struct {
	Username     string `json:"username"`
	PasswordHash string `json:"password_hash"`
	filePath     string
}

func LoadOrCreateConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err == nil {
		var cfg Config
		if err := json.Unmarshal(data, &cfg); err != nil {
			return nil, fmt.Errorf("invalid config.json: %w", err)
		}
		if cfg.Username != "" && cfg.PasswordHash != "" {
			cfg.filePath = path
			return &cfg, nil
		}
	}

	// First run — prompt for credentials
	fmt.Println("=== First Run Setup ===")
	fmt.Println("Create an admin account for the Distributor dashboard.")
	fmt.Println()

	reader := bufio.NewReader(os.Stdin)

	fmt.Print("Username: ")
	username, _ := reader.ReadString('\n')
	username = strings.TrimSpace(username)
	if username == "" {
		return nil, fmt.Errorf("username cannot be empty")
	}

	fmt.Print("Password: ")
	passwordBytes, err := terminal.ReadPassword(int(syscall.Stdin))
	fmt.Println()
	if err != nil {
		return nil, fmt.Errorf("failed to read password: %w", err)
	}
	password := strings.TrimSpace(string(passwordBytes))
	if len(password) < 4 {
		return nil, fmt.Errorf("password must be at least 4 characters")
	}

	fmt.Print("Confirm password: ")
	confirmBytes, err := terminal.ReadPassword(int(syscall.Stdin))
	fmt.Println()
	if err != nil {
		return nil, fmt.Errorf("failed to read password: %w", err)
	}
	if string(confirmBytes) != password {
		return nil, fmt.Errorf("passwords do not match")
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("failed to hash password: %w", err)
	}

	cfg := &Config{
		Username:     username,
		PasswordHash: string(hash),
		filePath:     path,
	}

	data, _ = json.MarshalIndent(cfg, "", "  ")
	if err := os.WriteFile(path, data, 0600); err != nil {
		return nil, fmt.Errorf("failed to write config: %w", err)
	}

	fmt.Printf("Admin account created for '%s'. Config saved.\n\n", username)
	return cfg, nil
}

func (c *Config) CheckPassword(password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(c.PasswordHash), []byte(password)) == nil
}
