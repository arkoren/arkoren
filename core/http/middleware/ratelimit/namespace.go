package ratelimit

import (
	"strconv"
	"time"

	"arkoren.dev/core/service/cache"
)

// counterKey joins the literal client and epoch index with the namespace's
// separator. Counter retention is supplied atomically by the window operation.
func counterKey(space cache.Namespace[int64], client string, index int64) cache.Key[int64] {
	return space.Key(client + space.Separator() + strconv.FormatInt(index, 10))
}

// deniedMarker shares the counter's literal identity and two-window retention.
func deniedMarker(current cache.Key[int64], separator string, length time.Duration) cache.Key[bool] {
	return cache.NewKey[bool](current.Name()+separator+"denied", {
		TTL: 2 * length,
	})
}
