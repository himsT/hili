package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

type Config struct {
	Server   Server   `toml:"server"`
	Database Database `toml:"database"`
	Auth     Auth     `toml:"auth"`
	Parsing  Parsing  `toml:"parsing"`
	HTTP     HTTP     `toml:"http"`
	Mail     Mail     `toml:"mail"`
	GeoIP    GeoIP    `toml:"geoip"`
}

type Server struct {
	Host           string   `toml:"host"`
	Port           int      `toml:"port"`
	BaseURL        string   `toml:"base_url"`
	Mode           string   `toml:"mode"`
	StaticDir      string   `toml:"static_dir"`
	TrustedProxies []string `toml:"trusted_proxies"`
}

type Database struct {
	URL      string `toml:"url"`
	AdminURL string `toml:"admin_url"`
	MaxConns int32  `toml:"max_conns"`
}

type Auth struct {
	JWTSecret     string `toml:"jwt_secret"`
	TokenTTLHours int    `toml:"token_ttl_hours"`
}

type Parsing struct {
	YtdlpConcurrency     int    `toml:"ytdlp_concurrency"`
	ParseTimeoutSeconds  int    `toml:"parse_timeout_seconds"`
	SocketTimeoutSeconds int    `toml:"socket_timeout_seconds"`
	BinDir               string `toml:"bin_dir"`
	YtdlpPath            string `toml:"ytdlp_path"`
	BilibiliCookie       string `toml:"bilibili_cookie"`
}

type HTTP struct {
	CORSOrigins           []string `toml:"cors_origins"`
	PublicRateLimitPerMin int      `toml:"public_rate_limit_per_minute"`
}

type GeoIP struct {
	DBPath string `toml:"db_path"`
}

type Mail struct {
	Mode     string `toml:"mode"`
	Host     string `toml:"host"`
	Port     int    `toml:"port"`
	Username string `toml:"username"`
	Password string `toml:"password"`
	From     string `toml:"from"`
}

func Default() Config {
	return Config{
		Server:   Server{Host: "0.0.0.0", Port: 8080, BaseURL: "http://localhost:8080", Mode: "release", StaticDir: "./web/dist"},
		Database: Database{MaxConns: 20},
		Auth:     Auth{TokenTTLHours: 168},
		Parsing:  Parsing{YtdlpConcurrency: 5, ParseTimeoutSeconds: 20, SocketTimeoutSeconds: 15, BinDir: "./data/bin"},
		HTTP:     HTTP{PublicRateLimitPerMin: 3},
		Mail:     Mail{Mode: "smtp", Port: 587},
	}
}

func (a Auth) TokenTTL() time.Duration {
	hours := a.TokenTTLHours
	if hours <= 0 {
		hours = 168
	}
	return time.Duration(hours) * time.Hour
}

// Load reads path when it exists, then applies environment overrides.
// A missing file is fine when every required value comes from the environment.
func Load(path string) (Config, error) {
	cfg := Default()

	if path != "" {
		if _, err := os.Stat(path); err == nil {
			if _, err := toml.DecodeFile(path, &cfg); err != nil {
				return cfg, fmt.Errorf("read %s: %w", path, err)
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return cfg, fmt.Errorf("stat %s: %w", path, err)
		}
	}

	applyEnv(&cfg)

	if err := cfg.Validate(); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func applyEnv(cfg *Config) {
	if v := os.Getenv("HILI_DATABASE_URL"); v != "" {
		cfg.Database.URL = v
	}
	if v := os.Getenv("HILI_DATABASE_ADMIN_URL"); v != "" {
		cfg.Database.AdminURL = v
	}
	if v := os.Getenv("HILI_DATABASE_MAX_CONNS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.Database.MaxConns = int32(n)
		}
	}
	if v := os.Getenv("HILI_JWT_SECRET"); v != "" {
		cfg.Auth.JWTSecret = v
	}
	if v := os.Getenv("HILI_PORT"); v != "" {
		if port, err := strconv.Atoi(v); err == nil {
			cfg.Server.Port = port
		}
	}
	if v := os.Getenv("HILI_BASE_URL"); v != "" {
		cfg.Server.BaseURL = v
	}
	if v := os.Getenv("HILI_MODE"); v != "" {
		cfg.Server.Mode = v
	}
	if v := os.Getenv("HILI_STATIC_DIR"); v != "" {
		cfg.Server.StaticDir = v
	}
	if v := os.Getenv("HILI_YTDLP_PATH"); v != "" {
		cfg.Parsing.YtdlpPath = v
	}
	if v := os.Getenv("HILI_BILIBILI_COOKIE"); v != "" {
		cfg.Parsing.BilibiliCookie = v
	}
	if v := os.Getenv("HILI_CORS_ORIGINS"); v != "" {
		cfg.HTTP.CORSOrigins = splitList(v)
	}
	if v := os.Getenv("HILI_TRUSTED_PROXIES"); v != "" {
		cfg.Server.TrustedProxies = splitList(v)
	}
	if v := os.Getenv("HILI_GEOIP_DB"); v != "" {
		cfg.GeoIP.DBPath = v
	}
	if v := os.Getenv("HILI_MAIL_MODE"); v != "" {
		cfg.Mail.Mode = v
	}
	if v := os.Getenv("HILI_SMTP_HOST"); v != "" {
		cfg.Mail.Host = v
	}
	if v := os.Getenv("HILI_SMTP_PORT"); v != "" {
		if port, err := strconv.Atoi(v); err == nil && port > 0 {
			cfg.Mail.Port = port
		}
	}
	if v := os.Getenv("HILI_SMTP_USERNAME"); v != "" {
		cfg.Mail.Username = v
	}
	if v := os.Getenv("HILI_SMTP_PASSWORD"); v != "" {
		cfg.Mail.Password = v
	}
	if v := os.Getenv("HILI_MAIL_FROM"); v != "" {
		cfg.Mail.From = v
	}
}

func splitList(v string) []string {
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func (c Config) Validate() error {
	if c.Database.URL == "" {
		return errors.New("database.url is required")
	}
	if c.Database.AdminURL == "" {
		return errors.New("database.admin_url is required")
	}
	if len(c.Auth.JWTSecret) < 32 {
		return errors.New("auth.jwt_secret must be at least 32 characters")
	}
	if c.Auth.TokenTTLHours < 1 || c.Auth.TokenTTLHours > 24*365 {
		return errors.New("auth.token_ttl_hours must be between 1 and 8760")
	}
	if c.Server.Port < 1 || c.Server.Port > 65535 {
		return errors.New("server.port out of range")
	}
	if c.Server.Mode != "debug" && c.Server.Mode != "release" {
		return errors.New(`server.mode must be "debug" or "release"`)
	}
	if c.Mail.Mode != "smtp" && c.Mail.Mode != "log" {
		return errors.New(`mail.mode must be "smtp" or "log"`)
	}
	if c.Server.Mode == "release" && c.Mail.Mode == "log" {
		return errors.New(`mail.mode="log" is not allowed when server.mode is "release"`)
	}
	if c.Mail.Port < 1 || c.Mail.Port > 65535 {
		return errors.New("mail.port out of range")
	}
	base := strings.TrimSpace(c.Server.BaseURL)
	if base == "" && c.Server.Mode == "release" {
		return errors.New("server.base_url is required when server.mode is release")
	}
	if base != "" {
		u, err := url.Parse(base)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
			u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
			(u.Path != "" && u.Path != "/") {
			return errors.New("server.base_url must be an http(s) URL without credentials, query, fragment or path")
		}
	}
	for _, origin := range c.HTTP.CORSOrigins {
		raw := strings.TrimSpace(origin)
		u, err := url.Parse(raw)
		if raw == "" || raw == "*" || err != nil || (u.Scheme != "http" && u.Scheme != "https") ||
			u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" {
			return fmt.Errorf("http.cors_origins has invalid origin %q", origin)
		}
	}
	if c.Parsing.YtdlpConcurrency < 1 || c.Parsing.YtdlpConcurrency > 100 {
		return errors.New("parsing.ytdlp_concurrency must be between 1 and 100")
	}
	if c.Parsing.ParseTimeoutSeconds < 1 || c.Parsing.ParseTimeoutSeconds > 600 {
		return errors.New("parsing.parse_timeout_seconds must be between 1 and 600")
	}
	if c.Parsing.SocketTimeoutSeconds < 1 || c.Parsing.SocketTimeoutSeconds > 600 {
		return errors.New("parsing.socket_timeout_seconds must be between 1 and 600")
	}
	for _, raw := range c.Server.TrustedProxies {
		proxy := strings.TrimSpace(raw)
		if proxy == "" {
			return errors.New("server.trusted_proxies contains an empty entry")
		}
		if net.ParseIP(proxy) == nil {
			if _, _, err := net.ParseCIDR(proxy); err != nil {
				return fmt.Errorf("server.trusted_proxies has invalid entry %q", raw)
			}
		}
	}
	return nil
}
