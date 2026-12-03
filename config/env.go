package config

import (
	"os"
	"strings"
)

const envPrefix = "GOSAZ_"

// envName returns the environment variable name for a setting suffix such as
// "DATABASE_HOST".
func envName(suffix string) string {
	return envPrefix + suffix
}

// LookupEnv returns the value of GOSAZ_<suffix>.
func LookupEnv(suffix string) (string, bool) {
	return os.LookupEnv(envName(suffix))
}

// Getenv returns the value of GOSAZ_<suffix>.
func Getenv(suffix string) string {
	return os.Getenv(envName(suffix))
}

// prefixReplacer implements viper.StringReplacer for GOSAZ environment names.
type prefixReplacer struct{}

// Replace converts a viper key like "server.host" into an environment
// variable name such as "GOSAZ_SERVER_HOST".
func (prefixReplacer) Replace(s string) string {
	s = strings.ReplaceAll(s, ".", "_")
	s = strings.TrimPrefix(s, envPrefix)
	return envName(s)
}
