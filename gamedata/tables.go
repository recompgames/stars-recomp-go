package gamedata

import (
	"cmp"
	"math"
	"slices"
)

// Data holds the tables of the program. It is read-only after Load. The index
// in a slice is the item or number that the rules use.
type Data struct {
	Image *Image

	// Parts is indexed by the number of the category's bit (see PartEngines …).
	// The entries of the two hull categories are empty: see Hulls.
	Parts    [16][]Part
	Hulls    Hulls
	Races    Races
	Rules    Rules
	AI       AI
	Tutorial Tutorial

	texts       []string
	messages    []string
	valueCounts []int8
	planetNames []string
	tutorial    []string
}

// Numbers of the category bits: a DesignSlot's Category is 1 << number.
const (
	PartEngines = iota
	PartScanners
	PartShields
	PartArmor
	PartBeams
	PartTorpedoes
	PartBombs
	PartMiningRobots
	PartMineLayers
	PartOrbital
	PartStarbaseHulls
	PartElectrical
	PartMechanical
	PartTerraforming
	PartShipHulls
	PartPlanetary
)

// TechLevels are in the order energy, weapons, propulsion, construction,
// electronics, biotechnology.
type TechLevels [6]int8

// Minerals are ironium, boranium, germanium in kT.
type Minerals [3]uint16

// Common is the start of every part and hull.
type Common struct {
	Number    uint16     `json:"number"` // item + 1
	Name      string     `json:"name"`
	Tech      TechLevels `json:"tech"`
	Mass      uint16     `json:"mass"`
	Resources uint16     `json:"resources"`
	Minerals  Minerals   `json:"minerals"`
	Picture   uint16     `json:"picture"`
}

// Part is a component. Fields that the records of a category do not have are 0;
// data-tables.md section 3.3 has their meaning.
type Part struct {
	Common
	Value      int16     `json:"value"`
	Power      int16     `json:"power"`
	Initiative int16     `json:"initiative"`
	Kind       int16     `json:"kind"`
	FuelUse    [12]int16 `json:"fuel_use"` // engines only, by warp
}

type Hulls struct {
	Ships             []Hull   `json:"ship_hulls"`
	Starbases         []Hull   `json:"starbase_hulls"` // hull number - 32
	ShipTemplates     []Design `json:"ship_templates"`
	StarbaseTemplates []Design `json:"starbase_templates"`
}

type Hull struct {
	Common
	Hold       uint16     `json:"hold"` // starbase: heaviest hull the dock builds, 0 none, 0xffff any
	Fuel       uint16     `json:"fuel"`
	Armor      uint16     `json:"armor"`
	Initiative uint16     `json:"initiative"` // bits 0-5 of Traits
	Traits     uint16     `json:"traits"`
	HoldStart  uint8      `json:"hold_start"`
	HoldEnd    uint8      `json:"hold_end"`
	Slots      []HullSlot `json:"slots"`
}

type HullSlot struct {
	Categories uint16 `json:"categories"` // mask
	Max        uint8  `json:"max"`
	Place      uint8  `json:"place"` // x low nibble, y high nibble
}

// Design is a ready-made design.
type Design struct {
	Hull         uint16       `json:"hull"`
	Name         string       `json:"name"`
	Mass         uint16       `json:"mass"`
	Resources    uint16       `json:"resources"`
	Minerals     Minerals     `json:"minerals"`
	Picture      uint16       `json:"picture"`
	DockCapacity uint16       `json:"dock_capacity"`
	Unknown36    [2]uint8     `json:"-"` // not in the extractor's output
	Strength     uint16       `json:"strength"`
	Slots        []DesignSlot `json:"slots"`
	Flags        uint8        `json:"flags"`
}

type DesignSlot struct {
	Category uint16 `json:"category"` // one bit
	Item     uint8  `json:"item"`
	Count    uint8  `json:"count"`
}

type Races struct {
	Standard    []Race    `json:"standard"`
	Computer    [6][]Race `json:"computer"` // by kind and level
	RandomNames []string  `json:"random_names"`
}

// PlayerRecord is the original's Player structure.
type PlayerRecord [192]byte

type Race struct {
	Name            string       `json:"name"`
	PluralName      string       `json:"plural_name"`
	RecordFlags     uint8        `json:"record_flags"`
	StatusFlags     uint8        `json:"status_flags"`
	EnvCenter       [3]int8      `json:"env_center"`
	EnvLow          [3]int8      `json:"env_low"`
	EnvHigh         [3]int8      `json:"env_high"`
	GrowthRate      int8         `json:"growth_rate"`
	TechLevels      [6]int8      `json:"tech_levels"`
	ResearchPercent int8         `json:"research_percent"`
	ResearchFields  uint8        `json:"research_fields"`
	Attrs           [16]int8     `json:"attrs"`
	TraitBits       uint32       `json:"trait_bits"`
	Raw             PlayerRecord `json:"raw"`
}

type Rules struct {
	RandomSeedValues        []int16             `json:"random_seed_values"`
	ResearchLevelCosts      []uint32            `json:"research_level_costs"`
	Minefields              [3]Minefield        `json:"minefields"`
	BattleStartSquares      map[int][]Square    `json:"battle_start_squares"` // by number of sides, 1 to 16
	DefaultBattlePlans      []BattlePlan        `json:"default_battle_plans"`
	ColonistsByStarbaseHull []int32             `json:"colonists_by_starbase_hull"`
	RaceAttributeHighest    []int8              `json:"race_attribute_highest"`
	RaceAttributeLowest     []int8              `json:"race_attribute_lowest"`
	RacePointsResearch      map[int]int16       `json:"race_points_research"` // 1 to 6
	RacePointsLesserTraits  []int16             `json:"race_points_lesser_traits"`
	RacePointsPrimaryTraits []int16             `json:"race_points_primary_traits"`
	Constants               map[string]Constant `json:"constants"`
	FileTextCode            FileTextCode        `json:"file_text_code"`
	DesignerLines           DesignerLines       `json:"designer_lines"`
	BrowserCategories       []uint16            `json:"browser_categories"`
}

type Minefield struct {
	Type         string   `json:"type"`
	HitChance    int16    `json:"hit_chance"`
	FleetDamage  [2]int16 `json:"fleet_damage"`  // without and with ram scoops
	EngineDamage [2]int16 `json:"engine_damage"` // the same
	SafeWarp     int16    `json:"safe_warp"`
}

type Square struct {
	X uint8 `json:"x"`
	Y uint8 `json:"y"`
}

type BattlePlan struct {
	Flags     uint8  `json:"flags"`
	Targets   uint8  `json:"targets"`
	AttackWho uint8  `json:"attack_who"`
	Name      string `json:"name"`
}

// Constant is a floating point constant of the data segment.
type Constant struct {
	Offset uint16
	Single bool   // a 32-bit float; Bits then holds 32 bits
	Bits   uint64 // the exact pattern
}

func (c Constant) Float64() float64 {
	if c.Single {
		return float64(math.Float32frombits(uint32(c.Bits)))
	}
	return math.Float64frombits(c.Bits)
}

// FileTextCode has the tables for the packed texts in game files.
type FileTextCode struct {
	LetterCodes []uint16 `json:"letter_codes"`
	Characters  string   `json:"characters"`
	Signs       string   `json:"signs"`
}

type DesignerLines struct {
	StarbaseTexts      []uint16 `json:"starbase_texts"`
	StarbaseCategories []uint16 `json:"starbase_categories"`
	ShipTexts          []uint16 `json:"ship_texts"`
	ShipCategories     []uint16 `json:"ship_categories"`
	SlotKindTexts      []uint16 `json:"slot_kind_texts"`
	SlotKindCategories []uint16 `json:"slot_kind_categories"`
}

// AI has the lists of the computer players, by "kind_0", "kind_1", "kind_2",
// "kind_4" and "kind_5". Offsets are those that the C uses to name a list.
type AI struct {
	SlotKinds               [][]Candidate             `json:"slot_kinds"`
	DesignLists             map[string][]DesignList   `json:"design_lists"`
	StarbaseLists           []StarbaseList            `json:"starbase_lists"`
	Kind4SmallStarbaseLists map[int]uint8             `json:"kind_4_small_starbase_lists"`
	Kind4LargeStarbaseLists map[int]uint8             `json:"kind_4_large_starbase_lists"`
	PacketRangeSquared      []int32                   `json:"packet_range_squared"`
	ResearchGoals           map[string][]ResearchGoal `json:"research_goals"`
}

type Candidate struct {
	Category uint16 `json:"category"` // one bit
	BestItem uint8  `json:"best_item"`
	Tries    uint8  `json:"tries"` // how many items to try downwards
}

type DesignList struct {
	Offset    int   `json:"offset"`
	SlotKinds []int `json:"slot_kinds"`
}

type StarbaseList struct {
	Offset    int   `json:"offset"`
	Hull      int   `json:"hull"` // from 0
	SlotKinds []int `json:"slot_kinds"`
}

type ResearchGoal struct {
	Field uint8 `json:"field"`
	Level uint8 `json:"level"`
}

// Tutorial has the queues and orders that the tutorial compares the player's with.
type Tutorial struct {
	DefaultQueues   []Queue         `json:"default_queues"`
	TransportOrders TransportOrders `json:"transport_orders"`
}

type Queue struct {
	Kind  uint8      `json:"kind"`
	Count uint8      `json:"count"`
	Items [12]uint16 `json:"items"`
}

type TransportOrders struct {
	LoadColonists   [5]uint16 `json:"load_colonists"`
	UnloadColonists [5]uint16 `json:"unload_colonists"`
	LoadAll         [5]uint16 `json:"load_all"`
	UnloadAll       [5]uint16 `json:"unload_all"`
}

// Load reads all tables and texts from the bytes of the program file.
func Load(exe []byte) (*Data, error) {
	im, err := Open(exe)
	if err != nil {
		return nil, err
	}
	d := &Data{Image: im, Hulls: readHulls(im), Races: readRaces(im), Rules: readRules(im), Tutorial: readTutorial(im)}
	for _, t := range partTables {
		d.Parts[t.category] = records(im.Segment(2), t.offset, t.size, t.count, readPart)
	}
	d.AI = readAI(im, d.Hulls.Starbases)
	d.readTexts()
	return d, nil
}

func records[T any](segment []byte, at, size, count int, read func([]byte) T) []T {
	out := make([]T, count)
	for n := range out {
		out[n] = read(segment[at+n*size : at+(n+1)*size])
	}
	return out
}

// ---- parts and hulls

const engineSize = 78

// partTables is part_tables of src/game/parts.c without the hulls; offsets are in segment 2.
var partTables = [...]struct {
	name                          string
	category, count, size, offset int
}{
	{"engines", PartEngines, 16, engineSize, 0x4b9c},
	{"scanners", PartScanners, 16, 56, 0x4594},
	{"shields", PartShields, 10, 54, 0x4378},
	{"armor", PartArmor, 12, 54, 0x4914},
	{"beams", PartBeams, 24, 60, 0x268c},
	{"torpedoes", PartTorpedoes, 12, 60, 0x2c2c},
	{"bombs", PartBombs, 15, 58, 0x2efc},
	{"mining_robots", PartMiningRobots, 8, 54, 0x39c4},
	{"mine_layers", PartMineLayers, 10, 54, 0x3b74},
	{"orbital", PartOrbital, 16, 56, 0x000f},
	{"electrical", PartElectrical, 17, 54, 0x3fe2},
	{"mechanical", PartMechanical, 11, 54, 0x3d90},
	{"terraforming", PartTerraforming, 20, 54, 0x3262},
	{"planetary", PartPlanetary, 15, 54, 0x369a},
}

func readCommon(raw []byte) Common {
	return Common{
		Number: get[uint16](raw, 0), Tech: get[TechLevels](raw, 2), Name: cText(raw[8:40]),
		Mass: get[uint16](raw, 40), Resources: get[uint16](raw, 42), Minerals: get[Minerals](raw, 44), Picture: get[uint16](raw, 50),
	}
}

func readPart(raw []byte) Part {
	p := Part{Common: readCommon(raw)}
	if len(raw) == engineSize {
		p.Kind, p.FuelUse = get[int16](raw, 52), get[[12]int16](raw, 54)
		return p
	}
	for n, field := range []*int16{&p.Value, &p.Power, &p.Initiative, &p.Kind} {
		if at := 52 + 2*n; at < len(raw) {
			*field = get[int16](raw, at)
		}
	}
	return p
}

func readHulls(im *Image) Hulls {
	s := im.Segment(2)
	return Hulls{
		Ships: records(s, 0x14ac, 143, 32, readHull), Starbases: records(s, 0x05c3, 143, 5, readHull),
		ShipTemplates: records(s, 0x088e, 141, 22, readDesign), StarbaseTemplates: records(s, 0x038f, 141, 4, readDesign),
	}
}

func readSlots(raw []byte) []DesignSlot { return values[DesignSlot](raw, 58, int(raw[122])) }

func readHull(raw []byte) Hull {
	traits := get[uint16](raw, 123)
	h := Hull{
		Common: readCommon(raw), Hold: get[uint16](raw, 52), Fuel: get[uint16](raw, 54), Armor: get[uint16](raw, 56),
		Initiative: traits & 63, Traits: traits, HoldEnd: raw[125], HoldStart: raw[126],
	}
	for n, s := range readSlots(raw) {
		h.Slots = append(h.Slots, HullSlot{s.Category, s.Count, raw[127+n]})
	}
	return h
}

func readDesign(raw []byte) Design {
	return Design{
		Hull: get[uint16](raw, 0), Name: cText(raw[8:40]), Mass: get[uint16](raw, 40), Resources: get[uint16](raw, 42),
		Minerals: get[Minerals](raw, 44), Picture: get[uint16](raw, 50), DockCapacity: get[uint16](raw, 52),
		Unknown36: get[[2]uint8](raw, 54), Strength: get[uint16](raw, 56), Slots: readSlots(raw), Flags: raw[124],
	}
}

// ---- races and rules

func readRace(raw []byte) Race {
	return Race{
		Name: cText(raw[128:160]), PluralName: cText(raw[160:192]), RecordFlags: raw[6], StatusFlags: raw[7],
		EnvCenter: get[[3]int8](raw, 16), EnvLow: get[[3]int8](raw, 19), EnvHigh: get[[3]int8](raw, 22), GrowthRate: int8(raw[25]),
		TechLevels: get[[6]int8](raw, 26), ResearchPercent: int8(raw[56]), ResearchFields: raw[57],
		Attrs: get[[16]int8](raw, 62), TraitBits: get[uint32](raw, 78), Raw: PlayerRecord(raw),
	}
}

func readRaces(im *Image) Races {
	ds := im.Segment(dgroup)
	r := Races{Standard: records(ds, 0x0de2, 192, 7, readRace)}
	for kind := range r.Computer {
		r.Computer[kind] = records(im.Segment(15), 0x0061+kind*4*192, 192, 4, readRace)
	}
	for _, at := range values[uint16](ds, 0x13de, 24) {
		r.RandomNames = append(r.RandomNames, cText(ds[at:]))
	}
	return r
}

// constants are the floating point numbers that the formulas read from the data segment.
var constants = [...]struct {
	name   string
	offset uint16
	single bool
}{
	{"a_third", 8024, false}, {"planet_value_round", 8032, false}, {"resources_tenth", 8040, false}, {"resources_round", 8048, false},
	{"fuel_almost_one", 8056, false}, {"fuel_per_kt", 8064, false}, {"distance_round_up", 8072, false}, {"fuel_one", 8080, false},
	{"planet_turn_quarter", 0x1fd4, true}, {"planet_turn_ten_thousand", 0x1fe0, false}, {"planet_turn_hundred", 0x1fe8, false},
	{"planet_turn_half", 0x1ff0, false}, {"raid_half", 8196, false}, {"raid_one", 8204, false}, {"raid_ten_thousand", 8212, true},
	{"race_points_percent", 8224, false}, {"race_points_immune_width", 8232, false}, {"race_points_tenth", 8240, false},
	{"race_points_half", 8248, false}, {"ai_rounding", 8272, false}, {"just_below_one", 0x207c, false}, {"gate_nearly_one", 8324, false},
	{"ai_damage_per_kt", 8340, false}, {"ai_loss_two_drivers", 8348, false}, {"ai_loss_one_driver", 8356, false}, {"ai_spread", 8364, false},
	{"ai_half_spread", 8372, false}, {"ai_own_packet_years", 8380, false}, {"ai_attack_packet_years", 8388, false},
	{"ai_rest_two_drivers", 8396, false}, {"ai_rest_one_driver", 8404, false},
}

// EmptySlotCategories lists the masks of what the slots of the hulls take, in the order of the pictures of empty slots.
func (d *Data) EmptySlotCategories() []uint16 {
	return values[uint16](d.Image.Segment(dgroup), 0x0c4c, 21)
}

func readRules(im *Image) Rules {
	ds, points, designer := im.Segment(dgroup), im.Segment(28), im.Segment(25)
	r := Rules{
		RandomSeedValues:        values[int16](im.Segment(8), 0x8554, 128),
		ResearchLevelCosts:      values[uint32](im.Segment(27), 0x064e, 27),
		BattleStartSquares:      map[int][]Square{},
		ColonistsByStarbaseHull: values[int32](ds, 0x0894, 5),
		RaceAttributeHighest:    values[int8](points, 0x0300, 16),
		RaceAttributeLowest:     values[int8](points, 0x0310, 16),
		RacePointsResearch:      map[int]int16{},
		RacePointsLesserTraits:  values[int16](points, 0x02d0, 14),
		RacePointsPrimaryTraits: values[int16](points, 0x02ec, 10),
		Constants:               map[string]Constant{},
		FileTextCode:            FileTextCode{values[uint16](ds, 0x1558, 26), latin1(ds[0x158c : 0x158c+27]), cText(ds[0x15aa:])},
		DesignerLines: DesignerLines{
			values[uint16](designer, 141, 8), values[uint16](designer, 157, 8), values[uint16](designer, 173, 13),
			values[uint16](designer, 199, 13), values[uint16](designer, 225, 14), values[uint16](designer, 253, 14),
		},
		BrowserCategories: values[uint16](im.Segment(27), 1582, 16),
	}
	m := get[struct {
		Hit           [3]int16
		Fleet, Engine [3][2]int16
		Warp          [3]int16
	}](im.Segment(22), 0x0e6e)
	for n, name := range []string{"standard", "heavy", "speed_trap"} {
		r.Minefields[n] = Minefield{name, m.Hit[n], m.Fleet[n], m.Engine[n], m.Warp[n]}
	}
	at := 0x0306
	for sides := 1; sides <= 16; sides++ {
		for range sides {
			s := im.Segment(30)[at]
			r.BattleStartSquares[sides] = append(r.BattleStartSquares[sides], Square{s & 15, s >> 4})
			at++
		}
	}
	r.DefaultBattlePlans = records(im.Segment(15), 0x1261, 36, 5, func(raw []byte) BattlePlan {
		return BattlePlan{raw[1], raw[2], raw[3], cText(raw[4:])}
	})
	for n, v := range values[int16](points, 0x02c4, 6) {
		r.RacePointsResearch[n+1] = v
	}
	for _, c := range constants {
		bits := uint64(get[uint32](ds, int(c.offset)))
		if !c.single {
			bits = get[uint64](ds, int(c.offset))
		}
		r.Constants[c.name] = Constant{c.offset, c.single, bits}
	}
	return r
}

func readTutorial(im *Image) Tutorial {
	s := im.Segment(31)
	return Tutorial{
		DefaultQueues:   values[Queue](s, 0x01ae, 2),
		TransportOrders: get[TransportOrders](s, 0x01e2),
	}
}

// ---- computer players

// aiLists: where the design lists of each kind start, relative to the table of the kind; the last number is the end.
var aiLists = [...]struct {
	name            string
	segment, offset int
	starts          []int
	goalSegment     int
	goalOffset      int
	goals           int
}{
	{"kind_0", 17, 548, []int{0, 7, 14, 21, 28, 35, 42, 49, 56, 63, 70, 77, 84, 91, 98, 103, 108, 115, 122, 129, 136, 143, 150, 157, 164, 171, 178,
		182, 193, 204, 215, 226, 237, 248, 259, 270, 277, 288, 301}, 17, 1085, 36},
	{"kind_1", 17, 925, []int{0, 2, 6, 13, 20, 27, 34, 41, 48, 59, 70, 81, 92, 101, 106, 111, 119, 123, 129, 141}, 17, 517, 31},
	{"kind_2", 19, 727, []int{0, 3, 12, 19, 26, 33, 40, 47, 54, 65, 76, 87, 98, 101, 105, 112, 117, 121}, 19, 709, 18},
	{"kind_4", 21, 4296, []int{0, 7, 14, 21, 28, 35, 42, 49, 56, 63, 70, 75, 80, 84, 91, 98, 109, 122, 129, 136, 143, 150, 157, 164, 171, 178, 185,
		196, 207, 218, 229, 240, 251, 262, 275, 288, 301}, 21, 4254, 42},
	{"kind_5", 20, 7265, []int{0, 7, 14, 21, 28, 35, 42, 49, 56, 63, 70, 74, 85, 96, 107, 118, 129, 140, 151, 162, 173, 175, 181, 187, 191, 194, 201,
		208, 215, 222, 235, 248}, 20, 7575, 8},
}

func ints(b []byte) []int {
	out := make([]int, len(b))
	for n, v := range b {
		out[n] = int(v)
	}
	return out
}

func readAI(im *Image, starbases []Hull) AI {
	lists := im.Segment(18)
	ai := AI{
		DesignLists: map[string][]DesignList{}, ResearchGoals: map[string][]ResearchGoal{},
		Kind4SmallStarbaseLists: map[int]uint8{}, Kind4LargeStarbaseLists: map[int]uint8{},
		PacketRangeSquared: values[int32](lists, 0x0303, 2),
	}
	at := 0x01d7
	for _, count := range im.Segment(dgroup)[0x160c : 0x160c+45] {
		var kind []Candidate
		for _, w := range values[uint16](lists, at, int(count)) {
			kind = append(kind, Candidate{1 << (w & 15), uint8(w >> 4 & 31), uint8(w >> 9 & 15)})
		}
		ai.SlotKinds = append(ai.SlotKinds, kind)
		at += 2 * int(count)
	}
	for _, l := range aiLists {
		table := im.Segment(l.segment)[l.offset:]
		for n, end := range l.starts[1:] {
			ai.DesignLists[l.name] = append(ai.DesignLists[l.name], DesignList{l.starts[n], ints(table[l.starts[n]:end])})
		}
		for _, g := range im.Segment(l.goalSegment)[l.goalOffset : l.goalOffset+l.goals] {
			ai.ResearchGoals[l.name] = append(ai.ResearchGoals[l.name], ResearchGoal{g >> 5, g & 31})
		}
	}
	add := func(offset, hull int) {
		start := 0x0311 + offset
		ai.StarbaseLists = append(ai.StarbaseLists, StarbaseList{offset, hull, ints(lists[start : start+len(starbases[hull].Slots)])})
	}
	add(0, 2) // the station and the fort of make_starbase_design
	add(12, 0)
	for n := range 3 {
		small, large := lists[0x030b+n], lists[0x030e+n]
		ai.Kind4SmallStarbaseLists[n+1], ai.Kind4LargeStarbaseLists[n+2] = small, large
		add(int(small), n+1)
		add(int(large), n+2)
	}
	slices.SortFunc(ai.StarbaseLists, func(a, b StarbaseList) int {
		return cmp.Or(cmp.Compare(a.Offset, b.Offset), cmp.Compare(a.Hull, b.Hull))
	})
	ai.StarbaseLists = slices.CompactFunc(ai.StarbaseLists, func(a, b StarbaseList) bool { return a.Offset == b.Offset && a.Hull == b.Hull })
	return ai
}
