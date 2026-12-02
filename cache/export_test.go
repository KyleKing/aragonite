package cache

import "time"

func NewSizedDiskCache(dir string, maxBytes int64) *DiskCache {
	d := NewDiskCache(dir)
	d.maxBytes = maxBytes

	return d
}

//nolint:ireturn // T is the cache's own type parameter, not an abstraction leak
func PersistedStaleUsing[T any](
	d *DiskCache, c *TTLCache[T], upstream, key string, stamp Stamp,
) (T, time.Duration, bool) {
	return persistedStaleFrom(d, c, upstream, key, stamp)
}
