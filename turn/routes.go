package turn

import "github.com/recompgames/stars-recomp-go/engine"

// routeFleetFromPlanet sends a fleet from a planet to the one that the planet routes its fleets to
// (route_fleet_from_planet; also for new ships of the production). The fleet gets waypoint 1.
//
// TODO(P6.2): not ported yet; only the waypoint is there, without a warp.
func (y *year) routeFleetFromPlanet(f *engine.Fleet, p *engine.Planet) {
	target := p.RouteTarget&engine.TargetPlanetMask - 1
	at := y.Positions[target]
	f.Waypoints = append(f.Waypoints[:1], engine.Waypoint{X: at.X, Y: at.Y, TargetID: target, Flags: engine.TaskRoute | engine.WaypointPlanet | engine.WaypointNotDone})
}
