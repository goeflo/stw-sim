// Package route snaps stops to an OSM rail graph and caches shortest-path legs
// between stops, so trips can be mapped onto the track network efficiently.
package route

import (
	"github.com/goeflo/stw-sim/internal/geo"
	"github.com/goeflo/stw-sim/internal/osmrail"
)

// Leg is a routed connection between two graph nodes.
type Leg struct {
	Path   []int64
	Meters float64
}

// Router caches snapping and shortest-path legs against a graph.
type Router struct {
	g       *osmrail.Graph
	maxSnap float64
	snap    map[[2]int64]int64
	leg     map[[2]int64]Leg
	legOK   map[[2]int64]bool
	maxDist float64
}

// New creates a Router with the given maximum snap distance in metres.
func New(g *osmrail.Graph, maxSnapMeters float64) *Router {
	return &Router{
		g:       g,
		maxSnap: maxSnapMeters,
		snap:    map[[2]int64]int64{},
		leg:     map[[2]int64]Leg{},
		legOK:   map[[2]int64]bool{},
	}
}

func coordKey(p geo.Point) [2]int64 {
	return [2]int64{int64(p.Lat * 1e6), int64(p.Lon * 1e6)}
}

// Snap returns the nearest graph node to p if within the snap radius.
func (r *Router) Snap(p geo.Point) (int64, bool) {
	k := coordKey(p)
	if n, ok := r.snap[k]; ok {
		return n, n != 0
	}
	n, d := r.g.NearestNode(p)
	if d > r.maxSnap {
		r.snap[k] = 0
		return 0, false
	}
	r.snap[k] = n
	if d > r.maxDist {
		r.maxDist = d
	}
	return n, true
}

// Leg returns the shortest path between two nodes (cached).
func (r *Router) Leg(a, b int64) (Leg, bool) {
	k := [2]int64{a, b}
	if ok, done := r.legOK[k]; done {
		return r.leg[k], ok
	}
	path, m, ok := r.g.ShortestPath(a, b)
	if ok {
		r.leg[k] = Leg{Path: path, Meters: m}
	}
	r.legOK[k] = ok
	return r.leg[k], ok
}

// MaxSnapMeters is the largest distance observed while snapping.
func (r *Router) MaxSnapMeters() float64 { return r.maxDist }

// LegCount is the number of distinct cached stop pairs.
func (r *Router) LegCount() int { return len(r.legOK) }
