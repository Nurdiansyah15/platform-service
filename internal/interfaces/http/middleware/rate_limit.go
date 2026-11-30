package middleware

import (
	"math"
	"net/netip"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"platform-service/internal/app/apperror"
	"platform-service/internal/app/port"
	"platform-service/internal/interfaces/http/httperror"
)

// IPRateLimit membatasi permintaan per IP klien. name memisahkan penghitung antar kelompok
// endpoint; limit <= 0 = tidak dibatasi. onLimited (boleh nil) mengganti format respons 429.
func IPRateLimit(limiter port.RateLimiter, name string, limit int, window time.Duration, onLimited func(*gin.Context)) gin.HandlerFunc {
	return func(c *gin.Context) {
		key := ipKey(c.ClientIP())
		if limiter == nil || limit <= 0 || key == "" {
			c.Next()
			return
		}
		allowed, retryAfter, err := limiter.Allow(c.Request.Context(), "ip:"+name+":"+key, limit, window)
		if err != nil {
			httperror.Handle(c, apperror.Internal(string(apperror.CodeInternal), err))
			return
		}
		if allowed {
			c.Next()
			return
		}
		if onLimited != nil {
			c.Header("Retry-After", strconv.Itoa(int(math.Ceil(retryAfter.Seconds()))))
			onLimited(c)
			c.Abort()
			return
		}
		httperror.Handle(c, apperror.TooManyRequests(retryAfter))
	}
}

// ipKey — IPv6 dikelompokkan per /64, karena satu klien biasanya menguasai satu /64 penuh.
func ipKey(raw string) string {
	addr, err := netip.ParseAddr(raw)
	if err != nil {
		return ""
	}
	addr = addr.Unmap()
	if addr.Is4() {
		return addr.String()
	}
	prefix, err := addr.WithZone("").Prefix(64)
	if err != nil {
		return ""
	}
	return prefix.String()
}
