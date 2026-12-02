// Package osmrail builds a routable graph from OpenStreetMap railway data and
// provides shortest-path search on it. It is used by the import tools to route
// GTFS trips over the mapped track network.
package osmrail

import (
	"container/heap"
	"context"
	"os"
	"runtime"

	"github.com/goeflo/stw-sim/internal/geo"
	"github.com/paulmach/osm"
	"github.com/paulmach/osm/osmpbf"
)

// Edge is a directed graph edge to a neighbouring node.
type Edge struct {
	To     int64
	Meters float64
}

// Graph is an undirected rail graph keyed by OSM node IDs.
type Graph struct {
	Coords map[int64]geo.Point
	Adj    map[int64][]Edge

	Ways       int
	RailNodeID map[int64]bool
}

// Build scans a .osm.pbf file and builds a rail graph from all ways tagged
// railway=rail. Nodes are connected along each way.
func Build(pbfPath string) (*Graph, error) {
	f, err := os.Open(pbfPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	sc := osmpbf.New(context.Background(), f, runtime.NumCPU())
	defer sc.Close()

	allCoords := map[int64]geo.Point{}
	g := &Graph{
		Coords:     map[int64]geo.Point{},
		Adj:        map[int64][]Edge{},
		RailNodeID: map[int64]bool{},
	}

	for sc.Scan() {
		switch o := sc.Object().(type) {
		case *osm.Node:
			allCoords[int64(o.ID)] = geo.Point{Lat: o.Lat, Lon: o.Lon}
		case *osm.Way:
			if o.Tags.Find("railway") != "rail" {
				continue
			}
			g.Ways++
			for i, wn := range o.Nodes {
				id := int64(wn.ID)
				g.RailNodeID[id] = true
				if i == 0 {
					continue
				}
				prev := int64(o.Nodes[i-1].ID)
				// Coordinates may be missing if the node was clipped at the
				// extract boundary; skip such segments.
				pa, okA := allCoords[prev]
				pb, okB := allCoords[id]
				if !okA || !okB {
					continue
				}
				m := geo.Haversine(pa, pb)
				g.Adj[prev] = append(g.Adj[prev], Edge{To: id, Meters: m})
				g.Adj[id] = append(g.Adj[id], Edge{To: prev, Meters: m})
			}
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}

	for id := range g.RailNodeID {
		if p, ok := allCoords[id]; ok {
			g.Coords[id] = p
		}
	}
	return g, nil
}

// NodeCount returns the number of nodes that are part of the rail graph.
func (g *Graph) NodeCount() int { return len(g.Coords) }

// EdgeCount returns the number of undirected edges.
func (g *Graph) EdgeCount() int {
	n := 0
	for _, es := range g.Adj {
		n += len(es)
	}
	return n / 2
}

// NearestNode returns the rail node closest to p and the distance in metres.
func (g *Graph) NearestNode(p geo.Point) (int64, float64) {
	best := int64(0)
	bestD := 1e18
	for id, c := range g.Coords {
		if d := geo.Haversine(p, c); d < bestD {
			bestD, best = d, id
		}
	}
	return best, bestD
}

// LargestComponent returns the size of the largest connected component and a
// map from node ID to component ID.
func (g *Graph) LargestComponent() (int, map[int64]int) {
	comp := make(map[int64]int, len(g.Coords))
	sizes := []int{}
	visited := make(map[int64]bool, len(g.Coords))
	stack := []int64{}
	for id := range g.Coords {
		if visited[id] {
			continue
		}
		c := len(sizes)
		size := 0
		stack = stack[:0]
		stack = append(stack, id)
		visited[id] = true
		for len(stack) > 0 {
			cur := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			comp[cur] = c
			size++
			for _, e := range g.Adj[cur] {
				if !visited[e.To] {
					visited[e.To] = true
					stack = append(stack, e.To)
				}
			}
		}
		sizes = append(sizes, size)
	}
	largest := 0
	for _, s := range sizes {
		if s > largest {
			largest = s
		}
	}
	return largest, comp
}

// ShortestPath runs Dijkstra between from and to and returns the node sequence
// and its length in metres. ok is false if no path exists.
func (g *Graph) ShortestPath(from, to int64) ([]int64, float64, bool) {
	if _, ok := g.Coords[from]; !ok {
		return nil, 0, false
	}
	if _, ok := g.Coords[to]; !ok {
		return nil, 0, false
	}
	if from == to {
		return []int64{from}, 0, true
	}

	dist := map[int64]float64{from: 0}
	prev := map[int64]int64{}
	pq := &nodeHeap{}
	heap.Init(pq)
	heap.Push(pq, nodeItem{id: from, dist: 0})

	for pq.Len() > 0 {
		it := heap.Pop(pq).(nodeItem)
		if it.id == to {
			break
		}
		if it.dist > dist[it.id] {
			continue
		}
		for _, e := range g.Adj[it.id] {
			nd := it.dist + e.Meters
			if old, ok := dist[e.To]; !ok || nd < old {
				dist[e.To] = nd
				prev[e.To] = it.id
				heap.Push(pq, nodeItem{id: e.To, dist: nd})
			}
		}
	}

	d, ok := dist[to]
	if !ok {
		return nil, 0, false
	}
	path := []int64{to}
	for cur := to; cur != from; {
		p, ok := prev[cur]
		if !ok {
			return nil, 0, false
		}
		path = append(path, p)
		cur = p
	}
	for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
		path[i], path[j] = path[j], path[i]
	}
	return path, d, true
}

// --- priority queue ---

type nodeItem struct {
	id   int64
	dist float64
}

type nodeHeap []nodeItem

func (h nodeHeap) Len() int           { return len(h) }
func (h nodeHeap) Less(i, j int) bool { return h[i].dist < h[j].dist }
func (h nodeHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *nodeHeap) Push(x any)        { *h = append(*h, x.(nodeItem)) }
func (h *nodeHeap) Pop() any          { old := *h; n := len(old); it := old[n-1]; *h = old[:n-1]; return it }
