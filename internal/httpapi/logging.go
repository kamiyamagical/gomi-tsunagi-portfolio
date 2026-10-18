package httpapi

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net"
	"net/http"

	"github.com/go-sql-driver/mysql"
	"gomi-support/internal/calendar"
)

// Log only allowlisted diagnostic fields. Driver messages can contain SQL,
// submitted values and credentials, and must never be written verbatim.
func logInternalError(r *http.Request, requestID string, err error) {
	class := "internal"
	fields := []any{"request_id", requestID, "method", r.Method, "route", r.Pattern, "status", 503}
	var mysqlErr *mysql.MySQLError
	var netErr net.Error
	switch {
	case errors.As(err, &mysqlErr):
		class = "mysql"
		fields = append(fields, "mysql_number", mysqlErr.Number, "mysql_sqlstate", string(mysqlErr.SQLState[:]))
	case errors.Is(err, context.DeadlineExceeded):
		class = "deadline_exceeded"
	case errors.Is(err, context.Canceled):
		class = "canceled"
	case errors.Is(err, sql.ErrConnDone):
		class = "connection_closed"
	case errors.Is(err, calendar.ErrUnavailable):
		class = "calendar_unavailable"
	case errors.As(err, &netErr):
		class = "network"
	}
	fields = append(fields, "error_class", class)
	slog.ErrorContext(r.Context(), "api_internal_error", fields...)
}
