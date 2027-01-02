package config

import (
	"strings"
	"testing"
	"time"
)

func TestValidate(t *testing.T) {
	base := Config{App: AppConfig{Port: "4000", Env: "test", RequestTimeout: time.Second, ShutdownTimeout: time.Second, AuthIPLimit: 100}, Database: DatabaseConfig{Host: "localhost", Port: "5432", User: "test", Name: "test", MaxOpenConns: 2, MaxIdleConns: 1, ConnMaxLifetime: time.Minute}, Redis: RedisConfig{Port: "6379", PoolSize: 1}, JWT: JWTConfig{Secret: strings.Repeat("x", 32), TTL: time.Hour}, S3: S3Config{Region: "us-east-1", Bucket: "test"}}
	if err := base.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*Config){
		func(c *Config) { c.App.Port = "70000" }, func(c *Config) { c.JWT.Secret = "short" },
		func(c *Config) { c.JWT.TTL = 0 }, func(c *Config) { c.Database.MaxIdleConns = 3 },
		func(c *Config) { c.App.RequestTimeout = 0 }, func(c *Config) { c.Redis.DB = -1 },
		func(c *Config) { c.App.AuthIPLimit = 0 },
	} {
		value := base
		mutate(&value)
		if value.Validate() == nil {
			t.Error("accepted invalid config")
		}
	}
}
