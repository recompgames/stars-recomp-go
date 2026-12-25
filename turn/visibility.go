package turn

import "github.com/recompgames/stars-recomp-go/engine"

const (
	goesIntoFile = 1 // of the flags of planets, fleets and designs

	planetVisited            = 1 // Planet.InfoLevel
	planetCloakedBase        = 2 // seen, but not its starbase
	levelSeen                = 3 // also of fleets and designs
	levelWithCargo           = 4
	recordNamesOnly          = 3 // of Player.RecordFlags
	seenThisTurn             = engine.LastMoveHeadingKnown
	host              uint16 = engine.None // instead of a player
)

// viewer marks what goes into the file of one player.
type viewer struct {
	*year
	player uint16
	bit    playerSet
}

// shipScanners gives what the scanners of a fleet can do.
// QUIRK: without the ratings the original adds the powers to a word that still holds a selector, so in the first
// year every fleet looks into the planet and the fleets at its place.
func (y *year) shipScanners(f *engine.Fleet) engine.Scanners {
	if y.unrated {
		s := y.FleetScanners(f)
		s.StealsFromPlanets, s.StealsFromFleets = true, true
		return s
	}
	return f.FleetScannerRanges(func(slot int) engine.Scanners { return engine.UnpackScanners(y.ShipDesigns[f.Owner][slot].Rating) })
}

// markWhatPlayerSees marks everything that goes into the turn file of a player, or into that of the host. The
// writers in files go by these marks. Later, higher levels replace lower ones.
func (y *year) markWhatPlayerSees(player uint16) {
	v := &viewer{year: y, player: player}
	if player != host {
		v.bit = playerBit(player)
	}
	v.markOwnThings()
	if player == host {
		return
	}
	v.markWhatFleetsSee()
	v.markWhatPlanetsSee()
	v.markWhatTraitShows()
	v.markKnownDesigns()
}

func (v *viewer) showNames(player uint16) {
	p := &v.Players[player]
	p.StatusFlags |= engine.PlayerStatusInFile
	p.RecordFlags = p.RecordFlags&^engine.PlayerRecordLongMask | recordNamesOnly
}

func (v *viewer) showPlayer(player uint16) {
	if v.Players[player].StatusFlags&engine.PlayerStatusInFile == 0 {
		v.showNames(player)
	}
}

func (v *viewer) showFleet(f *engine.Fleet, level uint8) {
	if f.Flags&goesIntoFile == 0 {
		f.Flags |= goesIntoFile
		f.Version = 0
		f.LastMove |= seenThisTurn
		v.Players[f.Owner].AddFleets(1)
		for slot, ships := range f.ShipCount {
			if ships != 0 {
				v.ShipDesigns[f.Owner][slot].Flags |= goesIntoFile
			}
		}
	}
	f.Version = max(f.Version, level)
}

func (v *viewer) showStarbaseDesign(owner uint16, d *engine.ShipDesign) (isNew bool) {
	if d.Flags&goesIntoFile != 0 {
		return false
	}
	d.Flags |= goesIntoFile
	v.Players[owner].AddStarbaseDesigns(1)
	return true
}

func (v *viewer) showPlanet(p *engine.Planet, level uint8) {
	if p.Flags&goesIntoFile == 0 {
		p.Flags |= goesIntoFile
		p.InfoLevel = 0
		v.Players[v.player].PlanetCount++
	}
	p.InfoLevel = max(p.InfoLevel, level)
	if p.Owner == engine.None {
		return
	}
	v.showPlayer(p.Owner)
	if level == planetCloakedBase || !p.HasStarbase() {
		return
	}
	d := &v.StarbaseDesigns[p.Owner][p.StarbaseSlot()]
	if v.showStarbaseDesign(p.Owner, d) {
		d.Version = 0
	}
	d.Version = max(d.Version, levelSeen)
}

// markOwnThings takes the marks of the last file away and marks what the player owns, with the planets that
// the player's fleets are at.
func (v *viewer) markOwnThings() {
	seesPackets := v.player == host || v.Players[v.player].PrimaryTrait() == engine.TraitPacketPhysics
	for n := range v.Header.PlayerCount {
		p, whole := &v.Players[n], v.player == host || n == v.player
		p.PlanetCount, p.FleetAndSBCounts, p.DesignCount = 0, 0, 0
		if whole || p.IsOut() {
			p.RecordFlags |= engine.PlayerRecordLongMask
			p.StatusFlags |= engine.PlayerStatusInFile
		} else {
			p.StatusFlags &^= engine.PlayerStatusInFile
		}
		p.DesignCount = markOwnDesigns(v.ShipDesigns[n][:], whole)
		p.AddStarbaseDesigns(int16(markOwnDesigns(v.StarbaseDesigns[n][:], whole)))
	}
	for n := range v.Planets {
		p := &v.Planets[n]
		if v.player != host && p.Owner != v.player {
			p.Flags &^= goesIntoFile
			continue
		}
		p.Flags |= goesIntoFile
		p.InfoLevel = engine.InfoLevelEverything
		if p.Owner != engine.None {
			v.Players[p.Owner].PlanetCount++
			if p.HasStarbase() {
				v.StarbaseDesigns[p.Owner][p.StarbaseSlot()].TotalRemaining++
			}
		}
	}
	for _, f := range v.Fleets {
		v.markOwnFleet(f)
	}
	for _, m := range v.MapObjects {
		switch m.Kind() {
		case engine.KindPacket:
			*m.PacketTarget() &^= engine.PacketSeen
			if seesPackets {
				*m.PacketTarget() |= engine.PacketSeen
				v.showPlayer(m.Owner())
			}
		case engine.KindWormhole:
			*m.WormholeState() &^= engine.WormholeSeen
			if v.player == host {
				*m.WormholeState() |= engine.WormholeSeen
			}
		case engine.KindTrader:
			*m.TraderMotion() |= engine.TraderSeen
		case engine.KindMinefield:
			if *m.SeenByMask()&v.bit != 0 {
				v.showPlayer(m.Owner())
			}
		}
	}
}

// markOwnDesigns: all designs go into the owner's file and the host's (whole), and none into another one so
// far. Their ships are counted anew.
func markOwnDesigns(designs []engine.ShipDesign, whole bool) (count uint8) {
	for n := range designs {
		d := &designs[n]
		if whole && !d.IsFree() {
			d.Flags |= goesIntoFile
			d.Version = engine.CurrentRecordVersion
			d.TotalRemaining = 0
			count++
		} else {
			d.Flags &^= goesIntoFile
		}
	}
	return count
}

func (v *viewer) markOwnFleet(f *engine.Fleet) {
	f.LastMove &^= seenThisTurn
	f.Flags &^= engine.FleetOrdered
	if v.player != host && f.Owner != v.player || f.Flags&engine.FleetEmpty != 0 {
		f.Flags &^= goesIntoFile
		return
	}
	f.Flags |= goesIntoFile
	f.Version = engine.CurrentRecordVersion
	v.Players[f.Owner].AddFleets(1)
	for slot, ships := range f.ShipCount {
		v.ShipDesigns[f.Owner][slot].TotalRemaining += uint32(int32(int16(ships)))
	}
	if v.player != host && f.PlanetID != engine.None {
		p := &v.Planets[f.PlanetID]
		v.showPlanet(p, v.visitorLearns(f, p))
	}
}

// visitorLearns: a fleet at a planet tells about it: more with a scanner, and all with one that looks into
// planets, or when it is mining an unowned one.
func (v *viewer) visitorLearns(f *engine.Fleet, p *engine.Planet) uint8 {
	s := v.shipScanners(f)
	switch {
	case s.StealsFromPlanets,
		f.Flags&engine.FleetStayed != 0 && p.Owner == engine.None && f.Waypoints[0].Task() == engine.TaskRemoteMining && v.FleetMiningRate(f) > 0:
		return levelWithCargo
	case s.Normal < 0:
		return planetVisited
	}
	return levelSeen
}

// sight is something that scans, and what it reaches. Distances are compared squared. The inner range is that
// of a scanner that looks into planets.
type sight struct {
	*viewer
	place          engine.Point
	reach          int16
	squared, inner int32
	cloakLeft      int32 // the percentage that is left of the cloak of a fleet
	seesFleetCargo bool  // of the fleets at the same place
	insideFields   bool  // a minefield is seen from inside it
}

func (v *viewer) newSight(place engine.Point, reach, inner int16) *sight {
	return &sight{viewer: v, place: place, reach: reach, squared: int32(reach) * int32(reach), inner: int32(inner) * int32(inner), cloakLeft: 100}
}

func (s *sight) distance(x, y uint16) int32 {
	dx, dy := int32(engine.Abs16(int16(s.place.X-x))), int32(engine.Abs16(int16(s.place.Y-y)))
	return dx*dx + dy*dy
}

// inRange: a range that did not fit in 16 bits is negative, and nothing is in it.
func (s *sight) inRange(x, y uint16) bool { return s.reach >= 0 && s.distance(x, y) <= s.squared }

func (s *sight) seesFleet(f *engine.Fleet) bool {
	inOrbit, distance := f.PlanetID != engine.None, s.distance(f.X, f.Y)
	if !s.inRange(f.X, f.Y) || inOrbit && distance > s.inner {
		return false
	}
	cloak := uint16(s.cloakLeft * int32(s.FleetCloakPercent(f)) / 100)
	if cloak == 0 {
		return true
	}
	return engine.CloakedRange(s.squared, cloak) >= distance && (!inOrbit || engine.CloakedRange(s.inner, cloak) >= distance)
}

func (s *sight) showFleets() {
	for _, f := range s.Fleets {
		if f.Flags&engine.FleetEmpty != 0 {
			continue
		}
		if s.seesFleetCargo && (engine.Point{X: f.X, Y: f.Y}) == s.place && (f.Flags&goesIntoFile == 0 || f.Version < levelWithCargo) {
			s.showFleet(f, levelWithCargo)
		}
		if f.Flags&goesIntoFile == 0 && s.seesFleet(f) {
			s.showFleet(f, levelSeen)
		}
	}
}

// seesCloaked: a quarter of the range finds minefields and wormholes, or the inner range, or the whole range
// once they have been found.
func (s *sight) seesCloaked(foundBy uint16, distance int32) bool {
	return foundBy&s.bit != 0 || distance <= s.inner || distance <= s.squared>>4
}

func (s *sight) seesMinefield(m *engine.MapObject) bool {
	distance := s.distance(m.X, m.Y)
	inside := s.insideFields && m.MineCount() >= distance
	if s.inRange(m.X, m.Y) {
		return s.seesCloaked(*m.KnownToMask(), distance) || inside
	}
	return inside || s.insideFields && distance <= s.inner
}

func (v *viewer) seesObject(m *engine.MapObject) bool {
	switch m.Kind() {
	case engine.KindMinefield:
		return *m.SeenByMask()&v.bit != 0
	case engine.KindPacket:
		return *m.PacketTarget()&engine.PacketSeen != 0
	case engine.KindTrader:
		return *m.TraderMotion()&engine.TraderSeen != 0
	}
	return *m.WormholeState()&engine.WormholeSeen != 0
}

func (s *sight) showObjects() {
	for _, m := range s.MapObjects {
		switch kind := m.Kind(); {
		case s.seesObject(m):
		case kind == engine.KindMinefield:
			if s.seesMinefield(m) {
				*m.KnownToMask() |= s.bit
				*m.SeenByMask() |= s.bit
				s.showPlayer(m.Owner())
			}
		case !s.inRange(m.X, m.Y):
		case kind == engine.KindPacket:
			*m.PacketTarget() |= engine.PacketSeen
			s.showPlayer(m.Owner())
		case kind == engine.KindTrader:
			*m.TraderMotion() |= engine.TraderSeen
		case kind == engine.KindWormhole && s.seesCloaked(*m.SeenMask(), s.distance(m.X, m.Y)):
			*m.SeenMask() |= s.bit
			*m.WormholeState() |= engine.WormholeSeen
		}
	}
}

// seesStarbase: the rating of a starbase design is the part of the squared range, in ten-thousandths, from
// which it can be seen.
func (s *sight) seesStarbase(p *engine.Planet) bool {
	visible, at := int32(s.StarbaseDesigns[p.Owner][p.StarbaseSlot()].Rating), s.Positions[p.ID]
	return visible >= engine.GateAnywhere || visible*s.squared/engine.GateAnywhere >= s.distance(at.X, at.Y)
}

func isShown(p *engine.Planet) bool { return p.Flags&goesIntoFile != 0 && p.InfoLevel >= levelSeen }

func (s *sight) showPlanets() {
	for n := range s.Planets {
		p := &s.Planets[n]
		if at := s.Positions[p.ID]; isShown(p) || !s.inRange(at.X, at.Y) {
			continue
		}
		if p.HasStarbase() && p.Owner != engine.None && !s.seesStarbase(p) {
			s.showPlanet(p, planetCloakedBase)
		} else {
			s.showPlanet(p, levelSeen)
		}
	}
}

func (v *viewer) markWhatFleetsSee() {
	for _, f := range v.Fleets {
		if f.Flags&engine.FleetEmpty != 0 {
			continue
		}
		inOrbit := f.PlanetID != engine.None
		if f.Owner != v.player { // a visitor of a planet of the player is always seen
			if f.Flags&goesIntoFile == 0 && inOrbit && v.Planets[f.PlanetID].Owner == v.player {
				v.showFleet(f, levelSeen)
			}
			continue
		}
		if f.Flags&engine.FleetSeesPlanet != 0 && inOrbit {
			v.showPlanet(&v.Planets[f.PlanetID], levelSeen)
		}
		scan := v.shipScanners(f)
		place := engine.Point{X: f.X, Y: f.Y}
		s := v.newSight(place, max(scan.Normal, 0), scan.Penetrating)
		s.cloakLeft, s.seesFleetCargo, s.insideFields = int32(scan.CloakLeft), scan.StealsFromFleets, true
		s.showFleets()
		s.showObjects()
		if scan.StealsFromPlanets && inOrbit {
			v.showPlanet(&v.Planets[f.PlanetID], levelWithCargo)
		}
		if scan.Penetrating > 0 {
			v.newSight(place, scan.Penetrating, scan.Penetrating).showPlanets()
		}
	}
}

func (v *viewer) markWhatPlanetsSee() {
	type scanner struct {
		planet *engine.Planet
		inner  int16
		sight  *sight
	}
	var scanners []scanner
	for n := range v.Planets {
		if p := &v.Planets[n]; p.Owner == v.player {
			reach, inner := v.PlanetScannerRange(p)
			scanners = append(scanners, scanner{p, inner, v.newSight(v.Positions[p.ID], reach, inner)})
		}
	}
	for _, s := range scanners {
		s.sight.showFleets()
	}
	for _, s := range scanners {
		s.sight.showObjects()
	}
	if v.Players[v.player].PrimaryTrait() == engine.TraitInterstellarTraveler {
		for _, s := range scanners {
			if d := &v.StarbaseDesigns[v.player][s.planet.StarbaseSlot()]; s.planet.HasStarbase() && !d.IsFree() {
				if reach := v.GateRange(d); reach > 0 {
					v.newSight(s.sight.place, reach, reach).showPlanetsWithGates()
				}
			}
		}
	}
	for _, s := range scanners {
		if s.inner > 0 {
			v.newSight(s.sight.place, s.inner, s.inner).showPlanets()
		}
	}
}

// showPlanetsWithGates: a stargate of an Interstellar Traveler looks at the planets with a stargate that it reaches.
func (s *sight) showPlanetsWithGates() {
	for n := range s.Planets {
		p := &s.Planets[n]
		if isShown(p) || !p.HasStarbase() || p.Owner == engine.None || s.GateRange(&s.StarbaseDesigns[p.Owner][p.StarbaseSlot()]) == 0 {
			continue
		}
		if at := s.Positions[p.ID]; s.reach >= engine.GateAnywhere || s.inRange(at.X, at.Y) && s.seesStarbase(p) {
			s.showPlanet(p, levelSeen)
		}
	}
}

// markWhatTraitShows: the packets of a Packet Physics race scan as far as their warp squared, into planets
// too, and the minefields of a Space Demolition race see the fleets in them; a cloak is the chance to stay
// unseen, so this draws random numbers.
func (v *viewer) markWhatTraitShows() {
	switch v.Players[v.player].PrimaryTrait() {
	case engine.TraitPacketPhysics:
		for _, m := range v.MapObjects {
			if m.Kind() != engine.KindPacket || m.Owner() != v.player || *m.PacketTarget()&engine.TargetWarpMask == 0 {
				continue
			}
			*m.PacketTarget() |= engine.PacketSeen
			warp := int16(*m.PacketTarget()&engine.TargetWarpMask>>engine.TargetWarpShift) + engine.TargetWarpBase
			s := v.newSight(engine.Point{X: m.X, Y: m.Y}, warp*warp, warp*warp)
			s.showFleets()
			s.showObjects()
			s.showPlanets()
		}
	case engine.TraitSpaceDemolition:
		for _, m := range v.MapObjects {
			if m.Kind() != engine.KindMinefield || m.Owner() != v.player {
				continue
			}
			s := v.newSight(engine.Point{X: m.X, Y: m.Y}, 0, 0)
			for _, f := range v.Fleets {
				if f.Flags&(goesIntoFile|engine.FleetEmpty) != 0 || f.PlanetID != engine.None || s.distance(f.X, f.Y) > m.MineCount() {
					continue
				}
				if cloak := v.FleetCloakPercent(f); cloak == 0 || v.Random.Below(100) >= cloak {
					v.showFleet(f, levelSeen)
				}
			}
		}
	}
}

// markKnownDesigns marks the designs of the other players: with all that is known those that the player has
// studied, and those of the ships and starbases in sight, which a War Monger knows at once.
func (v *viewer) markKnownDesigns() {
	version := uint8(levelSeen)
	if v.Players[v.player].PrimaryTrait() == engine.TraitWarMonger {
		version = engine.CurrentRecordVersion
	}
	mark := func(owner uint16, designs []engine.ShipDesign) (count uint8) {
		for n := range designs {
			d := &designs[n]
			known := d.SeenByPlayers&v.bit != 0
			if !known && d.Flags&goesIntoFile == 0 {
				continue
			}
			d.Flags |= goesIntoFile
			if d.Version = version; known {
				d.Version = engine.CurrentRecordVersion
			}
			v.showNames(owner)
			count++
		}
		return count
	}
	for n := range v.Header.PlayerCount {
		if n == v.player {
			continue
		}
		p := &v.Players[n]
		p.DesignCount = mark(n, v.ShipDesigns[n][:])
		p.FleetAndSBCounts &= engine.PlayerFleetCountMask
		p.AddStarbaseDesigns(int16(mark(n, v.StarbaseDesigns[n][:])))
	}
}
