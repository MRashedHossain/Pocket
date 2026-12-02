package middleware

import (
	"compress/gzip"
	"net/http"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
)

var gzipPool = sync.Pool{New: func() any {
	w, _ := gzip.NewWriterLevel(nil, gzip.DefaultCompression)
	return w
}}

// compressible lists the content types worth gzipping. Images (other than
// SVG), fonts and anything already compressed are left alone.
func compressible(contentType string) bool {
	ct := strings.ToLower(strings.TrimSpace(strings.SplitN(contentType, ";", 2)[0]))
	switch {
	case ct == "":
		return false
	case strings.HasPrefix(ct, "text/"):
		return true
	case strings.HasSuffix(ct, "json"), strings.HasSuffix(ct, "+xml"), strings.HasSuffix(ct, "/xml"):
		return true
	case ct == "application/javascript", ct == "application/x-javascript", ct == "application/wasm":
		return true
	}
	return false
}

// bodyless reports statuses that must not carry a body, and so must not be
// labelled Content-Encoding: gzip. 206 is skipped too: gzipping one byte range
// of a file would not match its Content-Range.
func bodyless(status int) bool {
	return status < 200 || status == http.StatusNoContent || status == http.StatusNotModified ||
		status == http.StatusPartialContent
}

// gzipWriter decides whether to compress at the first body Write, when the
// status and Content-Type are final (gin sets the status before the content
// type, so WriteHeader is too early). A response with no body, like a 204 or
// 304, never decides and never gets a Content-Encoding header; neither does a
// PNG or a font.
type gzipWriter struct {
	gin.ResponseWriter
	gz      *gzip.Writer
	decided bool
}

func (w *gzipWriter) decide(status int) {
	if w.decided {
		return
	}
	w.decided = true
	h := w.Header()
	if bodyless(status) || h.Get("Content-Encoding") != "" || !compressible(h.Get("Content-Type")) {
		return
	}
	h.Set("Content-Encoding", "gzip")
	h.Del("Content-Length")
	w.gz = gzipPool.Get().(*gzip.Writer)
	w.gz.Reset(w.ResponseWriter)
}

func (w *gzipWriter) Write(data []byte) (int, error) {
	if !w.decided {
		if w.Header().Get("Content-Type") == "" {
			w.Header().Set("Content-Type", http.DetectContentType(data))
		}
		w.decide(w.ResponseWriter.Status())
	}
	if w.gz == nil {
		return w.ResponseWriter.Write(data)
	}
	return w.gz.Write(data)
}

func (w *gzipWriter) WriteString(s string) (int, error) { return w.Write([]byte(s)) }

func (w *gzipWriter) Flush() {
	if w.gz != nil {
		_ = w.gz.Flush()
	}
	w.ResponseWriter.Flush()
}

func (w *gzipWriter) close() {
	if w.gz == nil {
		return
	}
	_ = w.gz.Close()
	w.gz.Reset(nil)
	gzipPool.Put(w.gz)
	w.gz = nil
}

// Gzip compresses responses for clients that accept it. Mounted ahead of both
// the API and the static file server, so JSON, the HTML shell and the JS/CSS
// bundles ship compressed; images, fonts, 204s and 304s go out as they are.
func Gzip() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !strings.Contains(c.Request.Header.Get("Accept-Encoding"), "gzip") ||
			c.Request.Method == http.MethodHead {
			c.Next()
			return
		}
		// Caches must key on Accept-Encoding whether or not this one is compressed.
		c.Writer.Header().Add("Vary", "Accept-Encoding")
		w := &gzipWriter{ResponseWriter: c.Writer}
		c.Writer = w
		defer w.close()
		c.Next()
	}
}
