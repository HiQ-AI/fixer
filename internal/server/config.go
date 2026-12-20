package server

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

type Config struct {
	Listen   string         `toml:"listen" json:"listen"`
	BaseURL  string         `toml:"base_url" json:"base_url"`
	Timezone string         `toml:"timezone" json:"timezone"`
	IDPrefix string         `toml:"id_prefix" json:"id_prefix"`
	DingTalk DingTalkConfig `toml:"dingtalk" json:"dingtalk"`
	OIDC     OIDCConfig     `toml:"oidc" json:"oidc"`
	Webhook  WebhookConfig  `toml:"webhook" json:"webhook"`
}

type DingTalkConfig struct {
	ClientID     string `toml:"client_id" json:"client_id"`
	ClientSecret string `toml:"client_secret" json:"client_secret"`
	CorpID       string `toml:"corp_id" json:"corp_id"`
	AgentID      int64  `toml:"agent_id" json:"agent_id"`
}

type OIDCConfig struct {
	Name         string `toml:"name" json:"name"`
	Issuer       string `toml:"issuer" json:"issuer"`
	ClientID     string `toml:"client_id" json:"client_id"`
	ClientSecret string `toml:"client_secret" json:"client_secret"`
}

type WebhookConfig struct {
	URL string `toml:"url" json:"url"`
}

func (c DingTalkConfig) Enabled() bool { return c.ClientID != "" && c.ClientSecret != "" }

func (c OIDCConfig) Enabled() bool { return c.Issuer != "" && c.ClientID != "" }

func defaultConfig() Config {
	return Config{Listen: ":8080", Timezone: "Local", IDPrefix: "FX"}
}

func LoadConfig(path string) (Config, error) {
	cfg := defaultConfig()
	_, err := toml.DecodeFile(path, &cfg)
	if errors.Is(err, fs.ErrNotExist) {
		return cfg, SaveConfig(path, cfg)
	}
	if err != nil {
		return cfg, err
	}
	cfg.IDPrefix = strings.ToUpper(strings.TrimSpace(cfg.IDPrefix))
	if cfg.IDPrefix == "" || strings.ContainsAny(cfg.IDPrefix, "-# ") {
		return cfg, errors.New("id_prefix 不能为空，也不能包含 - # 或空格")
	}
	return cfg, nil
}

func SaveConfig(path string, cfg Config) error {
	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(cfg); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
