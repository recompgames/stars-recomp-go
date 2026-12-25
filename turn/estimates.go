package turn

import "github.com/recompgames/stars-recomp-go/engine"

// updateEstimates makes what other players will read about a planet: about how many colonists it has, in units
// of 400 and changed by chance by up to an eighth, and in 15 steps how strong its defenses are.
func (y *year) updateEstimates() {
	const most = 4090
	for n := range y.Planets {
		p := &y.Planets[n]
		colonists := int32(p.SurfaceCargo[engine.CargoColonists])
		if colonists == 0 {
			p.PopulationEstimate = 0
			continue
		}
		people, defense := int32(0), int32(0)
		if !y.Players[p.Owner].LivesInStarbases() {
			change := int32(int16(y.Random.Below(int16(colonists>>2)))) - colonists>>3
			people = max(min((colonists+change)>>2, most), 1)
		}
		if p.Defenses() != 0 {
			leaks, _ := y.PlanetDefenseLeaks(p)
			percent := engine.F80FromFloat32(leaks).Mul(engine.F80FromInt32(100)).Add(half).Ftol()
			defense = max(min((104-percent)/6, 15), 1)
		}
		p.PopulationEstimate = uint16(people)&engine.PopulationEstimateMask | uint16(defense)<<engine.DefenseEstimateShift
	}
}
