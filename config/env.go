package config

import (
	"io"
	"log"
	"os"
	"sort"
	"strings"
	"sync"
)

const (
	envPrefix       = "GOSAZ_"
	legacyEnvPrefix = "FORGE_"
)

var deprecationOnce = &sync.Once{}
var deprecationLogger = log.Default()

// envName returns the environment variable name to read for a setting suffix
// such as "DATABASE_HOST": it prefers GOSAZ_ if set, else FORGE_ if set,
// else GOSAZ_ as the default.
func envName(suffix string) string {
	gosaz := envPrefix + suffix
	forge := legacyEnvPrefix + suffix
	if _, ok := os.LookupEnv(gosaz); ok {
		return gosaz
	}
	if _, ok := os.LookupEnv(forge); ok {
		return forge
	}
	return gosaz
}

// LookupEnv returns the value of the environment variable named by the given
// suffix. It first checks GOSAZ_<suffix>, then falls back to FORGE_<suffix>.
// If the FORGE_ name was used, warnDeprecatedEnv is called.
func LookupEnv(suffix string) (string, bool) {
	name := envName(suffix)
	if v, ok := os.LookupEnv(name); ok {
		if strings.HasPrefix(name, legacyEnvPrefix) {
			warnDeprecatedEnv()
		}
		return v, true
	}
	return "", false
}

// Getenv returns the value of the environment variable named by the given
// suffix. It first checks GOSAZ_<suffix>, then falls back to FORGE_<suffix>.
func Getenv(suffix string) string {
	v, _ := LookupEnv(suffix)
	return v
}

// prefixReplacer implements viper.StringReplacer: it maps viper keys to
// GOSAZ_ or FORGE_ environment variable names, handling both prefixes with
// no environ scanning at replacer construction time.
type prefixReplacer struct{}

// Replace converts a viper key like "server.host" into an environment
// variable name. It uppercases dots-to-underscores, strips any leading
// GOSAZ_ or FORGE_ prefix, then delegates to envName so the active prefix
// is chosen dynamically. If the resolved name uses the legacy prefix,
// warnDeprecatedEnv is triggered once per process.
func (prefixReplacer) Replace(s string) string {
	s = strings.ReplaceAll(s, ".", "_")
	if strings.HasPrefix(s, envPrefix) {
		s = s[len(envPrefix):]
	} else if strings.HasPrefix(s, legacyEnvPrefix) {
		s = s[len(legacyEnvPrefix):]
	}
	result := envName(s)
	if strings.HasPrefix(result, legacyEnvPrefix) {
		warnDeprecatedEnv()
	}
	return result
}

// warnDeprecatedEnv logs ONE warning per process when any FORGE_*
// environment variable is active without a corresponding GOSAZ_* override.
// The warning lists all deprecated variables in sorted order.
func warnDeprecatedEnv() {
	deprecationOnce.Do(func() {
		envVars := os.Environ()
		var deprecated []string
		for _, ev := range envVars {
			idx := strings.IndexByte(ev, '=')
			if idx < 0 {
				continue
			}
			key := ev[:idx]
			if !strings.HasPrefix(key, legacyEnvPrefix) {
				continue
			}
			suffix := key[len(legacyEnvPrefix):]
			if _, ok := os.LookupEnv(envPrefix + suffix); ok {
				continue
			}
			deprecated = append(deprecated, key)
		}
		sort.Strings(deprecated)
		if len(deprecated) > 0 {
			deprecationLogger.Printf("deprecated environment variables %s: rename them to GOSAZ_*; FORGE_* stops working in v1", strings.Join(deprecated, ", "))
		}
	})
}

// resetDeprecationWarning sets a fresh sync.Once and a logger writing to w
// so tests can observe deprecation warnings independently.
func resetDeprecationWarning(w io.Writer) {
	deprecationOnce = &sync.Once{}
	deprecationLogger = log.New(w, "", 0)
}
