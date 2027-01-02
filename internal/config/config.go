package config

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	App      AppConfig
	Database DatabaseConfig
	Redis    RedisConfig
	JWT      JWTConfig
	CORS     CORSConfig
	S3       S3Config
}

type AppConfig struct {
	TrustedProxies  []string
	ProxyHeader     string
	Port            string
	Env             string
	RequestTimeout  time.Duration
	ShutdownTimeout time.Duration
	AutoMigrate     bool
	SwaggerEnabled  bool
	AuthIPLimit     int64
}

type DatabaseConfig struct {
	Host            string
	Port            string
	User            string
	Password        string
	Name            string
	SSLMode         string
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
}

type RedisConfig struct {
	Host     string
	Port     string
	Password string
	DB       int
	PoolSize int
}

type JWTConfig struct {
	Secret string
	TTL    time.Duration
}

type CORSConfig struct {
	AllowOrigins string
}

type S3Config struct {
	AccessKey      string
	SecretKey      string
	Region         string
	Endpoint       string
	PublicEndpoint string
	Bucket         string
	UsePathStyle   bool
}

func Load() *Config {
	loadEnvFile()

	maxOpen := mustGetEnvInt("DB_MAX_OPEN_CONNS")
	maxIdle := mustGetEnvInt("DB_MAX_IDLE_CONNS")
	maxLife := mustGetEnvInt("DB_CONN_MAX_LIFETIME")
	redisDB := mustGetEnvInt("REDIS_DB")
	redisPool := mustGetEnvInt("REDIS_POOL_SIZE")
	jwtTTLHours := mustGetEnvInt("JWT_TTL_HOURS")

	return &Config{
		App: AppConfig{
			TrustedProxies:  splitProxyList(os.Getenv("TRUSTED_PROXIES")),
			ProxyHeader:     proxyHeaderEnv(),
			Port:            mustGetEnv("APP_PORT"),
			Env:             mustGetEnv("APP_ENV"),
			RequestTimeout:  durationEnv("REQUEST_TIMEOUT", 10*time.Second),
			ShutdownTimeout: durationEnv("SHUTDOWN_TIMEOUT", 10*time.Second),
			AutoMigrate:     boolEnv("DB_AUTO_MIGRATE", true),
			SwaggerEnabled:  boolEnv("SWAGGER_ENABLED", true),
			AuthIPLimit:     authIPLimitEnv(),
		},
		Database: DatabaseConfig{
			Host:            mustGetEnv("DB_HOST"),
			Port:            mustGetEnv("DB_PORT"),
			User:            mustGetEnv("DB_USER"),
			Password:        mustGetEnv("DB_PASSWORD"),
			Name:            mustGetEnv("DB_NAME"),
			SSLMode:         mustGetEnv("DB_SSLMODE"),
			MaxOpenConns:    maxOpen,
			MaxIdleConns:    maxIdle,
			ConnMaxLifetime: time.Duration(maxLife) * time.Minute,
		},
		Redis: RedisConfig{
			Host:     mustGetEnv("REDIS_HOST"),
			Port:     mustGetEnv("REDIS_PORT"),
			Password: os.Getenv("REDIS_PASSWORD"),
			DB:       redisDB,
			PoolSize: redisPool,
		},
		JWT: JWTConfig{
			Secret: mustGetEnv("JWT_SECRET"),
			TTL:    time.Duration(jwtTTLHours) * time.Hour,
		},
		CORS: CORSConfig{
			AllowOrigins: os.Getenv("CORS_ORIGINS"),
		},
		S3: S3Config{
			AccessKey:      mustGetEnv("AWS_ACCESS_KEY_ID"),
			SecretKey:      mustGetEnv("AWS_SECRET_ACCESS_KEY"),
			Region:         mustGetEnv("AWS_DEFAULT_REGION"),
			Endpoint:       os.Getenv("AWS_ENDPOINT"),
			PublicEndpoint: os.Getenv("AWS_PUBLIC_ENDPOINT"),
			Bucket:         mustGetEnv("AWS_BUCKET"),
			UsePathStyle:   boolEnv("AWS_USE_PATH_STYLE_ENDPOINT", false),
		},
	}
}

func loadEnvFile() {
	if root := findProjectRoot(); root != "" {
		envPath := filepath.Join(root, "envs", ".env")
		if err := godotenv.Load(envPath); err == nil {
			log.Printf("config: loaded environment from %s", envPath)
			return
		}
	}
	for _, p := range []string{"envs/.env", "../envs/.env"} {
		if err := godotenv.Load(p); err == nil {
			return
		}
	}
	log.Println("config: .env file not found, using system environment variables")
}

func findProjectRoot() string {
	dir, err := os.Getwd()
	if err != nil {
		return ""
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

func mustGetEnv(key string) string {
	v, ok := os.LookupEnv(key)
	if !ok {
		log.Fatalf("config: required environment variable %s is not set", key)
	}
	return v
}

func mustGetEnvInt(key string) int {
	v := mustGetEnv(key)
	n, err := strconv.Atoi(v)
	if err != nil {
		log.Fatalf("config: invalid integer value for %s: %q", key, v)
	}
	return n
}

// Validate rejects invalid limits before resources or listeners are opened.
func (c *Config) Validate() error {
	if c.App.AuthIPLimit <= 0 {
		return fmt.Errorf("config: AUTH_IP_LIMIT must be positive")
	}
	if len(c.App.TrustedProxies) > 0 && c.App.ProxyHeader != "X-Forwarded-For" && c.App.ProxyHeader != "X-Real-IP" {
		return fmt.Errorf("config: PROXY_HEADER must be X-Forwarded-For or X-Real-IP when trusted proxies are set")
	}
	for _, port := range []string{c.App.Port, c.Database.Port, c.Redis.Port} {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return fmt.Errorf("config: invalid port")
		}
	}
	if c.Database.MaxOpenConns < 1 || c.Database.MaxIdleConns < 0 || c.Database.MaxIdleConns > c.Database.MaxOpenConns || c.Database.ConnMaxLifetime <= 0 {
		return fmt.Errorf("config: invalid database pool limits")
	}
	if c.Redis.DB < 0 || c.Redis.PoolSize < 1 {
		return fmt.Errorf("config: invalid redis settings")
	}
	if c.JWT.TTL <= 0 || len(c.JWT.Secret) < 32 {
		return fmt.Errorf("config: JWT_SECRET must contain at least 32 bytes and JWT_TTL_HOURS must be positive")
	}
	if c.App.RequestTimeout <= 0 || c.App.ShutdownTimeout <= 0 {
		return fmt.Errorf("config: timeouts must be positive")
	}
	for _, value := range []string{c.App.Env, c.Database.Host, c.Database.User, c.Database.Name, c.S3.Region, c.S3.Bucket} {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("config: required setting is empty")
		}
	}
	return nil
}

func authIPLimitEnv() int64 {
	value := strings.TrimSpace(os.Getenv("AUTH_IP_LIMIT"))
	if value == "" {
		return 100
	}
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil || n < 1 {
		log.Fatal("config: AUTH_IP_LIMIT must be a positive integer")
	}
	return n
}

func splitProxyList(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	var result []string
	for _, item := range strings.Split(value, ",") {
		if item = strings.TrimSpace(item); item != "" {
			result = append(result, item)
		}
	}
	return result
}

func proxyHeaderEnv() string {
	if value := strings.TrimSpace(os.Getenv("PROXY_HEADER")); value != "" {
		return value
	}
	return "X-Forwarded-For"
}

func durationEnv(key string, fallback time.Duration) time.Duration {
	value, ok := os.LookupEnv(key)
	if !ok {
		return fallback
	}
	duration, err := time.ParseDuration(value)
	if err != nil {
		log.Fatalf("config: invalid duration for %s", key)
	}
	return duration
}

func boolEnv(key string, fallback bool) bool {
	value, ok := os.LookupEnv(key)
	if !ok {
		return fallback
	}
	b, err := strconv.ParseBool(value)
	if err != nil {
		log.Fatalf("config: invalid boolean for %s", key)
	}
	return b
}
