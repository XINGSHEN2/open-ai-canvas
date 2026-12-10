package handler

import (
	"github.com/gin-gonic/gin"
	"net/http"
	"net/http/httptest"
	"testing"
	"yingce/backend/internal/repository"
	"yingce/backend/internal/service"
)

func TestLocalGuestNetworkBoundary(t *testing.T) {
	t.Setenv("CANVAS_LOCAL_GUEST_ENABLED", "true")
	t.Setenv("CANVAS_LOCAL_GUEST_CIDRS", "10.42.0.0/16,127.0.0.1/32")
	for _, test := range []struct {
		remote, forwarded string
		want              bool
	}{
		{"10.42.2.5:1234", "", true},
		{"203.0.113.2:1234", "", false},
		{"203.0.113.2:1234", "10.42.1.2", false},
		{"127.0.0.1:1234", "10.42.1.9", true},
		{"127.0.0.1:1234", "10.42.1.2, 203.0.113.2", false},
	} {
		router := gin.New()
		_ = router.SetTrustedProxies([]string{"127.0.0.1"})
		router.GET("/test", func(c *gin.Context) {
			if got := localGuestAccessAllowed(c); got != test.want {
				t.Errorf("%s/%s allowed=%v", test.remote, test.forwarded, got)
			}
		})
		request := httptest.NewRequest("GET", "/test", nil)
		request.RemoteAddr = test.remote
		request.Header.Set("X-Forwarded-For", test.forwarded)
		router.ServeHTTP(httptest.NewRecorder(), request)
	}
}

func TestLocalGuestPublicAccountRouteExactMatch(t *testing.T) {
	for _, route := range []struct {
		method, path string
		want         bool
	}{
		{"GET", "/api/auth/settings", true},
		{"POST", "/api/auth/register", true},
		{"POST", "/api/auth/login", true},
		{"POST", "/api/auth/logout", true},
		{"POST", "/api/auth/settings", false},
		{"GET", "/api/auth/register", false},
		{"POST", "/api/auth/register/extra", false},
		{"POST", "/api/auth/profile/password", false},
		{"POST", "/api/auth/guest", false},
		{"POST", "/api/tasks", false},
		{"GET", "/api/admin/users", false},
	} {
		if got := localGuestPublicAccountRoute(route.method, route.path); got != route.want {
			t.Errorf("%s %s: %v", route.method, route.path, got)
		}
	}
}

func TestLocalGuestOutsideNetworkCanReachAccountRoutes(t *testing.T) {
	t.Setenv("CANVAS_LOCAL_GUEST_ENABLED", "true")
	t.Setenv("CANVAS_LOCAL_GUEST_CIDRS", "10.42.0.0/16,172.16.8.1/32")
	_, db, _ := profileHandlerFixture(t)
	svc := service.New(repository.New(db), t.TempDir())
	t.Cleanup(func() { _ = svc.Close() })
	guest, err := svc.LocalGuestSession(service.LoginContext{})
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	_ = router.SetTrustedProxies(nil)
	api := router.Group("/api")
	api.Use(LocalGuestBoundary(svc))
	RegisterAuthRoutes(api, svc)
	api.GET("/admin/test-boundary", func(c *gin.Context) { c.Status(204) })
	api.POST("/tasks", func(c *gin.Context) { c.Status(204) })
	// The actual public handlers must run, not simply return success.
	for _, route := range []struct {
		method, path string
		want         int
	}{
		{"GET", "/api/auth/settings", 200},
		{"POST", "/api/auth/register", 400},
		{"POST", "/api/auth/login", 400},
		{"POST", "/api/tasks", 403},
		{"GET", "/api/admin/test-boundary", 403},
		{"POST", "/api/auth/logout", 200},
	} {
		req := httptest.NewRequest(route.method, route.path, nil)
		req.RemoteAddr = "172.16.8.5:1234"
		req.AddCookie(&http.Cookie{Name: service.SessionCookieName, Value: guest.Session})
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != route.want {
			t.Errorf("%s %s: %d %s", route.method, route.path, rec.Code, rec.Body.String())
		}
	}
}

func TestLocalGuestInvalidNetworkFailsClosed(t *testing.T) {
	t.Setenv("CANVAS_LOCAL_GUEST_ENABLED", "true")
	t.Setenv("CANVAS_LOCAL_GUEST_CIDRS", "10.42.0.0/16,invalid")
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/", nil)
	c.Request.RemoteAddr = "10.42.1.2:1"
	if localGuestAccessAllowed(c) {
		t.Fatal("invalid CIDR accepted")
	}
}
