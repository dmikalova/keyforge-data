package mv

import "time"

// Pacer holds the throttle settings of a run. It lives for a whole run, so a
// later set starts at the pace that an earlier set settled on.
//
// The pace is adaptive. After ProbeAfter requests in a row without a
// throttle, the pace gets one Step faster, down to MinPace. A throttle makes
// it a quarter slower (at least 2 seconds), and the pace that got the
// throttle is a floor for Hold: the pacer does not probe below it again
// until Hold ends. Master Vault limits the rate, not a count of pages, so
// a faster pace finishes the crawl sooner.
type Pacer struct {
	// Pace is the time from the start of one request to the start of the
	// next.
	Pace time.Duration
	// MinPace and MaxPace bound Pace.
	MinPace time.Duration
	MaxPace time.Duration
	// Step is how much faster the pace gets after ProbeAfter requests in a
	// row without a throttle.
	Step       time.Duration
	ProbeAfter int
	// Hold is how long a pace that got a throttle stays a floor.
	Hold time.Duration
	// FirstBackoff is the first wait after a throttle. Each throttle in a row
	// doubles the wait, up to MaxBackoff. Master Vault sends no Retry-After
	// header, and a retry every minute kept a block for hours.
	FirstBackoff time.Duration
	// MaxBackoff caps one backoff wait.
	MaxBackoff time.Duration
	// Longest is the longest backoff wait of the run, for the logs.
	Longest time.Duration

	streak     int
	floor      time.Duration
	floorUntil time.Time
	now        func() time.Time
}

// NewPacer returns a pacer with the polite start values. A pace of about 10
// seconds read 240 feed pages an hour for 8 hours without a throttle. A pace
// of 1 second got a throttle after 23 pages. The pacer probes the paces
// between them.
func NewPacer() *Pacer {
	return &Pacer{
		Pace:         10 * time.Second,
		MinPace:      3 * time.Second,
		MaxPace:      time.Minute,
		Step:         250 * time.Millisecond,
		ProbeAfter:   50,
		Hold:         6 * time.Hour,
		FirstBackoff: 10 * time.Second,
		MaxBackoff:   time.Hour,
	}
}

func (p *Pacer) clock() time.Time {
	if p.now != nil {
		return p.now()
	}
	return time.Now()
}

// Floor returns the slowest pace that the pacer must not probe below now.
func (p *Pacer) Floor() time.Duration {
	if p.floor > 0 && p.clock().Before(p.floorUntil) {
		return max(p.floor, p.MinPace)
	}
	return p.MinPace
}

// Succeeded counts a request that got an answer without a throttle. It
// reports whether the pace got faster.
func (p *Pacer) Succeeded() bool {
	p.streak++
	if p.streak < p.ProbeAfter {
		return false
	}
	p.streak = 0
	next := max(p.Pace-p.Step, p.Floor())
	if next >= p.Pace {
		return false
	}
	p.Pace = next
	return true
}

// Throttled slows the pace by a quarter, at least 2 seconds, up to MaxPace.
// The pace that got the throttle, plus one Step, is a floor for Hold.
func (p *Pacer) Throttled() {
	p.streak = 0
	p.floor = p.Pace + p.Step
	p.floorUntil = p.clock().Add(p.Hold)
	p.Pace = min(max(p.Pace+2*time.Second, p.Pace*5/4), p.MaxPace)
}

// backoff is the retry state of one request.
type backoff struct {
	p    *Pacer
	wait time.Duration
	// throttled is true after the first throttle of the request. A block
	// throttles every retry, and only the first one slows the pace.
	throttled bool
}

func (p *Pacer) backoff() *backoff {
	return &backoff{p: p, wait: p.FirstBackoff}
}

// throttle slows the pace on the first throttle of the request.
func (b *backoff) throttle() {
	if !b.throttled {
		b.throttled = true
		b.p.Throttled()
	}
}

// next returns the wait before the next retry, then doubles the wait up to
// MaxBackoff. It records the longest wait in the pacer.
func (b *backoff) next() time.Duration {
	w := b.wait
	b.p.Longest = max(b.p.Longest, w)
	b.wait = min(b.wait*2, b.p.MaxBackoff)
	return w
}
