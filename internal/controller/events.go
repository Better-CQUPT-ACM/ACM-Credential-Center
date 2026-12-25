package controller

import (
	"acm/internal/middleware"
	"acm/internal/model"
	"acm/internal/service"
	"github.com/gin-gonic/gin"
	"net/url"
	"strconv"
	"strings"
)

func (h *Controller) Events(c *gin.Context) {
	items, err := h.App.Events()
	reply(c, items, err)
}
func (h *Controller) Create(c *gin.Context) {
	var v model.Event
	if !decode(c, &v) {
		middleware.Fail(c, model.Invalid("请求格式有误"))
		return
	}
	err := h.App.Create(middleware.Session(c), &v)
	reply(c, v, err)
}
func eventID(c *gin.Context) int64 {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		middleware.Fail(c, model.Invalid("赛事编号无效"))
		return 0
	}
	return id
}
func (h *Controller) EditEvent(c *gin.Context) {
	id := eventID(c)
	if id == 0 {
		return
	}
	var changes model.EventChanges
	if !decode(c, &changes) {
		middleware.Fail(c, model.Invalid("请求格式有误"))
		return
	}
	saved, err := h.App.EditEvent(middleware.Session(c), id, changes)
	reply(c, saved, err)
}
func (h *Controller) SetEventGroup(c *gin.Context) {
	id := eventID(c)
	if id == 0 {
		return
	}
	var form struct {
		EventGroup *string `json:"eventGroup"`
	}
	if !decode(c, &form) || form.EventGroup == nil {
		middleware.Fail(c, model.Invalid("请提供赛事群，清空时请传空字符串"))
		return
	}
	saved, err := h.App.EditEvent(middleware.Session(c), id, model.EventChanges{EventGroup: form.EventGroup})
	reply(c, gin.H{"eventGroup": saved.EventGroup}, err)
}
func (h *Controller) Participants(c *gin.Context) {
	id := eventID(c)
	if id == 0 {
		return
	}
	items, err := h.App.Participants(id)
	reply(c, items, err)
}
func auditBound(values []string) (*int64, bool) {
	if len(values) == 0 {
		return nil, true
	}
	value, err := strconv.ParseInt(values[0], 10, 64)
	return &value, len(values) == 1 && err == nil
}

func (h *Controller) Audit(c *gin.Context) {
	query, err := url.ParseQuery(c.Request.URL.RawQuery)
	from, validFrom := auditBound(query["from"])
	to, validTo := auditBound(query["to"])
	if err != nil || !validFrom || !validTo {
		middleware.Fail(c, model.Invalid("日志时间参数无效"))
		return
	}
	items, err := h.App.Audits(from, to)
	reply(c, items, err)
}
func (h *Controller) DeleteAudits(c *gin.Context) {
	var selection struct{ IDs []int64 }
	if !decode(c, &selection) {
		middleware.Fail(c, model.Invalid("请指定要删除的日志"))
		return
	}
	reply(c, nil, h.App.DeleteAudits(middleware.Session(c), selection.IDs))
}
func (h *Controller) Claim(c *gin.Context) {
	var form struct {
		StudentID string `json:"studentId"`
		Code      string `json:"code"`
	}
	if !decode(c, &form) {
		middleware.Fail(c, model.ClaimRejected("请求格式错误"))
		return
	}
	form.StudentID = strings.TrimSpace(form.StudentID)
	code := strings.TrimSpace(form.Code)
	validStudent := service.ValidStudentID(form.StudentID)
	if validStudent {
		c.Set("student", form.StudentID)
	}
	validCode := service.LooksLikeCode(code)
	if validCode && !h.Limits.AllowCode(code) {
		middleware.Fail(c, model.Limited)
		return
	}
	if !validStudent {
		middleware.Fail(c, model.ClaimRejected("学号为空或格式无效"))
		return
	}
	if !validCode {
		middleware.Fail(c, model.ClaimRejected("兑换码为空或格式无效"))
		return
	}
	result, err := h.App.Claim(form.StudentID, code)
	reply(c, result, err)
}
func (h *Controller) AddParticipant(c *gin.Context) {
	id := eventID(c)
	if id == 0 {
		return
	}
	var form struct {
		model.Profile
		model.LoginPair
	}
	if !decode(c, &form) {
		middleware.Fail(c, model.Invalid("请求格式有误"))
		return
	}
	reply(c, nil, h.App.Add(middleware.Session(c), id, form.Profile, form.LoginPair))
}

func (h *Controller) CopyParticipants(c *gin.Context) {
	id := eventID(c)
	if id == 0 {
		return
	}
	var req service.CopyRequest
	if !decode(c, &req) {
		middleware.Fail(c, model.Invalid("请指定选手和目标赛事"))
		return
	}
	result, err := h.App.CopyParticipants(middleware.Session(c), id, req)
	reply(c, result, err)
}

func (h *Controller) GenerateCredentials(c *gin.Context) {
	id := eventID(c)
	if id == 0 {
		return
	}
	var req service.GenerateRequest
	if !decode(c, &req) {
		middleware.Fail(c, model.Invalid("请指定选手和有效的生成规则"))
		return
	}
	count, err := h.App.Generate(middleware.Session(c), id, req)
	reply(c, gin.H{"count": count}, err)
}

func (h *Controller) ExportCredentials(c *gin.Context) {
	id := eventID(c)
	if id == 0 {
		return
	}
	var req struct {
		IDs []int64 `json:"ids"`
		All bool    `json:"all"`
	}
	if !decode(c, &req) {
		middleware.Fail(c, model.Invalid("请指定导出范围"))
		return
	}
	data, err := h.App.ExportCredentials(middleware.Session(c), id, req.IDs, req.All)
	if err != nil {
		middleware.Fail(c, err)
		return
	}
	c.Header("Content-Disposition", `attachment; filename="credentials.xlsx"`)
	c.Data(200, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", data)
}
func (h *Controller) EditParticipant(c *gin.Context) {
	eid := eventID(c)
	if eid == 0 {
		return
	}
	var form struct {
		ID int64 `json:"id"`
		model.ProfileChanges
	}
	if !decode(c, &form) || form.ID <= 0 {
		middleware.Fail(c, model.Invalid("请指定选手和有效的报名信息"))
		return
	}
	reply(c, nil, h.App.EditParticipant(middleware.Session(c), eid, form.ID, form.ProfileChanges))
}
func (h *Controller) FillStudentID(c *gin.Context) {
	eid := eventID(c)
	if eid == 0 {
		return
	}
	var form struct {
		ID        int64  `json:"id"`
		StudentID string `json:"studentId"`
	}
	if !decode(c, &form) || form.ID <= 0 {
		middleware.Fail(c, model.Invalid("请指定选手和学号"))
		return
	}
	reply(c, nil, h.App.FillStudentID(middleware.Session(c), eid, form.ID, form.StudentID))
}
func (h *Controller) Batch(c *gin.Context) {
	id := eventID(c)
	if id == 0 {
		return
	}
	var sel struct{ IDs []int64 }
	if !decode(c, &sel) {
		middleware.Fail(c, model.Invalid("请明确选择操作对象"))
		return
	}
	data, err := h.App.Batch(middleware.Session(c), id, c.Param("op"), sel.IDs)
	if err != nil {
		middleware.Fail(c, err)
		return
	}
	if data == nil {
		c.Status(204)
		return
	}
	c.Header("Content-Disposition", `attachment; filename="codes.csv"`)
	c.Data(200, "text/csv; charset=utf-8", data)
}
func validImportFlag(values []string) bool {
	return len(values) == 1 && (values[0] == "true" || values[0] == "false")
}

func (h *Controller) Import(c *gin.Context) {
	id := eventID(c)
	if id == 0 {
		return
	}
	r := c.Request
	if r.ParseMultipartForm(5<<20) != nil {
		middleware.Fail(c, model.Invalid("文件不完整或上传超过 5 MiB"))
		return
	}
	defer r.MultipartForm.RemoveAll()
	if !validImportFlag(r.PostForm["preview"]) {
		middleware.Fail(c, model.Invalid("请指定预览或确认导入"))
		return
	}
	if values := r.PostForm["overwrite"]; values != nil && !validImportFlag(values) {
		middleware.Fail(c, model.Invalid("请明确是否覆盖已有选手资料"))
		return
	}
	if len(r.MultipartForm.File["file"]) != 1 {
		middleware.Fail(c, model.Invalid("请选择一个 CSV 或 XLSX 文件"))
		return
	}
	file, info, err := r.FormFile("file")
	if err != nil {
		middleware.Fail(c, model.Invalid("文件读取失败"))
		return
	}
	defer file.Close()
	options := service.ImportOptions{Preview: r.PostFormValue("preview") == "true", Overwrite: r.PostFormValue("overwrite") == "true"}
	result, err := h.App.Import(middleware.Session(c), id, file, info.Filename, info.Size, options)
	reply(c, result, err)
}
func (h *Controller) DeleteEvent(c *gin.Context) {
	id := eventID(c)
	if id == 0 {
		return
	}
	var form struct{ Name string }
	if !decode(c, &form) {
		middleware.Fail(c, model.Invalid("请填写完整赛事名称"))
		return
	}
	reply(c, nil, h.App.DeleteEvent(middleware.Session(c), id, form.Name))
}
