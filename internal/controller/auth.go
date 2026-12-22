package controller

import (
	"acm/internal/config"
	"acm/internal/middleware"
	"acm/internal/model"
	"acm/internal/service"
	"encoding/json"
	"github.com/gin-gonic/gin"
	"io"
	"net/http"
	"time"
)

type Controller struct {
	Config *config.Config
	App    *service.Service
	Limits *middleware.Limiter
}

func decode(c *gin.Context, into any) bool {
	d := json.NewDecoder(c.Request.Body)
	d.DisallowUnknownFields()
	return d.Decode(into) == nil && d.Decode(new(any)) == io.EOF
}
func reply(c *gin.Context, data any, err error) {
	if err != nil {
		middleware.Fail(c, err)
		return
	}
	if data == nil {
		c.Status(http.StatusNoContent)
		return
	}
	c.JSON(200, data)
}
func (h *Controller) cookie(c *gin.Context, value string, age int) {
	http.SetCookie(c.Writer, &http.Cookie{Name: middleware.CookieName(h.Config, "session"), Value: value, MaxAge: age, Path: "/", HttpOnly: true, Secure: h.Config.Origin.Scheme == "https", SameSite: http.SameSiteStrictMode})
}
func (h *Controller) Login(c *gin.Context) {
	var form model.LoginPair
	if !decode(c, &form) {
		middleware.Fail(c, model.FailedLogin)
		return
	}
	session, err := h.App.Login(form.Username, form.Password)
	if err == nil {
		h.cookie(c, session, int(model.SessionLifetime/time.Second))
	}
	reply(c, nil, err)
}
func (h *Controller) Session(c *gin.Context) {
	session := middleware.Session(c)
	c.JSON(200, gin.H{"csrf": session.CSRF, "remainingMs": time.Until(session.ExpiresAt).Milliseconds()})
}
func (h *Controller) Logout(c *gin.Context) {
	err := h.App.Logout(middleware.Session(c))
	if err == nil {
		h.cookie(c, "", -1)
	}
	reply(c, nil, err)
}
