package ses

import (
	"acm/internal/config"
	"acm/internal/model"
	"context"
	"encoding/json"
	"errors"
	"html"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common"
	tcerr "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common/errors"
	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common/profile"
	tc "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/ses/v20201002"
)

const endpoint = "ses.tencentcloudapi.com"

var beijing = time.FixedZone("UTC+8", 8*60*60)

type Client struct {
	api           *tc.Client
	from, replyTo string
	templates     map[string]template
}

type template struct {
	defaultID uint64
	subject   string
	detailKey string
}

type transport struct{}

func (transport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Response != nil || req.URL.Scheme != "https" || req.URL.Host != endpoint {
		return nil, errors.New("unexpected SES endpoint")
	}
	return http.DefaultTransport.RoundTrip(req)
}

func New(cfg *config.SES) (*Client, error) {
	p := profile.NewClientProfile()
	p.HttpProfile.Endpoint = endpoint
	p.HttpProfile.ReqTimeout = 8
	p.DisableRegionBreaker = true
	p.NetworkFailureMaxRetries = 0
	p.RateLimitExceededMaxRetries = 0
	p.UnsafeRetryOnConnectionFailure = false
	api, err := tc.NewClient(common.NewCredential(cfg.SecretID, cfg.SecretKey), cfg.Region, p)
	if err != nil {
		return nil, errors.New("邮件服务配置无效")
	}
	api.WithHttpTransport(transport{})
	return &Client{api: api, from: cfg.From, replyTo: cfg.ReplyTo, templates: map[string]template{
		model.MailClaim:     {cfg.TemplateID, cfg.Subject, ""},
		model.MailPromotion: {cfg.PromotionTemplateID, cfg.PromotionSubject, "next_event_name"},
		model.MailAward:     {cfg.AwardTemplateID, cfg.AwardSubject, "award"},
	}}, nil
}

func (c *Client) DefaultTemplateID(kind string) uint64 {
	return c.templates[kind].defaultID
}

// These variables occur in HTML text nodes, never in markup or URL attributes.
func text(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) {
			return ' '
		}
		return r
	}, s)
	return strings.NewReplacer("{", "&#123;", "}", "&#125;").Replace(html.EscapeString(s))
}

// Give narrow mail clients optional breaks between phrases. Add them only
// to escaped display text, never to stored names, codes or addresses.
var titleBreaks = strings.NewReplacer(
	"大学生", "\u200b大学生", "大学", "大学\u200b", "学院", "学院\u200b",
	"届", "届\u200b", "程序设计", "\u200b程序设计", "本科生", "\u200b本科生",
	"竞赛", "竞赛\u200b", "大赛", "大赛\u200b", "赛区", "赛区\u200b",
	"专业组", "专业组\u200b", "年级组", "年级组\u200b", "最佳", "\u200b最佳",
	"（", "\u200b（", "）", "）\u200b", "“", "\u200b“", "杯”", "杯”\u200b",
	"暨 ", "\u200b暨\u00a0", "暨", "\u200b暨",
)

func resultTitle(s string) string {
	value := text(s)
	if utf8.RuneCountInString(s) <= 13 {
		return value
	}
	value = strings.Trim(titleBreaks.Replace(value), "\u200b")
	return strings.ReplaceAll(value, "\u200b\u200b", "\u200b")
}

func (c *Client) Send(ctx context.Context, m model.Notification) (string, string) {
	tpl, ok := c.templates[m.Kind]
	if !ok || m.TemplateID == 0 {
		return model.MailFailed, ""
	}
	data := map[string]string{"name": text(m.Name)}
	if tpl.detailKey == "" {
		if strings.TrimSpace(m.Code) == "" {
			return model.MailFailed, ""
		}
		data["event_name"] = text(m.Event)
		data["code"] = m.Code
		data["start_time"] = m.Starts.In(beijing).Format(time.DateTime)
		data["end_time"] = m.Ends.In(beijing).Format(time.DateTime)
	} else {
		detail := resultTitle(m.Detail)
		if strings.TrimSpace(detail) == "" {
			return model.MailFailed, ""
		}
		data["event_name"] = resultTitle(m.Event)
		data[tpl.detailKey] = detail
	}
	values, _ := json.Marshal(data)
	req := tc.NewSendEmailRequest()
	req.FromEmailAddress = &c.from
	req.Subject = &tpl.subject
	req.Destination = []*string{&m.To}
	if c.replyTo != "" {
		req.ReplyToAddresses = &c.replyTo
	}
	req.TriggerType = common.Uint64Ptr(1)
	req.Template = &tc.Template{TemplateID: &m.TemplateID, TemplateData: common.StringPtr(string(values))}
	response, err := c.api.SendEmailWithContext(ctx, req)
	if err != nil {
		var sdk *tcerr.TencentCloudSDKError
		if errors.As(err, &sdk) && sdk.RequestId != "" {
			category, _, _ := strings.Cut(sdk.Code, ".")
			switch category {
			case "AuthFailure", "UnauthorizedOperation", "InvalidParameter", "InvalidParameterValue", "MissingParameter", "RequestLimitExceeded", "LimitExceeded":
				return model.MailFailed, ""
			}
			switch sdk.Code {
			case tc.FAILEDOPERATION_EMAILADDRINBLACKLIST, tc.FAILEDOPERATION_EXCEEDSENDLIMIT,
				tc.FAILEDOPERATION_FREQUENCYLIMIT, tc.FAILEDOPERATION_HIGHREJECTIONRATE,
				tc.FAILEDOPERATION_INCORRECTEMAIL, tc.FAILEDOPERATION_INCORRECTSENDER,
				tc.FAILEDOPERATION_INSUFFICIENTBALANCE, tc.FAILEDOPERATION_INSUFFICIENTQUOTA,
				tc.FAILEDOPERATION_INVALIDTEMPLATEID, tc.FAILEDOPERATION_NOTAUTHENTICATEDSENDER,
				tc.FAILEDOPERATION_RECEIVERHASUNSUBSCRIBED, tc.FAILEDOPERATION_REJECTEDBYRECIPIENTS,
				tc.FAILEDOPERATION_WITHOUTPERMISSION, tc.FAILEDOPERATION_WRONGCONTENTJSON:
				return model.MailFailed, ""
			}
		}
		return model.MailUnknown, ""
	}
	if response == nil || response.Response == nil || response.Response.MessageId == nil {
		return model.MailUnknown, ""
	}
	id := *response.Response.MessageId
	if id == "" || len(id) > 256 || strings.ContainsAny(id, "\r\n@") || (m.Code != "" && strings.Contains(id, m.Code)) {
		return model.MailUnknown, ""
	}
	return model.MailAccepted, id
}

func (c *Client) Check(ctx context.Context, id, to string, sent time.Time) string {
	// The SES query API accepts a single date. A send that straddled midnight
	// can be indexed under the next Beijing day.
	date := sent.In(beijing).Format(time.DateOnly)
	dates := []string{date}
	if end := sent.Add(8 * time.Second).In(beijing).Format(time.DateOnly); end != date {
		dates = append(dates, end)
	}
	for _, day := range dates {
		req := tc.NewGetSendEmailStatusRequest()
		req.MessageId = &id
		req.RequestDate = &day
		req.Offset = common.Uint64Ptr(0)
		req.Limit = common.Uint64Ptr(10)
		result, err := c.api.GetSendEmailStatusWithContext(ctx, req)
		if err != nil || result == nil || result.Response == nil {
			continue
		}
		for _, entry := range result.Response.EmailStatusList {
			if entry == nil || entry.MessageId == nil || *entry.MessageId != id || entry.ToEmailAddress == nil || !strings.EqualFold(*entry.ToEmailAddress, to) || entry.SendStatus == nil {
				continue
			}
			switch *entry.SendStatus {
			case 1006, 1007, 1008, 1010, 1011, 1013, 3007, 3008, 3009, 3010, 3014, 3020, 3024, 3030, 3033:
				return model.MailFailed
			case 0:
				if entry.DeliverStatus != nil {
					switch *entry.DeliverStatus {
					case 1:
						return model.MailDelivered
					case 2, 3:
						return model.MailFailed
					}
				}
			}
		}
	}
	// Empty, delayed, still queued, or a failed status lookup: never claim delivery.
	return model.MailAccepted
}
