package turn

import "github.com/recompgames/stars-recomp-go/engine"

// patrol: a fleet on patrol gets a waypoint at an enemy fleet that is near enough; its owner's file has just been marked (patrol, add_chase and find_prey in save_game.c).
//
// TODO(P6.2): not ported yet.
func (y *year) patrol(player uint16, f *engine.Fleet) {}
