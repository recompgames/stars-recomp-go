package client

import (
	"fmt"
	"strings"

	"github.com/recompgames/stars-recomp-go/engine"
)

// Text makes a text of the game's records readable: they end at a zero byte
// and have one byte for each character.
func Text(raw []byte) string {
	var b strings.Builder
	for _, c := range raw {
		if c == 0 {
			break
		}
		b.WriteRune(rune(c))
	}
	return b.String()
}

// text is a text of the game by its number, with values printed into it.
func (c *Client) text(n int, values ...any) string {
	s, _ := c.Game.Data.Text(n)
	return Format(s, values...)
}

// Format prints values into a format of the original, whose long numbers have
// an "l" that Go does not know. Without values the text stays as it is.
func Format(format string, values ...any) string {
	if len(values) == 0 {
		return format
	}
	return fmt.Sprintf(strings.NewReplacer("%ld", "%d", "%03ld", "%03d", "%li", "%d", "%lu", "%d", "%u", "%d").Replace(format), values...)
}

// NameForm says how PlayerName writes a name.
type NameForm struct {
	Start   bool // of a sentence: "The" instead of "the"
	Plural  bool
	Article bool
	Verb    int // VerbHave, VerbBe or 0
}

const (
	VerbHave = iota + 1
	VerbBe
)

// RaceName is the name of a race that is not in a game.
func RaceName(race *engine.Player, form NameForm) string {
	c := &Client{Game: &engine.Game{Players: [engine.MaxPlayers]engine.Player{*race}}}
	return c.PlayerName(0, form)
}

// PlayerName is the name of a player's race (format_player_name). A player
// without a name is "Player n", with 's unless it is plural.
func (c *Client) PlayerName(player uint16, form NameForm) string {
	p := &c.Game.Players[player]
	name, plural := Text(p.Name[:]), Text(p.PluralName[:])
	named := name != ""
	if named {
		if form.Plural && plural != "" {
			name = plural
		}
		if form.Article {
			name = "the " + name
			if form.Start {
				name = "T" + name[1:]
			}
		}
		if name = strings.TrimRight(name, " "); name == "" {
			name = "No Name"
		}
		if form.Plural && plural == "" && !strings.HasSuffix(name, "s") && !strings.HasSuffix(name, "se") {
			name += "s"
		}
	} else {
		name = fmt.Sprintf("Player %d", player+1)
		if !form.Plural {
			name += "'s"
		}
	}
	verbs := [...][2]string{{}, {" has", " have"}, {" is", " are"}}
	if named {
		return name + verbs[form.Verb][1]
	}
	return name + verbs[form.Verb][0]
}

// owner is the name of another player and a space, for the start of a name.
func (c *Client) owner(player uint16) string {
	if player == c.Player {
		return ""
	}
	return c.PlayerName(player, NameForm{}) + " "
}

// PlanetName is the name of a planet; it need not be known to the player.
func (c *Client) PlanetName(id uint16) string {
	return c.Game.Data.PlanetName(int(c.Game.PlanetNames[id]))
}

// FleetName is the name that the owner gave a fleet, or "Design #n", after the
// owner when that is another player (fleet_description).
func (c *Client) FleetName(id uint16) string {
	const fleet, mostLetters = 1241, 28
	id &= 0x7fff
	f, owner := c.Game.FleetByID(id), id>>9
	if f != nil && f.Name != "" {
		return c.owner(owner) + Text([]byte(f.Name))
	}
	name := c.text(fleet)
	if f != nil {
		if slot, kinds := c.Game.MainDesign(f); slot < engine.ShipDesignsPerPlayer {
			name = Text(c.Game.ShipDesigns[owner][slot].Name[:])
			if kinds > 1 {
				if r := []rune(name); len(r) > mostLetters {
					name = string(r[:mostLetters])
				}
				name += "+"
			}
		}
	}
	return fmt.Sprintf("%s%s #%d", c.owner(owner), name, id&511+1)
}

// ObjectName is the name of a map object, or nothing for an unknown one
// (map_object_description).
func (c *Client) ObjectName(id uint16) string {
	const minefield, packet, salvage, wormhole, trader, other = 851, 900, 901, 1237, 1238, 1240
	o := c.Game.MapObjectByID(id)
	if o == nil {
		return ""
	}
	switch o.Kind() {
	case engine.KindMinefield:
		return c.text(minefield, c.owner(o.Owner()), MineTypeName(o.MineType()))
	case engine.KindPacket:
		if PacketWarp(o) == 0 {
			return c.text(salvage)
		}
		return c.text(packet, c.owner(o.Owner()))
	case engine.KindWormhole:
		return c.text(wormhole)
	case engine.KindTrader:
		return c.text(trader)
	}
	return c.text(other)
}

// MineTypeName is the name of a kind of mine.
func MineTypeName(kind uint8) string {
	return [...]string{"Standard", "Heavy", "Speed Bump"}[kind]
}

// ThingName is the name of a thing of ThingsAt; Kind is as in Hit.
func (c *Client) ThingName(t Thing) string {
	switch t.Kind {
	case NearPlanets:
		return c.PlanetName(t.ID)
	case NearFleets:
		return c.FleetName(t.ID)
	}
	return c.ObjectName(t.ID)
}

// TargetName is the name of what a waypoint leads to, or its place in space
// (waypoint_target_text).
func (c *Client) TargetName(w *engine.Waypoint) string {
	const space = 850
	if w.TargetID != None {
		switch w.TargetKind() {
		case engine.WaypointPlanet:
			return c.PlanetName(w.TargetID)
		case engine.WaypointFleet:
			return c.FleetName(w.TargetID)
		case engine.WaypointMapObject:
			return c.ObjectName(w.TargetID)
		}
	}
	return c.text(space, w.X, w.Y)
}

// EnvironmentText writes a value of a planet's environment: gravity,
// temperature or radiation.
func EnvironmentText(axis int, value int16) string {
	switch axis {
	case 1:
		return fmt.Sprintf("%dºC", (value-50)*4)
	case 2:
		return fmt.Sprintf("%dmR", value)
	}
	away := engine.Abs16(value - 50)
	gravity := (away + 25) * 4
	if away > 25 {
		gravity = away*24 - 400
	}
	if value < 50 {
		gravity = 10000 / gravity
	}
	return fmt.Sprintf("%d.%02dg", gravity/100, gravity%100)
}

// Commas writes a number with commas between the thousands.
func Commas(n int64) string {
	s := fmt.Sprint(n)
	for at := len(s) - 3; at > 0 && s[at-1] != '-'; at -= 3 {
		s = s[:at] + "," + s[at:]
	}
	return s
}

// PacketWarp is how fast a mineral packet flies; 0 stands for salvage.
func PacketWarp(o *engine.MapObject) uint16 {
	if code := *o.PacketTarget() >> 10 & 15; code != 0 {
		return code + 4
	}
	return 0
}
