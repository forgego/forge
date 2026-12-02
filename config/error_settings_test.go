package config

import (
	"reflect"
	"testing"

	"github.com/spf13/viper"
)

func errorSettingsConfig() *Config { return &Config{Viper: viper.New()} }

func TestDefaultErrorSettingsMatchesLoadSettingsDefaults(t *testing.T) {
	got := DefaultErrorSettings()
	want := LoadSettings(errorSettingsConfig()).Errors
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("DefaultErrorSettings() = %+v, want %+v", got, want)
	}
}

func TestStackTraceHidingSettingCanBeConfigured(t *testing.T) {
	cfg := errorSettingsConfig()
	if !LoadSettings(cfg).Errors.Sanitization.HideStackTraces {
		t.Fatal("stack traces should be hidden by default")
	}
	cfg.Set("errors.sanitization.hide_stack_traces", false)
	if LoadSettings(cfg).Errors.Sanitization.HideStackTraces {
		t.Fatal("explicit false should be retained")
	}
}
