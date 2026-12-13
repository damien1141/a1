package hooks

import (
	"log/slog"
	"os"
	"sync"

	"gopkg.in/yaml.v3"
)

// DefaultPath is where user hooks live: ~/.a1/hooks.yaml.
func DefaultPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return home + "/.a1/hooks.yaml"
}

// LoadFileSource returns a Source that reads and parses path on every
// call — hooks take effect on the next event without a restart. A
// missing file yields no hooks (the common case); a malformed file
// yields no hooks for that read and warns once per distinct error, so
// a broken config can't spam the log on every event.
func LoadFileSource(path string) Source {
	if path == "" {
		return Static(nil)
	}
	var mu sync.Mutex
	lastErr := ""
	return func() map[string][]HookConfig {
		data, err := os.ReadFile(path)
		if err != nil {
			if !os.IsNotExist(err) {
				warnOnce(&mu, &lastErr, err.Error())
			}
			return nil
		}
		var cfg map[string][]HookConfig
		if err := yaml.Unmarshal(data, &cfg); err != nil {
			warnOnce(&mu, &lastErr, err.Error())
			return nil
		}
		return cfg
	}
}

func warnOnce(mu *sync.Mutex, lastErr *string, msg string) {
	mu.Lock()
	defer mu.Unlock()
	if *lastErr == msg {
		return
	}
	*lastErr = msg
	slog.Warn("hooks: config unreadable; hooks disabled for this read", "error", msg)
}
