package pgstat_test

import (
	"fmt"
	"time"

	"github.com/thesyncim/vibekit/pgstat"
)

func ExampleRegistry() {
	reg := pgstat.New(pgstat.DefaultMaxEntries)
	reg.Record("app", "alice", "SELECT id FROM users WHERE id = 1", 2*time.Millisecond, 1)
	reg.Record("app", "alice", "SELECT id FROM users WHERE id = 99", 4*time.Millisecond, 1)
	snaps := reg.Snapshot()
	fmt.Printf("entries=%d calls=%d query=%q\n", len(snaps), snaps[0].Calls, snaps[0].Query)
	// Output:
	// entries=1 calls=2 query="SELECT id FROM users WHERE id = $?"
}
