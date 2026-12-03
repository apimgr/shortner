package httputil

import (
	"mime"
	"strconv"
	"strings"
)

// AcceptsExplicit reports whether the Accept header explicitly permits the
// requested media type with a valid, positive quality value.
func AcceptsExplicit(accept, mediaType string) bool {
	for _, part := range strings.Split(accept, ",") {
		parsedType, params, err := mime.ParseMediaType(strings.TrimSpace(part))
		if err != nil || !strings.EqualFold(parsedType, mediaType) {
			continue
		}
		if rawQuality, ok := params["q"]; ok {
			quality, err := strconv.ParseFloat(rawQuality, 64)
			if err != nil || quality <= 0 || quality > 1 {
				continue
			}
		}
		return true
	}
	return false
}
