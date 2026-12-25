package client

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/turn"
)

const (
	filterBytes     = 49 // a bit for each kind of message
	MostCommentText = 968
)

// Inbox has the messages of the turn and the comments of other players, which stand behind them.
type Inbox struct {
	Messages []files.Message
	// Message is the number of the shown one, from 0; -1 is none. From len(Messages) on it is a comment.
	Message int
	// ShowFiltered shows the messages too whose kind the player hides.
	ShowFiltered bool
	// Views: the Goto button showed the place already and now opens the window for it.
	Views bool
}

// What a message is about (Message.Subject): a planet, or one of these.
const (
	subjectFleet      = 0x8000
	subjectPart       = 0xc000
	subjectBattle     = 0x4000
	subjectRelations  = subjectBattle | 2048
	subjectBattleList = 0xfff9
	subjectMapObject  = 0xfffa
	subjectSerial     = 0xfffb
	subjectScore      = 0xfffc
	subjectShipDesign = 0xfffd
	subjectResearch   = 0xfffe
	subjectNone       = 0xffff
)

// openInbox puts together what the player is told: the messages of the file, what the program itself finds in the
// turn (load_game), and the number of battles before all of them.
func (c *Client) openInbox() {
	const packetTooFast, queueRunsEmpty, oneBattle = 337, 338, 339
	x := c.Extras
	x.Filter = append(x.Filter, make([]byte, max(0, filterBytes-len(x.Filter)))...)
	c.Inbox = Inbox{}
	from := 0
	for n := range x.NewPlanets {
		p := &x.NewPlanets[n]
		c.Messages = append(append(c.Messages, x.Messages[from:p.Behind]...), c.foundPlanet(p))
		from = p.Behind
	}
	c.Messages = append(c.Messages, x.Messages[from:]...)
	if !c.Me().IsComputer() {
		for _, o := range c.Game.MapObjects {
			if o.Kind() != engine.KindPacket || PacketWarp(o) == 0 {
				continue
			}
			p := c.Game.PlanetByID(*o.PacketTarget() & 1023)
			if p == nil || p.Owner != c.Player {
				continue
			}
			if warp, two := c.Game.MassDriverWarp(p); int16(PacketWarp(o)) > warp+two {
				c.Messages = append(c.Messages, files.Message{ID: packetTooFast, Subject: subjectMapObject, Values: []uint16{o.IDKind, p.ID}})
			}
		}
		if c.Game.Header.Options()&engine.GameTutorial == 0 {
			for n := range c.Game.Planets {
				if p := &c.Game.Planets[n]; c.queueRunsEmpty(p) {
					c.Messages = append(c.Messages, files.Message{ID: queueRunsEmpty, Subject: p.ID, Values: []uint16{p.ID}})
				}
			}
			if n := len(x.Battles); n > 0 {
				id := uint16(oneBattle)
				if n > 1 {
					id++
				}
				c.Messages = slices.Insert(c.Messages, 0, files.Message{ID: id, Subject: subjectBattleList, Values: []uint16{uint16(n)}})
			}
		}
	}
	c.StartAt(-1)
}

// StartAt shows the first message behind number n that is not hidden.
func (c *Client) StartAt(n int) {
	if n >= c.AllMessages() {
		n = -1
	}
	c.Message = n
	c.Message = c.NextMessage(0)
}

// foundPlanet tells what a new planet is worth to the race (report_new_planet).
func (c *Client) foundPlanet(found *files.NewPlanet) files.Message {
	const (
		owned, hostile, habitable, unknown, terraformable, byAdjuster = 170, 171, 172, 173, 174, 349

		withArticle, hostileScale = 48, 10
	)
	p, race := &found.Planet, &found.Race
	tell := func(id uint16, values ...uint16) files.Message {
		return files.Message{ID: id, Subject: p.ID, Values: values}
	}
	if p.Owner != engine.None {
		return tell(owned, p.ID, p.Owner|withArticle)
	}
	if p.InfoLevel <= 1 {
		return tell(unknown, p.ID)
	}
	then := *c.Game // with the race as it was in that year
	then.Players[c.Player] = *race
	better := then.PlanetValueFor(p, c.Player)
	if race.PrimaryTrait() == engine.TraitClaimAdjuster {
		return tell(byAdjuster, p.ID, uint16(better))
	}
	id, worth := uint16(hostile), engine.PlanetValue(p, race)
	scale := race.GrowthPercent()
	switch {
	case worth > 0:
		id = habitable
	case better > 0:
		id, worth = terraformable, better
	default:
		scale = hostileScale
	}
	return tell(id, uint16(engine.Abs16(worth*scale)), p.ID)
}

// queueRunsEmpty: all in the queue of a planet with a dock will be done next year, and it is not made only of the
// automatic items.
func (c *Client) queueRunsEmpty(p *engine.Planet) bool {
	const orbitalFort = 32
	if p.Owner != c.Player || !p.HasStarbase() || c.Game.StarbaseDesigns[c.Player][p.StarbaseSlot()].Hull == orbitalFort {
		return false
	}
	empty := false
	for n, e := range p.Queue {
		_, years := turn.Forecast(c.Game, p, n)
		if years > 1 {
			return false
		}
		empty = empty || years == 1 && !automatic(e)
	}
	return empty
}

// AllMessages is the number of messages and received comments.
func (c *Client) AllMessages() int { return len(c.Messages) + len(c.Extras.Comments) }

// ShowsMessage and ShowsComment tell what the number Message stands for. Behind the last one it is a comment, too.
func (c *Client) ShowsMessage() bool { return c.Message >= 0 && !c.ShowsComment() }
func (c *Client) ShowsComment() bool { return c.Message >= len(c.Messages) }

func (c *Client) hides(id uint16) bool { return c.Extras.Filter[id>>3]>>(id&7)&1 != 0 }

func (c *Client) isFiltered(n int) bool { return c.hides(c.Messages[n].ID) }

// ShownIsFiltered: the kind of the shown message is hidden.
func (c *Client) ShownIsFiltered() bool { return c.ShowsMessage() && c.isFiltered(c.Message) }

// Filters tells whether some message is hidden.
func (c *Client) Filters() bool {
	return slices.ContainsFunc(c.Messages, func(m files.Message) bool { return c.hides(m.ID) })
}

// NextMessage is the number of the message to show after this one, or -1. filtered: 0 looks for one that is not
// hidden, or takes any while the hidden ones are shown; 1 looks for a hidden one.
func (c *Client) NextMessage(filtered int) int {
	n := c.Message + 1
	if !c.ShowFiltered || filtered != 0 {
		for n < len(c.Messages) && c.isFiltered(n) != (filtered == 1) {
			n++
		}
	}
	if n >= c.AllMessages() {
		return -1
	}
	return n
}

// PreviousMessage is the same for the way back.
func (c *Client) PreviousMessage(filtered int) int {
	n := c.Message - 1
	if c.ShowFiltered && filtered == 0 || c.Message > len(c.Messages) {
		return max(n, -1)
	}
	for n >= 0 && c.isFiltered(n) != (filtered == 1) {
		n--
	}
	return max(n, -1)
}

// StepMessage goes to the next or the previous message, or with far to the last or first one. From the place behind
// the last message one can always go back. false: there is none.
func (c *Client) StepMessage(forward, far bool) bool {
	c.Views = false
	ahead := forward
	if far {
		c.Message = -1
		if forward {
			c.Message = c.AllMessages()
		}
		ahead = !forward
	}
	n := c.PreviousMessage(0)
	if ahead {
		n = c.NextMessage(0)
	}
	if n < 0 {
		if forward || c.Message != c.AllMessages() {
			return false
		}
		n = c.Message - 1
	}
	c.Message = n
	return true
}

// ToggleShowFiltered shows the hidden messages too, or not any more.
func (c *Client) ToggleShowFiltered() {
	c.ShowFiltered = !c.ShowFiltered
	filtered := 0
	if c.ShowFiltered {
		filtered = 1
	}
	if c.Message < 0 || c.ShownIsFiltered() != c.ShowFiltered {
		n := c.NextMessage(filtered)
		if n < 0 {
			n = c.PreviousMessage(filtered)
		}
		c.Message = n
	}
}

// ToggleFilter hides the kind of the shown message, or shows it again.
func (c *Client) ToggleFilter() {
	if c.ShowsMessage() {
		id := c.Messages[c.Message].ID
		c.SetFilter(id, !c.hides(id))
		c.Changed = true
	}
}

// SetFilter hides or shows a kind of message, and with it the kinds that tell the same.
func (c *Client) SetFilter(id uint16, hide bool) {
	groups := [...][2]uint16{{43, 46}, {47, 48}, {53, 54}, {55, 56}, {57, 58}, {66, 67}, {68, 69}, {70, 71}, {72, 73}, {74, 75}, {76, 77},
		{96, 100}, {106, 110}, {121, 122}, {145, 168}}
	set := func(id uint16) {
		c.Extras.Filter[id>>3] &^= 1 << (id & 7)
		if hide {
			c.Extras.Filter[id>>3] |= 1 << (id & 7)
		}
	}
	set(id)
	for _, g := range groups {
		if id >= g[0] && id <= g[1] {
			for n := g[0]; n <= g[1]; n++ {
				set(n)
			}
		}
	}
}

// MessageTitle is the line above the message.
func (c *Client) MessageTitle() string {
	const count, none, firstYear = 552, 553, 2400
	star := ' '
	if c.Changed {
		star = '*'
	}
	year := c.Game.Header.Turn + firstYear
	if c.AllMessages() == 0 {
		return c.text(none, year, star)
	}
	return c.text(count, year, star, c.Message+1, c.AllMessages())
}

// MessageText is the text of the shown message or comment.
func (c *Client) MessageText() string {
	const kindIsFiltered, allAreFiltered = 33, 34
	switch {
	case c.Message >= c.AllMessages():
		return ""
	case c.ShowsComment():
		comment := c.Extras.Comments[c.Message-len(c.Messages)]
		to := "Everybody"
		if comment.To != 0 {
			to = c.PlayerName(comment.To-1, NameForm{Start: true, Plural: true, Article: true})
		}
		from := c.PlayerName(comment.From, NameForm{Start: true, Plural: true, Article: true})
		return fmt.Sprintf("From:  %s\r\nTo:  %s\r\n%s", from, to, Text([]byte(comment.String())))
	case c.Message < 0 && len(c.Messages) > 0:
		return c.text(allAreFiltered)
	case c.Message < 0:
		return ""
	case !c.ShowFiltered && c.ShownIsFiltered():
		return c.text(kindIsFiltered)
	}
	return c.TextOf(c.Messages[c.Message])
}

// Target is where the Goto button leads.
type Target int

const (
	GotoNothing Target = iota
	GotoPlanet
	GotoFleet
	GotoMapObject
	GotoResearch
	GotoPart // the id is the number of the category << 8 | the item
	GotoShipDesign
	GotoBattle
	GotoRelations
	GotoScore
	GotoBattleList
)

// Goto tells where the button leads for the shown message, and the id or number of the target.
func (c *Client) Goto() (Target, uint16) {
	if !c.ShowsMessage() || !c.ShowFiltered && c.ShownIsFiltered() {
		return GotoNothing, 0
	}
	m := c.Messages[c.Message]
	switch m.Subject {
	case subjectNone, subjectSerial:
		return GotoNothing, 0
	case subjectResearch:
		return GotoResearch, 0
	case subjectShipDesign:
		return GotoShipDesign, 0
	case subjectScore:
		return GotoScore, 0
	case subjectMapObject:
		return GotoMapObject, m.Values[0]
	case subjectBattleList:
		return GotoBattleList, 0
	case subjectRelations:
		return GotoRelations, 0
	}
	switch id := m.Subject &^ subjectFleet; {
	case m.Subject&subjectPart == subjectPart:
		return GotoPart, id & 0xfff
	case m.Subject&subjectBattle != 0:
		return GotoBattle, id &^ subjectBattle
	case m.Subject&subjectFleet == 0:
		return GotoPlanet, id
	case c.Game.FleetByID(id) != nil:
		return GotoFleet, id
	}
	return GotoNothing, 0
}

// SelectAt shows what a message about a battle points at: a position, or 65535 and the id of a planet, or of a fleet
// with bit 15 (select_at_place). At a position an own fleet comes first, then a planet, salvage and the fleet of another.
func (c *Client) SelectAt(x, y uint16) {
	const nowhere, isFleet = 0xffff, 0x8000
	at := engine.Point{X: x, Y: y}
	switch {
	case x != nowhere:
	case y&isFleet != 0:
		c.Show(engine.ObjectFleet, y&^isFleet)
		return
	default:
		at = c.Game.Positions[y]
	}
	var other *engine.Fleet
	for _, f := range c.Game.Fleets {
		if (engine.Point{X: f.X, Y: f.Y}) != at {
			continue
		}
		if f.Owner == c.Player {
			c.Show(engine.ObjectFleet, f.ID)
			return
		}
		if other == nil {
			other = f
		}
	}
	if n := slices.Index(c.Game.Positions, at); n >= 0 {
		c.Show(engine.ObjectPlanet, uint16(n))
		return
	}
	// the nearest object, wherever it is
	if hit := c.Nearest(at, NearMapObjects); hit.First == NearMapObjects {
		if o := c.Game.MapObjects[hit.Object]; o.Kind() == engine.KindPacket && *o.PacketTarget()>>8&0x3c == 0 { // salvage has no warp
			c.SelectPlace(hit, true)
			return
		}
	}
	if other != nil {
		c.Show(engine.ObjectFleet, other.ID)
	}
}

// GotoIsProduction: the shown message is about a queue, so View opens the production dialog.
func (c *Client) GotoIsProduction() bool {
	const queueDone, queueEmpty, autoBuildFirst, autoBuildLast = 62, 63, 175, 180
	id := c.Messages[c.Message].ID
	return id == queueDone || id == queueEmpty || id >= autoBuildFirst && id <= autoBuildLast
}

// ---- comments

// StoreComment keeps the text of the player's comment number n, or of a new one when n is their number. to is 0 for
// everybody, else the player + 1. An empty text deletes the comment.
func (c *Client) StoreComment(n int, to uint16, text string) {
	if text == "" {
		if n < len(c.Comments) {
			c.Comments = slices.Delete(c.Comments, n, n+1)
			c.Changed = true
		}
		return
	}
	raw := make([]byte, 0, len(text))
	for _, r := range text {
		if r > 255 {
			r = '?'
		}
		raw = append(raw, byte(r))
	}
	comment := files.NewComment(c.Player, to, uint16(c.Message), string(raw))
	if n == len(c.Comments) {
		c.Comments = append(c.Comments, comment)
		c.Changed = true
		return
	}
	old := &c.Comments[n]
	comment.About = old.About
	// QUIRK: a text that is stored as it is counts as changed even when it is not
	if comment.Length < 0 || old.To != to || !slices.Equal(old.Text, comment.Text) {
		c.Changed = true
	}
	*old = comment
}

// CommentText is the text of a comment of the player and who gets it.
func (c *Client) CommentText(n int) (text string, to uint16) {
	return Text([]byte(c.Comments[n].String())), c.Comments[n].To
}

// Answer finds the answer to the comment that is shown, or the place for a new one, and who gets it.
func (c *Client) Answer() (n int, to uint16) {
	at := c.Message - len(c.Messages)
	if at >= len(c.Extras.Comments) {
		return len(c.Comments), 0
	}
	author := c.Extras.Comments[at].From + 1
	n = slices.IndexFunc(c.Comments, func(own files.Comment) bool { return own.To == author && own.About == uint16(c.Message) })
	if n < 0 {
		n = len(c.Comments)
	}
	return n, author
}

// ---- the text of a message

// expansion is a format that is being written out.
type expansion struct {
	c      *Client
	values []uint16
	out    strings.Builder
	unit   int // the kind of cargo that was named last
}

func (e *expansion) next() uint16 {
	if len(e.values) == 0 {
		return 0
	}
	v := e.values[0]
	e.values = e.values[1:]
	return v
}

// TextOf writes the text of a message (format_message): a backslash and a letter stand for one of the values.
func (c *Client) TextOf(m files.Message) string {
	format, _ := c.Game.Data.MessageFormat(int(m.ID))
	return c.Expand(format, m.Values...)
}

// Expand writes the values into a text whose letters are those of messages.
func (c *Client) Expand(format string, values ...uint16) string {
	e := expansion{c: c, values: values, unit: -1}
	for n := 0; n < len(format); n++ {
		if format[n] == '\\' && n+1 < len(format) {
			n++
			if e.convert(format[n]) {
				continue
			}
		}
		e.out.WriteRune(rune(format[n]))
	}
	return e.out.String()
}

func (e *expansion) convert(letter byte) bool {
	const kindOfMapObject, techField = 1235, 84
	c := e.c
	write := func(s string) { e.out.WriteString(s) }
	switch letter {
	case 'E':
		v := e.next()
		write(EnvironmentText(int(v>>8), int16(v&255)))
	case 'F':
		write(c.OwnFleetName(e.next()))
	case 'G':
		write(c.text(int(e.next()) + kindOfMapObject))
	case 'I':
		if e.next() != 0 {
			write("increased")
		} else {
			write("decreased")
		}
	case 'L', 'l':
		v := e.next()
		write(c.PlayerName(v&15, NameForm{Start: letter == 'L', Plural: v&16 != 0, Article: v&32 != 0, Verb: int(v >> 6 & 3)}))
	case 'M':
		write(MineTypeName(uint8(e.next())))
	case 'O':
		write(c.PlayerName(e.next()>>9&15, NameForm{}))
	case 'P':
		if v := int16(e.next()); v/100 >= 10 {
			write(fmt.Sprintf("%d%%", v/100))
		} else {
			write(fmt.Sprintf("%d.%02d%%", v/100, v%100))
		}
	case 'S':
		if v := e.next(); v != c.Player {
			write(" of " + c.PlayerName(v, NameForm{}) + " origin")
		}
	case 'U', 'V', 'v':
		e.amount(letter)
	case 'X':
		e.next()
	case 'Z':
		if len(e.values) > 0 && e.values[0] != 0 {
			write(c.playerList(e.next()))
		}
	case 'e':
		write([...]string{"Gravity", "Temperature", "Radiation"}[e.next()])
	case 'g':
		write(c.ObjectName(e.next()))
	case 'i':
		write(strconv.Itoa(int(int16(e.next()))))
	case 'j':
		write(c.text(int(e.next()) + techField))
	case 'k':
		category := e.next()
		write(c.PartName(category, uint8(e.next())))
	case 'm':
		e.unit = int(e.next())
		write(CargoName(e.unit))
	case 'n':
		switch x, y := e.next(), e.next(); x {
		case 0xfffe:
			write(c.ObjectName(y))
		case 0xffff:
			write(c.planetOrFleet(y))
		default:
			write(c.TargetName(&engine.Waypoint{X: x, Y: y, TargetID: None}))
		}
	case 'o':
		write(c.planetOrFleet(e.next()))
	case 'p':
		write(c.PlanetName(e.next()))
	case 's':
		write(c.FleetName(e.next()))
	case 'u':
		write(strconv.Itoa(int(e.next())))
	case 'z':
		v := e.next()
		if owner := v >> 5; owner != c.Player {
			write(c.PlayerName(owner, NameForm{Article: true}) + " ")
		}
		write(Text(c.DesignOf(v>>5, v&31).Name[:]))
	default:
		return false
	}
	return true
}

// amount writes a long number, with its unit unless the letter is v.
func (e *expansion) amount(letter byte) {
	low := e.next()
	e.out.WriteString(strconv.Itoa(int(int32(uint32(low) | uint32(e.next())<<16))))
	if letter == 'v' {
		return
	}
	if letter == 'V' && len(e.values) > 0 {
		e.unit = int(e.values[0]) // the kind is named behind the amount
	}
	if e.unit >= 0 {
		e.out.WriteString([...]string{"kT", "kT", "kT", "00", "mg", "% "}[e.unit])
	}
}

// CargoName is the name of a kind of cargo.
func CargoName(kind int) string {
	return [...]string{"Ironium", "Boranium", "Germanium", "Colonists", "Fuel"}[kind]
}

func (c *Client) planetOrFleet(id uint16) string {
	if id&subjectFleet != 0 {
		return c.FleetName(id)
	}
	return c.PlanetName(id)
}

// playerList names a set of players: "a, b and c".
func (c *Client) playerList(players uint16) string {
	var b strings.Builder
	for player := uint16(0); player < c.Game.Header.PlayerCount; player++ {
		if players>>player&1 == 0 {
			continue
		}
		if b.Len() > 0 {
			if players>>player > 1 {
				b.WriteString(", ")
			} else {
				b.WriteString(" and ")
			}
		}
		b.WriteString(c.PlayerName(player, NameForm{Plural: true, Article: true}))
	}
	return b.String()
}

// OwnFleetName is the name of a fleet of the player, which may be gone, by the code of Game.FleetNameCode.
func (c *Client) OwnFleetName(code uint16) string {
	const manyDesigns, fleet, mostLetters = 0x2000, 1241, 28
	d := &c.Game.ShipDesigns[c.Player][code>>9&15]
	name := Text(d.Name[:])
	if d.IsFree() {
		name = c.text(fleet)
	} else if code&manyDesigns != 0 {
		r := []rune(name)
		name = string(r[:min(len(r), mostLetters)]) + "+"
	}
	return fmt.Sprintf("%s #%d", name, code&511+1)
}

// DesignOf is a design of a player; starbases have the slots from 16 on.
func (c *Client) DesignOf(owner, slot uint16) *engine.ShipDesign {
	if slot >= engine.StarbaseDesignBase {
		return &c.Game.StarbaseDesigns[owner][slot-engine.StarbaseDesignBase]
	}
	return &c.Game.ShipDesigns[owner][slot]
}

// PartName is the name of a part or hull, by the bit of its category.
func (c *Client) PartName(category uint16, item uint8) string {
	switch category {
	case engine.PartsShipHulls:
		return c.Game.Data.Hulls.Ships[item].Name
	case engine.PartsStarbaseHulls:
		return c.Game.Data.Hulls.Starbases[item].Name
	}
	return c.Game.Part(category, item).Name
}
