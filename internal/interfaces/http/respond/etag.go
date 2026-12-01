package respond

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// OKWithETag mengirim 200 dengan ETag dari seluruh isi data, atau 304 tanpa isi bila If-None-Match cocok.
func OKWithETag(c *gin.Context, message string, data any) {
	raw, err := json.Marshal(data)
	if err != nil {
		Success(c, http.StatusOK, message, data)
		return
	}
	sum := sha256.Sum256(raw)
	etag := `"` + hex.EncodeToString(sum[:16]) + `"`
	c.Header("ETag", etag)
	c.Header("Cache-Control", "private, no-cache")
	for _, v := range strings.Split(c.GetHeader("If-None-Match"), ",") {
		if v = strings.TrimPrefix(strings.TrimSpace(v), "W/"); v == etag || v == "*" {
			c.Status(http.StatusNotModified)
			c.Writer.WriteHeaderNow()
			return
		}
	}
	Success(c, http.StatusOK, message, data)
}
