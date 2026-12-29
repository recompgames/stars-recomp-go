package agent

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/internal/mcp"
)

func addEmpireTools(server *mcp.Server, s Place) {
	addOrder(server, s, "set_production", "Gives an own planet a new production queue in place of the old one. What was already paid for an item that stays in the queue is kept, and lost for one that does not. It answers with the planet as it is then.", false, setProduction)
	addOrder(server, s, "set_packet_target", "Sets the planet to which the mass driver of an own planet throws mineral packets, and their warp. It answers with the planet as it is then.", false, setPacketTarget)
	addOrder(server, s, "set_ship_route", "Sets the planet to which fleets at an own planet go that are new or have the task route. It answers with the planet as it is then.", false, setShipRoute)
	addOrder(server, s, "set_research", "Sets what is researched and how much of the resources goes into it. It answers as get_research does.", false, setResearch)
	addOrder(server, s, "create_design", "Makes a new ship or starbase design. list_parts gives the hulls with their slots, and the parts. It answers with the design, its cost and its mass, or says why a part does not fit.", false, createDesign)
	addOrder(server, s, "delete_design", "Deletes an own design, and with it all ships or starbases of that design that exist. Without confirm: true it changes nothing and only tells how many would be lost.", true, deleteDesign)
	addOrder(server, s, "set_battle_plan", "Changes a battle plan, or makes a new one when plan is left out. What is left out stays as it is; a new plan begins as a copy of plan 0. It answers with all plans.", false, setBattlePlan)
	addOrder(server, s, "delete_battle_plan", "Deletes a battle plan. Its fleets get the plan before it, and the plans behind it move up by one number. It answers with all plans.", true, deleteBattlePlan)
	addOrder(server, s, "set_relation", "Sets what this player holds of another player. It answers as get_players does.", false, setRelation)
	addOrder(server, s, "send_message", "Writes a message that other players get with the next turn.", false, sendMessage)
}

// ownPlanetID checks that a planet belongs to the player.
func ownPlanetID(c *client.Client, id int) (uint16, error) {
	planet, err := planetID(c, id)
	if err != nil {
		return 0, err
	}
	if p := c.Game.PlanetByID(planet); p == nil || p.Owner != c.Player {
		return 0, fmt.Errorf("the planet %d does not belong to the player", id)
	}
	return planet, nil
}

type productionArgument struct {
	planetArgument
	Queue     []itemToBuild `json:"queue" jsonschema:"the whole queue, at most 40 lines; an empty one stops production"`
	Leftovers *bool         `json:"only_leftovers_to_research,omitempty" jsonschema:"whether research gets only what production leaves; stays as it is when it is left out"`
}

type itemToBuild struct {
	Item     string `json:"item" jsonschema:"as can_build and production_queue of get_planet name it. Items that begin with auto_ stay in the queue and are built again every year, at most so many as the quantity says and as the planet can use"`
	Quantity int    `json:"quantity" jsonschema:"1 to 1020"`
}

// parseItem is the opposite of itemID.
func parseItem(id string) (engine.ProdItem, error) {
	if id == planetScanner {
		return engine.PackProdItem(engine.ProdScannerBest, 1, engine.ProdClassPlanet), nil
	}
	for _, kind := range []struct {
		prefix      string
		first, last int
	}{{shipItem, 0, engine.StarbaseDesignBase - 1}, {starbaseItem, engine.StarbaseDesignBase, engine.StarbaseDesignBase + engine.StarbaseDesignsPerPlayer - 1}} {
		if digits, ok := strings.CutPrefix(id, kind.prefix); ok {
			n, err := strconv.Atoi(digits)
			if err != nil || n < kind.first || n > kind.last {
				return 0, fmt.Errorf("%q: the number of the design goes from %d to %d", id, kind.first, kind.last)
			}
			return engine.PackProdItem(uint16(n), 1, engine.ProdClassShip), nil
		}
	}
	n, err := number("item", id, planetItems)
	if err != nil {
		return 0, fmt.Errorf("%w, %s, %sN or %sN", err, planetScanner, shipItem, starbaseItem)
	}
	return engine.PackProdItem(uint16(n), 1, engine.ProdClassPlanet), nil
}

func sameItem(a, b engine.ProdItem) bool { return a.Class() == b.Class() && a.Item() == b.Item() }

func setProduction(c *client.Client, in productionArgument) (out planet, err error) {
	id, err := ownPlanetID(c, in.ID)
	if err != nil {
		return out, err
	}
	if len(in.Queue) > client.MostQueued {
		return out, fmt.Errorf("a queue has at most %d lines", client.MostQueued)
	}
	var wanted []engine.ProdItem
	for _, line := range in.Queue {
		item, err := parseItem(line.Item)
		if err != nil {
			return out, err
		}
		if line.Quantity < 1 || line.Quantity > client.MostOfAnItem {
			return out, fmt.Errorf("the quantity of %s goes from 1 to %d", line.Item, client.MostOfAnItem)
		}
		if n := len(wanted); n > 0 && sameItem(wanted[n-1], item) {
			return out, fmt.Errorf("%s stands in two lines that follow each other: make one of them", line.Item)
		}
		wanted = append(wanted, item.WithQuantity(uint16(line.Quantity)))
	}
	p := c.EditProduction(id)
	if err := fillQueue(p, wanted); err != nil {
		return out, err
	}
	if in.Leftovers != nil {
		p.SetLeftovers(*in.Leftovers)
	}
	p.Accept()
	return planetOf(c, id), nil
}

// fillQueue makes the queue the wanted one. An entry that stays is changed and not made anew, because it knows what
// was paid already.
func fillQueue(p *client.Production, wanted []engine.ProdItem) error {
	// Each entry serves the first line for its item that has none yet. What serves none goes, and none stays longer
	// than wanted; so everything that can be built again is free before something is added.
	served := make([]int, len(p.Planet.Queue))
	for n, e := range p.Planet.Queue {
		served[n] = -1
		for line, w := range wanted {
			if sameItem(w, e) && !slices.Contains(served[:n], line) {
				served[n] = line
				break
			}
		}
	}
	for n := len(served) - 1; n >= 0; n-- {
		have, keep := p.Planet.Queue[n].Quantity(), uint16(0)
		if served[n] >= 0 {
			keep = min(have, wanted[served[n]].Quantity())
		}
		if keep < have || keep == 0 {
			p.Line = n + 1
			p.Remove(have - keep)
		}
	}
	for n, w := range wanted {
		have := uint16(0)
		at := slices.IndexFunc(p.Planet.Queue[min(n, len(p.Planet.Queue)):], func(e engine.ProdItem) bool { return sameItem(e, w) })
		if at < 0 {
			p.Line = n
		} else {
			for p.Line = n + at + 1; p.Line > n+1; {
				p.Move(-1)
			}
			have = p.Planet.Queue[n].Quantity()
		}
		if have < w.Quantity() {
			if !p.Add(w, w.Quantity()-have) {
				return fmt.Errorf("the planet cannot build %s", itemID(w))
			}
			if got := p.Planet.Queue[n].Quantity(); got != w.Quantity() {
				return fmt.Errorf("the planet can build at most %d of %s there", got, itemID(w))
			}
		}
	}
	return nil
}

type packetArgument struct {
	planetArgument
	Target *int `json:"target_planet_id,omitempty" jsonschema:"where packets go; to no planet when it is left out"`
	Warp   int  `json:"warp,omitempty" jsonschema:"5 to 3 above mass_driver_warp of get_planet, which is chosen when it is left out"`
}

// aim lets the mass driver or the route of a planet lead to another planet, or to none.
func aim(c *client.Client, from uint16, target *int, route bool) error {
	to := from // stands for none
	if target != nil {
		id, err := planetID(c, *target)
		if err != nil {
			return err
		}
		if to = id; to == from {
			return errors.New("the target is the planet itself")
		}
	}
	c.Aim(to, route)
	return nil
}

func setPacketTarget(c *client.Client, in packetArgument) (out planet, err error) {
	const slowest, tooFast = engine.TargetWarpBase + 1, 3
	id, err := ownPlanetID(c, in.ID)
	if err != nil {
		return out, err
	}
	c.Command(engine.ObjectPlanet, id)
	best, _ := c.Game.MassDriverWarp(&c.Planet)
	if best == 0 {
		return out, errors.New("the planet has no mass driver")
	}
	if in.Warp == 0 {
		in.Warp = int(best)
	}
	if in.Warp < slowest || in.Warp > int(best)+tooFast {
		return out, fmt.Errorf("the warp of packets goes from %d to %d here", slowest, int(best)+tooFast)
	}
	if err := aim(c, id, in.Target, false); err != nil {
		return out, err
	}
	c.SetDriverWarp(uint16(in.Warp))
	return planetOf(c, id), nil
}

type shipRouteArgument struct {
	planetArgument
	Target *int `json:"target_planet_id,omitempty" jsonschema:"where the fleets go; they stay when it is left out"`
}

func setShipRoute(c *client.Client, in shipRouteArgument) (out planet, err error) {
	id, err := ownPlanetID(c, in.ID)
	if err != nil {
		return out, err
	}
	c.Command(engine.ObjectPlanet, id)
	if err := aim(c, id, in.Target, true); err != nil {
		return out, err
	}
	return planetOf(c, id), nil
}

type researchArgument struct {
	Field   string `json:"field,omitempty" jsonschema:"energy, weapons, propulsion, construction, electronics or biotechnology; stays when it is left out"`
	Next    string `json:"next_field,omitempty" jsonschema:"what comes after the next level: a field, same or lowest; stays when it is left out"`
	Percent *int   `json:"percent,omitempty" jsonschema:"0 to 100, the share of the resources that research takes; stays when it is left out"`
}

func setResearch(c *client.Client, in researchArgument) (out research, err error) {
	r := c.OpenResearch()
	for _, choice := range []struct {
		word  string
		words []string
		to    *uint8
	}{{in.Field, techFields, &r.Field}, {in.Next, nextFields, &r.Next}} {
		if choice.word != "" {
			n, err := number("field", choice.word, choice.words)
			if err != nil {
				return out, err
			}
			*choice.to = uint8(n)
		}
	}
	if in.Percent != nil {
		if *in.Percent < 0 || *in.Percent > 100 {
			return out, fmt.Errorf("percent goes from 0 to 100, and not to %d", *in.Percent)
		}
		r.SetPercent(*in.Percent)
	}
	err = r.Accept()
	out, _ = getResearch(c, nothing{})
	return out, err
}

type newDesign struct {
	Hull  int        `json:"hull" jsonschema:"the number of a hull as list_parts gives it"`
	Name  string     `json:"name" jsonschema:"at most 31 letters, digits or signs of the Latin-1 set"`
	Slots []slotFill `json:"slots" jsonschema:"what goes into the slots of the hull; the others stay empty"`
}

type slotFill struct {
	Slot  int    `json:"slot" jsonschema:"the number of the slot as list_parts gives it with the hull"`
	Part  string `json:"part" jsonschema:"as list_parts names it, like engines:1"`
	Count int    `json:"count,omitempty" jsonschema:"how many of it; as many as the slot takes when it is left out"`
}

// refusal gives an error of the game in its own words.
func refusal(c *client.Client, err error) error {
	var number client.Refusal
	if errors.As(err, &number) {
		return gameText(c, int(number))
	}
	return err
}

func gameText(c *client.Client, n int) error {
	text, _ := c.Game.Data.Text(n)
	return errors.New(text)
}

func createDesign(c *client.Client, in newDesign) (out design, err error) {
	starbase := in.Hull >= engine.FirstStarbaseHull
	if in.Hull < 0 || in.Hull >= int(engine.None) || !slices.Contains(c.UsableHulls(starbase), uint16(in.Hull)) {
		return out, fmt.Errorf("the player cannot build the hull %d", in.Hull)
	}
	if err := checkName(in.Name); err != nil {
		return out, err
	}
	d, err := c.CopyHull(uint16(in.Hull))
	if err != nil {
		return out, err
	}
	parts := c.PartsFor(designable, starbase)
	for _, fill := range in.Slots {
		if err := fillSlot(c, d, parts, fill); err != nil {
			return out, fmt.Errorf("slot %d: %w", fill.Slot, err)
		}
	}
	if err := d.Accept(in.Name); err != nil {
		return out, refusal(c, err)
	}
	return designOf(c, d.Place), nil
}

func fillSlot(c *client.Client, d *client.Designer, parts []engine.DesignSlot, fill slotFill) error {
	slots := c.Game.Hull(d.Hull).Slots
	if fill.Slot < 0 || fill.Slot >= len(slots) {
		return fmt.Errorf("the slots of this hull go from 0 to %d", len(slots)-1)
	}
	n := slices.IndexFunc(parts, func(p engine.DesignSlot) bool { return partID(p.Category, p.Item) == fill.Part })
	if n < 0 {
		return fmt.Errorf("the player cannot build the part %q into it", fill.Part)
	}
	part, room := parts[n], slots[fill.Slot]
	if why := d.WhyNot(part); why != 0 {
		return gameText(c, why)
	}
	if d.Slots[fill.Slot].Count != 0 {
		return errors.New("it is named twice")
	}
	if !d.Fits(part, fill.Slot) {
		return fmt.Errorf("%s does not fit: it takes %s", fill.Part, strings.Join(kindsOf(room.Categories), ", "))
	}
	least := 1
	if room.Categories&engine.PartsEngines != 0 {
		least = int(room.Max)
	}
	if fill.Count == 0 {
		fill.Count = int(room.Max)
	}
	if fill.Count < least || fill.Count > int(room.Max) {
		return fmt.Errorf("the count goes from %d to %d", least, room.Max)
	}
	part.Count = uint8(fill.Count)
	d.Put(part, client.FromList, fill.Slot)
	return nil
}

type deleteArgument struct {
	Design  int  `json:"design" jsonschema:"the number of an own design as list_designs gives it"`
	Confirm bool `json:"confirm,omitempty" jsonschema:"true to really delete it"`
}

type deleted struct {
	Deleted bool         `json:"deleted"`
	Name    string       `json:"name"`
	Lost    int          `json:"ships_lost" jsonschema:"ships or starbases of the design that are lost with it, or would be"`
	Queued  int          `json:"in_production_lost" jsonschema:"those in production queues"`
	Designs []designLine `json:"own_designs" jsonschema:"the designs that the player has now"`
}

func deleteDesign(c *client.Client, in deleteArgument) (out deleted, err error) {
	p, err := designArgument{Design: in.Design}.place(c)
	if err != nil {
		return out, err
	}
	if !c.CanDeleteDesign(p) {
		return out, errors.New("the race lives in starbases of this design")
	}
	d := c.Design(p)
	queued, _ := c.QueuedShips(p.Number())
	out = deleted{Deleted: in.Confirm, Name: client.Text(d.Name[:]), Lost: int(d.TotalRemaining), Queued: int(queued), Designs: []designLine{}}
	if in.Confirm {
		err = c.DeleteDesign(p)
	}
	for _, own := range slices.Concat(c.OwnDesigns(false), c.OwnDesigns(true)) {
		out.Designs = append(out.Designs, designLineOf(c, own))
	}
	return out, err
}

type battlePlanArgument struct {
	Plan         *int   `json:"plan,omitempty" jsonschema:"the number of the plan; a new one is made when it is left out"`
	Name         string `json:"name,omitempty" jsonschema:"at most 31 letters; that of plan 0 cannot be changed"`
	Primary      string `json:"primary_target,omitempty" jsonschema:"none, any, starbase, armed_ships, bombers_and_freighters, unarmed_ships, fuel_transports or freighters"`
	Secondary    string `json:"secondary_target,omitempty" jsonschema:"as primary_target"`
	Tactic       string `json:"tactic,omitempty" jsonschema:"disengage, disengage_if_challenged, minimize_damage_to_self, maximize_net_damage, maximize_damage_ratio or maximize_damage"`
	Attack       string `json:"attack,omitempty" jsonschema:"nobody, enemies, neutrals_and_enemies, everyone or one_player"`
	AttackPlayer int    `json:"attack_player,omitempty" jsonschema:"the number of another player, with attack: one_player"`
	DumpCargo    *bool  `json:"dump_cargo,omitempty" jsonschema:"whether cargo is thrown away in a battle"`
}

func setBattlePlan(c *client.Client, in battlePlanArgument) (out battlePlans, err error) {
	plans := c.OpenPlans()
	plans.Show(0)
	switch {
	case in.Plan == nil && !plans.CanCopy():
		return out, errors.New("the player has as many battle plans as there can be")
	case in.Plan == nil:
		plans.Copy()
	case *in.Plan < 0 || *in.Plan >= len(plans.Names()):
		return out, fmt.Errorf("there is no battle plan %d", *in.Plan)
	default:
		plans.Show(*in.Plan)
	}
	if in.Name != "" {
		if plans.Shown == 0 {
			return out, errors.New("the name of plan 0 cannot be changed")
		}
		if err := checkName(in.Name); err != nil {
			return out, err
		}
		plans.Rename(in.Name)
	}
	for _, choice := range []struct {
		what, word string
		words      []string
		set        func(int)
	}{{"target", in.Primary, battleTargets, plans.SetPrimary}, {"target", in.Secondary, battleTargets, plans.SetSecondary}, {"tactic", in.Tactic, tactics, plans.SetTactic}} {
		if choice.word != "" {
			n, err := number(choice.what, choice.word, choice.words)
			if err != nil {
				return out, err
			}
			choice.set(n)
		}
	}
	if in.Attack != "" || in.AttackPlayer != 0 {
		who, err := in.whom(c)
		if err != nil {
			return out, err
		}
		plans.SetWho(who)
	}
	if in.DumpCargo != nil {
		plans.SetDump(*in.DumpCargo)
	}
	plans.Keep()
	return getBattlePlans(c, nothing{})
}

// whom gives the line of the list of whom a plan attacks.
func (in battlePlanArgument) whom(c *client.Client) (int, error) {
	if c.Game.Header.Options()&engine.GameOnePerson != 0 {
		return 0, errors.New("whom a plan attacks cannot be chosen in a game for one person")
	}
	if in.Attack != onePlayer {
		if in.AttackPlayer != 0 {
			return 0, errors.New("attack_player goes with attack: one_player")
		}
		return number("choice of whom to attack", in.Attack, append(slices.Clone(attackWhom), onePlayer))
	}
	line, err := otherPlayer(c, in.AttackPlayer)
	return len(attackWhom) + line, err
}

// otherPlayer gives the line of another player in the list of them.
func otherPlayer(c *client.Client, number int) (int, error) {
	line := slices.IndexFunc(c.OtherPlayers(), func(p uint16) bool { return playerNumber(p) == number })
	if line < 0 {
		return 0, fmt.Errorf("%d is not the number of another player", number)
	}
	return line, nil
}

type planToDelete struct {
	Plan int `json:"plan" jsonschema:"the number of the plan; plan 0 always stays"`
}

func deleteBattlePlan(c *client.Client, in planToDelete) (out battlePlans, err error) {
	plans := c.OpenPlans()
	if in.Plan < 1 || in.Plan >= len(plans.Names()) {
		return out, fmt.Errorf("there is no battle plan %d that can be deleted", in.Plan)
	}
	plans.Show(in.Plan)
	err = plans.Delete()
	out, _ = getBattlePlans(c, nothing{})
	return out, err
}

type relationArgument struct {
	Player   int    `json:"player" jsonschema:"the number of the other player"`
	Relation string `json:"relation" jsonschema:"neutral, friend or enemy"`
}

func setRelation(c *client.Client, in relationArgument) (out players, err error) {
	if _, err := otherPlayer(c, in.Player); err != nil {
		return out, err
	}
	n, err := number("relation", in.Relation, relationNames)
	if err != nil {
		return out, err
	}
	other := uint16(in.Player - 1)
	if r := c.OpenRelations(); r.With(other) != n {
		r.Set(other, n)
		r.Keep()
	}
	return getPlayers(c, nothing{})
}

type messageArgument struct {
	To   int    `json:"to_player" jsonschema:"the number of the player who gets it, or 0 for all"`
	Text string `json:"text" jsonschema:"at most 968 letters of the Latin-1 set, without line breaks"`
}

func sendMessage(c *client.Client, in messageArgument) (out message, err error) {
	if in.To != 0 {
		if _, err := otherPlayer(c, in.To); err != nil {
			return out, err
		}
	}
	if n := len([]rune(in.Text)); n == 0 || n > client.MostCommentText {
		return out, fmt.Errorf("a message has 1 to %d letters", client.MostCommentText)
	}
	if err := checkLetters(in.Text); err != nil {
		return out, err
	}
	c.StoreComment(len(c.Comments), uint16(in.To), in.Text)
	return messageOf(c, c.AllMessages()+len(c.Comments)-1), nil
}
