package config

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const DefaultUIFont = "Microsoft YaHei UI"

// TimerSettings holds durations in minutes and recording preference.
type TimerSettings struct {
	FocusTime      int  `json:"focusTime"`
	ShortBreakTime int  `json:"shortBreakTime"`
	LongBreakTime  int  `json:"longBreakTime"`
	EnableRecord   bool `json:"enableRecord"`
}

// CloudSettings holds cloud sync configuration.
type CloudSettings struct {
	Open      bool   `json:"open"`
	ServerURL string `json:"serverUrl"`
}

// AppearanceSettings holds non-DIN UI font preferences.
type AppearanceSettings struct {
	UIFont string `json:"uiFont"`
}

// UserState holds the logged-in user info.
type UserState struct {
	UserID   int    `json:"userId"`
	Username string `json:"username"`
	Token    string `json:"token"`
}

// Config is the persisted application configuration.
type Config struct {
	Timer      TimerSettings      `json:"timer"`
	Cloud      CloudSettings      `json:"cloud"`
	Appearance AppearanceSettings `json:"appearance"`
	User       UserState          `json:"user"`
}

// Store manages thread-safe loading and saving of Config.
type Store struct {
	mu   sync.RWMutex
	path string
	cfg  Config
}

// DefaultConfig returns sensible defaults matching tomato-clock-3.0.
func DefaultConfig() Config {
	return Config{
		Timer: TimerSettings{
			FocusTime:      25,
			ShortBreakTime: 5,
			LongBreakTime:  15,
			EnableRecord:   true,
		},
		Cloud: CloudSettings{
			Open:      false,
			ServerURL: "http://localhost:3000/",
		},
		Appearance: AppearanceSettings{
			UIFont: DefaultUIFont,
		},
	}
}

// AppDataDir returns the application data directory for tomato-clock-go.
func AppDataDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "tomato-clock-go")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

// NewStore opens or creates config.json inside dir.
func NewStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	p := filepath.Join(dir, "config.json")
	s := &Store{
		path: p,
		cfg:  DefaultConfig(),
	}
	if data, err := os.ReadFile(p); err == nil {
		if err := json.Unmarshal(data, &s.cfg); err != nil {
			backupPath := p + ".bak"
			_ = os.WriteFile(backupPath, data, 0o600)
			log.Printf("config: invalid json in %s (backed up to %s): %v", p, backupPath, err)
			s.cfg = DefaultConfig()
		}
	}
	if s.cfg.Timer.FocusTime <= 0 {
		s.cfg.Timer.FocusTime = 25
	}
	if s.cfg.Timer.ShortBreakTime <= 0 {
		s.cfg.Timer.ShortBreakTime = 5
	}
	if s.cfg.Timer.LongBreakTime <= 0 {
		s.cfg.Timer.LongBreakTime = 15
	}
	s.cfg.Cloud.ServerURL = strings.TrimSpace(s.cfg.Cloud.ServerURL)
	if s.cfg.Cloud.ServerURL == "" {
		s.cfg.Cloud.ServerURL = "http://localhost:3000/"
	}
	s.cfg.Appearance.UIFont = strings.TrimSpace(s.cfg.Appearance.UIFont)
	if s.cfg.Appearance.UIFont == "" {
		s.cfg.Appearance.UIFont = DefaultUIFont
	}
	return s, nil
}

// Get returns a copy of the current Config.
func (s *Store) Get() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg
}

// Update mutates the Config and persists it to disk with restricted permissions.
func (s *Store) Update(fn func(*Config)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.cfg)
	s.cfg.Cloud.ServerURL = strings.TrimSpace(s.cfg.Cloud.ServerURL)
	s.cfg.Appearance.UIFont = strings.TrimSpace(s.cfg.Appearance.UIFont)
	if s.cfg.Appearance.UIFont == "" {
		s.cfg.Appearance.UIFont = DefaultUIFont
	}
	data, err := json.MarshalIndent(s.cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, data, 0o600)
}
