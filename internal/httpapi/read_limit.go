package httpapi

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/auth"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/stats"
)

// The statistics routes (also open to share links) can each keep a database
// connection busy for many seconds. So only a few run at once per account and
// per share link, further ones wait, and some connections of the pool always
// stay free for login, the health check and the sync.
const (
	// at most; fewer when the pool is small, see newReadGate
	readsPerAccount   = 6
	readsPerShareLink = 3
	// connections of the pool the statistics routes leave free
	reservedConns = 4
	readWait      = 20 * time.Second
	readTimeout   = 30 * time.Second
	// writeGrace is how long, after the longest query, a client has to take
	// the answer.
	writeGrace = 30 * time.Second
)

// readGate counts the running statistics requests.
type readGate struct {
	all, guests chan struct{}
	// slots of one account (its share link included) and of one share link:
	// less than all and guests, so one of them never takes every slot
	account, link int

	mu     sync.Mutex
	perKey map[string]*keySlots
}

type keySlots struct {
	slots chan struct{}
	users int // requests waiting or running
}

func newReadGate(maxConns int) *readGate {
	all := max(maxConns-reservedConns, 2)
	guests := max(all/2, 1)
	return &readGate{all: make(chan struct{}, all), guests: make(chan struct{}, guests),
		account: max(min(readsPerAccount, all-2), 1), link: max(min(readsPerShareLink, guests-1), 1),
		perKey: map[string]*keySlots{}}
}

// use returns the slots of key and counts the request in. g.mu is held.
func (g *readGate) use(key string, limit int) chan struct{} {
	k := g.perKey[key]
	if k == nil {
		k = &keySlots{slots: make(chan struct{}, limit)}
		g.perKey[key] = k
	}
	k.users++
	return k.slots
}

// acquire waits for a slot until ctx ends and returns the function to free it.
func (g *readGate) acquire(ctx context.Context, id *auth.Identity) (func(), bool) {
	// An admin looking at an account spends its own slots. A share link has
	// fewer slots than its owner and counts towards the owner's too.
	account, link := id.User.ID, ""
	switch {
	case id.ViewedBy != nil:
		account = id.ViewedBy.ID
	case id.Guest:
		link = "share:" + id.User.ID
	}
	keys := []string{"user:" + account}

	// Always taken in this order (link, account, guests, all): no deadlock.
	g.mu.Lock()
	var chans []chan struct{}
	if link != "" {
		keys = append(keys, link)
		chans = append(chans, g.use(link, g.link))
	}
	chans = append(chans, g.use(keys[0], g.account))
	g.mu.Unlock()

	if link != "" {
		chans = append(chans, g.guests) // all share links together
	}
	chans = append(chans, g.all)
	held := 0
	release := func() {
		for _, c := range chans[:held] {
			<-c
		}
		g.mu.Lock()
		for _, key := range keys {
			k := g.perKey[key]
			if k.users--; k.users == 0 {
				delete(g.perKey, key)
			}
		}
		g.mu.Unlock()
	}
	for _, c := range chans {
		select {
		case c <- struct{}{}:
			held++
		case <-ctx.Done():
			release()
			return nil, false
		}
	}
	return release, true
}

// limitedRead runs h, a route that only reads statistics, with a slot.
func (rt *Router) limitedRead(w http.ResponseWriter, r *http.Request, id *auth.Identity, h HandlerFunc) error {
	return rt.withReadSlot(w, r, id, func(ctx context.Context) error {
		// The slot is held until the answer is out, so writing has a deadline
		// too: a client that reads nothing would keep the slot. No reset here:
		// the last bytes go out after the handler, and the server drops the
		// deadline after each answer.
		window := rt.WriteTimeout
		if window == 0 {
			window = rt.queryTimeout() + writeGrace
		}
		// fails only for writers without a connection (tests with a recorder)
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(window))
		return h(w, r.WithContext(ctx))
	})
}

func (rt *Router) queryTimeout() time.Duration {
	if rt.ReadTimeout == 0 {
		return readTimeout
	}
	return rt.ReadTimeout
}

// withReadSlot runs query with a slot of the gate and a context with the
// deadline of the statistics queries. The slot is free again on return: a
// route that does more than reading keeps only its queries in here.
func (rt *Router) withReadSlot(w http.ResponseWriter, r *http.Request, id *auth.Identity, query func(context.Context) error) error {
	rt.gateOnce.Do(func() {
		maxConns := 10
		if pool, ok := rt.Pool.(*pgxpool.Pool); ok {
			maxConns = int(pool.Config().MaxConns)
		}
		rt.gate = newReadGate(maxConns)
	})
	wait := rt.ReadWait
	if wait == 0 {
		wait = readWait
	}
	waiting, cancel := context.WithTimeout(r.Context(), wait)
	release, ok := rt.gate.acquire(waiting, id)
	cancel()
	if !ok {
		w.Header().Set("Retry-After", "5")
		return Errorf(http.StatusTooManyRequests, "TOO_MANY_REQUESTS", "too many statistics requests at once, try again")
	}
	defer release()
	ctx, cancel := context.WithTimeout(r.Context(), rt.queryTimeout())
	defer cancel()
	err := query(ctx)
	if errors.Is(err, context.DeadlineExceeded) && r.Context().Err() == nil {
		return Errorf(http.StatusServiceUnavailable, "QUERY_TIMEOUT", "the request took too long; try a shorter period")
	}
	if errors.Is(err, stats.ErrTooLarge) {
		return Errorf(http.StatusUnprocessableEntity, "ANSWER_TOO_LARGE", "too much data for one answer; choose a shorter period")
	}
	return err
}
