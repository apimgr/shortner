package i18n

import (
	"net/http"
	"os"
	"strings"
	"time"
)

const defaultDisplayTimezone = "America/New_York"

// FormatTime formats a timestamp using the request locale and deployment
// timezone. Tor requests use UTC so server-local time cannot reveal operator
// location.
func FormatTime(r *http.Request, value time.Time, lang string) string {
	return formatLocalizedTime(TimeInRequestZone(r, value), lang)
}

// TimeInRequestZone converts a timestamp to the request's display timezone.
func TimeInRequestZone(r *http.Request, value time.Time) time.Time {
	if isTorRequest(r) {
		return value.UTC()
	}
	zone := strings.TrimSpace(os.Getenv("TZ"))
	if zone == "" {
		zone = defaultDisplayTimezone
	}
	return value.In(loadDisplayLocation(zone))
}

// FormatTimeInZone formats a timestamp in an explicit IANA timezone and the
// locale's date-time layout. Invalid zones fall back to the documented
// deployment default, then UTC.
func FormatTimeInZone(value time.Time, lang, zone string) string {
	loc := loadDisplayLocation(zone)
	return formatLocalizedTime(value.In(loc), lang)
}

func formatLocalizedTime(local time.Time, lang string) string {
	lang = Resolve(lang)
	timeLayout := Translate(lang, "format.time")
	dateTimeLayout := Translate(lang, "format.datetime")
	if timeLayout == "format.time" || dateTimeLayout == "format.datetime" {
		return local.Format("01/02/2006 3:04 PM")
	}
	formatted := local.Format(dateTimeLayout)
	if am := Translate(lang, "format.am"); am != "format.am" {
		formatted = strings.ReplaceAll(formatted, "AM", am)
	}
	if pm := Translate(lang, "format.pm"); pm != "format.pm" {
		formatted = strings.ReplaceAll(formatted, "PM", pm)
	}
	if digits := Translate(lang, "format.digits"); digits != "format.digits" && len([]rune(digits)) == 10 {
		formatted = local.Format(dateTimeLayout)
		formatted = localizeDigits(formatted, []rune(digits))
		if am := Translate(lang, "format.am"); am != "format.am" {
			formatted = strings.ReplaceAll(formatted, "AM", am)
		}
		if pm := Translate(lang, "format.pm"); pm != "format.pm" {
			formatted = strings.ReplaceAll(formatted, "PM", pm)
		}
	}
	return formatted
}

func loadDisplayLocation(zone string) *time.Location {
	loc, err := time.LoadLocation(zone)
	if err == nil {
		return loc
	}
	loc, err = time.LoadLocation(defaultDisplayTimezone)
	if err == nil {
		return loc
	}
	return time.UTC
}

// FormatDateInZone formats a date-only value with the locale's date layout.
// It preserves the supplied calendar date and does not apply timezone shifts.
func FormatDateInZone(value time.Time, lang string) string {
	lang = Resolve(lang)
	layout := Translate(lang, "format.date")
	if layout == "format.date" {
		layout = "01/02/2006"
	}
	formatted := value.Format(layout)
	if digits := Translate(lang, "format.digits"); digits != "format.digits" && len([]rune(digits)) == 10 {
		formatted = localizeDigits(formatted, []rune(digits))
	}
	return formatted
}

func localizeDigits(value string, digits []rune) string {
	var b strings.Builder
	for _, char := range value {
		if char >= '0' && char <= '9' {
			b.WriteRune(digits[char-'0'])
		} else {
			b.WriteRune(char)
		}
	}
	return b.String()
}

func isTorRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	host := strings.ToLower(strings.TrimSpace(r.Host))
	if colon := strings.LastIndexByte(host, ':'); colon >= 0 {
		host = host[:colon]
	}
	return strings.HasSuffix(host, ".onion")
}
