package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"yingce/backend/internal/model"
)

func TestDouyinRoutes(t *testing.T) {
	router, svc, db, _ := newDiscoverHandlerTestRouter(t)
	registerDouyin(router.Group("/api"), svc)
	t.Setenv("SANDBASE_API_KEY", "")
	for _, u := range []model.User{{ID: "d-admin", Username: "dyadmin", Role: model.UserRoleAdmin, Status: model.UserStatusActive}, {ID: "d-user", Username: "dyuser", Role: model.UserRoleUser, Status: model.UserStatusActive}} {
		if err := db.Create(&u).Error; err != nil {
			t.Fatal(err)
		}
	}
	user := testSessionCookie(t, db, "d-user")
	admin := testSessionCookie(t, db, "d-admin")
	check := func(method, url, body string, cookie *http.Cookie, code int) {
		req := httptest.NewRequest(method, "/api"+url, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			req.AddCookie(cookie)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != code || strings.Contains(rec.Body.String(), "secret-value") {
			t.Fatalf("%s %s %d", method, url, rec.Code)
		}
	}
	check("GET", "/shop/douyin?board=1001", "", nil, 401)
	check("GET", "/shop/douyin?board=1001", "", user, 200)
	check("GET", "/admin/douyin", "", user, 403)
	check("POST", "/admin/douyin/sync", "", user, 403)
	check("POST", "/admin/douyin/classify?board=1001", "", user, 403)
	check("POST", "/admin/douyin/sync", "", admin, 503)
	check("PUT", "/admin/douyin", `{"board":1002,"maxPages":5}`, admin, 400)
	check("PUT", "/admin/douyin", `{"board":1002,"maxPages":2}`, admin, 200)
	t.Setenv("SANDBASE_API_KEY", "secret-value")
	check("GET", "/admin/douyin", "", admin, 200)
	if err := db.Create(&model.DouyinVideo{ID: "1", Board: 1002, VideoURL: "secret-value"}).Error; err != nil {
		t.Fatal(err)
	}
	check("GET", "/shop/douyin/1002/1", "", user, 200)
	check("GET", "/shop/douyin/1002/1/play", "", nil, 401)
	check("POST", "/shop/douyin/1002/1/remix", "", nil, 401)
	check("POST", "/shop/douyin/1002/1/remix", "", user, 400)
	check("GET", "/shop/douyin/1002/1/trend", "", nil, 401)
	check("POST", "/shop/douyin/1002/1/analyze", "", user, 400)
	check("POST", "/shop/douyin/1002/1/analyze?video=1&submissionId=old-client", "", user, 409)
	check("POST", "/shop/douyin/1002/1/analyze?video=1&reportVersion=2&submissionId=test-user", "", nil, 401)
	check("POST", "/shop/douyin/1002/1/analyze", "", nil, 401)
}
