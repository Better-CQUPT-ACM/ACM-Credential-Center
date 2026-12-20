package middleware

import (
	"acm/internal/config"
	"acm/internal/model"
	"acm/internal/service"
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

func Fail(c *gin.Context, err error) {
	code, message := 500, "服务暂不可用，请稍后重试"
	var invalid model.Invalid
	var rejected model.ClaimRejected
	var reason string
	switch {
	case errors.As(err, &rejected):
		code, message, reason = 400, rejected.Error(), string(rejected)
	case errors.As(err, &invalid):
		code, message = 400, invalid.Error()
	case err == model.Unauthorized || err == model.FailedLogin:
		code, message = 401, err.Error()
	case err == model.Forbidden:
		code, message = 403, err.Error()
	case err == model.Limited || err == model.LoginLocked:
		code, message = 429, err.Error()
	case err == model.CorruptCredentials:
		reason = err.Error()
	default:
		reason = fmt.Sprintf("内部错误（%T）", err)
	}
	if reason == "" {
		reason = message
	}
	c.Set("failure", reason)
	c.AbortWithStatusJSON(code, gin.H{"error": message})
}

func Security(cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if recover() != nil {
				c.Set("failure", "服务处理异常")
				c.Abort()
				if !c.Writer.Written() {
					c.AbortWithStatusJSON(500, gin.H{"error": "服务暂不可用，请稍后重试"})
				}
			}
		}()
		r, w := c.Request, c.Writer
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; object-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		if r.Host != cfg.Origin.Host || strings.Contains(r.URL.EscapedPath(), "%") {
			Fail(c, model.Forbidden)
			return
		}
		ip, _, err := net.SplitHostPort(r.RemoteAddr)
		source, errIP := netip.ParseAddr(ip)
		if err != nil || errIP != nil {
			Fail(c, model.Forbidden)
			return
		}
		if cfg.Origin.Scheme == "https" {
			if !cfg.Proxy.IsValid() || source.Unmap() != cfg.Proxy {
				Fail(c, model.Forbidden)
				return
			}
			// Only the configured reverse proxy can supply this value. Caddy
			// appends its immediate peer to the right of any trusted chain.
			forwarded := r.Header.Get("X-Forwarded-For")
			source, err = netip.ParseAddr(strings.TrimSpace(forwarded[strings.LastIndexByte(forwarded, ',')+1:]))
			if err != nil || len(r.Header.Values("X-Forwarded-For")) != 1 || source.Zone() != "" {
				Fail(c, model.Forbidden)
				return
			}
			h.Set("Strict-Transport-Security", "max-age=31536000")
		} else if !cfg.LocalDocker && !source.IsLoopback() {
			Fail(c, model.Forbidden)
			return
		}
		c.Set("source", source.Unmap().String())
		if r.Method == "POST" {
			if r.Header.Get("Origin") != cfg.Origin.String() || len(r.Header.Values("Origin")) != 1 {
				Fail(c, model.Forbidden)
				return
			}
			media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			upload := strings.HasSuffix(r.URL.Path, "/import")
			if err != nil || (!upload && media != "application/json") || (upload && media != "multipart/form-data") {
				Fail(c, model.Invalid("请求类型有误"))
				return
			}
			size := int64(128 << 10)
			if r.URL.Path == "/api/claim" {
				size = 1024
			}
			if upload {
				size = 5 << 20
			}
			r.Body = http.MaxBytesReader(w, r.Body, size)
		}

		c.Next()
	}
}

func CookieName(cfg *config.Config, name string) string {
	if cfg.Origin.Scheme == "https" {
		return "__Host-" + name
	}
	return name
}
func Protect(cfg *config.Config, s *service.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		cookie, _ := c.Cookie(CookieName(cfg, "session"))
		write := c.Request.Method == "POST"
		session, err := s.Authorize(cookie, c.GetHeader("X-CSRF-Token"), service.SessionPolicy{
			Write:        write,
			RequireFresh: write && c.FullPath() != "/api/admin/logout",
			Background:   c.FullPath() == "/api/admin/events/:id/mail/progress",
		})
		if err != nil {
			Fail(c, err)
			return
		}
		c.Set("auth", session)
		c.Next()
	}
}
func Session(c *gin.Context) model.Session { return c.MustGet("auth").(model.Session) }
