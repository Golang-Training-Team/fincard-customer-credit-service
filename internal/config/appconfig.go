package config

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

type AppConfig struct {
	AppName string
	AppAddr string
}

func LoadAppConfig(path string) (AppConfig, error) {
	// 1. Read config from the requested path
	values, err := readConfigFile(path)
	if err != nil {
		return AppConfig{}, err
	}

	// 2. If the path is not the root config/settings.cfg, and root config/settings.cfg exists,
	// load it and override values.
	rootPath := "config/settings.cfg"
	if path != rootPath {
		if _, err := os.Stat(rootPath); err == nil {
			overrideValues, err := readConfigFile(rootPath)
			if err == nil {
				for k, v := range overrideValues {
					if v != "" {
						values[k] = v
					}
				}
			}
		}
	}

	settings := AppConfig{
		AppName: values["APP_NAME"],
		AppAddr: values["APP_ADDR"],
	}

	if settings.AppName == "" {
		return AppConfig{}, fmt.Errorf("APP_NAME is required")
	}
	if settings.AppAddr == "" {
		return AppConfig{}, fmt.Errorf("APP_ADDR is required")
	}

	return settings, nil
}

func readConfigFile(path string) (map[string]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open config: %w", err)
	}
	defer file.Close()

	values := map[string]string{}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("invalid config line: %q", line)
		}

		values[strings.TrimSpace(key)] = strings.TrimSpace(value)
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}

	return values, nil
}
