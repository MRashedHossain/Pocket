package handlers

import (
	"encoding/base64"
	"encoding/json"
	"strconv"

	"github.com/gin-gonic/gin"
)

// Keyset pagination for list endpoints that can grow without bound.
//
//	GET /debts?limit=50&cursor=<opaque>
//
// The body stays a plain JSON array. When more rows exist, the response
// carries an X-Next-Cursor header; pass it back as ?cursor= for the next
// page. A cursor is the sort key of the last row returned (base64url JSON),
// so pages stay stable while rows are added or deleted elsewhere.
const (
	defaultPageLimit = 50
	maxPageLimit     = 200
	NextCursorHeader = "X-Next-Cursor"
)

// cursorSpec says how many sort-key values an endpoint's cursor carries.
type cursorSpec struct{ n int }

type pageReq struct {
	limit int
	after []string // sort key of the last row already seen; nil on page one
}

// parsePage reads ?limit and ?cursor, answering 400 itself on bad input.
// limit defaults to 50 and is capped at 200.
func parsePage(c *gin.Context, spec cursorSpec) (pageReq, bool) {
	pg := pageReq{limit: defaultPageLimit}
	if s := c.Query("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 {
			validationErr(c, "limit must be a positive whole number")
			return pg, false
		}
		pg.limit = min(n, maxPageLimit)
	}
	if s := c.Query("cursor"); s != "" {
		raw, err := base64.RawURLEncoding.DecodeString(s)
		var key []string
		if err == nil {
			err = json.Unmarshal(raw, &key)
		}
		if err != nil || len(key) != spec.n {
			validationErr(c, "cursor is not valid")
			return pg, false
		}
		pg.after = key
	}
	return pg, true
}

func encodeCursor(key []string) string {
	raw, _ := json.Marshal(key)
	return base64.RawURLEncoding.EncodeToString(raw)
}

// setNextCursor takes rows fetched with LIMIT pg.limit+1. If the extra row is
// there, it is dropped and X-Next-Cursor is set from the last row kept.
func setNextCursor[T any](c *gin.Context, pg pageReq, rows []T, key func(T) []string) []T {
	if len(rows) <= pg.limit {
		return rows
	}
	rows = rows[:pg.limit]
	c.Header(NextCursorHeader, encodeCursor(key(rows[len(rows)-1])))
	return rows
}
