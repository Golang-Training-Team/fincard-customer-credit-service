// Package config handles the loading of configuration for the application.
package config

import (
	"bufio"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
)

// AppConfig represents the application configuration.
type AppConfig struct {
	AppName     string
	AppAddr     string
	rawSettings map[string]string
}

// LoadAppConfig loads the AppConfig from the specified file path.
func LoadAppConfig(path string) (AppConfig, error) {
	values := make(map[string]string)

	defaultConfigPath := "config/settings.cfg"
	// Load default configuration first.
	rootValues, err := readConfigFile(defaultConfigPath)
	if err != nil {
		return AppConfig{}, err
	}

	for k, v := range rootValues {
		values[k] = v
	}

	// Load environment-specific configuration overrides.
	if path != defaultConfigPath {
		envValues, err := readConfigFile(path)
		if err != nil {
			return AppConfig{}, err
		}

		for k, v := range envValues {
			if v != "" {
				values[k] = v
			}
		}
	}

	// Strip surrounding double quotes from values
	for k, v := range values {
		if strings.HasPrefix(v, `"`) && strings.HasSuffix(v, `"`) {
			values[k] = strings.Trim(v, `"`)
		}
	}

	// Expand variables like ${CONFIG} or $APP_NAME
	for k, v := range values {
		values[k] = os.Expand(v, func(envVar string) string {
			if val, ok := values[envVar]; ok {
				return val
			}
			return os.Getenv(envVar)
		})
	}


	settings := AppConfig{
		AppName:     values["APP_NAME"],
		AppAddr:     values["APP_ADDR"],
		rawSettings: values,
	}

	if settings.AppName == "" {
		return AppConfig{}, fmt.Errorf("APP_NAME is required")
	}
	if settings.AppAddr == "" {
		return AppConfig{}, fmt.Errorf("APP_ADDR is required")
	}

	return settings, nil
}

// RawSettings returns the merged key-value pairs from the loaded config files.
func (a AppConfig) RawSettings() map[string]string {
	return maps.Clone(a.rawSettings)
}

func readConfigFile(path string) (map[string]string, error) {
	file, err := os.Open(filepath.Clean(path))
	if err != nil {
		return nil, fmt.Errorf("open config: %w", err)
	}
	defer func() {
		_ = file.Close()
	}()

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
