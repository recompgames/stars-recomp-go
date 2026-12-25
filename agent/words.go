package agent

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/recompgames/stars-recomp-go/engine"
)

// The words that tools take and give for the numbers of the game: the place in a list is the number.
var (
	cargoKinds    = []string{"ironium", "boranium", "germanium", "colonists", "fuel"}
	techFields    = []string{"energy", "weapons", "propulsion", "construction", "electronics", "biotechnology"}
	nextFields    = append(slices.Clone(techFields), "same", "lowest")
	relationNames = []string{"neutral", "friend", "enemy"}
	taskNames     = []string{"none", "transport", "colonize", "remote_mining", "merge", "scrap", "lay_mines", "patrol", "route", "transfer"}
	cargoActions  = []string{"none", "load_all", "unload_all", "load_exactly", "unload_exactly", "fill_to_percent", "wait_for_percent", "load_dunnage", "set_amount_to", "set_waypoint_to"}
	tactics       = []string{"disengage", "disengage_if_challenged", "minimize_damage_to_self", "maximize_net_damage", "maximize_damage_ratio", "maximize_damage"}
	battleTargets = []string{"none", "any", "starbase", "armed_ships", "bombers_and_freighters", "unarmed_ships", "fuel_transports", "freighters"}
	attackWhom    = []string{"nobody", "enemies", "neutrals_and_enemies", "everyone"}
	primaryTraits = []string{"hyper_expansion", "super_stealth", "war_monger", "claim_adjuster", "inner_strength", "space_demolition", "packet_physics", "interstellar_traveler", "alternate_reality", "jack_of_all_trades"}
	lesserTraits  = []string{"improved_fuel_efficiency", "total_terraforming", "advanced_remote_mining", "improved_starbases", "generalized_research", "ultimate_recycling", "mineral_alchemy", "no_ram_scoop_engines", "cheap_engines", "only_basic_remote_mining", "no_advanced_scanners", "low_starting_population", "bleeding_edge_technology", "regenerating_shields"}
	// By the bit of the category.
	partKinds = []string{"engines", "scanners", "shields", "armor", "beams", "torpedoes", "bombs", "robots", "mine_layers", "orbital", "starbase_hulls", "electrical", "mechanical", "terraforming", "ship_hulls", "planetary"}
	// What a planet builds besides ships, by engine.Prod...; number 10 is not used.
	planetItems = []string{"auto_mines", "auto_factories", "auto_defenses", "auto_alchemy", "auto_min_terraform", "auto_max_terraform", "auto_packets", "factory", "mine", "defense", "", "alchemy", "terraform", "genesis_device", "packet_ironium", "packet_boranium", "packet_germanium", "packet_mixed"}
)

const (
	planetScanner  = "scanner"
	shipItem       = "ship:"
	starbaseItem   = "starbase:"
	designable     = engine.PartsEngines | engine.PartsScanners | engine.PartsShields | engine.PartsArmor | engine.PartsBeams | engine.PartsTorpedoes | engine.PartsBombs | engine.PartsRobots | engine.PartsMineLayers | engine.PartsOrbital | engine.PartsElectrical | engine.PartsMechanical
	colonistsPerKT = 100
)

// number is the place of a word in a list. what says what the word is, for the refusal.
func number(what, word string, words []string) (int, error) {
	if n := slices.Index(words, word); n >= 0 && word != "" {
		return n, nil
	}
	return 0, fmt.Errorf("%q is no %s: use one of %s", word, what, strings.Join(slices.DeleteFunc(slices.Clone(words), func(s string) bool { return s == "" }), ", "))
}

// word is that of a number, which a damaged or newer file may have too high.
func word(n int, words []string) string {
	if n < len(words) {
		return words[n]
	}
	return "unknown"
}

// kindsOf lists the kinds of parts in a mask.
func kindsOf(categories uint16) (kinds []string) {
	for n, kind := range partKinds {
		if categories>>n&1 != 0 {
			kinds = append(kinds, kind)
		}
	}
	return kinds
}

func partID(category uint16, item uint8) string {
	return strings.Join(kindsOf(category), "+") + ":" + strconv.Itoa(int(item))
}

// itemID names an entry of a production queue.
func itemID(e engine.ProdItem) string {
	item := int(e.Item())
	switch {
	case e.Class() == engine.ProdClassShip && item >= engine.StarbaseDesignBase:
		return starbaseItem + strconv.Itoa(item)
	case e.Class() == engine.ProdClassShip:
		return shipItem + strconv.Itoa(item)
	case item >= engine.ProdScannerFirst:
		return planetScanner
	}
	return planetItems[item]
}
