package config

import (
	"net"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
)

var environmentReference = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(?::-([^}]*))?\}`)

// ApplyConnectionEnvironment expands environment references after config
// merging, then applies the connection-string environment overrides and
// derives the database/cache drivers from their URL schemes.
func ApplyConnectionEnvironment(cfg *Config) []string {
	if cfg == nil {
		return nil
	}
	expandConfigEnvironment(reflect.ValueOf(cfg))
	warnings := []string{}
	if cfg.firstRun {
		warnings = append(warnings, seedDatabaseFields(cfg)...)
		warnings = append(warnings, seedCacheFields(cfg)...)
	} else {
		warnings = append(warnings, changedInitOnlyConnectionVariables(cfg)...)
	}
	if value, ok := os.LookupEnv("DATABASE_URL"); cfg.firstRun && ok && strings.TrimSpace(value) != "" {
		if cfg.databaseURLConfigured {
			if value != cfg.Server.Database.URL {
				warnings = append(warnings, "DATABASE_URL differs from the saved database connection and was ignored")
			}
		} else {
			cfg.Server.Database.URL = value
			cfg.databaseURLEnv = true
			cfg.databaseURLSeeded = true
		}
	} else if value, ok := os.LookupEnv("DATABASE_URL"); !cfg.firstRun && ok && strings.TrimSpace(value) != "" && value != cfg.Server.Database.URL {
		warnings = append(warnings, "DATABASE_URL differs from the saved database connection and was ignored")
	}
	if value, ok := os.LookupEnv("CACHE_URL"); cfg.firstRun && ok && strings.TrimSpace(value) != "" {
		if cfg.cacheURLConfigured {
			if value != cfg.Server.Cache.URL {
				warnings = append(warnings, "CACHE_URL differs from the saved cache connection and was ignored")
			}
		} else {
			cfg.Server.Cache.URL = value
			cfg.cacheURLEnv = true
			cfg.cacheURLSeeded = true
		}
	} else if value, ok := os.LookupEnv("CACHE_URL"); !cfg.firstRun && ok && strings.TrimSpace(value) != "" && value != cfg.Server.Cache.URL {
		warnings = append(warnings, "CACHE_URL differs from the saved cache connection and was ignored")
	}
	databaseScheme := connectionScheme(cfg.Server.Database.URL)
	if databaseScheme != "" {
		derived := ""
		switch strings.ToLower(databaseScheme) {
		case "libsql", "https", "http":
			derived = "libsql"
		case "file", "sqlite", "sqlite2", "sqlite3":
			derived = "sqlite"
		}
		if derived != "" {
			if explicit := strings.TrimSpace(os.Getenv("DATABASE_DRIVER")); cfg.firstRun && os.Getenv("DATABASE_URL") == "" && explicit != "" && !strings.EqualFold(explicit, derived) {
				warnings = append(warnings, "DATABASE_DRIVER disagrees with DATABASE_URL scheme; the URL scheme selects the database driver")
			}
			cfg.Server.Database.Driver = derived
			if cfg.databaseURLSeeded {
				cfg.databaseDriverSeeded = true
			}
		}
	} else if explicit := strings.TrimSpace(os.Getenv("DATABASE_DRIVER")); cfg.firstRun && explicit != "" {
		cfg.Server.Database.Driver = explicit
		cfg.databaseDriverSeeded = true
	} else if explicit := strings.TrimSpace(os.Getenv("DATABASE_DRIVER")); !cfg.firstRun && explicit != "" && !strings.EqualFold(explicit, cfg.Server.Database.Driver) {
		warnings = append(warnings, "DATABASE_DRIVER differs from the saved database driver and was ignored")
	}
	cacheScheme := strings.ToLower(connectionScheme(cfg.Server.Cache.URL))
	switch cacheScheme {
	case "redis", "rediss":
		cfg.Server.Cache.Type = "redis"
		cfg.Server.Cache.TLS = cacheScheme == "rediss"
	case "valkey", "valkeys":
		cfg.Server.Cache.Type = "valkey"
		cfg.Server.Cache.TLS = cacheScheme == "valkeys"
	case "unix":
		cfg.Server.Cache.Type = "valkey"
		cfg.Server.Cache.TLS = false
	}
	if query := connectionQuery(cfg.Server.Cache.URL); strings.EqualFold(query.Get("tls"), "true") || strings.EqualFold(query.Get("sslmode"), "require") || strings.EqualFold(query.Get("sslmode"), "verify-full") || strings.EqualFold(query.Get("encrypt"), "true") {
		cfg.Server.Cache.TLS = true
	}
	if value, present := connectionQuery(cfg.Server.Cache.URL)["tls_skip_verify"]; present && len(value) > 0 {
		cfg.Server.Cache.TLSSkipVerify = !strings.EqualFold(value[0], "false")
	}
	if cfg.Server.Cache.TLS && !cfg.Server.Cache.tlsSkipVerifySet && cfg.Server.Cache.TLSCA == "" {
		if _, present := connectionQuery(cfg.Server.Cache.URL)["tls_skip_verify"]; !present {
			cfg.Server.Cache.TLSSkipVerify = true
		}
	}
	return warnings
}

func seedDatabaseFields(cfg *Config) []string {
	urlValue, urlSet := os.LookupEnv("DATABASE_URL")
	variables := []string{"DB_TYPE", "DB_HOST", "DB_PORT", "DB_NAME", "DB_USER", "DB_PASSWORD", "DB_TOKEN", "DATABASE_DRIVER"}
	var present []string
	for _, name := range variables {
		if strings.TrimSpace(os.Getenv(name)) != "" {
			present = append(present, name)
		}
	}
	if urlSet && strings.TrimSpace(urlValue) != "" {
		if len(present) > 0 {
			return []string{"DATABASE_URL takes precedence; ignored " + strings.Join(present, ", ")}
		}
		return nil
	}
	typeValue := strings.TrimSpace(os.Getenv("DB_TYPE"))
	legacyType := strings.TrimSpace(os.Getenv("DATABASE_DRIVER"))
	if typeValue != "" && legacyType != "" && !strings.EqualFold(typeValue, legacyType) {
		return []string{"DB_TYPE and DATABASE_DRIVER differ; DB_TYPE takes precedence"}
	}
	if typeValue == "" {
		typeValue = legacyType
	}
	host := strings.TrimSpace(os.Getenv("DB_HOST"))
	if typeValue == "" && host != "" {
		if strings.HasPrefix(strings.ToLower(host), "file:") || filepath.IsAbs(host) {
			typeValue = "sqlite"
		} else {
			return []string{"DB_TYPE is required for DB_HOST"}
		}
	}
	driver := strings.ToLower(typeValue)
	switch driver {
	case "sqlite3":
		driver = "sqlite"
	case "turso":
		driver = "libsql"
	}
	if driver != "" && driver != "sqlite" && driver != "libsql" {
		return []string{"DB_TYPE is unsupported; use sqlite or libsql"}
	}
	if driver != "" {
		cfg.Server.Database.Driver = driver
		cfg.databaseDriverSeeded = true
	}
	if host != "" {
		switch driver {
		case "libsql":
			if strings.Contains(host, "://") {
				cfg.Server.Database.URL = host
			} else {
				cfg.Server.Database.URL = "libsql://" + host
			}
			cfg.databaseURLSeeded = true
		case "sqlite":
			if strings.HasPrefix(strings.ToLower(host), "file:") {
				cfg.Server.Database.URL = host
			} else if filepath.IsAbs(host) {
				cfg.Server.Database.URL = "file://" + host
			} else {
				return []string{"DB_HOST must be an absolute SQLite path"}
			}
			cfg.databaseURLSeeded = true
		}
	}
	if token := os.Getenv("DB_TOKEN"); token != "" && driver == "libsql" {
		cfg.Server.Database.Token = token
	}
	if strings.TrimSpace(os.Getenv("DB_TOKEN")) != "" && driver != "libsql" {
		return []string{"DB_TOKEN is only used by libsql"}
	}
	if driver == "libsql" && host == "" {
		return []string{"DB_HOST is required for DB_TYPE=libsql"}
	}
	var ignored []string
	for _, name := range []string{"DB_PORT", "DB_NAME", "DB_USER", "DB_PASSWORD"} {
		if strings.TrimSpace(os.Getenv(name)) != "" {
			ignored = append(ignored, name)
		}
	}
	if len(ignored) > 0 {
		return []string{"ignored unsupported database settings: " + strings.Join(ignored, ", ")}
	}
	return nil
}

func seedCacheFields(cfg *Config) []string {
	if value, ok := os.LookupEnv("CACHE_URL"); ok && strings.TrimSpace(value) != "" {
		var ignored []string
		for _, name := range []string{"CACHE_TYPE", "CACHE_HOST", "CACHE_PORT", "CACHE_DB", "CACHE_USER", "CACHE_PASSWORD"} {
			if strings.TrimSpace(os.Getenv(name)) != "" {
				ignored = append(ignored, name)
			}
		}
		if len(ignored) > 0 {
			return []string{"CACHE_URL takes precedence; ignored " + strings.Join(ignored, ", ")}
		}
		return nil
	}
	fields := []struct{ name, value string }{
		{"CACHE_TYPE", os.Getenv("CACHE_TYPE")}, {"CACHE_HOST", os.Getenv("CACHE_HOST")},
		{"CACHE_PORT", os.Getenv("CACHE_PORT")}, {"CACHE_DB", os.Getenv("CACHE_DB")},
		{"CACHE_USER", os.Getenv("CACHE_USER")}, {"CACHE_PASSWORD", os.Getenv("CACHE_PASSWORD")},
	}
	var present []string
	for _, field := range fields {
		if strings.TrimSpace(field.value) != "" {
			present = append(present, field.name)
		}
	}
	if len(present) == 0 {
		return nil
	}
	cfg.cacheFieldsSeeded = true
	cfg.Server.Cache.Type = strings.ToLower(strings.TrimSpace(os.Getenv("CACHE_TYPE")))
	if cfg.Server.Cache.Type == "" && strings.TrimSpace(os.Getenv("CACHE_HOST")) != "" {
		cfg.Server.Cache.Type = "valkey"
	}
	if cfg.Server.Cache.Type == "" {
		cfg.Server.Cache.Type = "memory"
	}
	if cfg.Server.Cache.Type != "valkey" && cfg.Server.Cache.Type != "redis" && cfg.Server.Cache.Type != "memory" && cfg.Server.Cache.Type != "none" {
		return []string{"CACHE_TYPE is unsupported"}
	}
	cfg.Server.Cache.Host = strings.TrimSpace(os.Getenv("CACHE_HOST"))
	cfg.Server.Cache.Username = os.Getenv("CACHE_USER")
	cfg.Server.Cache.Password = os.Getenv("CACHE_PASSWORD")
	if value := strings.TrimSpace(os.Getenv("CACHE_PORT")); value != "" {
		port, err := strconv.Atoi(value)
		if err != nil || port < 1 || port > 65535 {
			return []string{"CACHE_PORT is invalid"}
		}
		cfg.Server.Cache.Port = port
	} else if cfg.Server.Cache.Port == 0 {
		cfg.Server.Cache.Port = 6379
	}
	if value := strings.TrimSpace(os.Getenv("CACHE_DB")); value != "" {
		database, err := strconv.Atoi(value)
		if err != nil || database < 0 {
			return []string{"CACHE_DB is invalid"}
		}
		cfg.Server.Cache.DB = database
	}
	if strings.HasPrefix(cfg.Server.Cache.Host, "unix://") {
		cfg.Server.Cache.URL = cfg.Server.Cache.Host
		cfg.Server.Cache.Host = ""
	}
	return nil
}

// HasSeededConnection reports whether an init-only connection variable
// supplied a first-run value that must be written to the config files.
func HasSeededConnection(cfg *Config) bool {
	return cfg != nil && (cfg.databaseURLSeeded || cfg.databaseDriverSeeded || cfg.cacheURLSeeded || cfg.cacheFieldsSeeded)
}

func changedInitOnlyConnectionVariables(cfg *Config) []string {
	var warnings []string
	checks := []struct{ name, current string }{
		{"DB_TYPE", cfg.Server.Database.Driver}, {"DATABASE_DRIVER", cfg.Server.Database.Driver},
		{"DB_HOST", cfg.Server.Database.URL}, {"DB_TOKEN", cfg.Server.Database.Token},
		{"CACHE_TYPE", cfg.Server.Cache.Type}, {"CACHE_HOST", cfg.Server.Cache.Host},
		{"CACHE_PORT", strconv.Itoa(cfg.Server.Cache.Port)}, {"CACHE_DB", strconv.Itoa(cfg.Server.Cache.DB)},
		{"CACHE_USER", cfg.Server.Cache.Username}, {"CACHE_PASSWORD", cfg.Server.Cache.Password},
	}
	for _, check := range checks {
		if value, ok := os.LookupEnv(check.name); ok && strings.TrimSpace(value) != "" && value != check.current {
			warnings = append(warnings, check.name+" differs from the saved connection and was ignored")
		}
	}
	return warnings
}

// ValidateConnectionSettings reports non-secret connection URL errors without
// replacing a rejected URL with a fallback database or cache driver.
func ValidateConnectionSettings(cfg *Config) []string {
	if cfg == nil {
		return nil
	}
	warnings := []string{}
	databaseURL := strings.TrimSpace(cfg.Server.Database.URL)
	if looksLikeUnsupportedConnectionString(databaseURL) {
		warnings = append(warnings, "invalid server.database.url; use the URL form")
	} else if scheme := strings.ToLower(connectionScheme(databaseURL)); scheme != "" {
		switch scheme {
		case "libsql", "https":
		case "http":
			u, _ := url.Parse(databaseURL)
			if u == nil || !privateConnectionHost(u.Hostname()) {
				warnings = append(warnings, "invalid server.database.url; use HTTPS for non-private hosts")
			}
		case "file", "sqlite", "sqlite2", "sqlite3":
		default:
			warnings = append(warnings, "invalid server.database.url; use the URL form")
		}
	} else if driver := strings.ToLower(strings.TrimSpace(cfg.Server.Database.Driver)); driver != "" && driver != "sqlite" && driver != "sqlite2" && driver != "sqlite3" {
		warnings = append(warnings, "invalid server.database.url; use the URL form")
	}
	cacheURL := strings.TrimSpace(cfg.Server.Cache.URL)
	if looksLikeUnsupportedConnectionString(cacheURL) {
		warnings = append(warnings, "invalid server.cache.url; use the URL form")
	} else if scheme := strings.ToLower(connectionScheme(cacheURL)); scheme != "" {
		switch scheme {
		case "redis", "rediss", "valkey", "valkeys":
		case "unix":
			if !ValidUnixCacheURL(cacheURL) {
				warnings = append(warnings, "invalid server.cache.url; use an absolute Unix socket path without TLS")
			}
		default:
			warnings = append(warnings, "invalid server.cache.url; use the URL form")
		}
	}
	return warnings
}

// ValidUnixCacheURL validates the cache driver's local socket URL form.
func ValidUnixCacheURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || !strings.EqualFold(u.Scheme, "unix") || u.Host != "" || !filepath.IsAbs(u.Path) || u.Fragment != "" || filepath.Clean(u.Path) != u.Path {
		return false
	}
	if u.User != nil {
		username := u.User.Username()
		_, hasPassword := u.User.Password()
		if username != "" || !hasPassword {
			return false
		}
	}
	query := u.Query()
	for key, values := range query {
		if strings.EqualFold(key, "db") {
			if len(values) != 1 {
				return false
			}
			db, err := strconv.Atoi(values[0])
			if err != nil || db < 0 {
				return false
			}
			continue
		}
		if !strings.EqualFold(key, "password") && !strings.EqualFold(key, "pwd") && !strings.EqualFold(key, "token") && !strings.EqualFold(key, "authtoken") {
			return false
		}
		if len(values) != 1 || values[0] == "" {
			return false
		}
	}
	return true
}

// DatabaseConnectionURLValid reports whether the database URL selects a
// supported scheme and obeys the private-host rule for plain HTTP.
func DatabaseConnectionURLValid(cfg *Config) bool {
	for _, warning := range ValidateConnectionSettings(cfg) {
		if strings.HasPrefix(warning, "invalid server.database.url") {
			return false
		}
	}
	return true
}

func looksLikeUnsupportedConnectionString(value string) bool {
	lower := strings.ToLower(strings.TrimSpace(value))
	return strings.HasPrefix(lower, "jdbc:") || strings.HasPrefix(lower, "server=") || strings.HasPrefix(lower, "host=") || strings.Contains(lower, ";password=")
}

func expandConfigEnvironment(value reflect.Value) {
	if !value.IsValid() {
		return
	}
	if value.Kind() == reflect.Pointer {
		if !value.IsNil() {
			expandConfigEnvironment(value.Elem())
		}
		return
	}
	switch value.Kind() {
	case reflect.Struct:
		for index := 0; index < value.NumField(); index++ {
			if value.Field(index).CanSet() {
				expandConfigEnvironment(value.Field(index))
			}
		}
	case reflect.String:
		value.SetString(environmentReference.ReplaceAllStringFunc(value.String(), func(match string) string {
			parts := environmentReference.FindStringSubmatch(match)
			if actual, ok := os.LookupEnv(parts[1]); ok {
				return actual
			}
			return parts[2]
		}))
	case reflect.Slice:
		for index := 0; index < value.Len(); index++ {
			expandConfigEnvironment(value.Index(index))
		}
	case reflect.Map:
		if value.Type().Key().Kind() != reflect.String || value.Type().Elem().Kind() != reflect.String {
			return
		}
		for _, key := range value.MapKeys() {
			copy := reflect.New(value.Type().Elem()).Elem()
			copy.SetString(expandEnvironmentString(value.MapIndex(key).String()))
			value.SetMapIndex(key, copy)
		}
	}
}

func expandEnvironmentString(value string) string {
	return environmentReference.ReplaceAllStringFunc(value, func(match string) string {
		parts := environmentReference.FindStringSubmatch(match)
		if actual, ok := os.LookupEnv(parts[1]); ok {
			return actual
		}
		return parts[2]
	})
}

func connectionScheme(raw string) string {
	if isWindowsConnectionPath(raw) {
		return ""
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	return u.Scheme
}

func isWindowsConnectionPath(raw string) bool {
	value := strings.TrimSpace(raw)
	return len(value) >= 3 && ((value[0] >= 'A' && value[0] <= 'Z') || (value[0] >= 'a' && value[0] <= 'z')) && value[1] == ':' && (value[2] == '\\' || value[2] == '/')
}

func connectionQuery(raw string) url.Values {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return url.Values{}
	}
	return u.Query()
}

func connectionHasCredentials(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	if u.User != nil {
		if _, hasPassword := u.User.Password(); hasPassword {
			return true
		}
	}
	query := u.Query()
	for key, values := range query {
		if values == nil || values[0] == "" {
			continue
		}
		switch strings.ToLower(key) {
		case "password", "pwd", "token", "authtoken":
			return true
		}
	}
	return false
}

func privateConnectionHost(host string) bool {
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback() || ip.IsPrivate()
	}
	addresses, err := net.LookupIP(host)
	if err != nil || len(addresses) == 0 {
		return false
	}
	for _, address := range addresses {
		if !address.IsLoopback() && !address.IsPrivate() {
			return false
		}
	}
	return true
}
