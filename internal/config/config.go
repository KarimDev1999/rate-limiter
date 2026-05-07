package config

import (
	"os"
	"path/filepath"
	"time"

	"github.com/fsnotify/fsnotify"
	"gopkg.in/yaml.v3"
)

type ServerConfig struct {
	GRPCPort int    `yaml:"grpc_port"`
	HTTPPort int    `yaml:"http_port"`
	Debug    bool   `yaml:"debug"`
	Backend  string `yaml:"backend"`
	Redis    struct {
		Addr     string `yaml:"addr"`
		Password string `yaml:"password"`
		DB       int    `yaml:"db"`
	} `yaml:"redis"`
	Cluster struct {
		Enabled   bool     `yaml:"enabled"`
		NodeName  string   `yaml:"node_name"`
		BindAddr  string   `yaml:"bind_addr"`
		BindPort  int      `yaml:"bind_port"`
		JoinAddrs []string `yaml:"join_addrs"`
	} `yaml:"cluster"`
}

type RuleConfig struct {
	Name      string `yaml:"name"`
	Limit     int64  `yaml:"limit"`
	Window    string `yaml:"window"`
	Algorithm string `yaml:"algorithm"`
}

type AppConfig struct {
	Server ServerConfig `yaml:"server"`
	Rules  []RuleConfig `yaml:"rules"`
}

func Load(path string) (AppConfig, error) {
	var cfg AppConfig
	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, err
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return cfg, err
	}
	if name := os.Getenv("NODE_NAME"); name != "" {
		cfg.Server.Cluster.NodeName = name
	}
	return cfg, nil
}

func Watch(path string, onChange func(AppConfig)) error {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}

	if err := watcher.Add(path); err != nil {
		watcher.Close()
		return err
	}
	if err := watcher.Add(filepath.Dir(path)); err != nil {
		watcher.Close()
		return err
	}

	ticker := time.NewTicker(500 * time.Millisecond)
	var pending bool

	go func() {
		defer watcher.Close()
		defer ticker.Stop()
		for {
			select {
			case event, ok := <-watcher.Events:
				if !ok {
					return
				}
				if event.Name == path || filepath.Dir(event.Name) == filepath.Dir(path) {
					if event.Op&fsnotify.Write == fsnotify.Write ||
						event.Op&fsnotify.Create == fsnotify.Create {
						pending = true
					}
				}
			case <-ticker.C:
				if pending {
					pending = false
					cfg, err := Load(path)
					if err == nil {
						onChange(cfg)
					}
				}
			case <-watcher.Errors:
			}
		}
	}()

	return nil
}

func ParseDuration(s string) time.Duration {
	d, err := time.ParseDuration(s)
	if err != nil {
		return time.Minute
	}
	return d
}
