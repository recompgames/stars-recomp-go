package engine

import "github.com/recompgames/stars-recomp-go/gamedata"

// Fields of ShipDesign.Rating of ships while the files of a new year are written.
const (
	ratingRangeMask = 2047 // all of it: no scanner
	ratingInner     = 11
	ratingCloak     = 22
	ratingCloakMask = 127
	ratingFleets    = 1 << 29
	ratingPlanets   = 1 << 30
)

// Pack puts the scanners of a design into one word, as the original does for ShipDesign.Rating.
func (s Scanners) Pack() uint32 {
	word := uint32(uint16(s.Normal)&ratingRangeMask) | uint32(uint16(s.Penetrating)&ratingRangeMask)<<ratingInner |
		uint32(uint16(s.CloakLeft)&ratingCloakMask)<<ratingCloak
	if s.StealsFromFleets {
		word |= ratingFleets
	}
	if s.StealsFromPlanets {
		word |= ratingPlanets
	}
	return word
}

// UnpackScanners is the reverse of Pack.
func UnpackScanners(word uint32) Scanners {
	s := Scanners{
		Normal:            int16(word & ratingRangeMask),
		Penetrating:       int16(word >> ratingInner & ratingRangeMask),
		CloakLeft:         int16(word >> ratingCloak & ratingCloakMask),
		StealsFromFleets:  word&ratingFleets != 0,
		StealsFromPlanets: word&ratingPlanets != 0,
	}
	if s.Normal == ratingRangeMask {
		s.Normal = -1
	}
	return s
}

// FleetScannerRanges gives the best of the scanners of a fleet; scanners tells those of a design slot.
func (f *Fleet) FleetScannerRanges(scanners func(slot int) Scanners) Scanners {
	all := Scanners{Normal: -1, CloakLeft: 100}
	for slot := range f.ShipCount {
		if f.Ships(slot) <= 0 {
			continue
		}
		s := scanners(slot)
		all.Normal = max(all.Normal, s.Normal)
		all.Penetrating = max(all.Penetrating, s.Penetrating)
		all.CloakLeft = min(all.CloakLeft, s.CloakLeft)
		all.StealsFromFleets = all.StealsFromFleets || s.StealsFromFleets
		all.StealsFromPlanets = all.StealsFromPlanets || s.StealsFromPlanets
	}
	return all
}

// FleetScanners works the scanners of a fleet out from the parts of its designs.
func (g *Game) FleetScanners(f *Fleet) Scanners {
	return f.FleetScannerRanges(func(slot int) Scanners { return g.DesignScannerRanges(&g.ShipDesigns[f.Owner][slot], f.Owner) })
}

// BestPlanetScanner is the best planetary scanner that a player can build, a part of PartsPlanetary.
func (g *Game) BestPlanetScanner(player uint16) uint8 {
	item := uint8(8)
	for item != 0 && g.ItemUsable(PartsPlanetary, item, player) != UsableNow {
		item--
	}
	return item
}

// PlanetScannerRange is how far the scanner of a planet that somebody owns sees, and how far inside planets.
func (g *Game) PlanetScannerRange(p *Planet) (normal, penetrating int16) {
	const ultraStation = 35
	owner := &g.Players[p.Owner]
	if owner.LivesInStarbases() {
		normal = int16(F80FromInt32(int32(p.SurfaceCargo[CargoColonists] * 10)).Sqrt().Ftol())
		if owner.HasTrait(LesserNoAdvancedScanners) {
			normal = int16(int32(normal) * 1412 / 1000)
		} else if p.HasStarbase() && int16(g.StarbaseDesigns[p.Owner][p.StarbaseSlot()].Hull) >= ultraStation {
			penetrating = normal / 2
		}
		return normal, penetrating
	}
	if p.Scanner() == PlanetNoScanner {
		return 0, 0
	}
	normal = g.Data.Parts[gamedata.PartPlanetary][g.BestPlanetScanner(p.Owner)].Value
	if normal < 0 {
		normal = -normal
		penetrating = normal >> 1
	}
	if owner.HasTrait(LesserNoAdvancedScanners) {
		normal *= 2
	}
	return normal, penetrating
}

// MassDriverWarp is how fast the best mass driver of a planet throws, 0 without one, and 1 more when there are
// two of them, which work together. Nothing is hidden: it is for the host and for the owner.
func (g *Game) MassDriverWarp(p *Planet) (warp, two int16) {
	const firstDriver, lastDriver, warpOfItem = 7, 15, 2
	if p.Owner == None || !p.HasStarbase() {
		return 0, 0
	}
	base := &g.StarbaseDesigns[p.Owner][p.StarbaseSlot()]
	for _, s := range base.Slots[:base.SlotCount] {
		if s.Category != PartsOrbital || s.Count == 0 || s.Item < firstDriver || s.Item > lastDriver {
			continue
		}
		switch w := int16(s.Item) - warpOfItem; {
		case w == warp:
			two = 1
		case w > warp:
			warp, two = w, 0
		}
	}
	return warp, two
}

// GateAnywhere is the range of a stargate without a limit.
const GateAnywhere = 10000

// GateRange is how far the first stargate of a starbase design reaches, 0 without one.
func (g *Game) GateRange(base *ShipDesign) int16 {
	for _, s := range base.Slots[:base.SlotCount] {
		if s.Category == PartsOrbital && s.Count != 0 && s.Item <= lastStargate {
			if r := g.Part(s.Category, s.Item).Power; r != -1 {
				return r
			}
			return GateAnywhere
		}
	}
	return 0
}

// FleetCloakPercent is how well a fleet hides: 0 to 98 percent.
func (g *Game) FleetCloakPercent(f *Fleet) uint16 {
	stealth := g.Players[f.Owner].PrimaryTrait() == TraitSuperStealth
	var mass, cloaked int32 // cloaked: units times mass
	var largeMass, largeCloaked float64
	large := false // large sums go on in floating point
	for slot := range f.ShipCount {
		if f.Ships(slot) <= 0 {
			continue
		}
		d := &g.ShipDesigns[f.Owner][slot]
		ships, units := int32(f.Ships(slot))*int32(d.Mass), int32(0)
		if stealth {
			units = 300
		}
		for _, s := range d.Slots[:d.SlotCount] {
			units += int32(int16(g.SlotCloakUnits(s)))
		}
		if units > 0 {
			if !large && (units > 4000 || ships > 500000 || cloaked > 100000000 || mass > 50000000) {
				large, largeCloaked, largeMass = true, float64(cloaked), float64(mass)
			}
			if large {
				largeCloaked = F80FromInt32(units).Mul(F80FromInt32(ships)).Add(F80FromFloat64(largeCloaked)).Float64()
			} else {
				cloaked += units * ships
			}
		}
		if large {
			largeMass += float64(ships)
		} else {
			mass += ships
		}
	}
	if !large && cloaked == 0 {
		return 0
	}
	if !stealth {
		for _, amount := range f.Cargo {
			largeMass += float64(int32(amount))
			mass += int32(amount)
		}
	}
	var units int32
	if large {
		units = F80FromFloat64(largeCloaked).Div(F80FromFloat64(largeMass)).Ftol()
	} else {
		units = Idiv32(cloaked, mass)
	}
	if units < 0 {
		return 0
	}
	return CloakPercent(int16(units))
}

// DesignUsable tells whether a player can build a design with the technology of now.
func (g *Game) DesignUsable(d *ShipDesign, player uint16) bool {
	category, item := uint16(PartsShipHulls), d.Hull
	if int16(d.Hull) >= FirstStarbaseHull {
		category, item = PartsStarbaseHulls, d.Hull-FirstStarbaseHull
	}
	if g.ItemUsable(category, uint8(item), player) != UsableNow {
		return false
	}
	for _, s := range d.Slots[:d.SlotCount] {
		if s.Count != 0 && g.ItemUsable(s.Category, s.Item, player) != UsableNow {
			return false
		}
	}
	return true
}
