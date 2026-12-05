package api

import (
	"net/http"

	"github.com/sethiaeeshaan/idempotent-wallet-service/internal/store"
)

type handler struct {
	store *store.Store
}

type depositRequest struct {
	Amount *int64 `json:"amount"`
}

type transferRequest struct {
	From   *int64 `json:"from"`
	To     *int64 `json:"to"`
	Amount *int64 `json:"amount"`
}

type statusWriter struct {
	http.ResponseWriter
	status int
}
