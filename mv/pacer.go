package mv

import "time"

// Pacer holds the throttle settings of a run. It lives for a whole run, so a
// later set starts at the pace that an earlier set settled on.
//
// The pace is adaptive. After ProbeAfter requests in a row without a
// throttle, the pace gets one step faster, down to MinPace. The step is
// Step or a 40th of the pace, so a slow pace comes down in hours, not days.
// A throttle makes the pace 15% slower (at least 2 seconds), and the pace
// that got the throttle is a floor for the hold: the pacer does not probe
// below it again until the hold ends.
//
// The pacer learns. A throttle soon after the last one is a strike: each
// strike adds one Hold to the hold (up to MaxHold) and one Step to the
// margin above the throttled pace (up to MaxMargin), so a pace that keeps
// getting throttled gets harder to reach again. A quiet stretch of 2 holds
// takes one strike away.
//
// The throttles of one block count one time: a throttle within BurstWindow
// of the last throttle waits, but does not slow the pace or add a strike.
// On 2026-12-04, 5 throttles in 3 minutes took the pace from 15 to 45
// seconds. On 2026-12-12, a block of 35 minutes with a throttle every few
// minutes still made 5 strikes, when the window started at the last counted
// throttle: the pace went from 15 to 41 seconds and the floor held for 4
// days. Master Vault limits the rate, not a count of pages, so a faster
// pace finishes the crawl sooner.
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
	// Hold is how long a pace that got a throttle stays a floor, at one
	// strike. MaxHold caps the hold.
	Hold    time.Duration
	MaxHold time.Duration
	// MaxMargin caps the margin of the floor above the throttled pace. At
	// one strike the margin is one Step.
	MaxMargin time.Duration
	// FirstBackoff is the first wait after a throttle. Each throttle in a row
	// doubles the wait, up to MaxBackoff. Master Vault sends no Retry-After
	// header, and a retry every minute kept a block for hours.
	FirstBackoff time.Duration
	// MaxBackoff caps one backoff wait.
	MaxBackoff time.Duration
	// BurstWindow is the time after a counted throttle in which a throttle
	// is part of the same block. Zero counts every throttle.
	BurstWindow time.Duration
	// Longest is the longest backoff wait of the run, for the logs.
	Longest time.Duration

	streak  int
	strikes int
	// last is the time of the last counted throttle, and lastAny of the last
	// throttle of a block.
	last       time.Time
	lastAny    time.Time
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
		MaxHold:      7 * 24 * time.Hour,
		MaxMargin:    4 * time.Second,
		FirstBackoff: 10 * time.Second,
		MaxBackoff:   time.Hour,
		BurstWindow:  10 * time.Minute,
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
	next := max(p.Pace-max(p.Step, p.Pace/40), p.Floor())
	if next >= p.Pace {
		return false
	}
	p.Pace = next
	return true
}

// Throttled slows the pace by 15%, at least 2 seconds, up to MaxPace,
// unless the throttle is in the BurstWindow of the last throttle. The pace
// that got the throttle, plus a margin, is a floor for the hold. The margin
// and the hold grow by one Step and one Hold with each strike.
func (p *Pacer) Throttled() {
	now := p.clock()
	inBlock := p.BurstWindow > 0 && !p.lastAny.IsZero() && now.Sub(p.lastAny) < p.BurstWindow
	p.lastAny = now
	p.streak = 0
	if inBlock {
		return
	}
	if !p.last.IsZero() && p.Hold > 0 {
		p.strikes = max(0, p.strikes-int(now.Sub(p.last)/(2*p.Hold)))
	}
	p.strikes = min(p.strikes+1, 16)
	p.last = now
	p.floor = p.Pace + min(p.Step*time.Duration(p.strikes), p.MaxMargin)
	p.floorUntil = now.Add(p.hold(p.strikes))
	p.Pace = min(max(p.Pace+2*time.Second, p.Pace*23/20), p.MaxPace)
}

// hold is how long the floor of a throttle at a count of strikes lasts.
func (p *Pacer) hold(strikes int) time.Duration {
	return min(p.Hold*time.Duration(max(strikes, 1)), p.MaxHold)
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

// throttle slows the pace on the first throttle of the request. It reports
// whether the pace changed.
func (b *backoff) throttle() bool {
	if b.throttled {
		return false
	}
	b.throttled = true
	b.p.Throttled()
	return true
}

// next returns the wait before the next retry, then doubles the wait up to
// MaxBackoff. It records the longest wait in the pacer.
func (b *backoff) next() time.Duration {
	w := b.wait
	b.p.Longest = max(b.p.Longest, w)
	b.wait = min(b.wait*2, b.p.MaxBackoff)
	return w
}

// Strikes returns the number of recent throttles that the pacer counts.
func (p *Pacer) Strikes() int { return p.strikes }

// PacerState is what a pacer learned. A crawler saves it and restores it
// after a restart: a restarted pacer at the start pace probed a pace that
// Master Vault had throttled, and got a block of 13 hours.
type PacerState struct {
	Pace       time.Duration `json:"pace"`
	Floor      time.Duration `json:"floor"`
	FloorUntil time.Time     `json:"floor_until"`
	Strikes    int           `json:"strikes"`
	// LastThrottle is the time of the last throttle.
	LastThrottle time.Time `json:"last_throttle"`
}

// State returns what the pacer learned.
func (p *Pacer) State() PacerState {
	return PacerState{
		Pace:         p.Pace,
		Floor:        p.floor,
		FloorUntil:   p.floorUntil,
		Strikes:      p.strikes,
		LastThrottle: p.last,
	}
}

// Restore sets what the pacer learned before. The pace stays between
// MinPace and MaxPace, and not below a floor that holds now. A floor ends no
// later than the hold of its strikes, so a state saved with a longer hold
// rule gets the current one.
func (p *Pacer) Restore(s PacerState) {
	p.floor = s.Floor
	p.strikes = min(max(s.Strikes, 0), 16)
	p.floorUntil = s.FloorUntil
	if !s.LastThrottle.IsZero() {
		p.floorUntil = minTime(s.FloorUntil, s.LastThrottle.Add(p.hold(p.strikes)))
	}
	p.last = s.LastThrottle
	p.lastAny = s.LastThrottle
	p.streak = 0
	if s.Pace > 0 {
		p.Pace = s.Pace
	}
	p.Pace = min(max(p.Pace, p.Floor()), p.MaxPace)
}

func minTime(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}
