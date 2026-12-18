package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

func Env(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok {
		return strings.TrimSpace(v)
	}
	return fallback
}
func Int(key string, fallback int) int {
	n, err := strconv.Atoi(Env(key, ""))
	if err != nil {
		return fallback
	}
	return n
}
func Float(key string, fallback float64) float64 {
	n, err := strconv.ParseFloat(Env(key, ""), 64)
	if err != nil {
		return fallback
	}
	return n
}
func Enabled(key string, fallback bool) bool {
	v, err := strconv.ParseBool(Env(key, ""))
	if err != nil {
		return fallback
	}
	return v
}
func Seconds(key string, fallback int) time.Duration {
	return time.Duration(max(1, Int(key, fallback))) * time.Second
}
