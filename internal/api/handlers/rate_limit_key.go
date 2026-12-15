package handlers

import (
	"net/http"
	"strings"

	"go.zerohttp.dev/zerohttp/v2/middleware/ratelimit"
)

// RateLimitKey returns the key used for rate limiting. With trustProxy, the
// first X-Forwarded-For address is used so clients behind a reverse proxy get
// distinct buckets. Only enable that when the proxy overwrites the header;
// otherwise clients can spoof it to evade the limit.
func RateLimitKey(trustProxy bool) ratelimit.KeyExtractor {
	fallback := ratelimit.IPKeyExtractor()
	if !trustProxy {
		return fallback
	}

	return func(r *http.Request) string {
		if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
			first := forwarded
			if i := strings.IndexByte(first, ','); i >= 0 {
				first = first[:i]
			}
			if ip := strings.TrimSpace(first); ip != "" {
				return ip
			}
		}
		return fallback(r)
	}
}
