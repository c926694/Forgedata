package httputil

import (
	"database/sql"
	"errors"
	"log/slog"

	"github.com/gin-gonic/gin"
)

// AppError 表示带有明确 HTTP 状态码与业务提示的错误。
type AppError struct {
	Status  int
	Message string
}

func (e *AppError) Error() string { return e.Message }

func NewError(status int, message string) error {
	return &AppError{Status: status, Message: message}
}

func Fail(c *gin.Context, status int, message string) {
	c.AbortWithStatusJSON(status, gin.H{"message": message})
}

func BindJSON(c *gin.Context, dst any) bool {
	if c.ShouldBindJSON(dst) != nil {
		Fail(c, 400, "请求参数有误")
		return false
	}
	return true
}

// HandleError 将业务错误或未找到记录映射为统一 HTTP 状态码与消息。
func HandleError(c *gin.Context, err error) bool {
	if err == nil {
		return false
	}
	var appErr *AppError
	if errors.As(err, &appErr) {
		Fail(c, appErr.Status, appErr.Message)
		return true
	}
	if errors.Is(err, sql.ErrNoRows) {
		Fail(c, 404, "记录不存在")
		return true
	}
	slog.Error("请求失败", "path", c.FullPath(), "error", err)
	Fail(c, 500, "服务处理失败")
	return true
}
