package opampsrv

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/stretchr/testify/assert/yaml"
)

type serverConfig struct {
	Server struct {
		Endpoint   string `yaml:"endpoint"`
		CACert     string `yaml:"ca_cert"`
		ServerCert string `yaml:"server_cert"`
		ServerKey  string `yaml:"server_key"`
	} `yaml:"server"`
}

func loadServerConfig(configPath string) (serverConfig, error) {
	var config serverConfig

	contents, err := os.ReadFile(configPath)
	if err != nil {
		return config, fmt.Errorf("cannot read server configuration %q: %w", configPath, err)
	}
	if err := yaml.Unmarshal(contents, &config); err != nil {
		return config, fmt.Errorf("cannot parse server configuration %q: %w", configPath, err)
	}

	if config.Server.Endpoint == "" {
		return config, fmt.Errorf("server.endpoint is required")
	}
	if config.Server.CACert == "" || config.Server.ServerCert == "" || config.Server.ServerKey == "" {
		return config, fmt.Errorf("server.ca_cert, server.server_cert, and server.server_key are required")
	}

	return config, nil
}

func resolveConfigPath(configPath, value string) string {
	if filepath.IsAbs(value) {
		return value
	}
	return filepath.Join(filepath.Dir(configPath), value)
}