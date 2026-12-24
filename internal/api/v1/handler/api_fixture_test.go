package handler

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"goonhub/internal/api/middleware"
	"goonhub/internal/core"
	"goonhub/internal/data"
	"goonhub/internal/infrastructure/persistence/migrator"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// apiFixture is the database of the handler tests that go through the real services
// (GOONHUB_TEST_IMPORT_POSTGRES_DSN, a disposable database). Its users and scenes are deleted at
// the end.
type apiFixture struct {
	db     *gorm.DB
	prefix string
}

func newAPIFixture(t *testing.T) *apiFixture {
	t.Helper()
	dsn := os.Getenv("GOONHUB_TEST_IMPORT_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set GOONHUB_TEST_IMPORT_POSTGRES_DSN (disposable database) to run the API integration tests")
	}
	if err := migrator.Run(dsn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	f := &apiFixture{db: db, prefix: "api-" + uuid.NewString()[:8]}
	t.Cleanup(func() {
		db.Unscoped().Where("stored_path LIKE ?", "/"+f.prefix+"/%").Delete(&data.Scene{})
		db.Where("username LIKE ?", f.prefix+"-%").Delete(&data.User{})
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return f
}

// viewer creates a user with the permissions given and returns their access.
func (f *apiFixture) viewer(t *testing.T, name string, perms ...string) *core.UserAccess {
	t.Helper()
	u := &data.User{Username: f.prefix + "-" + name, Password: "x", Role: "user"}
	f.create(t, u)
	return core.NewUserAccess(u.ID, "user", false, perms...)
}

func (f *apiFixture) scene(t *testing.T, name string, change ...func(*data.Scene)) *data.Scene {
	t.Helper()
	s := &data.Scene{Title: name, StoredPath: "/" + f.prefix + "/" + name + ".mp4", OriginalFilename: name + ".mp4", Duration: 60, Size: 1000,
		Tags: pq.StringArray{}, Actors: pq.StringArray{}}
	for _, c := range change {
		c(s)
	}
	f.create(t, s)
	return s
}

func (f *apiFixture) create(t *testing.T, row any) {
	t.Helper()
	if err := f.db.Create(row).Error; err != nil {
		t.Fatalf("create %T: %v", row, err)
	}
}

// apiRouter serves the routes added by register.
type apiRouter struct {
	engine *gin.Engine
	access *core.UserAccess
}

func newAPIRouter(register func(*gin.RouterGroup)) *apiRouter {
	gin.SetMode(gin.TestMode)
	r := &apiRouter{engine: gin.New()}
	register(r.engine.Group("", func(c *gin.Context) {
		if r.access != nil {
			middleware.SetAccess(c, r.access)
			c.Set("user", &core.UserPayload{UserID: r.access.UserID, Username: "tester", Role: r.access.Role})
		}
	}))
	return r
}

// apiAnswer is an answer and its JSON object.
type apiAnswer struct {
	code int
	raw  string
	json map[string]any
}

// call sends a request as the viewer (nil: nobody). A string body is sent as it is.
func (r *apiRouter) call(viewer *core.UserAccess, method, path string, body any) apiAnswer {
	var reader io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		reader = strings.NewReader(b)
	default:
		raw, err := json.Marshal(b)
		if err != nil {
			panic(err)
		}
		reader = bytes.NewReader(raw)
	}
	r.access = viewer
	req := httptest.NewRequest(method, path, reader)
	if reader != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	r.engine.ServeHTTP(rec, req)
	return parseAnswer(rec)
}

func parseAnswer(rec *httptest.ResponseRecorder) apiAnswer {
	a := apiAnswer{code: rec.Code, raw: rec.Body.String()}
	_ = json.Unmarshal(rec.Body.Bytes(), &a.json)
	return a
}

// ok calls and requires a 2xx status, given.
func (r *apiRouter) ok(t *testing.T, viewer *core.UserAccess, status int, method, path string, body any) apiAnswer {
	t.Helper()
	a := r.call(viewer, method, path, body)
	if a.code != status {
		t.Fatalf("%s %s = %d %s, want %d", method, path, a.code, a.raw, status)
	}
	return a
}

// refused is a call which must fail, with this status and code or message.
type refused struct {
	name   string
	viewer *core.UserAccess
	method string
	path   string
	body   any
	status int
	// code is the error code, or the message for the errors that have none
	code string
}

func (r *apiRouter) checkRefused(t *testing.T, cases []refused) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := r.call(tc.viewer, tc.method, tc.path, tc.body)
			if a.code != tc.status || a.json["code"] != tc.code && a.json["error"] != tc.code {
				t.Fatalf("%s %s = %d %s, want %d %s", tc.method, tc.path, a.code, a.raw, tc.status, tc.code)
			}
		})
	}
}

// get follows the keys and indexes of the path in the JSON of the answer (nil when absent).
func (a apiAnswer) get(path ...any) any {
	var v any = a.json
	for _, p := range path {
		switch k := p.(type) {
		case string:
			m, _ := v.(map[string]any)
			v = m[k]
		case int:
			l, _ := v.([]any)
			if k >= len(l) {
				return nil
			}
			v = l[k]
		}
	}
	return v
}

func (a apiAnswer) str(path ...any) string {
	s, _ := a.get(path...).(string)
	return s
}

func (a apiAnswer) id(path ...any) uint {
	n, _ := a.get(path...).(float64)
	return uint(n)
}

// ids lists the field of each object of the array at path.
func (a apiAnswer) ids(field string, path ...any) []uint {
	l, _ := a.get(path...).([]any)
	out := make([]uint, 0, len(l))
	for _, o := range l {
		m, _ := o.(map[string]any)
		n, _ := m[field].(float64)
		out = append(out, uint(n))
	}
	return out
}

// want compares fields of the answer, by dotted path, with JSON values (numbers are float64).
func (a apiAnswer) want(t *testing.T, fields map[string]any) {
	t.Helper()
	for path, want := range fields {
		var keys []any
		for _, k := range strings.Split(path, ".") {
			keys = append(keys, k)
		}
		if got := a.get(keys...); !reflect.DeepEqual(got, want) {
			t.Errorf("%s = %#v, want %#v in %s", path, got, want, a.raw)
		}
	}
}

func sameIDs(got, want []uint) bool {
	g, w := slices.Clone(got), slices.Clone(want)
	slices.Sort(g)
	slices.Sort(w)
	return slices.Equal(g, w)
}
