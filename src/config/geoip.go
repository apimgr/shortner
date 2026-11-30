package config

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var countryCodePattern = regexp.MustCompile(`^[A-Z]{2}$`)
var contentIDPattern = regexp.MustCompile(`^link:[1-9][0-9]*$`)

// ValidateGeoIP removes invalid GeoIP policy entries and restores safe policy
// defaults without disabling GeoIP or changing valid operator selections.
func ValidateGeoIP(cfg *Config) []string {
	geo := &cfg.Server.GeoIP
	warnings := []string{}
	if !validBehavior(geo.UnknownBehavior) {
		warnings = append(warnings, "invalid server.geoip.unknown_behavior, using allow")
		geo.UnknownBehavior = "allow"
	}
	if !validBehavior(geo.TorBehavior) {
		warnings = append(warnings, "invalid server.geoip.tor_behavior, using allow")
		geo.TorBehavior = "allow"
	}
	geo.DenyCountries, warnings = filterCountries("server.geoip.deny_countries", geo.DenyCountries, warnings)
	geo.AllowCountries, warnings = filterCountries("server.geoip.allow_countries", geo.AllowCountries, warnings)
	for name, codes := range geo.Presets {
		filtered, next := filterCountries("server.geoip.presets."+name, codes, warnings)
		warnings = next
		geo.Presets[name] = filtered
	}
	canonical := make(map[string][]string, len(geo.ContentRestrictions))
	selectors := make([]string, 0, len(geo.ContentRestrictions))
	for selector := range geo.ContentRestrictions {
		selectors = append(selectors, selector)
	}
	// Sort before normalization so case-folded duplicates are combined
	// deterministically instead of depending on Go map iteration order.
	sort.Strings(selectors)
	for _, selector := range selectors {
		ids := geo.ContentRestrictions[selector]
		upper := strings.ToUpper(selector)
		if upper != "UNKNOWN" && upper != "TOR" && !countryCodePattern.MatchString(upper) {
			warnings = append(warnings, fmt.Sprintf("invalid server.geoip.content_restrictions selector %q, removing it", selector))
			delete(geo.ContentRestrictions, selector)
			continue
		}
		filtered := make([]string, 0, len(ids))
		for _, id := range ids {
			value, err := strconv.ParseInt(strings.TrimPrefix(id, "link:"), 10, 64)
			if !contentIDPattern.MatchString(id) || err != nil || value < 1 {
				warnings = append(warnings, fmt.Sprintf("invalid server.geoip.content_restrictions.%s entry, removing it", upper))
				continue
			}
			filtered = append(filtered, id)
		}
		canonical[upper] = append(canonical[upper], filtered...)
	}
	geo.ContentRestrictions = canonical
	return warnings
}

func validBehavior(value string) bool {
	return value == "allow" || value == "deny"
}

func filterCountries(path string, values, warnings []string) ([]string, []string) {
	filtered := make([]string, 0, len(values))
	for _, value := range values {
		if !countryCodePattern.MatchString(value) {
			warnings = append(warnings, "invalid "+path+" country code, removing it")
			continue
		}
		filtered = append(filtered, value)
	}
	return filtered, warnings
}
