package config

import "os"

type Config struct {
	DataPath string
}

func New() Config {
	path := os.Getenv("FLATNOTES_PATH")
	if path == "" {
		path = "/data"
	}

	return Config{
		DataPath: path,
	}
}
