package config

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Database      DatabaseConfig
	PublicAddr    string
	InternalAddr  string
	InviteCode    string
	SessionSecret string
	CookieSecure  bool
	AutoMigrate   bool
}

type DatabaseConfig struct {
	Host     string
	Port     int
	User     string
	Password string
	Database string
	SSLMode  string
}

func Load(envPath string) (Config, error) {
	fileVars, err := parseDotEnv(envPath)
	if err != nil {
		return Config{}, err
	}

	lookup := func(key string) string {
		if value, ok := os.LookupEnv(key); ok {
			return strings.TrimSpace(value)
		}
		return strings.TrimSpace(fileVars[key])
	}

	port, err := parsePort(lookup("pg_port"))
	if err != nil {
		return Config{}, err
	}

	cfg := Config{
		Database: DatabaseConfig{
			Host:     lookup("pg_host"),
			Port:     port,
			User:     lookup("pg_user"),
			Password: lookup("pg_password"),
			Database: lookup("pg_database"),
			SSLMode:  defaultString(lookup("pg_sslmode"), "disable"),
		},
		PublicAddr:    defaultString(lookup("public_addr"), ":8080"),
		InternalAddr:  defaultString(lookup("internal_addr"), "127.0.0.1:8081"),
		InviteCode:    lookup("invite_code"),
		SessionSecret: lookup("session_secret"),
		CookieSecure:  parseBoolDefault(lookup("cookie_secure"), false),
		AutoMigrate:   parseBoolDefault(lookup("auto_migrate"), true),
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c Config) Validate() error {
	missing := make([]string, 0)
	required := map[string]string{
		"pg_host":        c.Database.Host,
		"pg_user":        c.Database.User,
		"pg_password":    c.Database.Password,
		"pg_database":    c.Database.Database,
		"invite_code":    c.InviteCode,
		"session_secret": c.SessionSecret,
	}
	for key, value := range required {
		if value == "" {
			missing = append(missing, key)
		}
	}
	if c.Database.Port <= 0 {
		missing = append(missing, "pg_port")
	}
	if len(missing) > 0 {
		return fmt.Errorf("缺少必要配置: %s", strings.Join(missing, ", "))
	}
	if _, _, err := net.SplitHostPort(normalizeAddr(c.PublicAddr)); err != nil {
		return fmt.Errorf("public_addr 无效: %w", err)
	}
	if _, _, err := net.SplitHostPort(normalizeAddr(c.InternalAddr)); err != nil {
		return fmt.Errorf("internal_addr 无效: %w", err)
	}
	if len(c.SessionSecret) < 32 {
		return errors.New("session_secret 长度至少需要 32 个字符")
	}
	return nil
}

func (d DatabaseConfig) DSN() string {
	return fmt.Sprintf(
		"host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
		d.Host,
		d.Port,
		d.User,
		d.Password,
		d.Database,
		d.SSLMode,
	)
}

func parseDotEnv(path string) (map[string]string, error) {
	values := make(map[string]string)
	file, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return values, nil
		}
		return nil, err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf(".env 配置行缺少等号: %s", line)
		}
		key = strings.TrimSpace(key)
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		if key != "" {
			values[key] = value
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return values, nil
}

func parsePort(value string) (int, error) {
	if value == "" {
		return 0, nil
	}
	port, err := strconv.Atoi(value)
	if err != nil || port <= 0 || port > 65535 {
		return 0, fmt.Errorf("pg_port 无效: %s", value)
	}
	return port, nil
}

func parseBoolDefault(value string, fallback bool) bool {
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func defaultString(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func normalizeAddr(addr string) string {
	if strings.HasPrefix(addr, ":") {
		return "0.0.0.0" + addr
	}
	return addr
}
