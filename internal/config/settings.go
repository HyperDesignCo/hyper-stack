package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Settings are per-machine options in <data dir>/settings.json.
type Settings struct {
	HTTPPort    int `json:"http_port"`
	HTTPSPort   int `json:"https_port"`
	MySQLPort   int `json:"mysql_port"`
	FPMBasePort int `json:"fpm_base_port"` // PHP 8.2 -> base+2, 8.3 -> base+3 ... each with 4 workers
	RedisPort   int `json:"redis_port"`
	MailSMTP    int `json:"mail_smtp_port"` // Mailpit receives the projects' mail here
	MailUI      int `json:"mail_ui_port"`   // Mailpit's inbox in the browser
	// LANSites lets other devices on the network open the projects (never
	// phpMyAdmin). Off means this computer only.
	LANSites bool `json:"lan_sites"`
	// PHP holds the php.ini values shared by every project.
	PHP PHPSettings `json:"php"`
	// Autostart lists project folders to start whenever Hyper Stack starts at login.
	Autostart []string `json:"autostart,omitempty"`
	// Removed lists the folders in www that were taken off the list of projects.
	Removed []string `json:"removed,omitempty"`
}

// DefaultSettings are the standard ports.
func DefaultSettings() Settings {
	return Settings{HTTPPort: 80, HTTPSPort: 443, MySQLPort: 3306, FPMBasePort: 9000, RedisPort: 6379, MailSMTP: 1025, MailUI: 8025, PHP: DefaultPHPSettings()}
}

// LoadSettings reads settings.json, filling missing values with defaults.
func (p Paths) LoadSettings() (Settings, error) {
	s := DefaultSettings()
	b, err := os.ReadFile(filepath.Join(p.Root, "settings.json"))
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(b, &s); err != nil {
		return s, fmt.Errorf("settings.json is invalid: %w. Fix or delete %s", err, filepath.Join(p.Root, "settings.json"))
	}
	d := DefaultSettings()
	if s.HTTPPort == 0 {
		s.HTTPPort = d.HTTPPort
	}
	if s.HTTPSPort == 0 {
		s.HTTPSPort = d.HTTPSPort
	}
	if s.MySQLPort == 0 {
		s.MySQLPort = d.MySQLPort
	}
	if s.FPMBasePort == 0 {
		s.FPMBasePort = d.FPMBasePort
	}
	if s.RedisPort == 0 {
		s.RedisPort = d.RedisPort
	}
	if s.MailSMTP == 0 {
		s.MailSMTP = d.MailSMTP
	}
	if s.MailUI == 0 {
		s.MailUI = d.MailUI
	}
	if s.PHP.Validate() != nil { // edited by hand into something PHP would not accept
		s.PHP = d.PHP
	}
	return s, nil
}

// SaveSettings writes settings.json.
func (p Paths) SaveSettings(s Settings) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(p.Root, "settings.json"), b, 0o644)
}

// MailURL is the address of the Mailpit inbox.
func (s Settings) MailURL() string { return fmt.Sprintf("http://127.0.0.1:%d", s.MailUI) }

// SiteURL builds the public URL for a domain given the HTTPS port.
func (s Settings) SiteURL(domain string) string {
	if s.HTTPSPort == 443 {
		return "https://" + domain
	}
	return fmt.Sprintf("https://%s:%d", domain, s.HTTPSPort)
}
