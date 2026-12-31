// Package command defines only the shared command log contract, not a business repository.
package command

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
)

type Log interface {
	// LockReplay serializes commands with the same scoped key until the transaction ends.
	LockReplay(context.Context, resource.Actor, string, string, string) ([]byte, error)
	SaveResult(context.Context, resource.Actor, string, string, string, []byte) error
	Audit(context.Context, resource.Actor, string, string) error
}

func Execute[T any](ctx context.Context, log Log, a resource.Actor, route, key string, input any, run func() (T, error)) (T, error) {
	var result T
	if strings.TrimSpace(key) == "" || len(key) > 128 {
		return result, resource.ErrInvalid
	}
	b, e := json.Marshal(input)
	if e != nil {
		return result, e
	}
	h := sha256.Sum256(b)
	hash := hex.EncodeToString(h[:])
	previous, e := log.LockReplay(ctx, a, route, key, hash)
	if e != nil {
		return result, e
	}
	if previous != nil {
		e = json.Unmarshal(previous, &result)
		return result, e
	}
	result, e = run()
	if e != nil {
		return result, e
	}
	b, e = json.Marshal(result)
	if e != nil {
		return result, e
	}
	e = log.SaveResult(ctx, a, route, key, hash, b)
	return result, e
}
