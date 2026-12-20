package config

import (
	"os"
	"strings"
	"time"
)

type Config struct {
	PanelPort      string
	PanelPassword  string
	ServerPassword string
	TerrariaDir    string
	TerrariaConfig string
	DeathsFile     string
	Timezone       string
	IdleTimeout    time.Duration
	StopTimeout    time.Duration
	AutoStart      bool
}

func Load() Config {
	return Config{
		PanelPort:      getEnv("PANEL_PORT", "7776"),
		PanelPassword:  os.Getenv("PANEL_PASSWORD"),
		ServerPassword: os.Getenv("SERVER_PASSWORD"),
		TerrariaDir:    getEnv("TERRARIA_DIR", "/terraria-server"),
		TerrariaConfig: getEnv("TERRARIA_CONFIG", "/terraria-server/serverconfig.txt"),
		DeathsFile:     getEnv("DEATHS_FILE", "/worlds/deaths.json"),
		Timezone:       getEnv("PANEL_TIMEZONE", getEnv("TZ", "America/Sao_Paulo")),
		IdleTimeout:    getDuration("IDLE_TIMEOUT", 5*time.Minute),
		StopTimeout:    getDuration("STOP_TIMEOUT", 45*time.Second),
		AutoStart:      getBool("AUTO_START", false),
	}
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func getDuration(key string, fallback time.Duration) time.Duration {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		return fallback
	}
	return d
}

func getBool(key string, fallback bool) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	switch v {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}
