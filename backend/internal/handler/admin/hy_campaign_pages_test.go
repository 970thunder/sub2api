package admin

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func TestCampaignPageValidation(t *testing.T) {
	in := pageInput{Title: "title", Summary: "summary", Body: "body", Theme: "ocean", Opens: time.Now(), Closes: time.Now().Add(time.Hour)}
	if !in.valid() {
		t.Fatal("valid page rejected")
	}
	in.Target = "https://example.invalid"
	if in.valid() {
		t.Fatal("external link allowed")
	}
	in.Target = "/keys"
	in.Closes = in.Opens
	if in.valid() {
		t.Fatal("empty range allowed")
	}
}

func TestCampaignCatalog(t *testing.T) {
	if os.Getenv("NY27_TEST_DB") != "ephemeral" {
		t.Skip("requires disposable database")
	}
	db, err := sql.Open("postgres", "postgres://postgres@testdb:5432/ny27_test?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = repository.ApplyMigrations(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	r.Use(func(c *gin.Context) {
		if role := c.GetHeader("Role"); role != "" {
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 2})
			c.Set(string(middleware.ContextKeyUserRole), role)
			c.Set("auth_method", "jwt")
		}
	})
	h := &DashboardHandler{finance: &financeConsole{db: db}}
	h.RegisterCampaign(r.Group("/admin"), true)
	h.RegisterCampaign(r.Group(""), false)
	path := "/campaigns/pages/" + uuid.NewString()
	request := func(role, url string, in any, code int) string {
		t.Helper()
		w := httptest.NewRecorder()
		data, _ := json.Marshal(in)
		method := "GET"
		if in != nil {
			method = "POST"
		}
		req := httptest.NewRequest(method, url, bytes.NewReader(data))
		req.Header.Set("Role", role)
		r.ServeHTTP(w, req)
		if w.Code != code {
			t.Fatalf("%s %s expected %d got %d %s", method, url, code, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	for _, role := range []string{"", "user"} {
		request(role, "/admin/campaigns", nil, 403)
		request(role, "/admin"+path, nil, 403)
		request(role, "/admin"+path, struct{}{}, 403)
	}
	request("", path, nil, 403)
	now := time.Now()
	in := pageInput{Action: "create", Reason: "test reason", Title: "样例", Summary: "简介", Body: strings.Repeat("字", 2800), Theme: "iris", Opens: now.Add(time.Hour), Closes: now.Add(2 * time.Hour)}
	write := func(action string, rev, code int) {
		in.Action = action
		in.Revision = rev
		request("admin", "/admin"+path, in, code)
	}
	write("create", 0, 200)
	write("create", 0, 409)
	request("user", path, nil, 404)
	list := request("admin", "/admin/campaigns", nil, 200)
	if !strings.Contains(list, "new-year-2027") || !strings.Contains(list, in.Title) || strings.Contains(list, in.Body) {
		t.Fatal("catalog summary")
	}
	write("publish", 1, 200)
	request("user", path, nil, 404)
	write("save", 2, 409)
	write("archive", 2, 409)
	write("pause", 2, 200)
	write("archive", 3, 200)
	write("restore", 4, 200)
	in.Opens = now.Add(-time.Hour)
	write("save", 5, 200)
	write("publish", 5, 409)
	write("publish", 6, 200)
	body := request("user", path, nil, 200)
	if strings.Contains(body, "test reason") || strings.Contains(body, "revision") || !strings.Contains(body, in.Body) {
		t.Fatal("incorrect public fields")
	}
	write("pause", 7, 200)
	request("user", path, nil, 404)
	write("resume", 8, 200)
	request("user", path, nil, 200)
	if strings.Count(request("admin", "/admin"+path, nil, 200), "test reason") != 9 {
		t.Fatal("audit records")
	}
	if _, err = db.Exec("UPDATE hy_campaign_pages SET closes=now() WHERE id=$1", strings.TrimPrefix(path, "/campaigns/pages/")); err != nil {
		t.Fatal(err)
	}
	request("user", path, nil, 404)
	write("archive", 9, 200)
}
