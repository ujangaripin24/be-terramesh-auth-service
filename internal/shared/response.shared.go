package shared

import (
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

type APIResponse struct {
	Status  int                    `json:"status"`
	Success bool                   `json:"success"`
	Code    string                 `json:"code,omitempty"`
	Message string                 `json:"message"`
	Data    any                    `json:"data,omitempty"`
	Errors  []ValidationFieldError `json:"errors,omitempty"`
	Date    string                 `json:"date"`
}

func nowFormatted() string {
	return time.Now().Format("2006-01-02 15:04:05")
}

func SuccessResponse(c *gin.Context, statusCode int, message string, data any) {
	c.JSON(statusCode, APIResponse{
		Status:  statusCode,
		Success: true,
		Message: message,
		Data:    data,
		Date:    nowFormatted(),
	})
}

func ErrorResponse(c *gin.Context, err error) {
	if appErr, ok := AsAppError(err); ok {
		if appErr.StatusCode >= http.StatusInternalServerError && appErr.Err != nil {
			log.Printf("[SERVICE-AUTH] Internal error [%s]: %v", appErr.Code, appErr.Err)
		}

		c.JSON(appErr.StatusCode, APIResponse{
			Status:  appErr.StatusCode,
			Success: false,
			Code:    appErr.Code,
			Message: appErr.Message,
			Errors:  appErr.Details,
			Date:    nowFormatted(),
		})
		return
	}

	log.Printf("[SERVICE-AUTH] Unhandled error: %v", err)
	c.JSON(http.StatusInternalServerError, APIResponse{
		Status:  http.StatusInternalServerError,
		Success: false,
		Code:    "INTERNAL_SERVER_ERROR",
		Message: "Terjadi kesalahan internal pada server",
		Date:    nowFormatted(),
	})
}
