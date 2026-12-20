package controller

import (
	"acm/internal/middleware"
	"acm/internal/model"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"github.com/gin-gonic/gin"
)

func (h *Controller) MailTemplates(c *gin.Context) {
	settings, err := h.App.MailTemplates()
	reply(c, settings, err)
}

func (h *Controller) SaveMailTemplates(c *gin.Context) {
	var form struct {
		Version                 *int64 `json:"version"`
		Claim, Promotion, Award *string
	}
	if !decode(c, &form) || form.Version == nil || form.Claim == nil || form.Promotion == nil || form.Award == nil {
		middleware.Fail(c, model.Invalid("请提交完整的模板配置"))
		return
	}
	settings, err := h.App.SaveMailTemplates(middleware.Session(c), model.MailTemplates{
		Version: *form.Version, Claim: *form.Claim, Promotion: *form.Promotion, Award: *form.Award,
	})
	reply(c, settings, err)
}

func mailKind(c *gin.Context) string {
	values, ok := c.GetQueryArray("kind")
	if !ok {
		return model.MailClaim
	}
	if len(values) == 1 {
		switch values[0] {
		case model.MailClaim, model.MailPromotion, model.MailAward:
			return values[0]
		}
	}
	middleware.Fail(c, model.Invalid("请指定有效的通知类型"))
	return ""
}

func (h *Controller) Mail(c *gin.Context) {
	eid := eventID(c)
	if eid == 0 {
		return
	}
	h.mailReport(c, eid, mailKind(c), "")
}

func (h *Controller) mailReport(c *gin.Context, eid int64, kind, cursor string) {
	if kind == "" {
		return
	}
	result, err := h.App.MailStatuses(eid, kind)
	if err != nil {
		middleware.Fail(c, err)
		return
	}
	// Hash only the ordered public snapshot. A receipt or eligibility can
	// change without advancing the queue version or a job's timestamp.
	digest := sha256.New()
	if err := json.NewEncoder(digest).Encode(result); err != nil {
		middleware.Fail(c, err)
		return
	}
	result.Cursor = hex.EncodeToString(digest.Sum(nil))
	if cursor == result.Cursor {
		c.Status(204)
		return
	}
	c.JSON(200, result)
}

func (h *Controller) MailProgress(c *gin.Context) {
	eid := eventID(c)
	if eid == 0 {
		return
	}
	kind := mailKind(c)
	if kind == "" {
		return
	}
	if cursor, ok := c.GetQuery("cursor"); ok {
		h.mailReport(c, eid, kind, cursor)
		return
	}
	result, err := h.App.MailProgress(eid)
	reply(c, result, err)
}

func (h *Controller) MailInterval(c *gin.Context) {
	eid := eventID(c)
	if eid == 0 {
		return
	}
	var form struct {
		Seconds int `json:"seconds"`
	}
	if !decode(c, &form) {
		middleware.Fail(c, model.Invalid("邮件发送间隔须为整数秒"))
		return
	}
	err := h.App.SetMailInterval(middleware.Session(c), eid, form.Seconds)
	reply(c, gin.H{"mailIntervalSeconds": form.Seconds}, err)
}

func (h *Controller) QueueMail(c *gin.Context) {
	eid := eventID(c)
	if eid == 0 {
		return
	}
	action := c.Param("action")
	switch action {
	case "pause", "resume", "cancel":
		var request struct {
			QueueID int64 `json:"queueId"`
		}
		if !decode(c, &request) || request.QueueID <= 0 {
			middleware.Fail(c, model.Invalid("请指定当前邮件队列"))
			return
		}
		if err := h.App.ControlMail(middleware.Session(c), eid, request.QueueID, action); err != nil {
			middleware.Fail(c, err)
			return
		}
		c.Status(204)
		return
	}
	kind := mailKind(c)
	if kind == "" {
		return
	}
	var form model.MailRequest
	if !decode(c, &form) || (action != "resend" && form.ConfirmResend != nil) || (action != "send" && form.QueueID != 0) {
		middleware.Fail(c, model.Invalid("请指定要操作的选手"))
		return
	}
	if action == "resend" && (form.ConfirmResend == nil || !*form.ConfirmResend) {
		middleware.Fail(c, model.Invalid("请先确认补发邮件"))
		return
	}
	if action == "add" || action == "edit" || action == "remove" {
		if err := h.App.ChangeMailList(middleware.Session(c), eid, kind, action, form); err != nil {
			middleware.Fail(c, err)
			return
		}
		c.JSON(200, gin.H{"count": len(form.IDs)})
		return
	}
	if err := h.App.QueueMail(middleware.Session(c), eid, kind, action, form); err != nil {
		middleware.Fail(c, err)
		return
	}
	c.JSON(202, gin.H{"count": len(form.IDs)})
}
