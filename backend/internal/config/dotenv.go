package config

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
)

// LoadDotEnv reads KEY=VALUE lines from the first .env file found in the current
// directory or its parents (so `go run ./cmd/api` and `go test ./...` both find
// backend/.env). Variables already set in the environment win. Blank lines and
// # comments are skipped; values may be wrapped in single or double quotes.
// It returns the file it loaded, or "" if none was found.
func LoadDotEnv() string {
	dir, err := os.Getwd()
	if err != nil {
		return ""
	}
	for {
		path := filepath.Join(dir, ".env")
		if f, err := os.Open(path); err == nil {
			defer f.Close()
			sc := bufio.NewScanner(f)
			for sc.Scan() {
				line := strings.TrimSpace(sc.Text())
				if line == "" || strings.HasPrefix(line, "#") {
					continue
				}
				key, val, ok := strings.Cut(line, "=")
				key = strings.TrimSpace(strings.TrimPrefix(key, "export "))
				if !ok || key == "" {
					continue
				}
				val = strings.TrimSpace(val)
				if len(val) >= 2 && (val[0] == '"' || val[0] == '\'') && val[len(val)-1] == val[0] {
					val = val[1 : len(val)-1]
				}
				if _, set := os.LookupEnv(key); !set {
					_ = os.Setenv(key, val)
				}
			}
			return path
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}
