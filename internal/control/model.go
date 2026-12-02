// Package control implements the control layer: switches, signals and routes
// (Fahrstraßen) as commands, with locking/validation and player takeover of
// control areas.
package control

import (
	"encoding/json"
	"fmt"
	"os"
)

// Position is a switch position.
type Position string

// Switch positions.
const (
	Left  Position = "left"
	Right Position = "right"
)

// Aspect is a signal aspect.
type Aspect string

// Signal aspects.
const (
	Stop Aspect = "stop"
	Go   Aspect = "go"
)

// Switch is a track switch.
type Switch struct {
	ID   string  `json:"id"`
	Lat  float64 `json:"lat"`
	Lon  float64 `json:"lon"`
	Name string  `json:"name,omitempty"`
}

// Signal is a railway signal.
type Signal struct {
	ID   string  `json:"id"`
	Kind string  `json:"kind,omitempty"` // main / distant / combined
	Lat  float64 `json:"lat"`
	Lon  float64 `json:"lon"`
	Name string  `json:"name,omitempty"`
}

// Route (Fahrstraße) locks a set of switches in required positions and sets an
// entry/exit signal.
type Route struct {
	ID     string              `json:"id"`
	Name   string              `json:"name,omitempty"`
	AreaID string              `json:"area_id"`
	Entry  string              `json:"entry_signal"`
	Exit   string              `json:"exit_signal"`
	Locks  map[string]Position `json:"locks"`
}

// Area is a control area (Stellwerk / Kontrollbereich).
type Area struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	SwitchIDs []string `json:"switch_ids"`
	SignalIDs []string `json:"signal_ids"`
	RouteIDs  []string `json:"route_ids"`
}

// Model is the static interlocking configuration.
type Model struct {
	Areas    []Area   `json:"areas"`
	Switches []Switch `json:"switches"`
	Signals  []Signal `json:"signals"`
	Routes   []Route  `json:"routes"`
	Note     string   `json:"note,omitempty"`

	swByID    map[string]*Switch
	sigByID   map[string]*Signal
	routeByID map[string]*Route
	areaByID  map[string]*Area
}

// Index builds lookup maps; call after loading or constructing a Model.
func (m *Model) Index() {
	m.swByID = map[string]*Switch{}
	m.sigByID = map[string]*Signal{}
	m.routeByID = map[string]*Route{}
	m.areaByID = map[string]*Area{}
	for i := range m.Switches {
		m.swByID[m.Switches[i].ID] = &m.Switches[i]
	}
	for i := range m.Signals {
		m.sigByID[m.Signals[i].ID] = &m.Signals[i]
	}
	for i := range m.Routes {
		m.routeByID[m.Routes[i].ID] = &m.Routes[i]
	}
	for i := range m.Areas {
		m.areaByID[m.Areas[i].ID] = &m.Areas[i]
	}
}

// Switch returns a switch by ID.
func (m *Model) Switch(id string) (*Switch, bool) { s, ok := m.swByID[id]; return s, ok }

// Signal returns a signal by ID.
func (m *Model) Signal(id string) (*Signal, bool) { s, ok := m.sigByID[id]; return s, ok }

// Route returns a route by ID.
func (m *Model) Route(id string) (*Route, bool) { r, ok := m.routeByID[id]; return r, ok }

// Area returns an area by ID.
func (m *Model) Area(id string) (*Area, bool) { a, ok := m.areaByID[id]; return a, ok }

// LoadModel reads a model from a JSON file.
func LoadModel(path string) (*Model, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m Model
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("parse model: %w", err)
	}
	m.Index()
	return &m, nil
}

// SaveModel writes a model as indented JSON.
func SaveModel(path string, m *Model) error {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}
