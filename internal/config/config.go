package config

import (
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/uptriva/snmp-connector/internal/snmp"
)

type SectionCollect struct {
	Enabled         bool `yaml:"enabled"`
	IntervalSeconds int  `yaml:"interval_seconds"`
}

type CollectConfig struct {
	Inventory SectionCollect `yaml:"inventory"`
	Metrics   SectionCollect `yaml:"metrics"`
	Events    SectionCollect `yaml:"events"`
}

type UptrivaOutput struct {
	Enabled  bool   `yaml:"enabled"`
	Endpoint string `yaml:"endpoint"`
	Token    string `yaml:"token"`
}

type WebhookOutput struct {
	Enabled bool              `yaml:"enabled"`
	URL     string            `yaml:"url"`
	Headers map[string]string `yaml:"headers"`
}

type PrometheusOutput struct {
	Enabled bool   `yaml:"enabled"`
	Listen  string `yaml:"listen"`
}

type OutputsConfig struct {
	Uptriva    UptrivaOutput    `yaml:"uptriva"`
	Webhook    WebhookOutput    `yaml:"webhook"`
	Prometheus PrometheusOutput `yaml:"prometheus"`
}

type BatchConfig struct {
	Size         int `yaml:"size"`
	FlushSeconds int `yaml:"flush_seconds"`
}

type UpdateConfig struct {
	Enabled       *bool  `yaml:"enabled"`
	IntervalHours int    `yaml:"interval_hours"`
	Repo          string `yaml:"repo"`
}

type Config struct {
	Name    string        `yaml:"name"`
	Devices []snmp.Device `yaml:"devices"`
	Collect CollectConfig `yaml:"collect"`
	Outputs OutputsConfig `yaml:"outputs"`
	Batch   BatchConfig   `yaml:"batch"`
	Update  UpdateConfig  `yaml:"update"`
}

func expandEnv(v string) string {
	if strings.HasPrefix(v, "$") {
		return os.Getenv(strings.TrimPrefix(v, "$"))
	}
	return os.ExpandEnv(v)
}

func Load(path string) (*Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	cfg := &Config{
		Name: "snmp",
		Collect: CollectConfig{
			Inventory: SectionCollect{Enabled: true, IntervalSeconds: 300},
			Metrics:   SectionCollect{Enabled: true, IntervalSeconds: 60},
			Events:    SectionCollect{Enabled: true, IntervalSeconds: 60},
		},
		Batch: BatchConfig{Size: 200, FlushSeconds: 10},
	}
	if err := yaml.Unmarshal(raw, cfg); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	cfg.Outputs.Uptriva.Token = expandEnv(cfg.Outputs.Uptriva.Token)
	for k, v := range cfg.Outputs.Webhook.Headers {
		cfg.Outputs.Webhook.Headers[k] = expandEnv(v)
	}
	if len(cfg.Devices) == 0 {
		return nil, fmt.Errorf("at least one device is required")
	}
	seen := map[string]bool{}
	for i := range cfg.Devices {
		d := &cfg.Devices[i]
		d.Host = strings.TrimSpace(d.Host)
		if d.Host == "" {
			return nil, fmt.Errorf("device %d: host is required", i)
		}
		if seen[d.Host] {
			return nil, fmt.Errorf("device %s listed twice", d.Host)
		}
		seen[d.Host] = true
		d.Community = expandEnv(d.Community)
		if d.Community == "" {
			d.Community = "public"
		}
		if d.Version == "" {
			d.Version = "2c"
		}
		if d.Port <= 0 {
			d.Port = 161
		}
	}
	if cfg.Update.Enabled == nil {
		enabled := true
		cfg.Update.Enabled = &enabled
	}
	if cfg.Update.IntervalHours <= 0 {
		cfg.Update.IntervalHours = 6
	}
	if cfg.Update.Repo == "" {
		cfg.Update.Repo = "uptriva/snmp-connector"
	}
	return cfg, nil
}
