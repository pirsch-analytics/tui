package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

const (
	dirName  = "pirsch-tui"
	fileName = "config.json"
)

// Config is the configuration stored on disk.
// The session token or client secret is only stored if the user chose to stay logged in.
type Config struct {
	URL       string `json:"url,omitempty"`
	Session   string `json:"session,omitempty"`
	Secret    string `json:"secret,omitempty"`
	Dashboard string `json:"dashboard,omitempty"`
	Theme     string `json:"theme,omitempty"`

	path string
}

// Load loads the configuration from given path, or the default path if empty.
// A missing file returns an empty configuration.
func Load(path string) (*Config, error) {
	if path == "" {
		dir, err := os.UserConfigDir()

		if err != nil {
			return nil, err
		}

		path = filepath.Join(dir, dirName, fileName)
	}

	c := &Config{path: path}
	data, err := os.ReadFile(path)

	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	} else if err != nil {
		return nil, err
	}

	if err := json.Unmarshal(data, c); err != nil {
		return nil, err
	}

	return c, nil
}

// Path returns the path of the configuration file.
func (c *Config) Path() string {
	return c.path
}

// Save writes the configuration to disk. The file is only readable by the current user.
func (c *Config) Save() error {
	if c.path == "" {
		return errors.New("no configuration path")
	}

	if err := os.MkdirAll(filepath.Dir(c.path), 0o700); err != nil {
		return err
	}

	data, err := json.MarshalIndent(c, "", "  ")

	if err != nil {
		return err
	}

	tmp := c.path + ".tmp"

	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}

	return os.Rename(tmp, c.path)
}

// ClearCredentials removes the stored session and client secret.
func (c *Config) ClearCredentials() {
	c.Session = ""
	c.Secret = ""
}
