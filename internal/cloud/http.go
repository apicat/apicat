package cloud

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"regexp"
	"strings"

	"github.com/apicat/apicat/v3/internal/problem"
	"github.com/apicat/apicat/v3/internal/snapshot"
	"github.com/apicat/apicat/v3/web"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
)

type service struct {
	store                      *Store
	objects                    *Objects
	registration, secureCookie bool
}

const cookieName = "apicat_cloud_session"

var projectID = regexp.MustCompile("^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$")

type credentialsForm struct{ Email, Password string }
type fault struct {
	status  int
	message *problem.Error
}

func (f *fault) Error() string { return f.message.Error() }
func fail(status int, key string, values map[string]any) error {
	return &fault{status, problem.New(key, values)}
}

func Handler(store *Store, objects *Objects, registration, secureCookie bool) (http.Handler, error) {
	s := &service{store, objects, registration, secureCookie}
	assets, err := fs.Sub(web.Content, "dist")
	if err != nil {
		return nil, err
	}
	index, err := fs.ReadFile(assets, "index.html")
	if err != nil {
		return nil, err
	}
	index = bytes.Replace(index, []byte("<html "), []byte("<html data-apicat-cloud "), 1)
	e := echo.New()
	e.HTTPErrorHandler = func(c *echo.Context, err error) {
		status, key := 500, "云端服务暂时不可用"
		var f *fault
		var he echo.HTTPStatusCoder
		var values map[string]any
		switch {
		case errors.As(err, &f):
			status, key, values = f.status, f.message.Key, f.message.Values
		case errors.Is(err, errInvalid):
			status, key = 400, "提交的信息无效"
		case errors.Is(err, errLogin):
			status, key = 401, "请登录或检查邮箱和密码"
		case errors.Is(err, errInvitation):
			status, key = 403, "邀请无效、已过期或与当前邮箱不符"
		case errors.Is(err, errTeamDenied):
			status, key = 404, "团队不存在或无权访问"
		case errors.Is(err, errDenied):
			status, key = 404, "项目不存在或无权访问"
		case errors.Is(err, errExists):
			status, key = 409, "名称或邮箱已被使用"
		case errors.Is(err, errConflict):
			status, key = 409, "云端版本已更新，请核对后重新发布"
		case errors.As(err, &he):
			status, key = he.StatusCode(), "请求失败 ({status})"
			values = map[string]any{"status": status}
		default:
			slog.Error("cloud request failed", "path", c.Path(), "error", err)
		}
		_ = c.JSON(status, map[string]any{"error": problem.New(key, values).Error(), "messageKey": key, "values": values})
	}
	e.Use(middleware.Recover())
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			c.Response().Header().Set("X-Content-Type-Options", "nosniff")
			c.Response().Header().Set("Referrer-Policy", "same-origin")
			c.Response().Header().Set("X-Frame-Options", "DENY")
			if !strings.HasPrefix(c.Request().URL.Path, "/assets/") {
				c.Response().Header().Set("Cache-Control", "private, no-store")
			}
			return next(c)
		}
	})
	limit := middleware.RateLimiter(middleware.NewRateLimiterMemoryStore(5))
	e.POST("/api/cloud/register", s.register, limit)
	e.POST("/api/cloud/login", s.login, limit)
	e.POST("/api/cloud/token", s.login, limit)
	e.PUT("/api/cloud/password", s.changePassword, limit)
	e.POST("/api/cloud/logout", s.logout)
	e.GET("/api/cloud/session", func(c *echo.Context) error {
		a, err := s.store.identity(c.Request().Context(), tokenFor(c))
		if errors.Is(err, errLogin) {
			return c.JSON(200, map[string]any{"account": nil, "registration": registration})
		}
		if err != nil {
			return err
		}
		return c.JSON(200, map[string]any{"account": a, "registration": registration})
	})
	e.GET("/api/cloud/teams", s.teams)
	e.POST("/api/cloud/teams", s.teams)
	e.GET("/api/cloud/teams/:team", s.team)
	e.GET("/api/cloud/teams/:team/projects/:id/owner", s.ownership)
	e.PUT("/api/cloud/teams/:team/projects/:id/owner", s.ownership)
	e.GET("/api/cloud/teams/:team/members", s.members)
	e.DELETE("/api/cloud/teams/:team/members/:user", s.changeMember)
	e.POST("/api/cloud/teams/:team/invitations", s.invite)
	e.DELETE("/api/cloud/teams/:team/invitations/:invite", s.revokeInvitation)
	e.GET("/api/cloud/projects", s.projects)
	e.POST("/api/cloud/projects", s.projects)
	e.GET("/api/cloud/projects/:id", s.project)
	e.PUT("/api/cloud/projects/:id/workspace", s.moveProject)
	e.PATCH("/api/cloud/projects/:id/visibility", s.changeVisibility)
	e.GET("/api/cloud/projects/:id/raw/*", s.rawFile)
	e.GET("/api/cloud/projects/:id/document", s.document)
	e.GET("/api/cloud/projects/:id/source", s.source)
	e.GET("/api/cloud/projects/:id/revisions", s.revisions)
	e.POST("/api/cloud/projects/:id/revisions/:revision/restore", s.restore)
	e.POST("/api/cloud/projects/:id/publish", s.publish)
	e.GET("/api/cloud/projects/:id/members", s.members)
	e.PATCH("/api/cloud/projects/:id/members/:user", s.changeMember)
	e.DELETE("/api/cloud/projects/:id/members/:user", s.changeMember)
	e.POST("/api/cloud/projects/:id/invitations", s.invite)
	e.DELETE("/api/cloud/projects/:id/invitations/:invite", s.revokeInvitation)
	e.POST("/api/cloud/invitations/accept", s.invitation)
	e.POST("/api/cloud/invitations/preview", s.invitation)
	e.GET("/api/cloud/projects/:id/operations", s.readOperations)
	e.GET("/api/cloud/projects/:id/operations/:route", s.readOperations)
	e.GET("/assets/*", echo.WrapHandler(http.FileServer(http.FS(assets))))
	for _, route := range []string{"/", "/login", "/invite", "/teams", "/teams/:team", "/teams/:team/members", "/projects/:id/members", "/projects/:id", "/projects/:id/endpoints/:operationId", "/projects/:id/components",
		"/projects/:id/history", "/projects/:id/revisions/:revision", "/projects/:id/revisions/:revision/endpoints/:operationId", "/projects/:id/revisions/:revision/components"} {
		e.GET(route, func(c *echo.Context) error { return c.HTMLBlob(200, index) })
	}
	return http.NewCrossOriginProtection().Handler(e), nil
}
func decode(c *echo.Context, v any, max int64) error {
	if t, _, _ := strings.Cut(c.Request().Header.Get("Content-Type"), ";"); strings.TrimSpace(t) != "application/json" {
		return fail(415, "请使用 JSON 请求", nil)
	}
	d := json.NewDecoder(http.MaxBytesReader(c.Response(), c.Request().Body, max))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return fail(400, "请求 JSON 格式或字段无效", nil)
	}
	if d.Decode(new(any)) != io.EOF {
		return fail(400, "请求只能包含一个 JSON 对象", nil)
	}
	return nil
}
func tokenFor(c *echo.Context) string {
	if token, ok := strings.CutPrefix(c.Request().Header.Get("Authorization"), "Bearer "); ok {
		return token
	}
	if cookie, err := c.Request().Cookie(cookieName); err == nil {
		return cookie.Value
	}
	return ""
}
func (s *service) register(c *echo.Context) error {
	var input struct{ Email, Password, Invitation string }
	if err := decode(c, &input, 4096); err != nil {
		return err
	}
	if !s.registration && input.Invitation == "" {
		return fail(403, "当前实例已关闭注册", nil)
	}
	if err := s.store.register(c.Request().Context(), input.Email, input.Password, input.Invitation); err != nil {
		return err
	}
	return c.JSON(201, map[string]bool{"created": true})
}
func (s *service) login(c *echo.Context) error {
	var input credentialsForm
	if err := decode(c, &input, 4096); err != nil {
		return err
	}
	token, err := s.store.login(c.Request().Context(), input.Email, input.Password)
	if err != nil {
		return err
	}
	return s.writeSession(c, token, c.Path() == "/api/cloud/token")
}

func (s *service) changePassword(c *echo.Context) error {
	var input struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if err := decode(c, &input, 4096); err != nil {
		return err
	}
	token, err := s.store.changePassword(c.Request().Context(), tokenFor(c), input.CurrentPassword, input.NewPassword)
	if errors.Is(err, errLogin) {
		return fail(401, "会话已过期，请刷新页面", nil)
	}
	if err != nil {
		return err
	}
	return s.writeSession(c, token, strings.HasPrefix(c.Request().Header.Get("Authorization"), "Bearer "))
}

func (s *service) writeSession(c *echo.Context, token string, bearer bool) error {
	if bearer {
		return c.JSON(200, map[string]string{"token": token})
	}
	http.SetCookie(c.Response(), &http.Cookie{Name: cookieName, Value: token, Path: "/", HttpOnly: true, Secure: s.secureCookie, SameSite: http.SameSiteLaxMode, MaxAge: int(sessionTTL.Seconds())})
	return c.JSON(200, map[string]bool{"ok": true})
}
func (s *service) logout(c *echo.Context) error {
	digest := sha256.Sum256([]byte(tokenFor(c)))
	if _, err := s.store.pool.Exec(c.Request().Context(), "DELETE FROM cloud_sessions WHERE digest=$1", digest[:]); err != nil {
		return err
	}
	http.SetCookie(c.Response(), &http.Cookie{Name: cookieName, Path: "/", HttpOnly: true, Secure: s.secureCookie, SameSite: http.SameSiteLaxMode, MaxAge: -1})
	return c.JSON(200, map[string]bool{"ok": true})
}
func (s *service) projects(c *echo.Context) error {
	ctx := c.Request().Context()
	a, err := s.store.identity(ctx, tokenFor(c))
	if err != nil {
		return err
	}
	if c.Request().Method == http.MethodGet {
		items, err := s.store.list(ctx, a.ID)
		if err != nil {
			return err
		}
		return c.JSON(200, items)
	}
	var input struct {
		Name, Visibility string
		TeamID           *string `json:"teamId"`
	}
	if err := decode(c, &input, 2048); err != nil {
		return err
	}
	p, err := s.store.create(ctx, a.ID, input.Name, input.Visibility, input.TeamID)
	if err != nil {
		return err
	}
	return c.JSON(201, p)
}
func (s *service) access(c *echo.Context) (account, projectInfo, error) {
	return s.projectAccess(c, false)
}

func (s *service) projectAccess(c *echo.Context, allowGuest bool) (account, projectInfo, error) {
	ctx := c.Request().Context()
	a, err := s.store.identity(ctx, tokenFor(c))
	guest := allowGuest && errors.Is(err, errLogin) && c.Request().Header.Get("Authorization") == ""
	if err != nil && !guest {
		return a, projectInfo{}, err
	}
	id := c.Param("id")
	if !projectID.MatchString(id) {
		return a, projectInfo{}, errDenied
	}
	p, err := s.store.project(ctx, a.ID, id)
	if guest && errors.Is(err, errDenied) {
		err = errLogin
	}
	return a, p, err
}
func (s *service) project(c *echo.Context) error {
	_, p, err := s.projectAccess(c, true)
	if err != nil {
		return err
	}
	return c.JSON(200, p)
}
func (s *service) changeVisibility(c *echo.Context) error {
	who, p, err := s.access(c)
	if err != nil {
		return err
	}
	if !p.CanManage {
		return fail(403, "需要项目管理权限", nil)
	}
	var input struct{ Visibility string }
	if err := decode(c, &input, 2048); err != nil {
		return err
	}
	if err := s.store.setVisibility(c.Request().Context(), who.ID, p.ID, input.Visibility); err != nil {
		return err
	}
	return c.JSON(200, map[string]string{"visibility": input.Visibility})
}

func (s *service) document(c *echo.Context) error {
	p, err := s.documentProject(c)
	if err != nil {
		return err
	}
	data, err := s.objects.get(c.Request().Context(), p.key)
	if err != nil {
		return err
	}
	var stored struct {
		Document json.RawMessage `json:"document"`
	}
	if err = json.Unmarshal(data, &stored); err != nil {
		return err
	}
	return c.JSON(200, map[string]any{"project": p, "document": stored.Document})
}
func (s *service) publish(c *echo.Context) error {
	who, p, err := s.access(c)
	if err != nil {
		return err
	}
	if !p.CanPublish {
		return fail(403, "需要项目发布权限", nil)
	}
	var input publishInput
	if err := decode(c, &input, snapshot.MaxWireBytes); err != nil {
		return err
	}
	result, retry, err := s.publishSnapshot(c.Request().Context(), who, p, input)
	if errors.Is(err, errConflict) {
		current, lookupErr := s.store.project(c.Request().Context(), who.ID, p.ID)
		if lookupErr != nil {
			return lookupErr
		}
		return fail(409, "云端版本已更新，请核对后重新发布", map[string]any{"currentRevision": current.Revision})
	}
	if err != nil {
		return err
	}
	if retry {
		return c.JSON(200, result)
	}
	return c.JSON(201, result)
}
