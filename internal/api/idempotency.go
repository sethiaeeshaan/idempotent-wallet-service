package api

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"unicode/utf8"

	"github.com/sethiaeeshaan/idempotent-wallet-service/internal/store"
)

var errInvalidKey = errors.New("invalid idempotency key")

func respondToPost[T any](h handler, w http.ResponseWriter, r *http.Request, request any, status int, work func(*store.Tx) (T, error)) {
	keys := r.Header.Values("Idempotency-Key")
	if len(keys) == 0 {
		respondInTx(h, w, r, status, work)
		return
	}
	if len(keys) != 1 || keys[0] == "" || !utf8.ValidString(keys[0]) || utf8.RuneCountInString(keys[0]) > 255 {
		writeError(w, errInvalidKey)
		return
	}
	key := keys[0]
	body, err := json.Marshal(request)
	if err != nil {
		writeError(w, err)
		return
	}
	digest := sha256.Sum256(append([]byte(r.Method+" "+r.URL.Path+"\n"), body...))
	hash := hex.EncodeToString(digest[:])

	ctx := r.Context()
	var response store.KeyRecord
	var replay bool
	for attempt := range 2 {
		err = h.store.InTx(ctx, func(tx *store.Tx) error {
			rec, terr := tx.LookupKey(ctx, key)
			if terr != nil {
				return terr
			}
			if rec != nil {
				if rec.Hash != hash {
					return store.ErrKeyReused
				}
				response, replay = *rec, true
				return nil
			}
			result, terr := work(tx)
			if terr != nil {
				return terr
			}
			encoded, terr := json.Marshal(result)
			if terr != nil {
				return terr
			}
			response = store.KeyRecord{Hash: hash, Status: status, Body: append(encoded, '\n')}
			return tx.SaveKey(ctx, key, response)
		})
		if attempt == 0 && errors.Is(err, store.ErrKeyExists) {
			continue
		}
		break
	}
	if err != nil {
		writeError(w, err)
		return
	}
	if replay {
		w.Header().Set("Idempotent-Replayed", "true")
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(response.Status)
	if _, err := w.Write(response.Body); err != nil {
		slog.Error("write response", "error", err)
	}
}
