package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"

	"github.com/Chheangseng/chat-system/backend/internal/platform/apperr"
	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
)

type FieldError struct {
	Field   string `json:"field"`
	Tag     string `json:"tag"`
	Param   string `json:"param,omitempty"`
	Message string `json:"message"`
}

// ErrorHandlerMiddleware centralizes HTTP error translation after handlers attach
// errors via c.Error(err). It never overwrites an already-written response.
func ErrorHandlerMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()

		if c.Writer.Written() || len(c.Errors) == 0 {
			return
		}

		err := c.Errors.Last().Err
		status, resp := translateError(c, err)
		c.JSON(status, resp)
	}
}

func translateError(c *gin.Context, err error) (int, Response[any]) {
	meta := newMeta(c)

	var appErr *apperr.AppError
	if errors.As(err, &appErr) {
		if appErr.HTTPStatus >= http.StatusInternalServerError {
			log.Printf("ERROR [%s %s] req=%s code=%s err=%v", c.Request.Method, c.Request.URL.Path, meta.RequestID, appErr.Code, appErr)
			return appErr.HTTPStatus, Response[any]{
				Success: false,
				Code:    appErr.Code,
				Message: "an unexpected internal error occurred",
				Meta:    meta,
			}
		}
		var detail *ErrorDetail
		if appErr.Details != nil {
			detail = &ErrorDetail{Details: appErr.Details}
		}
		return appErr.HTTPStatus, Response[any]{
			Success: false,
			Code:    appErr.Code,
			Message: appErr.Message,
			Error:   detail,
			Meta:    meta,
		}
	}

	var maxBytesErr *http.MaxBytesError
	if errors.As(err, &maxBytesErr) {
		return http.StatusRequestEntityTooLarge, Response[any]{
			Success: false,
			Code:    "PAYLOAD_TOO_LARGE",
			Message: fmt.Sprintf("request body exceeds limit of %d bytes", maxBytesErr.Limit),
			Meta:    meta,
		}
	}

	var validationErrs validator.ValidationErrors
	if errors.As(err, &validationErrs) {
		fields := make([]FieldError, 0, len(validationErrs))
		for _, fe := range validationErrs {
			fields = append(fields, FieldError{
				Field:   fe.Field(),
				Tag:     fe.Tag(),
				Param:   fe.Param(),
				Message: formatValidationMessage(fe),
			})
		}
		return http.StatusBadRequest, Response[any]{
			Success: false,
			Code:    "VALIDATION_ERROR",
			Message: "request validation failed",
			Error:   &ErrorDetail{Details: fields},
			Meta:    meta,
		}
	}

	var syntaxErr *json.SyntaxError
	var unmarshalTypeErr *json.UnmarshalTypeError
	if errors.As(err, &syntaxErr) || errors.As(err, &unmarshalTypeErr) {
		return http.StatusBadRequest, Response[any]{
			Success: false,
			Code:    "INVALID_JSON",
			Message: "malformed JSON request body",
			Meta:    meta,
		}
	}

	if errors.Is(err, context.DeadlineExceeded) {
		log.Printf("WARN [%s %s] req=%s request deadline exceeded: %v", c.Request.Method, c.Request.URL.Path, meta.RequestID, err)
		return http.StatusGatewayTimeout, Response[any]{
			Success: false,
			Code:    "REQUEST_TIMEOUT",
			Message: "request timed out",
			Meta:    meta,
		}
	}

	if errors.Is(err, context.Canceled) {
		return http.StatusRequestTimeout, Response[any]{
			Success: false,
			Code:    "REQUEST_CANCELED",
			Message: "request was canceled",
			Meta:    meta,
		}
	}

	log.Printf("ERROR [%s %s] req=%s unhandled error: %v", c.Request.Method, c.Request.URL.Path, meta.RequestID, err)
	return http.StatusInternalServerError, Response[any]{
		Success: false,
		Code:    "INTERNAL_ERROR",
		Message: "an unexpected internal error occurred",
		Meta:    meta,
	}
}

func formatValidationMessage(fe validator.FieldError) string {
	switch fe.Tag() {
	case "required":
		return fmt.Sprintf("%s is required", fe.Field())
	case "email":
		return fmt.Sprintf("%s must be a valid email address", fe.Field())
	case "min":
		return fmt.Sprintf("%s must be at least %s characters", fe.Field(), fe.Param())
	case "max":
		return fmt.Sprintf("%s must be at most %s characters", fe.Field(), fe.Param())
	default:
		return fmt.Sprintf("%s failed validation (%s)", fe.Field(), fe.Tag())
	}
}
