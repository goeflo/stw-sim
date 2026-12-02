// Package engine runs the simulation continuously: a tick loop advances a
// simulated clock and moves trains along their routes according to the
// timetable, independent of any player. State is exposed through snapshots
// and a simple publish/subscribe channel.
package engine

import (
	"context"
	"sync"
	"time"

	"github.com/goeflo/stw-sim/internal/control"
	"github.com/goeflo/stw-sim/internal/geo"
	"github.com/goeflo/stw-sim/internal/sim"
)

// Config configures an Engine.
type Config struct {
	DataSource  sim.DataSource
	BBox        geo.BBox
	Date        string
	MaxSnap     int
	StartTime   int           // simulated start time in seconds
	Speed       float64       // simulated seconds per real second
	Tick        time.Duration // real-time tick interval
	ControlPath string        // optional interlocking model (JSON)
}

// Engine is a running simulation.
type Engine struct {
	cfg   Config
	trajs []sim.Trajectory
	load  sim.BuildStats
	ctl   *control.Control

	mu      sync.RWMutex
	simTime float64
	speed   float64
	running bool
	subs    map[int]chan sim.Snapshot
	nextSub int
	ticks   uint64
}

// New builds the trajectories and returns an Engine ready to run.
func New(cfg Config) (*Engine, error) {
	if cfg.Tick <= 0 {
		cfg.Tick = time.Second
	}
	if cfg.Speed <= 0 {
		cfg.Speed = 1
	}
	trajs, st, err := sim.Build(cfg.DataSource, sim.Options{BBox: cfg.BBox, MaxSnap: cfg.MaxSnap, Date: cfg.Date})
	if err != nil {
		return nil, err
	}
	e := &Engine{
		cfg:     cfg,
		trajs:   trajs,
		load:    st,
		simTime: float64(cfg.StartTime),
		speed:   cfg.Speed,
		subs:    map[int]chan sim.Snapshot{},
	}
	if cfg.ControlPath != "" {
		m, err := control.LoadModel(cfg.ControlPath)
		if err != nil {
			return nil, err
		}
		e.ctl = control.New(m)
	}
	return e, nil
}

// Control returns the control layer, or nil if no model was loaded.
func (e *Engine) Control() *control.Control { return e.ctl }

// Trains returns the number of routed trains.
func (e *Engine) Trains() int { return len(e.trajs) }

// Load returns the build statistics.
func (e *Engine) Load() sim.BuildStats { return e.load }

// SimTime returns the current simulated time in seconds.
func (e *Engine) SimTime() float64 {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.simTime
}

// SetSpeed sets the time factor (simulated seconds per real second).
func (e *Engine) SetSpeed(f float64) {
	e.mu.Lock()
	e.speed = f
	e.mu.Unlock()
}

// Snapshot returns the current train positions.
func (e *Engine) Snapshot() sim.Snapshot {
	e.mu.RLock()
	t := int(e.simTime)
	e.mu.RUnlock()
	return sim.SnapshotAt(e.trajs, t)
}

// ActiveCount returns the number of trains currently running.
func (e *Engine) ActiveCount() int {
	e.mu.RLock()
	t := int(e.simTime)
	e.mu.RUnlock()
	n := 0
	for i := range e.trajs {
		if e.trajs[i].Active(t) {
			n++
		}
	}
	return n
}

// Subscribe returns a channel that receives a snapshot on every tick.
func (e *Engine) Subscribe() (<-chan sim.Snapshot, func()) {
	e.mu.Lock()
	id := e.nextSub
	e.nextSub++
	ch := make(chan sim.Snapshot, 1)
	e.subs[id] = ch
	e.mu.Unlock()
	return ch, func() {
		e.mu.Lock()
		delete(e.subs, id)
		e.mu.Unlock()
	}
}

// Run advances the simulation until ctx is cancelled.
func (e *Engine) Run(ctx context.Context) error {
	e.mu.Lock()
	e.running = true
	e.mu.Unlock()
	defer func() {
		e.mu.Lock()
		e.running = false
		e.mu.Unlock()
	}()

	ticker := time.NewTicker(e.cfg.Tick)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			e.Step(e.cfg.Tick)
		}
	}
}

// Step advances the simulated clock by one real-time duration.
func (e *Engine) Step(d time.Duration) {
	e.mu.Lock()
	e.simTime += d.Seconds() * e.speed
	e.ticks++
	t := int(e.simTime)
	snap := sim.SnapshotAt(e.trajs, t)
	subs := make([]chan sim.Snapshot, 0, len(e.subs))
	for _, ch := range e.subs {
		subs = append(subs, ch)
	}
	e.mu.Unlock()

	for _, ch := range subs {
		select {
		case ch <- snap:
		default: // drop if the subscriber is slow
		}
	}
}

// Ticks returns how many ticks have been processed.
func (e *Engine) Ticks() uint64 {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.ticks
}
