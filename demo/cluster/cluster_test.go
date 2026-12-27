package cluster

import (
	"encoding/json"
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"testing"
)

var update = flag.Bool("update", false, "rewrite raft/opening.json")

// The page draws opening.json before WebAssembly loads, then carries on from
// the same point, so the file has to match what the code produces.
func TestOpeningFileIsCurrent(t *testing.T) {
	const file = "../../raft/opening.json"
	_, ev := Opening()
	rows := make([][]any, len(ev))
	for i, e := range ev {
		rows[i] = e.Pack()
	}
	want, _ := json.Marshal(map[string]any{"now": OpeningEnd, "events": rows})
	if *update {
		if err := os.WriteFile(file, want, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := os.ReadFile(file); string(got) != string(want) {
		t.Fatal("raft/opening.json is out of date; run demo/build.sh")
	}
}

// Random crashes and restarts must never lose a confirmed write, and the
// cluster must recover once they stop.
func TestCrashesLoseNothing(t *testing.T) {
	for seed := uint64(0); seed < 150; seed++ {
		c := New(seed)
		r := rand.New(rand.NewPCG(seed, 7))
		for i := 0; i < 80; i++ {
			c.Advance(200 + r.Int64N(1500))
			id := 1 + r.Uint64N(Nodes)
			if r.IntN(3) == 0 {
				if l := c.Status().Leader; l != 0 {
					id = l
				}
			}
			if r.IntN(2) == 0 {
				c.Crash(id)
			} else {
				c.Restart(id)
			}
			if n := c.Lost(); n != 0 {
				t.Fatalf("seed %d: %d confirmed writes lost", seed, n)
			}
		}
		before := c.Status().Acked
		c.Advance(restartAfter + 20000)
		s := c.Status()
		if s.Up != Nodes || s.Leader == 0 || s.Acked <= before {
			t.Fatalf("seed %d: did not recover: %+v", seed, s)
		}
		if n := c.Lost(); n != 0 || len(c.Broken()) > 0 {
			t.Fatalf("seed %d: lost %d, broken %v", seed, n, c.Broken())
		}
	}
}

func TestSameSeedSameHistory(t *testing.T) {
	run := func() string {
		c := New(3)
		s := fmt.Sprint(c.Advance(9000))
		c.Crash(c.Status().Leader)
		return s + fmt.Sprint(c.Advance(20000))
	}
	if run() != run() {
		t.Fatal("two runs of the same seed differ")
	}
}

func TestNoQuorumNoWrites(t *testing.T) {
	c := New(1)
	c.Advance(9000)
	for id := uint64(1); id <= 3; id++ {
		c.Crash(id)
	}
	c.Advance(6000)
	a := c.Status()
	c.Advance(3000)
	if b := c.Status(); b.Leader != 0 || b.Acked != a.Acked {
		t.Fatalf("two of five servers made progress: %+v", b)
	}
}
