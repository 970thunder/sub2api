package admin

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// The catalog only needs summary fields. A dedicated campaign keeps its own
// execution, authorization and accounting; never send it through the page editor.
const campaignCatalog = `SELECT json_build_object('server', now(), 'items',
 coalesce(json_agg(c ORDER BY opens DESC, id), '[]'::json)) FROM (
 SELECT id::text, 'page' AS kind, title, summary, theme, opens, closes, state, revision
 FROM hy_campaign_pages
 UNION ALL
 SELECT 'new-year-2027', 'special', '新岁启程 · 2027 元旦', '充值与消费送红包，年度礼包与专属充值券。', 'sunset',
 opens, closes, state, version FROM hy_campaigns WHERE id=2027
) c`

const pageFields = `id, title, summary, body, theme, target, opens, closes`

func (f *financeConsole) registerCampaignPages(root *gin.RouterGroup, admin bool) {
	if admin {
		root.GET("/campaigns", func(c *gin.Context) { f.campaignJSON(c, campaignCatalog) })
		root.POST("/campaigns/pages/:id", f.writeCampaignPage)
	}
	root.GET("/campaigns/pages/:id", func(c *gin.Context) {
		id, err := uuid.Parse(c.Param("id"))
		if err != nil {
			response.Error(c, 404, "活动不存在或未开放")
			return
		}
		query := "SELECT row_to_json(p) FROM (SELECT " + pageFields + ` FROM hy_campaign_pages
   WHERE id=$1 AND state='published' AND opens<=now() AND now()<closes) p`
		if admin {
			query = "SELECT row_to_json(p) FROM (SELECT " + pageFields + `, state, revision, now() AS server,
     (SELECT json_agg(a ORDER BY revision DESC) FROM
       (SELECT action,actor,reason,revision,created_at FROM hy_campaign_page_audit WHERE page_id=$1 ORDER BY revision DESC LIMIT 50) a) AS audit
     FROM hy_campaign_pages WHERE id=$1) p`
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
		defer cancel()
		var raw json.RawMessage
		err = f.db.QueryRowContext(ctx, query, id).Scan(&raw)
		if errors.Is(err, sql.ErrNoRows) {
			response.Error(c, 404, "活动不存在或未开放")
			return
		}
		if err != nil {
			response.Error(c, 503, "活动数据暂不可用")
			return
		}
		response.Success(c, raw)
	})
}

type pageInput struct {
	Action, Reason                      string
	Revision                            int
	Title, Summary, Body, Theme, Target string
	Opens, Closes                       time.Time
}

func (in *pageInput) valid() bool {
	in.Title = strings.TrimSpace(in.Title)
	in.Summary = strings.TrimSpace(in.Summary)
	in.Body = strings.TrimSpace(in.Body)
	if in.Title == "" || in.Summary == "" || in.Body == "" || utf8.RuneCountInString(in.Title) > 64 ||
		utf8.RuneCountInString(in.Summary) > 160 || utf8.RuneCountInString(in.Body) > 3000 ||
		in.Opens.Year() < 2000 || in.Closes.Year() > 9999 || !in.Closes.After(in.Opens) {
		return false
	}
	switch in.Theme {
	case "ocean", "sunset", "iris":
	default:
		return false
	}
	switch in.Target {
	case "", "/keys", "/usage", "/redeem", "/purchase", "/coupons":
		return true
	}
	return false
}

func (f *financeConsole) writeCampaignPage(c *gin.Context) {
	var in pageInput
	id, err := uuid.Parse(c.Param("id"))
	if err != nil || id == uuid.Nil || c.ShouldBindJSON(&in) != nil || in.Revision < 0 {
		response.BadRequest(c, "无效的活动请求")
		return
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if utf8.RuneCountInString(in.Reason) > 240 || in.Reason == "" {
		response.BadRequest(c, "请填写操作原因（最多 240 字）")
		return
	}
	// A create retry uses the same UUID. Every subsequent write compares the
	// revision observed by the operator, including pause and resume.
	var q string
	args := []any{id, in.Revision}
	switch in.Action {
	case "create", "save":
		if !in.valid() || (in.Action == "create") != (in.Revision == 0) {
			response.BadRequest(c, "请检查活动文案、时间、主题及入口")
			return
		}
		args = append(args, in.Title, in.Summary, in.Body, in.Theme, in.Target, in.Opens, in.Closes)
		if in.Action == "create" {
			q = `INSERT INTO hy_campaign_pages(id,revision,title,summary,body,theme,target,opens,closes)
      VALUES($1,$2::integer+1,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT DO NOTHING`
		} else {
			q = `UPDATE hy_campaign_pages SET title=$3,summary=$4,body=$5,theme=$6,target=$7,opens=$8,closes=$9,
      revision=revision+1,updated_at=now() WHERE id=$1 AND revision=$2 AND state='draft'`
		}
	default:
		conditions := map[string]struct{ state, guard string }{
			"publish": {"published", "state='draft' AND closes>now()"},
			"pause":   {"paused", "state='published' AND closes>now()"},
			"resume":  {"published", "state='paused' AND closes>now()"},
			"archive": {"archived", "state='draft' OR state='paused' OR (state='published' AND closes<=now())"},
			"restore": {"draft", "state='archived'"},
		}
		next, ok := conditions[in.Action]
		if !ok {
			response.BadRequest(c, "不支持的活动操作")
			return
		}
		args = append(args, next.state)
		q = "UPDATE hy_campaign_pages SET state=$3, revision=revision+1,updated_at=now() WHERE id=$1 AND revision=$2 AND (" + next.guard + ")"
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	tx, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		response.Error(c, http.StatusServiceUnavailable, "暂时无法保存活动")
		return
	}
	defer tx.Rollback()
	var revision int
	err = tx.QueryRowContext(ctx, q+" RETURNING revision", args...).Scan(&revision)
	if errors.Is(err, sql.ErrNoRows) {
		response.Error(c, 409, "活动已变更或不允许此操作，请刷新后检查状态")
		return
	}
	if err == nil {
		_, err = tx.ExecContext(ctx, `INSERT INTO hy_campaign_page_audit(page_id,revision,actor,action,reason) VALUES($1,$2,$3,$4,$5)`, id, revision, c.GetInt64("ny_uid"), in.Action, in.Reason)
	}
	if err != nil || tx.Commit() != nil {
		response.Error(c, 503, "保存未确认，请刷新后检查操作记录")
		return
	}
	response.Success(c, gin.H{"id": id, "revision": revision})
}
