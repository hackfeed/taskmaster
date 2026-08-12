package config

import (
	"fmt"
	"time"

	"github.com/caarlos0/env/v11"
)

type Config struct {
	HTTP      HTTP      `envPrefix:"HTTP_"`
	MySQL     MySQL     `envPrefix:"MYSQL_"`
	Valkey    Valkey    `envPrefix:"VALKEY_"`
	JWT       JWT       `envPrefix:"JWT_"`
	Cache     Cache     `envPrefix:"CACHE_"`
	RateLimit RateLimit `envPrefix:"RATE_LIMIT_"`
	LogLevel  string    `env:"LOG_LEVEL" envDefault:"info"`
	GinMode   string    `env:"GIN_MODE" envDefault:"release"`
}

type HTTP struct {
	Addr            string        `env:"ADDR" envDefault:":8080"`
	ReadTimeout     time.Duration `env:"READ_TIMEOUT" envDefault:"15s"`
	WriteTimeout    time.Duration `env:"WRITE_TIMEOUT" envDefault:"30s"`
	ShutdownTimeout time.Duration `env:"SHUTDOWN_TIMEOUT" envDefault:"10s"`
}

type MySQL struct {
	Host            string        `env:"HOST" envDefault:"localhost"`
	Port            string        `env:"PORT" envDefault:"3306"`
	User            string        `env:"USER" envDefault:"tasks"`
	Password        string        `env:"PASSWORD" envDefault:"tasks"`
	Database        string        `env:"DATABASE" envDefault:"tasks"`
	MaxOpenConns    int           `env:"MAX_OPEN_CONNS" envDefault:"25"`
	MaxIdleConns    int           `env:"MAX_IDLE_CONNS" envDefault:"25"`
	ConnMaxLifetime time.Duration `env:"CONN_MAX_LIFETIME" envDefault:"5m"`
}

func (m MySQL) DSN() string {
	return fmt.Sprintf(
		"%s:%s@tcp(%s:%s)/%s?parseTime=true&charset=utf8mb4&collation=utf8mb4_unicode_ci&loc=UTC&multiStatements=true",
		m.User, m.Password, m.Host, m.Port, m.Database,
	)
}

type Valkey struct {
	Host     string `env:"HOST" envDefault:"localhost"`
	Port     string `env:"PORT" envDefault:"6379"`
	Username string `env:"USERNAME"`
	Password string `env:"PASSWORD"`
	DB       int    `env:"DB" envDefault:"0"`
}

func (v Valkey) Addr() string { return v.Host + ":" + v.Port }

type JWT struct {
	Secret string        `env:"SECRET,required,notEmpty"`
	TTL    time.Duration `env:"TTL" envDefault:"24h"`
}

type Cache struct {
	TasksTTL time.Duration `env:"TASKS_TTL" envDefault:"5m"`
}

type RateLimit struct {
	Enabled  bool          `env:"ENABLED" envDefault:"true"`
	Requests int           `env:"REQUESTS" envDefault:"120"`
	Window   time.Duration `env:"WINDOW" envDefault:"1m"`
}

func Load() (Config, error) {
	cfg, err := env.ParseAs[Config]()
	if err != nil {
		return Config{}, fmt.Errorf("parse environment: %w", err)
	}
	return cfg, nil
}
