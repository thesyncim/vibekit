package ratelimit_test

import (
	"fmt"
	"time"

	"github.com/thesyncim/vibekit/ratelimit"
)

func ExampleLimiter() {
	var l ratelimit.Limiter
	const rate = 2 // 2 units per second, burst of 2
	t0 := int64(0)
	fmt.Println(l.Take(t0, 1, rate))
	fmt.Println(l.Take(t0, 1, rate))
	fmt.Println(l.Take(t0, 1, rate))
	fmt.Println(l.Take(t0+int64(500*time.Millisecond), 1, rate))
	// Output:
	// true
	// true
	// false
	// true
}

func ExampleBandwidth() {
	bw := ratelimit.NewBandwidth(1024, 512)
	fmt.Println(bw.Limit(), bw.Burst(), bw.ReadSize(4096))
	// Output:
	// 1024 512 512
}
