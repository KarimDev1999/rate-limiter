package benchmarks

import (
	"testing"
	"time"

	"rate-limiter/internal/domain"
	"rate-limiter/internal/infrastructure/store"
)

func BenchmarkFixedWindow(b *testing.B) {
	memStore := store.NewMemoryStore()
	rule := domain.Rule{
		Name:      "bench",
		Limit:     1000000,
		Window:    time.Minute,
		Algorithm: domain.FixedWindow,
	}

	b.ResetTimer()
	b.ReportAllocs()

	b.RunParallel(func(pb *testing.PB) {
		i := int64(0)
		for pb.Next() {
			key := "user:" + itoa(i)
			memStore.Check(key, rule, time.Now(), 1)
			i++
		}
	})
}

func BenchmarkSlidingWindow(b *testing.B) {
	memStore := store.NewMemoryStore()
	rule := domain.Rule{
		Name:      "bench",
		Limit:     1000000,
		Window:    time.Minute,
		Algorithm: domain.SlidingWindow,
	}

	b.ResetTimer()
	b.ReportAllocs()

	b.RunParallel(func(pb *testing.PB) {
		i := int64(0)
		for pb.Next() {
			key := "user:" + itoa(i)
			memStore.Check(key, rule, time.Now(), 1)
			i++
		}
	})
}

func BenchmarkTokenBucket(b *testing.B) {
	memStore := store.NewMemoryStore()
	rule := domain.Rule{
		Name:      "bench",
		Limit:     1000000,
		Window:    time.Second,
		Algorithm: domain.TokenBucket,
	}

	b.ResetTimer()
	b.ReportAllocs()

	b.RunParallel(func(pb *testing.PB) {
		i := int64(0)
		for pb.Next() {
			key := "user:" + itoa(i)
			memStore.Check(key, rule, time.Now(), 1)
			i++
		}
	})
}

func BenchmarkFixedWindowContended(b *testing.B) {
	memStore := store.NewMemoryStore()
	rule := domain.Rule{
		Name:      "bench",
		Limit:     1000000,
		Window:    time.Minute,
		Algorithm: domain.FixedWindow,
	}

	b.ResetTimer()
	b.ReportAllocs()

	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			memStore.Check("user:single", rule, time.Now(), 1)
		}
	})
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = '0' + byte(n%10)
		n /= 10
	}
	return string(buf[i:])
}
