package router

import (
	"acm/frontend"
	"acm/internal/config"
	"acm/internal/controller"
	"acm/internal/middleware"
	"acm/internal/service"
	"github.com/gin-gonic/gin"
	"io/fs"
	"net/http"
	"strings"
)

func New(cfg *config.Config, s *service.Service) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	engine := gin.New()
	engine.RedirectTrailingSlash = false
	engine.RedirectFixedPath = false
	engine.RemoveExtraSlash = false
	if err := engine.SetTrustedProxies(nil); err != nil {
		panic(err)
	}
	engine.Use(middleware.RequestLog, middleware.Security(cfg))
	limits := new(middleware.Limiter)
	h := &controller.Controller{Config: cfg, App: s, Limits: limits}
	index := func(c *gin.Context) {
		http.ServeFileFS(c.Writer, c.Request, frontend.Files, "dist/index.html")
	}
	engine.GET("/", index)
	engine.GET("/admin", index)
	engine.Match([]string{http.MethodGet, http.MethodHead}, "/assets/*path", func(c *gin.Context) {
		name := "dist" + c.Request.URL.Path
		info, err := fs.Stat(frontend.Files, name)
		if err != nil || !info.Mode().IsRegular() || strings.Contains(name, "/.") {
			c.AbortWithStatus(http.StatusNotFound)
			return
		}
		http.ServeFileFS(c.Writer, c.Request, frontend.Files, name)
	})

	public := engine.Group("/api")
	public.POST("/claim", limits.Limit(s, "claim", 3000, 1000), h.Claim)
	public.POST("/admin/login", limits.Limit(s, "password", 24, 8), h.Login)
	admin := public.Group("/admin", middleware.Protect(cfg, s))
	admin.GET("/session", h.Session)
	admin.POST("/logout", h.Logout)
	admin.GET("/events", h.Events)
	admin.POST("/events", h.Create)
	admin.POST("/events/:id/edit", h.EditEvent)
	admin.POST("/events/:id/group", h.SetEventGroup)
	admin.GET("/events/:id/participants", h.Participants)
	admin.POST("/events/:id/participants", h.AddParticipant)
	admin.POST("/events/:id/participants/edit", h.EditParticipant)
	admin.POST("/events/:id/participants/copy", h.CopyParticipants)
	admin.POST("/events/:id/credentials/generate", h.GenerateCredentials)
	admin.POST("/events/:id/credentials/export", h.ExportCredentials)
	admin.POST("/events/:id/import", h.Import)
	admin.POST("/events/:id/student-id", h.FillStudentID)
	admin.POST("/events/:id/delete-event", h.DeleteEvent)
	admin.GET("/events/:id/mail", h.Mail)
	admin.GET("/mail/templates", h.MailTemplates)
	admin.POST("/mail/templates", h.SaveMailTemplates)
	admin.GET("/events/:id/mail/progress", h.MailProgress)
	mailLimit := limits.Limit(s, "mail", 60, 30)
	admin.POST("/events/:id/mail/interval", mailLimit, h.MailInterval)
	admin.POST("/events/:id/mail/:action", mailLimit, h.QueueMail)
	admin.POST("/events/:id/:op", h.Batch)
	admin.GET("/audit", h.Audit)
	admin.POST("/audit/delete", h.DeleteAudits)
	return engine
}
