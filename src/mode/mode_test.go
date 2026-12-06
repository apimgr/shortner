package mode

import (
	"strings"
	"testing"
)

// resetModeState restores package-level state between test cases, since
// mode.go keeps mutable package vars (currentMode/debugEnabled).
func resetModeState() {
	currentMode = AppModeProduction
	debugEnabled = false
	debugExplicit = false
}

func TestAppModeString(t *testing.T) {
	tests := []struct {
		name string
		m    AppMode
		want string
	}{
		{"production", AppModeProduction, "production"},
		{"development", AppModeDevelopment, "development"},
		{"debug", AppModeDebug, "debug"},
		{"unknown value falls back to production", AppMode(99), "production"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.m.String(); got != tt.want {
				t.Errorf("String() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSetAppMode(t *testing.T) {
	tests := []struct {
		name      string
		in        string
		wantMode  AppMode
		wantDebug bool
	}{
		{"dev alias", "dev", AppModeDevelopment, false},
		{"devel alias", "devel", AppModeDevelopment, false},
		{"development full", "development", AppModeDevelopment, false},
		{"debug selects debug mode and enables debug", "debug", AppModeDebug, true},
		{"uppercase normalizes", "DEBUG", AppModeDebug, true},
		{"whitespace trimmed", "  dev  ", AppModeDevelopment, false},
		{"empty defaults to production", "", AppModeProduction, false},
		{"unknown defaults to production", "bogus", AppModeProduction, false},
		{"explicit production", "production", AppModeProduction, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resetModeState()
			SetAppMode(tt.in)
			if GetCurrentAppMode() != tt.wantMode {
				t.Errorf("GetCurrentAppMode() = %v, want %v", GetCurrentAppMode(), tt.wantMode)
			}
			if IsDebugEnabled() != tt.wantDebug {
				t.Errorf("IsDebugEnabled() = %v, want %v", IsDebugEnabled(), tt.wantDebug)
			}
		})
	}
}

func TestSetDebugEnabled(t *testing.T) {
	resetModeState()
	SetDebugEnabled(true)
	if !IsDebugEnabled() {
		t.Fatal("expected debug enabled")
	}
	SetDebugEnabled(false)
	if IsDebugEnabled() {
		t.Fatal("expected debug disabled")
	}
}

func TestDebugModeDefaultRespectsExplicitSettingBeforeAndAfter(t *testing.T) {
	resetModeState()
	SetDebugEnabled(false)
	SetAppMode("debug")
	if IsDebugEnabled() {
		t.Fatal("MODE=debug overrode an explicitly disabled debug flag")
	}
	if !IsAppModeDev() || GetAppModeString() != "debug" {
		t.Fatalf("debug mode state = dev:%v string:%q", IsAppModeDev(), GetAppModeString())
	}
	resetModeState()
	SetAppMode("debug")
	SetDebugEnabled(false)
	if IsDebugEnabled() {
		t.Fatal("explicit debug=false did not override the mode default")
	}
}

func TestIsAppModeDevProd(t *testing.T) {
	resetModeState()
	SetAppMode("production")
	if !IsAppModeProd() || IsAppModeDev() {
		t.Fatal("expected production mode")
	}
	SetAppMode("development")
	if !IsAppModeDev() || IsAppModeProd() {
		t.Fatal("expected development mode")
	}
}

func TestGetAppModeString(t *testing.T) {
	resetModeState()
	SetAppMode("production")
	if got := GetAppModeString(); got != "production" {
		t.Errorf("GetAppModeString() = %q, want %q", got, "production")
	}

	resetModeState()
	SetAppMode("debug")
	if got := GetAppModeString(); got != "debug [debugging]" {
		t.Errorf("GetAppModeString() = %q, want %q", got, "debug [debugging]")
	}
}

func TestBanner(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	resetModeState()
	SetAppMode("production")
	if got := Banner(""); strings.Contains(got, "🔒") || !strings.Contains(got, "production") {
		t.Errorf("Banner() = %q, want plain production text under NO_COLOR", got)
	}

	resetModeState()
	SetAppMode("development")
	if got := Banner(""); strings.Contains(got, "🔧") || !strings.Contains(got, "development") {
		t.Errorf("Banner() = %q, want plain development text under NO_COLOR", got)
	}
}

// TestFromEnv covers the MODE/DEBUG env var priority rules: MODE=debug
// selects debug mode and defaults debug on, but a non-empty DEBUG value
// (including DEBUG=false) always wins over that default.
func TestFromEnv(t *testing.T) {
	tests := []struct {
		name      string
		mode      string
		debug     string
		setDebug  bool
		wantMode  AppMode
		wantDebug bool
	}{
		{"MODE unset, DEBUG unset", "", "", false, AppModeProduction, false},
		{"MODE=development", "development", "", false, AppModeDevelopment, false},
		{"MODE=debug sets debug mode + debug on", "debug", "", false, AppModeDebug, true},
		{"MODE=debug DEBUG=false disables debug but keeps debug mode", "debug", "false", true, AppModeDebug, false},
		{"MODE=debug DEBUG empty preserves default", "debug", "", true, AppModeDebug, true},
		{"MODE=production DEBUG=true", "production", "true", true, AppModeProduction, true},
		{"DEBUG=1 alone enables debug, mode stays production", "", "1", true, AppModeProduction, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resetModeState()
			if tt.mode != "" {
				t.Setenv("MODE", tt.mode)
			} else {
				t.Setenv("MODE", "")
			}
			if tt.setDebug {
				t.Setenv("DEBUG", tt.debug)
			} else {
				t.Setenv("DEBUG", "")
			}
			FromEnv()
			if GetCurrentAppMode() != tt.wantMode {
				t.Errorf("mode = %v, want %v", GetCurrentAppMode(), tt.wantMode)
			}
			if IsDebugEnabled() != tt.wantDebug {
				t.Errorf("debug = %v, want %v", IsDebugEnabled(), tt.wantDebug)
			}
		})
	}
}
