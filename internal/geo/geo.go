// Package geo provides small geographic helpers shared by the import tools.
package geo

import (
	"fmt"
	"math"
	"strings"
)

// Point is a WGS84 coordinate.
type Point struct {
	Lat float64
	Lon float64
}

// Haversine returns the great-circle distance between a and b in metres.
func Haversine(a, b Point) float64 {
	const r = 6371000.0
	rad := math.Pi / 180
	dLat := (b.Lat - a.Lat) * rad
	dLon := (b.Lon - a.Lon) * rad
	la1 := a.Lat * rad
	la2 := b.Lat * rad
	h := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(la1)*math.Cos(la2)*math.Sin(dLon/2)*math.Sin(dLon/2)
	return 2 * r * math.Asin(math.Sqrt(h))
}

// BBox is a bounding box (min/max lat/lon).
type BBox struct {
	MinLat, MinLon, MaxLat, MaxLon float64
}

// Contains reports whether p lies inside the bounding box.
func (b BBox) Contains(p Point) bool {
	return p.Lat >= b.MinLat && p.Lat <= b.MaxLat && p.Lon >= b.MinLon && p.Lon <= b.MaxLon
}

// Round rounds v to the given number of decimals.
func Round(v float64, decimals int) float64 {
	p := math.Pow(10, float64(decimals))
	return math.Round(v*p) / p
}

// ParseBBox parses "minLat,minLon,maxLat,maxLon".
func ParseBBox(s string) (BBox, error) {
	var b BBox
	_, err := fmt.Sscanf(strings.ReplaceAll(s, " ", ""), "%f,%f,%f,%f",
		&b.MinLat, &b.MinLon, &b.MaxLat, &b.MaxLon)
	if err != nil {
		return b, fmt.Errorf("erwartet minLat,minLon,maxLat,maxLon: %w", err)
	}
	return b, nil
}

// PointSegDistM returns the distance in metres from p to the segment a–b and
// the fraction (0..1) of the closest point along the segment.
func PointSegDistM(p, a, b Point) (float64, float64) {
	latM := 110540.0
	lonM := 111320.0 * math.Cos(p.Lat*math.Pi/180)
	ax := (a.Lon - p.Lon) * lonM
	ay := (a.Lat - p.Lat) * latM
	bx := (b.Lon - p.Lon) * lonM
	by := (b.Lat - p.Lat) * latM
	dx := bx - ax
	dy := by - ay
	den := dx*dx + dy*dy
	var t float64
	if den > 1e-9 {
		t = -(ax*dx + ay*dy) / den
		if t < 0 {
			t = 0
		} else if t > 1 {
			t = 1
		}
	}
	return math.Hypot(ax+t*dx, ay+t*dy), t
}
