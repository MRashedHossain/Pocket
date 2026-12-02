package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/MRashedHossain/pocket/internal/middleware"
	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
	"gorm.io/gorm"
)

// dbErr reports a failed database call as a 500 and returns true, so handlers
// can write `if dbErr(c, db.Create(&x).Error) { return }`. A nil err is a no-op.
func dbErr(c *gin.Context, err error) bool {
	if err == nil {
		return false
	}
	slog.ErrorContext(c.Request.Context(), "db error", "err", err,
		"method", c.Request.Method, "route", c.FullPath(),
		"request_id", c.GetString(middleware.RequestIDKey))
	errResp(c, http.StatusInternalServerError, "server_error", "Something went wrong, please try again")
	return true
}

// isUniqueViolation reports whether err is a Postgres unique-constraint error
// (SQLSTATE 23505), e.g. a duplicate category name that slipped past the
// pre-check under a concurrent request.
func isUniqueViolation(err error) bool {
	var pg interface{ SQLState() string }
	return errors.As(err, &pg) && pg.SQLState() == "23505"
}

var registerJSONNames sync.Once

// useJSONFieldNames makes validator errors name fields by their JSON key
// ("amount") instead of the Go struct field ("Amount").
func useJSONFieldNames() {
	registerJSONNames.Do(func() {
		if v, ok := binding.Validator.Engine().(*validator.Validate); ok {
			v.RegisterTagNameFunc(func(f reflect.StructField) string {
				name := strings.SplitN(f.Tag.Get("json"), ",", 2)[0]
				if name == "-" || name == "" {
					return f.Name
				}
				return name
			})
		}
	})
}

// bindJSON decodes the request body into dst and writes a 400 with a readable
// message on failure. It returns false when the handler should stop.
func bindJSON(c *gin.Context, dst any) bool {
	useJSONFieldNames()
	if err := c.ShouldBindJSON(dst); err != nil {
		validationErr(c, bindMessage(err))
		return false
	}
	return true
}

func bindMessage(err error) string {
	var verrs validator.ValidationErrors
	if errors.As(err, &verrs) && len(verrs) > 0 {
		fe := verrs[0]
		switch fe.Tag() {
		case "required":
			return fe.Field() + " is required"
		case "email":
			return fe.Field() + " must be a valid email address"
		case "min":
			if fe.Kind() == reflect.String {
				return fmt.Sprintf("%s must be at least %s characters", fe.Field(), fe.Param())
			}
			return fmt.Sprintf("%s must be at least %s", fe.Field(), fe.Param())
		case "oneof":
			return fmt.Sprintf("%s must be one of: %s", fe.Field(), strings.ReplaceAll(fe.Param(), " ", ", "))
		default:
			return fe.Field() + " is invalid"
		}
	}
	var typeErr *json.UnmarshalTypeError
	if errors.As(err, &typeErr) && typeErr.Field != "" {
		return typeErr.Field + " has the wrong type"
	}
	if errors.Is(err, io.EOF) {
		return "Request body is required"
	}
	return "Invalid request body"
}

// cleanName trims s and checks it is non-empty and at most max characters.
func cleanName(field, s string, max int) (string, string) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", field + " cannot be empty"
	}
	if utf8.RuneCountInString(s) > max {
		return "", fmt.Sprintf("%s must be at most %d characters", field, max)
	}
	return s, ""
}

// validMonth reports whether s is a "YYYY-MM" month.
func validMonth(s string) bool {
	_, ok := monthWindow(s)
	return ok && len(s) == 7
}

// reads collects the first error from a series of aggregate queries, so code
// that sums several things can check once at the end instead of after each.
type reads struct{ err error }

// check records r's error (if it is the first) and returns r for chaining.
func (q *reads) check(r *gorm.DB) *gorm.DB {
	if q != nil && q.err == nil && r.Error != nil {
		q.err = r.Error
	}
	return r
}
