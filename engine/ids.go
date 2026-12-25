package engine

import "slices"

// FleetID packs the owner and the number (from 0) of a fleet.
func FleetID(owner, number uint16) uint16 { return owner<<9&0x1e00 | number&511 }

// MapObjectID packs the kind, owner and serial number (from 0) of a map object.
func MapObjectID(kind, owner, serial uint16) uint16 { return kind<<13 | owner&15<<9 | serial&511 }

// PackProdItem makes an entry of a production queue of which nothing is paid yet.
func PackProdItem(item, quantity, class uint16) ProdItem {
	return ProdItem(quantity&0x3ff) | ProdItem(item&0x7f)<<10 | ProdItem(class&7)<<17
}

// PackScoreCount packs a count into 13 bits and an exponent of 4; large counts lose precision.
func PackScoreCount(value uint32) uint16 {
	exponent := uint16(0)
	for ; value > 0x1fff; value >>= 2 {
		exponent++
	}
	return exponent<<13 | uint16(value)
}

// UnpackScoreCount reads what PackScoreCount wrote.
func UnpackScoreCount(packed uint16) uint32 { return uint32(packed&0x1fff) << (packed >> 13 * 2) }

// PlanetByID finds a planet by its id, nil when there is none or it is not known.
func (g *Game) PlanetByID(id uint16) *Planet {
	if id >= g.Header.PlanetCount || int16(id) < 0 {
		return nil
	}
	if int(g.Header.PlanetCount) == len(g.Planets) {
		return &g.Planets[id]
	}
	below, above := -1, len(g.Planets)
	for below+1 < above {
		middle := (above + below) >> 1
		switch found := g.Planets[middle].ID; {
		case found == id:
			return &g.Planets[middle]
		case found < id:
			below = middle
		default:
			above = middle
		}
	}
	return nil
}

// FleetByID finds a fleet by its id, whose bits 13 to 15 do not count; nil when there is none.
func (g *Game) FleetByID(id uint16) *Fleet {
	n, found := slices.BinarySearchFunc(g.Fleets, id&0x1fff, func(f *Fleet, id uint16) int { return int(f.ID) - int(id) })
	if !found {
		return nil
	}
	return g.Fleets[n]
}

// MapObjectByID finds a map object by its id, nil when there is none.
func (g *Game) MapObjectByID(id uint16) *MapObject {
	for _, m := range g.MapObjects {
		if m.IDKind == id {
			return m
		}
	}
	return nil
}

// CreateFleet adds an empty fleet with one waypoint: where it is. It takes the lowest free number of its
// owner. planetID is None in deep space; the caller then sets the place, also that of the waypoint.
// Like the original it does not check the limit of MaxFleetsPerPlayer: the caller does.
func (g *Game) CreateFleet(owner, planetID uint16) *Fleet {
	number, index := uint16(0), 0
	for ; index < len(g.Fleets); index++ {
		other := g.Fleets[index]
		if int16(other.Owner) > int16(owner) {
			break
		}
		if other.Owner != owner {
			continue
		}
		if other.ID&511 != number {
			break
		}
		number++
	}
	fleet := &Fleet{ID: FleetID(owner, number), Owner: owner, Version: CurrentRecordVersion, PlanetID: planetID}
	target := uint16(WaypointSpace)
	if planetID != None {
		target = WaypointPlanet
		fleet.X, fleet.Y = g.Positions[planetID].X, g.Positions[planetID].Y
	}
	fleet.Waypoints = []Waypoint{{X: fleet.X, Y: fleet.Y, TargetID: planetID, Flags: target | WaypointNotDone}}
	g.Fleets = slices.Insert(g.Fleets, index, fleet)
	g.Players[owner].AddFleets(1)
	return fleet
}

// CreateMapObject adds an empty object with the next free number for its owner and kind. It returns nil when
// the table is full, or when it meets number 511.
// QUIRK: the original tests the number only while an object follows in the table, so the last kind and
// owner of the table can get number 511 too.
func (g *Game) CreateMapObject(owner, kind uint16) *MapObject {
	if len(g.MapObjects) >= MaxMapObjects {
		return nil
	}
	id, n := MapObjectID(kind, owner, 0), 0
	for n < len(g.MapObjects) && g.MapObjects[n].IDKind < id {
		n++
	}
	for ; n < len(g.MapObjects); n++ {
		if id&511 == 511 {
			return nil
		}
		if g.MapObjects[n].IDKind != id {
			break
		}
		id++
	}
	object := &MapObject{IDKind: id}
	g.MapObjects = slices.Insert(g.MapObjects, n, object)
	return object
}
