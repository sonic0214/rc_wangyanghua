package config

import (
	"fmt"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server         ServerConfig         `yaml:"server"`
	Database       DatabaseConfig       `yaml:"database"`
	HTTPClient     HTTPClientConfig     `yaml:"http_client"`
	Retry          RetryConfig          `yaml:"retry"`
	Worker         WorkerConfig         `yaml:"worker"`
	RateLimit      RateLimitConfig      `yaml:"rate_limit"`
	CircuitBreaker CircuitBreakerConfig `yaml:"circuit_breaker"`
}

type ServerConfig struct {
	Port         int           `yaml:"port"`
	ReadTimeout  time.Duration `yaml:"read_timeout"`
	WriteTimeout time.Duration `yaml:"write_timeout"`
}

type DatabaseConfig struct {
	Host         string `yaml:"host"`
	Port         int    `yaml:"port"`
	User         string `yaml:"user"`
	Password     string `yaml:"password"`
	DBName       string `yaml:"dbname"`
	MaxOpenConns int    `yaml:"max_open_conns"`
	MaxIdleConns int    `yaml:"max_idle_conns"`
}

type HTTPClientConfig struct {
	Timeout             time.Duration `yaml:"timeout"`
	DialTimeout         time.Duration `yaml:"dial_timeout"`
	MaxIdleConns        int           `yaml:"max_idle_conns"`
	MaxIdleConnsPerHost int           `yaml:"max_idle_conns_per_host"`
	MaxConnsPerHost     int           `yaml:"max_conns_per_host"`
	IdleConnTimeout     time.Duration `yaml:"idle_conn_timeout"`
}

type RetryConfig struct {
	MaxImmediateRetries int           `yaml:"max_immediate_retries"`
	MaxCompensationTime time.Duration `yaml:"max_compensation_time"`
	BackoffBase         time.Duration `yaml:"backoff_base"`
}

type WorkerConfig struct {
	BatchSize   int `yaml:"batch_size"`
	Concurrency int `yaml:"concurrency"`
}

type RateLimitConfig struct {
	DefaultQPS float64            `yaml:"default_qps"`
	Providers  map[string]float64 `yaml:"providers"`
}

type CircuitBreakerConfig struct {
	FailureThreshold float64       `yaml:"failure_threshold"`
	MinRequests      int           `yaml:"min_requests"`
	OpenDuration     time.Duration `yaml:"open_duration"`
}

// Load reads YAML config from path, applies defaults, and validates required fields.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}

	applyDefaults(&cfg)

	if err := validate(&cfg); err != nil {
		return nil, err
	}

	return &cfg, nil
}

func applyDefaults(cfg *Config) {
	if cfg.Server.Port == 0 {
		cfg.Server.Port = 8080
	}
	if cfg.Server.ReadTimeout == 0 {
		cfg.Server.ReadTimeout = 30 * time.Second
	}
	if cfg.Server.WriteTimeout == 0 {
		cfg.Server.WriteTimeout = 30 * time.Second
	}

	if cfg.Database.Port == 0 {
		cfg.Database.Port = 5432
	}
	if cfg.Database.MaxOpenConns == 0 {
		cfg.Database.MaxOpenConns = 25
	}
	if cfg.Database.MaxIdleConns == 0 {
		cfg.Database.MaxIdleConns = 5
	}

	if cfg.HTTPClient.Timeout == 0 {
		cfg.HTTPClient.Timeout = 3 * time.Second
	}
	if cfg.HTTPClient.DialTimeout == 0 {
		cfg.HTTPClient.DialTimeout = 5 * time.Second
	}
	if cfg.HTTPClient.MaxIdleConns == 0 {
		cfg.HTTPClient.MaxIdleConns = 25
	}
	if cfg.HTTPClient.MaxIdleConnsPerHost == 0 {
		cfg.HTTPClient.MaxIdleConnsPerHost = 5
	}
	if cfg.HTTPClient.MaxConnsPerHost == 0 {
		cfg.HTTPClient.MaxConnsPerHost = 5
	}
	if cfg.HTTPClient.IdleConnTimeout == 0 {
		cfg.HTTPClient.IdleConnTimeout = 90 * time.Second
	}

	if cfg.Retry.MaxImmediateRetries == 0 {
		cfg.Retry.MaxImmediateRetries = 3
	}
	if cfg.Retry.MaxCompensationTime == 0 {
		cfg.Retry.MaxCompensationTime = 10 * time.Minute
	}
	if cfg.Retry.BackoffBase == 0 {
		cfg.Retry.BackoffBase = time.Second
	}

	if cfg.Worker.BatchSize == 0 {
		cfg.Worker.BatchSize = 100
	}
	if cfg.Worker.Concurrency == 0 {
		cfg.Worker.Concurrency = 10
	}

	if cfg.RateLimit.DefaultQPS == 0 {
		cfg.RateLimit.DefaultQPS = 100
	}
	if cfg.RateLimit.Providers == nil {
		cfg.RateLimit.Providers = map[string]float64{}
	}

	if cfg.CircuitBreaker.FailureThreshold == 0 {
		cfg.CircuitBreaker.FailureThreshold = 0.5
	}
	if cfg.CircuitBreaker.MinRequests == 0 {
		cfg.CircuitBreaker.MinRequests = 10
	}
	if cfg.CircuitBreaker.OpenDuration == 0 {
		cfg.CircuitBreaker.OpenDuration = 30 * time.Second
	}
}

func validate(cfg *Config) error {
	if cfg.Database.Host == "" {
		return fmt.Errorf("database.host is required")
	}
	if cfg.Database.User == "" {
		return fmt.Errorf("database.user is required")
	}
	if cfg.Database.DBName == "" {
		return fmt.Errorf("database.dbname is required")
	}
	return nil
}
