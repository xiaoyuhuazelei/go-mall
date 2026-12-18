package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"mall/internal/model"
	"mall/internal/repository"
	"mall/pkg/ctxdata"
)

type stubUserRepository struct {
	user *model.User
	err  error
}

func (r *stubUserRepository) Create(context.Context, *model.User) error { return nil }

func (r *stubUserRepository) GetByID(context.Context, uint64) (*model.User, error) {
	return r.user, r.err
}

func (r *stubUserRepository) LockByID(context.Context, uint64) (*model.User, error) {
	return r.user, r.err
}

func (r *stubUserRepository) GetByUsername(context.Context, string) (*model.User, error) {
	return nil, gorm.ErrRecordNotFound
}

func (r *stubUserRepository) List(context.Context, repository.UserFilter) ([]model.User, int64, error) {
	return nil, 0, nil
}

func (r *stubUserRepository) UpdateFields(context.Context, uint64, map[string]any) error { return nil }

func (r *stubUserRepository) Stats(context.Context) (repository.UserStats, error) {
	return repository.UserStats{}, nil
}

func TestRequireActiveUser(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cases := []struct {
		name       string
		repo       repository.UserRepository
		wantStatus int
		wantCode   int
	}{
		{
			name:       "active user passes",
			repo:       &stubUserRepository{user: &model.User{ID: 1, Status: model.UserStatusActive}},
			wantStatus: http.StatusOK,
		},
		{
			name:       "disabled user is forbidden",
			repo:       &stubUserRepository{user: &model.User{ID: 1, Status: model.UserStatusDisabled}},
			wantStatus: http.StatusForbidden,
			wantCode:   20005,
		},
		{
			name:       "deleted user token is invalid",
			repo:       &stubUserRepository{err: gorm.ErrRecordNotFound},
			wantStatus: http.StatusUnauthorized,
			wantCode:   20004,
		},
		{
			name:       "database error is internal",
			repo:       &stubUserRepository{err: errors.New("db down")},
			wantStatus: http.StatusInternalServerError,
			wantCode:   10000,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			engine := gin.New()
			engine.Use(func(c *gin.Context) {
				ctxdata.SetUserID(c, 1)
				c.Next()
			})
			engine.GET("/test", RequireActiveUser(tc.repo), func(c *gin.Context) {
				c.Status(http.StatusOK)
			})

			recorder := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/test", nil)
			engine.ServeHTTP(recorder, req)

			if recorder.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d, body=%s", recorder.Code, tc.wantStatus, recorder.Body.String())
			}
			if tc.wantCode != 0 {
				var body struct {
					Code int `json:"code"`
				}
				if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
					t.Fatalf("decode body: %v", err)
				}
				if body.Code != tc.wantCode {
					t.Fatalf("code = %d, want %d", body.Code, tc.wantCode)
				}
			}
		})
	}
}
