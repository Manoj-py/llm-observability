package util

import (
	"errors"
	"net/http"
)

var (
	ErrInternal      = errors.New("internal error")
	ErrDatabase      = errors.New("database error")
	ErrBadRequest    = errors.New("bad request")
	ErrNotFound      = errors.New("not found")
	ErrConversationNotFound = errors.New("conversation not found")
	ErrConversationCancelled = errors.New("conversation is cancelled")
	ErrProviderFailed = errors.New("llm provider request failed")
	ErrProviderUnavailable = errors.New("llm provider not configured")
	ErrValidation    = errors.New("payload validation failed")
)

var CustomErrorType = map[error]int{
	ErrInternal:              http.StatusInternalServerError,
	ErrDatabase:              http.StatusInternalServerError,
	ErrBadRequest:            http.StatusBadRequest,
	ErrNotFound:              http.StatusNotFound,
	ErrConversationNotFound:  http.StatusNotFound,
	ErrConversationCancelled: http.StatusConflict,
	ErrProviderFailed:        http.StatusBadGateway,
	ErrProviderUnavailable:   http.StatusServiceUnavailable,
	ErrValidation:            http.StatusUnprocessableEntity,
}
