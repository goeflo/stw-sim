package control

import (
	"fmt"
	"sort"
	"sync"
)

// Control holds the mutable interlocking state for a Model.
type Control struct {
	mu sync.RWMutex
	m  *Model

	switches map[string]Position // current switch positions
	signals  map[string]Aspect   // current signal aspects
	routes   map[string]bool     // set routes
	owners   map[string]string   // area ID -> player ("" = automatic/unowned)
	lockedBy map[string]string   // switch ID -> route ID that locks it
}

// New creates a Control for the given model.
func New(m *Model) *Control {
	m.Index()
	c := &Control{
		m:        m,
		switches: map[string]Position{},
		signals:  map[string]Aspect{},
		routes:   map[string]bool{},
		owners:   map[string]string{},
		lockedBy: map[string]string{},
	}
	for _, s := range m.Switches {
		c.switches[s.ID] = Left
	}
	for _, s := range m.Signals {
		c.signals[s.ID] = Stop
	}
	for _, a := range m.Areas {
		c.owners[a.ID] = ""
	}
	return c
}

func (c *Control) requireOwner(areaID, player string) error {
	owner, ok := c.owners[areaID]
	if !ok {
		return fmt.Errorf("unbekannter Bereich %q", areaID)
	}
	if owner == "" {
		return fmt.Errorf("Bereich %q wird nicht von einem Spieler gesteuert (erst übernehmen)", areaID)
	}
	if owner != player {
		return fmt.Errorf("Bereich %q wird von %q gesteuert", areaID, owner)
	}
	return nil
}

// TakeControl lets a player take over an area.
func (c *Control) TakeControl(areaID, player string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	owner, ok := c.owners[areaID]
	if !ok {
		return fmt.Errorf("unbekannter Bereich %q", areaID)
	}
	if owner != "" && owner != player {
		return fmt.Errorf("Bereich %q bereits von %q gesteuert", areaID, owner)
	}
	c.owners[areaID] = player
	return nil
}

// ReleaseControl releases a player's control of an area.
func (c *Control) ReleaseControl(areaID, player string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.requireOwner(areaID, player); err != nil {
		return err
	}
	// release all set routes of the area
	if a, ok := c.m.Area(areaID); ok {
		for _, rid := range a.RouteIDs {
			if c.routes[rid] {
				c.releaseRouteLocked(rid)
			}
		}
	}
	c.owners[areaID] = ""
	return nil
}

// SetSwitch moves a switch unless it is locked by a set route.
func (c *Control) SetSwitch(areaID, swID, player string, pos Position) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.requireOwner(areaID, player); err != nil {
		return err
	}
	if pos != Left && pos != Right {
		return fmt.Errorf("ungültige Weichenstellung %q", pos)
	}
	if _, ok := c.m.Switch(swID); !ok {
		return fmt.Errorf("unbekannte Weiche %q", swID)
	}
	if rid, locked := c.lockedBy[swID]; locked {
		return fmt.Errorf("Weiche %q ist durch Fahrstraße %q verschlossen", swID, rid)
	}
	c.switches[swID] = pos
	return nil
}

// SetSignal sets a signal aspect (manual).
func (c *Control) SetSignal(areaID, sigID, player string, asp Aspect) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.requireOwner(areaID, player); err != nil {
		return err
	}
	if asp != Stop && asp != Go {
		return fmt.Errorf("ungültiger Signalbegriff %q", asp)
	}
	if _, ok := c.m.Signal(sigID); !ok {
		return fmt.Errorf("unbekanntes Signal %q", sigID)
	}
	c.signals[sigID] = asp
	return nil
}

// SetRoute sets a route: locks its switches, moves them to the required
// positions and sets the entry signal to go. Conflicts are rejected.
func (c *Control) SetRoute(areaID, routeID, player string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.requireOwner(areaID, player); err != nil {
		return err
	}
	r, ok := c.m.Route(routeID)
	if !ok {
		return fmt.Errorf("unbekannte Fahrstraße %q", routeID)
	}
	if r.AreaID != areaID {
		return fmt.Errorf("Fahrstraße %q gehört nicht zu Bereich %q", routeID, areaID)
	}
	if c.routes[routeID] {
		return fmt.Errorf("Fahrstraße %q ist bereits eingestellt", routeID)
	}
	// conflict check: every locked switch must be free
	for sw, pos := range r.Locks {
		if _, ok := c.m.Switch(sw); !ok {
			return fmt.Errorf("Fahrstraße %q verweist auf unbekannte Weiche %q", routeID, sw)
		}
		if rid, locked := c.lockedBy[sw]; locked {
			return fmt.Errorf("Konflikt: Weiche %q ist durch Fahrstraße %q verschlossen", sw, rid)
		}
		_ = pos
	}
	// apply
	for sw, pos := range r.Locks {
		c.switches[sw] = pos
		c.lockedBy[sw] = routeID
	}
	c.routes[routeID] = true
	if _, ok := c.m.Signal(r.Entry); ok {
		c.signals[r.Entry] = Go
	}
	if _, ok := c.m.Signal(r.Exit); ok {
		c.signals[r.Exit] = Stop
	}
	return nil
}

// ReleaseRoute releases a set route and its switch locks.
func (c *Control) ReleaseRoute(areaID, routeID, player string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.requireOwner(areaID, player); err != nil {
		return err
	}
	r, ok := c.m.Route(routeID)
	if !ok || r.AreaID != areaID {
		return fmt.Errorf("Fahrstraße %q nicht in Bereich %q", routeID, areaID)
	}
	if !c.routes[routeID] {
		return fmt.Errorf("Fahrstraße %q ist nicht eingestellt", routeID)
	}
	c.releaseRouteLocked(routeID)
	return nil
}

func (c *Control) releaseRouteLocked(routeID string) {
	r, ok := c.m.Route(routeID)
	if !ok {
		return
	}
	for sw := range r.Locks {
		if c.lockedBy[sw] == routeID {
			delete(c.lockedBy, sw)
		}
	}
	delete(c.routes, routeID)
	if _, ok := c.m.Signal(r.Entry); ok {
		c.signals[r.Entry] = Stop
	}
}

// AreaState is a snapshot of one control area.
type AreaState struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Owner    string            `json:"owner"`
	Switches map[string]string `json:"switches"`
	Signals  map[string]string `json:"signals"`
	Routes   []string          `json:"routes_set"`
}

// Snapshot is the full control state.
type Snapshot struct {
	Areas []AreaState `json:"areas"`
}

// Snapshot returns the current control state.
func (c *Control) Snapshot() Snapshot {
	c.mu.RLock()
	defer c.mu.RUnlock()
	var out Snapshot
	for _, a := range c.m.Areas {
		as := AreaState{ID: a.ID, Name: a.Name, Owner: c.owners[a.ID], Switches: map[string]string{}, Signals: map[string]string{}}
		for _, sw := range a.SwitchIDs {
			as.Switches[sw] = string(c.switches[sw])
		}
		for _, sg := range a.SignalIDs {
			as.Signals[sg] = string(c.signals[sg])
		}
		for _, rid := range a.RouteIDs {
			if c.routes[rid] {
				as.Routes = append(as.Routes, rid)
			}
		}
		sort.Strings(as.Routes)
		out.Areas = append(out.Areas, as)
	}
	return out
}

// Model returns the underlying model.
func (c *Control) Model() *Model { return c.m }

// Aspect returns the current aspect of a signal ("go"/"stop"). Unknown signals
// are reported as "go" so trains are not held by signals outside the model.
func (c *Control) Aspect(signalID string) string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if a, ok := c.signals[signalID]; ok {
		return string(a)
	}
	return string(Go)
}
