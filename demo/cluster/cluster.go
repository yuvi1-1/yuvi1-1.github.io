// Package cluster runs five raftkv servers on a virtual clock so a web page
// can draw them. The servers are the real thing: the host, raft, kv and wal
// packages from github.com/yuvi1-1/raftkv, unchanged. Only the clock, the
// network and the disks are simulated, and everything is driven by one seed,
// so the same seed and the same clicks always give the same history.
package cluster

import (
	"container/heap"
	"fmt"
	"math/rand/v2"
	"strconv"

	"github.com/yuvi1-1/raftkv/host"
	"github.com/yuvi1-1/raftkv/kv"
	"github.com/yuvi1-1/raftkv/raft"
)

// Timings are in milliseconds of page time. They are far slower than a real
// cluster so that people can follow individual messages.
const (
	Nodes = 5

	tickEvery     = 110
	electionTicks = 10
	heartbeat     = 5
	minDelay      = 130
	maxDelay      = 380
	writeEvery    = 950
	retryAfter    = 1500
	restartAfter  = 11000
)

// Event is one thing that happened, in a form the page can draw.
type Event struct {
	Kind string // send, lost, state, crash, start, ack
	T    int64
	Node uint64 // sender, or the node the event is about
	To   uint64
	At   int64  // send: arrival time
	Msg  string // send: vote, beat, append, reply
	ID   int    // send, lost: message number
	Role string // state
	Term uint64 // state, send
}

type item struct {
	at  int64
	seq int
	fn  func()
}
type queue []*item

func (q queue) Len() int { return len(q) }
func (q queue) Less(i, j int) bool {
	return q[i].at < q[j].at || q[i].at == q[j].at && q[i].seq < q[j].seq
}
func (q queue) Swap(i, j int) { q[i], q[j] = q[j], q[i] }
func (q *queue) Push(x any)   { *q = append(*q, x.(*item)) }
func (q *queue) Pop() any     { o := *q; x := o[len(o)-1]; *q = o[:len(o)-1]; return x }

type node struct {
	id    uint64
	fs    *memFS
	h     *host.Host
	up    bool
	life  int // counts restarts, so work queued for an earlier life is dropped
	role  raft.StateType
	term  uint64
	drift float64
}

type write struct {
	seq    uint64
	target uint64
	sentAt int64
}

// Cluster is five servers and one client that writes and retries.
type Cluster struct {
	now    int64
	seq    int
	msgs   int
	q      queue
	rng    *rand.Rand
	nodes  [Nodes]*node
	events []Event

	pending *write
	nextSeq uint64
	acked   uint64

	applied map[uint64]string // log index -> command, from the first server to apply it
	broken  []string
}

// New starts a cluster from a seed.
func New(seed uint64) *Cluster {
	c := &Cluster{rng: rand.New(rand.NewPCG(seed, 1131)), applied: map[uint64]string{}}
	for i := range c.nodes {
		c.nodes[i] = &node{id: uint64(i + 1), fs: newMemFS()}
	}
	for _, n := range c.nodes {
		c.start(n)
	}
	c.after(writeEvery, c.writeNext)
	return c
}

func (c *Cluster) after(d int64, fn func()) {
	c.seq++
	heap.Push(&c.q, &item{c.now + d, c.seq, fn})
}

func (c *Cluster) emit(e Event) { e.T = c.now; c.events = append(c.events, e) }

// Advance moves the clock forward and returns what happened.
func (c *Cluster) Advance(ms int64) []Event {
	end := c.now + ms
	for len(c.q) > 0 && c.q[0].at <= end {
		it := heap.Pop(&c.q).(*item)
		c.now = it.at
		it.fn()
	}
	c.now = end
	ev := c.events
	c.events = nil
	return ev
}

func (c *Cluster) start(n *node) {
	n.life++
	life := n.life
	voters := raft.ConfState{Voters: []uint64{1, 2, 3, 4, 5}}
	h, err := host.Open(host.Config{
		ID: n.id, FS: n.fs, InitialConf: voters,
		Raft: raft.Config{
			ElectionTick: electionTicks, HeartbeatTick: heartbeat,
			PreVote: true, CheckQuorum: true, Rand: c.rng.IntN,
		},
		SnapshotEvery: 200,
		Send:          c.send,
		Reply:         func(tok any, r host.Reply) { c.reply(n, life, tok.(uint64), r) },
		OnApply:       func(e raft.Entry) { c.checkApply(n, e) },
	})
	if err != nil {
		panic(err)
	}
	n.h, n.up = h, true
	n.role, n.term = h.R.State(), h.R.Term()
	n.drift = 0.94 + c.rng.Float64()*0.12
	c.emit(Event{Kind: "start", Node: n.id, Term: n.term})
	c.after(c.rng.Int64N(tickEvery), func() { c.tick(n, life) })
	c.process(n)
}

func (c *Cluster) tick(n *node, life int) {
	if !n.up || n.life != life {
		return
	}
	n.h.Tick()
	c.process(n)
	c.after(int64(tickEvery*n.drift), func() { c.tick(n, life) })
}

func (c *Cluster) process(n *node) {
	if err := n.h.Process(); err != nil {
		panic(err)
	}
	if r, t := n.h.R.State(), n.h.R.Term(); r != n.role || t != n.term {
		n.role, n.term = r, t
		c.emit(Event{Kind: "state", Node: n.id, Role: r.String(), Term: t})
	}
}

func kindOf(m raft.Message) string {
	switch m.Type {
	case raft.MsgPreVote, raft.MsgVote:
		return "vote"
	case raft.MsgHeartbeat:
		return "beat"
	case raft.MsgApp:
		if len(m.Entries) == 0 {
			return "beat"
		}
		return "append"
	case raft.MsgSnap:
		return "append"
	case raft.MsgPreVoteResp, raft.MsgVoteResp:
		return "ballot"
	}
	return "reply"
}

func (c *Cluster) send(ms []raft.Message) {
	for _, m := range ms {
		m, to := m, c.nodes[m.To-1]
		d := minDelay + c.rng.Int64N(maxDelay-minDelay)
		c.msgs++
		id := c.msgs
		c.emit(Event{Kind: "send", Node: m.From, To: m.To, At: c.now + d, Msg: kindOf(m), ID: id, Term: m.Term})
		c.after(d, func() {
			if !to.up {
				c.emit(Event{Kind: "lost", ID: id, Node: m.From, To: m.To})
				return
			}
			to.h.Step(m)
			c.process(to)
		})
	}
}

// ---- client: one write at a time, retried with the same number until confirmed

func (c *Cluster) writeNext() {
	c.nextSeq++
	c.pending = &write{seq: c.nextSeq}
	c.submit()
}

func (c *Cluster) submit() {
	w := c.pending
	if w == nil {
		return
	}
	to := c.nodes[c.rng.IntN(Nodes)]
	if l := c.leader(); l != nil {
		to = l
	}
	w.sentAt = c.now
	sent := w.sentAt
	if to.up {
		s := strconv.FormatUint(w.seq, 10)
		to.h.Submit(kv.Command{ClientID: 1, Seq: w.seq, Op: kv.OpPut, Key: "k" + s, Value: []byte(s)}, w.seq)
		c.process(to)
	}
	c.after(retryAfter, func() {
		if c.pending == w && w.sentAt == sent {
			c.submit()
		}
	})
}

func (c *Cluster) reply(n *node, life int, seq uint64, r host.Reply) {
	if n.life != life || c.pending == nil || c.pending.seq != seq || r.Status != host.StatusOK {
		return // not the answer we are waiting for; the timer retries
	}
	c.pending = nil
	c.acked = seq
	c.emit(Event{Kind: "ack", Node: n.id})
	c.after(writeEvery, c.writeNext)
}

// ---- checks

// checkApply asserts Raft's state machine safety: no two servers ever apply
// different commands at the same position in the log.
func (c *Cluster) checkApply(n *node, e raft.Entry) {
	k := fmt.Sprintf("%d/%d/%x", e.Term, e.Type, e.Data)
	if first, ok := c.applied[e.Index]; !ok {
		c.applied[e.Index] = k
	} else if first != k {
		c.broken = append(c.broken, fmt.Sprintf("server %d applied a different entry at %d", n.id, e.Index))
	}
	delete(c.applied, e.Index-min(e.Index, 2000))
}

// Lost counts confirmed writes that the current leader does not have, either
// applied or still waiting in its log (Raft's leader completeness property).
func (c *Cluster) Lost() (lost uint64) {
	l := c.leader()
	if l == nil {
		return 0
	}
	waiting := map[string]bool{}
	for _, e := range l.h.R.EntriesFrom(l.h.SM.Applied() + 1) {
		if cmd, err := kv.DecodeCommand(e.Data); err == nil && len(e.Data) > 0 {
			waiting[cmd.Key] = true
		}
	}
	for s := uint64(1); s <= c.acked; s++ {
		k := strconv.FormatUint(s, 10)
		if r := l.h.SM.Get("k" + k); (!r.Found || string(r.Value) != k) && !waiting["k"+k] {
			lost++
		}
	}
	return lost
}

// Broken lists safety violations. It should always be empty.
func (c *Cluster) Broken() []string { return c.broken }

func (c *Cluster) leader() *node {
	var best *node
	for _, n := range c.nodes {
		if n.up && n.h.R.State() == raft.StateLeader && (best == nil || n.h.R.Term() > best.h.R.Term()) {
			best = n
		}
	}
	return best
}

// Status is what the page shows in words.
type Status struct {
	Now          int64
	Leader, Term uint64
	Up           int
	Acked        uint64
}

// Status reports the current state of the cluster.
func (c *Cluster) Status() Status {
	s := Status{Now: c.now, Acked: c.acked}
	if l := c.leader(); l != nil {
		s.Leader, s.Term = l.id, l.h.R.Term()
	}
	for _, n := range c.nodes {
		if n.up {
			s.Up++
		}
	}
	return s
}

// Crash stops a server and discards whatever it had not synced to disk. It
// restarts by itself after a while.
func (c *Cluster) Crash(id uint64) {
	n := c.nodes[id-1]
	if !n.up {
		return
	}
	n.up = false
	n.life++
	life := n.life
	n.h = nil
	n.fs.crash()
	c.emit(Event{Kind: "crash", Node: id})
	c.after(restartAfter, func() {
		if !n.up && n.life == life {
			c.start(n)
		}
	})
}

// Restart brings a crashed server back early.
func (c *Cluster) Restart(id uint64) {
	if n := c.nodes[id-1]; !n.up {
		c.start(n)
	}
}

// The opening is the history already on screen when the page loads: the first
// election, some writes, then the leader crashes and a new one takes over.
const (
	OpeningSeed  = 11
	openingCrash = 12600
	OpeningEnd   = 20000
)

// Opening replays the opening and returns the cluster at its end.
func Opening() (*Cluster, []Event) {
	c := New(OpeningSeed)
	ev := c.Advance(openingCrash)
	c.Crash(c.Status().Leader)
	return c, append(ev, c.Advance(OpeningEnd-openingCrash)...)
}

// Pack turns an event into the short array the page reads.
func (e Event) Pack() []any {
	return []any{e.Kind, e.T, e.Node, e.To, e.At, e.Msg, e.ID, e.Role, e.Term}
}
