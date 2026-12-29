package config

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"sync"
)

// ConfigurationFile is the single JSON config. $KVM_CONFIG overrides it.
const ConfigurationFile = "/etc/nanokvm/config.json"

var (
	instance Config
	once     sync.Once
)

func GetInstance() *Config {
	once.Do(initialize)
	return &instance
}

func configPath() string {
	if p := os.Getenv("KVM_CONFIG"); p != "" {
		return p
	}
	return ConfigurationFile
}

func initialize() {
	path := configPath()
	if err := readFile(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			create(path)
		}
		if rerr := readFile(path); rerr != nil {
			log.Println("using built-in default configuration")
			*instancePtr() = *defaultConfig
		}
	}
	validate()
	checkDefaultValue()
	if instance.Authentication == "disable" {
		log.Println("NOTICE: Authentication is disabled! Please ensure your service is secure!")
	}
	log.Println("config loaded successfully from", path)
}

func instancePtr() *Config { return &instance }

func readFile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, &instance)
}

func create(path string) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		log.Printf("create config dir failed: %s", err)
		return
	}
	data, err := json.MarshalIndent(defaultConfig, "", "  ")
	if err != nil {
		log.Printf("marshal default config failed: %s", err)
		return
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
		log.Printf("create config failed: %s", err)
		return
	}
	log.Printf("create file %s with default configuration", path)
}

func validate() {
	if instance.Port.Http > 0 && instance.Port.Https > 0 {
		return
	}
	log.Println("configuration invalid, resetting ports to defaults")
	instance.Port = defaultConfig.Port
}
