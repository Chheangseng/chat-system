package httpx

// ErrorResponse documents the error envelope for Swagger only.
// Runtime errors are produced by ErrorHandlerMiddleware as Response[any].
type ErrorResponse struct {
	Success bool         `json:"success" example:"false"`
	Code    string       `json:"code" example:"VALIDATION_ERROR"`
	Message string       `json:"message" example:"request validation failed"`
	Error   *ErrorDetail `json:"error,omitempty"`
	Meta    Meta         `json:"meta"`
}
