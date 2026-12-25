package client

import (
	"slices"

	"github.com/recompgames/stars-recomp-go/engine"
)

// MostWaypoints is how many waypoints a fleet can have; for one more there is the message TextTooManyWaypoints.
const (
	MostWaypoints        = engine.MaxWaypoints
	TextTooManyWaypoints = 1287
)

// place of a waypoint.
func place(w *engine.Waypoint) engine.Point { return engine.Point{X: w.X, Y: w.Y} }

// HitID is the id that a waypoint needs of the thing that was hit.
func (c *Client) HitID(h *Hit) uint16 {
	switch h.First {
	case NearPlanets:
		return h.Planet
	case NearFleets:
		return c.Game.Fleets[h.Fleet].ID
	case NearMapObjects:
		return c.Game.MapObjects[h.Object].IDKind
	}
	return h.Waypoint
}

func setTarget(w *engine.Waypoint, at engine.Point, kind, id uint16) {
	const kindShift = 8
	w.X, w.Y, w.TargetID = at.X, at.Y, id
	w.Flags = w.Flags&^engine.WaypointTargetMask | kind<<kindShift&engine.WaypointTargetMask
}

// writeFleet writes the copy of the commanded fleet back.
func (c *Client) writeFleet() { c.SetFleet(&c.Fleet) }

// AddWaypoint gives the commanded fleet a waypoint behind the selected one, at a place or at the thing found near it
// (add_waypoint_at). It answers false when the place is that of the waypoint before or behind it, or when the fleet
// has as many waypoints as it can have.
func (c *Client) AddWaypoint(at engine.Point) bool {
	const nearPixels = 20
	hit := c.Nearest(at, NearAll)
	dx, dy := int16(at.X-hit.At.X), int16(at.Y-hit.At.Y)
	reach := PixelsToMap(c.Zoom, nearPixels)
	if int32(dx)*int32(dx)+int32(dy)*int32(dy) > int32(reach*reach) {
		hit = Hit{At: at, First: NearWaypoints, Kinds: NearWaypoints, Planet: None, Fleet: None, Waypoint: c.Waypoint + 1, Object: hit.Object}
	}
	return c.addWaypoint(hit)
}

// AddWaypointTo is AddWaypoint without looking around: the waypoint leads to a thing of Targets for its place, or with
// Kind 0 to the place alone.
func (c *Client) AddWaypointTo(at engine.Point, t Thing) bool {
	hit := c.Nearest(at, NearAll|NearExact)
	if hit.First == 0 {
		hit.At, hit.First, hit.Waypoint = at, NearWaypoints, c.Waypoint+1
	}
	if !c.addWaypoint(hit) {
		return false
	}
	c.SetTarget(t)
	return true
}

func (c *Client) addWaypoint(hit Hit) bool {
	const forever = 5
	f, selected := &c.Fleet, int(c.Waypoint)
	if len(f.Waypoints) == MostWaypoints {
		if c.Notify != nil {
			c.Notify(TextTooManyWaypoints, MostWaypoints-1)
		}
		return false
	}
	if c.waypointAt(selected) == hit.At || selected+1 < len(f.Waypoints) && c.waypointAt(selected+1) == hit.At {
		return false
	}
	added := f.Waypoints[selected]
	setTarget(&added, hit.At, hit.First, c.HitID(&hit))
	f.Waypoints = slices.Insert(f.Waypoints, selected+1, added)
	f.Waypoints[selected+1].SetWarp(c.legWarp(selected + 1))
	hit.First, hit.Waypoint = NearWaypoints, uint16(selected+1)
	hit.Kinds |= NearWaypoints
	c.writeFleet()
	// Laying mines without an end stops now that the route goes on from there.
	if before := &f.Waypoints[selected]; before.Task() == engine.TaskLayMines && before.Orders[0] == forever {
		before.Orders = [5]uint16{}
		before.SetTask(engine.TaskNone)
		c.writeFleet()
	}
	c.SelectPlace(hit, true)
	return true
}

// CanDrag tells whether there is a waypoint of the commanded fleet at a place that can be dragged. The place where
// the fleet is does not count unless its route comes back to it.
func (c *Client) CanDrag(at engine.Point) bool {
	if !c.HasFleet() {
		return false
	}
	hit := c.Nearest(at, NearAll|NearOnly)
	return hit.Kinds&NearWaypoints != 0 && (hit.At != c.At || c.laterWaypointAt(hit.At) < len(c.Fleet.Waypoints))
}

// laterWaypointAt is the number of the waypoint, from the second on, at a place, or the number of waypoints.
func (c *Client) laterWaypointAt(at engine.Point) int {
	n := 1
	for n < len(c.Fleet.Waypoints) && c.waypointAt(n) != at {
		n++
	}
	return n
}

// Grab begins to drag a waypoint: at the place where the fleet is the later waypoint there is the one.
func (c *Client) Grab() {
	if c.Waypoint == 0 {
		c.SelectWaypoint(uint16(c.laterWaypointAt(engine.Point{X: c.Fleet.X, Y: c.Fleet.Y})))
	}
}

// Drop is the place where the selected waypoint is dropped: what is near it, or with exact only what is there.
func (c *Client) Drop(at engine.Point, exact bool) Hit {
	how := uint16(NearOnly)
	if exact {
		how = NearExact
	}
	hit := c.Nearest(at, NearAll|how)
	if hit.First == 0 {
		hit.At, hit.First, hit.Waypoint = at, NearWaypoints, c.Waypoint
	}
	return hit
}

// OnNeighbour tells whether a waypoint would be dropped on the one before it or behind it. The program then asks
// (text 97) and calls DeleteWaypoint, with goBack = onBefore.
func (c *Client) OnNeighbour(hit Hit) (onBefore, onNext bool) {
	n := int(c.Waypoint)
	if hit.At == c.waypointAt(n-1) {
		return true, false
	}
	return false, n+1 < len(c.Fleet.Waypoints) && hit.At == c.waypointAt(n+1)
}

// MoveWaypoint gives the selected waypoint the place and the target of a hit of Drop.
func (c *Client) MoveWaypoint(hit Hit) {
	w := &c.Fleet.Waypoints[c.Waypoint]
	setTarget(w, hit.At, hit.First, c.HitID(&hit))
	w.SetWarp(c.legWarp(int(c.Waypoint)))
	c.writeFleet()
	hit.Waypoint = c.Waypoint
	hit.Kinds |= NearWaypoints
	c.SelectPlace(hit, true)
}

// DeleteWaypoint deletes the selected waypoint, and the next one too when the fleet would then go from a place to the
// same place. goBack selects the waypoint before it, else the one that followed. Waypoint 0 stays.
func (c *Client) DeleteWaypoint(goBack bool) bool {
	f, n := &c.Fleet, int(c.Waypoint)
	if !c.HasFleet() || len(f.Waypoints) < 2 || n == 0 {
		return false
	}
	f.Waypoints = slices.Delete(f.Waypoints, n, n+1)
	n--
	if n+1 < len(f.Waypoints) && c.waypointAt(n+1) == c.waypointAt(n) {
		f.Waypoints = slices.Delete(f.Waypoints, n+1, n+2)
	}
	if !goBack && n+1 < len(f.Waypoints) {
		n++
	}
	c.Waypoint = uint16(n)
	c.writeFleet()
	c.SelectPlace(c.Nearest(c.waypointAt(n), NearAll|NearExact), true)
	return true
}

// ChangeWarp makes the selected waypoint, or the first one behind the fleet, faster or slower.
func (c *Client) ChangeWarp(by int) bool {
	n := max(int(int16(c.Waypoint)), 1)
	if !c.HasFleet() || n >= len(c.Fleet.Waypoints) {
		return false
	}
	w := &c.Fleet.Waypoints[n]
	warp := int(w.Warp()) + by
	if warp < 0 || warp > engine.WarpStargate {
		return false
	}
	w.SetWarp(uint16(warp))
	c.writeFleet()
	return true
}

// Aim sets the planet to which the mass driver of the commanded planet shoots, or with route the one to which its new
// ships go. The planet itself stands for none.
func (c *Client) Aim(planet uint16, route bool) {
	aim := &c.Planet.DriverTarget
	if route {
		aim = &c.Planet.RouteTarget
	}
	*aim &^= engine.TargetPlanetMask
	if planet != c.Planet.ID {
		*aim |= (planet + 1) & engine.TargetPlanetMask
	}
	c.SetPlanet(&c.Planet)
}

// SetDriverWarp sets how fast the mass driver of the commanded planet throws packets.
func (c *Client) SetDriverWarp(warp uint16) {
	c.Planet.DriverTarget = c.Planet.DriverTarget&^engine.TargetWarpMask | (warp-engine.TargetWarpBase)<<engine.TargetWarpShift&engine.TargetWarpMask
	c.SetPlanet(&c.Planet)
}

// legWarp is the warp that a new leg to waypoint n of the commanded fleet gets.
func (c *Client) legWarp(n int) uint16 {
	return uint16(c.Game.OptimalWarp(&c.Fleet, n, &c.Fleet, c.Player, false))
}
