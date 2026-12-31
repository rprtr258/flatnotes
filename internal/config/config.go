package config

import "flag"

type Config struct {
	DataPath string
}

func DirFlag(flags *flag.FlagSet) *string {
	return flags.String("dir", "/data", "data directory")
}
