package engine

// The records of a game. Every field has the width and sign of the original; bit fields stay one
// integer with accessor methods, and fields named Unknown are kept so that a file survives a round trip.

// Limits of the tables.
const (
	MaxPlayers               = 16
	MaxPlanets               = 999
	MaxFleetsPerPlayer       = 512
	ShipDesignsPerPlayer     = 16
	StarbaseDesignsPerPlayer = 10
	StarbaseDesignBase       = 16 // where ships and starbases share a number, starbases start here
	BattlePlansPerPlayer     = 16
	DesignSlots              = 16
	MaxMapObjects            = 4050
	MaxMapObjectSerial       = 511
	MaxWaypoints             = 87 // in the user interface, with waypoint 0
	MaxQueueEntries          = 40 // in the user interface
	MaxQueueQuantity         = 1020
	TechFields               = 6
	TechLevelMax             = 26
	UniverseOrigin           = 1000
	UniverseSizeUnit         = 400
	FirstStarbaseHull        = 32
)

// None means "nobody" or "nothing" in 16-bit owners and ids.
const None uint16 = 0xffff

// Cargo kinds: the index of Fleet.Cargo and Planet.SurfaceCargo. CargoFuel is only an index of Waypoint.Orders.
const (
	CargoIronium = iota
	CargoBoranium
	CargoGermanium
	CargoColonists // in hundreds
	CargoFuel
	Minerals = 3
)

// Technology fields.
const (
	TechEnergy = iota
	TechWeapons
	TechPropulsion
	TechConstruction
	TechElectronics
	TechBiotechnology
)

// Kinds of object in cargo orders and transfers.
const (
	ObjectPlanet    = 1
	ObjectFleet     = 2
	ObjectSpace     = 4
	ObjectMapObject = 8
)

// Bits of GameHeader.Options.
const (
	GameMaximumMinerals  = 1
	GameSlowTech         = 2
	GameOnePerson        = 4
	GameTutorial         = 8
	GameComputersAllied  = 16
	GameFastStart        = 32
	GamePublicScores     = 64
	GameNoRandomEvents   = 128
	GameHighClumps       = 256
	ConditionCounts      = 128 // of a byte of VictoryConditions
	ConditionValueMask   = 127
	ConditionPlanets     = 0 // indexes of VictoryConditions
	ConditionTechLevel   = 1
	ConditionTechFields  = 2
	ConditionScore       = 3
	ConditionSecondPlace = 4
	ConditionCapacity    = 5
	ConditionCapitals    = 6
	ConditionHighest     = 7
	ConditionsNeeded     = 8
	ConditionYears       = 9
)

// GameHeader is the one header of a game (64 bytes in the original).
type GameHeader struct {
	GameID            uint32
	UniverseSize      uint16 // 0 tiny to 4 huge
	PlanetDensity     uint16
	PlayerCount       uint16
	PlanetCount       uint16 // of the universe, also when Game.Planets holds fewer
	StartingDistance  uint16
	UnsavedChanges    uint16
	Flags80           uint8
	Flags81           uint8
	Turn              uint16 // years since 2400
	VictoryConditions [10]uint8
	Unknown1E         [2]uint8
	GameName          Text32
}

// Options gives Flags80 and Flags81 as one word of Game... bits.
func (h *GameHeader) Options() uint16 { return uint16(h.Flags80) | uint16(h.Flags81)<<8 }

// Player.RecordFlags, Player.StatusFlags and Player.TurnFlags.
const (
	PlayerRecordLongMask = 7
	PlayerPictureShift   = 3

	PlayerStatusInFile   = 1 // the player goes into the file, or was in the file read
	PlayerStatusComputer = 2
	PlayerAILevelMask    = 0x1c
	PlayerAILevelShift   = 2
	PlayerAIKindMask     = 0xe0
	PlayerAIKindShift    = 5

	PlayerTurnOut     = 1 // out of the game
	PlayerTurnKept    = 7 // the bits that are in the game file; the others are for one turn
	PlayerTurnLearned = 8 // got something from a wreck this turn

	PlayerFleetCountMask     = 0x0fff
	PlayerStarbaseCountShift = 12
)

// Player.Relations.
const (
	RelationNeutral = iota
	RelationFriend
	RelationEnemy
)

// Indexes of Player.Attrs.
const (
	RaceAttrColonistsPerResource = 0
	RaceAttrFactoryOutput        = 1
	RaceAttrFactoryCost          = 2
	RaceAttrFactoriesOperated    = 3
	RaceAttrMineOutput           = 4
	RaceAttrMineCost             = 5
	RaceAttrMinesOperated        = 6
	RaceAttrSparePoints          = 7
	RaceAttrResearchCosts        = 8 // six of them: 0 expensive, 1 normal, 2 cheap
	RaceAttrPrimaryTrait         = 14
	RaceAttrs                    = 16
)

// Primary racial traits.
const (
	TraitHyperExpansion = iota
	TraitSuperStealth
	TraitWarMonger
	TraitClaimAdjuster
	TraitInnerStrength
	TraitSpaceDemolition
	TraitPacketPhysics
	TraitInterstellarTraveler
	TraitAlternateReality
	TraitJackOfAllTrades
)

// Lesser racial traits: bit numbers of Player.TraitBits.
const (
	LesserFuelEfficiency = iota
	LesserTotalTerraforming
	LesserAdvancedRemoteMining
	LesserImprovedStarbases
	LesserGeneralizedResearch
	LesserUltimateRecycling
	LesserMineralAlchemy
	LesserNoRamScoops
	LesserCheapEngines
	LesserOnlyBasicRemoteMining
	LesserNoAdvancedScanners
	LesserLowStartingPopulation
	LesserBleedingEdge
	LesserRegeneratingShields
	LesserHeadStart      = 29 // expensive fields start at level 3 or 4
	LesserLightFactories = 31 // factories cost 1 kT less germanium
)

// Parts that cannot be researched: bit numbers of Player.SpecialParts and of a trader's offer.
const (
	LootMultiCargoPod = iota
	LootMultiFunctionPod
	LootLangstonShell
	LootMegaPolyShell
	LootAlienMiner
	LootHushABoom
	LootAntiMatterTorpedo
	LootMultiContainedMunition
	LootMiniMorph
	LootEnigmaPulsar
	LootGenesisDevice
	LootJumpGate
	LootShips // of a trader's offer only
)

// Player is one player and race (192 bytes).
type Player struct {
	PlayerID         uint8
	DesignCount      uint8
	PlanetCount      uint16
	FleetAndSBCounts uint16
	RecordFlags      uint8
	StatusFlags      uint8
	HomePlanetID     uint16
	Rank             uint16
	Password         uint32
	EnvCenter        [3]int8 // all three values of an axis are -1 when the race is immune to it
	EnvLow           [3]int8
	EnvHigh          [3]int8
	GrowthRate       int8
	TechLevels       [TechFields]int8
	TechProgress     [TechFields]uint32
	ResearchPercent  int8
	ResearchFields   uint8
	ResearchLastYear uint32
	Attrs            [RaceAttrs]int8
	TraitBits        uint32
	SpecialParts     uint16
	TurnFlags        uint16
	ZipProduction    [26]uint8 // kind, count and 12 items of a ZipPreset
	Relations        [MaxPlayers]uint8
	Name             Text32
	PluralName       Text32
}

func (p *Player) FleetCount() uint16          { return p.FleetAndSBCounts & PlayerFleetCountMask }
func (p *Player) StarbaseDesignCount() uint16 { return p.FleetAndSBCounts >> PlayerStarbaseCountShift }

// AddFleets and AddStarbaseDesigns change one of the two counts; each wraps within its own bits.
func (p *Player) AddFleets(more int16) {
	c := p.FleetAndSBCounts
	p.FleetAndSBCounts = c&^PlayerFleetCountMask | (c+uint16(more))&PlayerFleetCountMask
}
func (p *Player) AddStarbaseDesigns(more int16) {
	p.FleetAndSBCounts += uint16(more) << PlayerStarbaseCountShift
}

func (p *Player) IsComputer() bool     { return p.StatusFlags&PlayerStatusComputer != 0 }
func (p *Player) AILevel() uint8       { return p.StatusFlags & PlayerAILevelMask >> PlayerAILevelShift }
func (p *Player) AIKind() uint8        { return p.StatusFlags >> PlayerAIKindShift }
func (p *Player) Picture() uint8       { return p.RecordFlags >> PlayerPictureShift }
func (p *Player) IsOut() bool          { return p.TurnFlags&PlayerTurnOut != 0 }
func (p *Player) PrimaryTrait() int8   { return p.Attrs[RaceAttrPrimaryTrait] }
func (p *Player) HasTrait(n uint) bool { return p.TraitBits>>n&1 != 0 }
func (p *Player) ResearchNow() uint8   { return p.ResearchFields & 15 }
func (p *Player) ResearchNext() uint8  { return p.ResearchFields >> 4 }

// Planet flags and fields of its packed words.
const (
	PlanetHasStarbase = 2
	PlanetHomeWorld   = 4
	PlanetUpdated     = 8

	PlanetFieldMask            = 0xfff // of mines, factories and defenses
	PlanetNoScanner            = 31
	PlanetHasArtifact          = 1 << 22 // of Installations2
	PlanetLeftoverResearchOnly = 1 << 23

	PopulationEstimateMask = 0xfff
	DefenseEstimateShift   = 12

	TargetPlanetMask     = 0x3ff  // of DriverTarget, RouteTarget (planet id + 1) and a packet's target (planet id)
	TargetWarpMask       = 0x3c00 // warp - 4
	TargetWarpShift      = 10
	TargetWarpBase       = 4
	DriverNoRepair       = 1 << 14 // the starbase is not repaired this year
	StarbaseDesignMask   = 15      // of StarbaseLow
	StarbaseDamageShift  = 4       // in 1/500 of its armor
	InfoLevelEverything  = 7       // of Planet.InfoLevel, Fleet.Version, ShipDesign.Version
	CurrentRecordVersion = 7
)

// Planet (56 bytes). Its position is in Game.Positions.
type Planet struct {
	ID                   uint16
	Owner                uint16
	InfoLevel            uint8
	Flags                uint8
	MineralFraction      [Minerals]uint8
	MineralConcentration [Minerals]uint8
	EnvCurrent           [3]uint8 // read as signed
	EnvOriginal          [3]uint8
	PopulationEstimate   uint16
	Installations        uint32
	Installations2       uint32
	SurfaceCargo         [4]uint32
	StarbaseLow          uint16
	DriverTarget         uint16
	RouteTarget          uint16
	Turn                 uint16
	Queue                []ProdItem // nil: there is no queue
}

func setBits(word *uint32, shift, mask, v uint32) { *word = *word&^(mask<<shift) | v&mask<<shift }

// ColonistHundredths is the part of the last colonist unit, 0 to 99.
func (p *Planet) ColonistHundredths() uint8     { return uint8(p.Installations) }
func (p *Planet) SetColonistHundredths(n uint8) { setBits(&p.Installations, 0, 0xff, uint32(n)) }
func (p *Planet) Mines() uint16                 { return uint16(p.Installations >> 8 & PlanetFieldMask) }
func (p *Planet) SetMines(n uint16)             { setBits(&p.Installations, 8, PlanetFieldMask, uint32(n)) }
func (p *Planet) Factories() uint16             { return uint16(p.Installations >> 20) }
func (p *Planet) SetFactories(n uint16)         { setBits(&p.Installations, 20, PlanetFieldMask, uint32(n)) }
func (p *Planet) Defenses() uint16              { return uint16(p.Installations2 & PlanetFieldMask) }
func (p *Planet) SetDefenses(n uint16)          { setBits(&p.Installations2, 0, PlanetFieldMask, uint32(n)) }

// Scanner is an item of the planetary category, PlanetNoScanner for none.
func (p *Planet) Scanner() uint8       { return uint8(p.Installations2 >> 12 & 31) }
func (p *Planet) SetScanner(n uint8)   { setBits(&p.Installations2, 12, 31, uint32(n)) }
func (p *Planet) HasStarbase() bool    { return p.Flags&PlanetHasStarbase != 0 }
func (p *Planet) StarbaseSlot() uint16 { return p.StarbaseLow & StarbaseDesignMask }

// PackDriverTarget is the DriverTarget word for packets to a planet at a warp from 4 on.
func PackDriverTarget(planetID, warp uint16) uint16 {
	return (planetID+1)&TargetPlanetMask | (warp-TargetWarpBase)<<TargetWarpShift&TargetWarpMask
}

// ProdItem is one entry of a production queue (4 bytes): quantity in bits 0-9, item in 10-16, class in
// 17-19, percent paid of the next piece from bit 20 on.
type ProdItem uint32

const (
	ProdClassPlanet = 1
	ProdClassShip   = 2 // the item is a ship design, or StarbaseDesignBase + a starbase design

	ProdPercentShift = 20
)

// Items of class ProdClassPlanet.
const (
	ProdAutoMines = iota
	ProdAutoFactories
	ProdAutoDefenses
	ProdAutoAlchemy
	ProdAutoMinTerraform
	ProdAutoMaxTerraform
	ProdAutoPackets
	ProdFactory
	ProdMine
	ProdDefense
	_
	ProdAlchemy
	ProdTerraform
	ProdGenesisDevice
	ProdPacketIronium
	ProdPacketBoranium
	ProdPacketGermanium
	ProdPacketMixed
	ProdScannerFirst
	ProdScannerLast = 26
	ProdScannerBest = 27
)

func (i ProdItem) Quantity() uint16 { return uint16(i & 0x3ff) }
func (i ProdItem) Item() uint16     { return uint16(i >> 10 & 0x7f) }
func (i ProdItem) Class() uint16    { return uint16(i >> 17 & 7) }
func (i ProdItem) Percent() uint16  { return uint16(i >> ProdPercentShift & 0x7f) }

// WithQuantity and WithPercent keep all other bits.
func (i ProdItem) WithQuantity(n uint16) ProdItem { return i&^0x3ff | ProdItem(n&0x3ff) }
func (i ProdItem) WithPercent(n uint16) ProdItem {
	return i&^(0x7f<<ProdPercentShift) | ProdItem(n&0x7f)<<ProdPercentShift
}

// ZipPreset is a saved production queue (40 bytes). An item has its number in the low 6 bits, the quantity above.
type ZipPreset struct {
	Name  [13]uint8
	InUse uint8
	Kind  uint8
	Count uint8
	Items [12]uint16
}

// Fleet flags; some bits mean something else in another phase.
const (
	FleetFights        = 0x01 // in battles; while files are written: goes into the file
	FleetRepeatsOrders = 0x02
	FleetEmpty         = 0x04
	FleetHandled       = 0x08 // movement: done in this pass; in a file: byte-sized counts
	FleetByteCounts    = 0x08
	FleetSeesPlanet    = 0x10 // hit by a mine detonation, or left out of a battle
	FleetStayed        = 0x20
	FleetHurt          = 0x40 // not repaired this year
	FleetOrdered       = 0x80 // computer players: has its orders; movement: follows a fleet

	FleetDamagePercentMask = 0x7f // of Fleet.Damage: percent of the ships damaged
	FleetDamageShift       = 7    // damage of each in 1/500 of its armor
	FleetHeadingBias       = 127

	LastMoveWarpMask     = 0x0f
	LastMoveHeadingKnown = 0x10
	LastMoveSplit        = 0x20 // made by a split or a merge
	LastMoveFollowed     = 0x40 // only while a turn is made
	LastMoveOrderDone    = 0x80 // only while a turn is made
)

// Fleet (124 bytes). The original's waypoint_count is len(Waypoints): the two were always kept equal.
type Fleet struct {
	ID         uint16
	Owner      uint16
	Version    uint8
	Flags      uint8
	PlanetID   uint16 // None in deep space
	X, Y       uint16
	ShipCount  [ShipDesignsPerPlayer]uint16 // compared as int16, see Ships
	Damage     [ShipDesignsPerPlayer]uint16
	Cargo      [4]uint32
	Fuel       uint32
	BattlePlan uint8
	Unknown61  uint8
	Waypoints  []Waypoint // number 0 is where the fleet is
	Next       *Fleet     // next fleet at the same place; a link that a phase makes when it needs it
	ChaseLeft  uint16
	ChaseDone  uint16
	ChaseFuel  uint32
	Heading    [2]uint8 // last move in x and y, plus FleetHeadingBias
	LastMove   uint8
	Unknown77  uint8
	Name       string // in the original's character set; empty when it has no name of its own
}

func (f *Fleet) Ships(slot int) int16 { return int16(f.ShipCount[slot]) }

// Number is what the player sees, less 1.
func (f *Fleet) Number() uint16 { return f.ID & 511 }

// Waypoint tasks.
const (
	TaskNone = iota
	TaskTransport
	TaskColonize
	TaskRemoteMining
	TaskMerge
	TaskScrap
	TaskLayMines
	TaskPatrol
	TaskRoute
	TaskTransfer
)

// Fields of Waypoint.Flags.
const (
	WaypointTaskMask      = 0x000f
	WaypointWarpMask      = 0x00f0
	WaypointWarpShift     = 4
	WaypointTargetMask    = 0x0f00
	WaypointPlanet        = 0x0100
	WaypointFleet         = 0x0200
	WaypointSpace         = 0x0400
	WaypointMapObject     = 0x0800
	WaypointNotDone       = 0x1000
	WaypointKeepsPlace    = 0x2000
	WarpStargate          = 11
	PatrolRangeEverywhere = 10
)

// Actions of a cargo order: the top 4 bits of a word of Waypoint.Orders; the low 12 bits are the amount.
const (
	OrderNone = iota
	OrderLoadAll
	OrderUnloadAll
	OrderLoadExact
	OrderUnloadExact
	OrderFillToPercent
	OrderWaitForPercent
	OrderLoadDunnage
	OrderSetAmount
	OrderSetWaypoint
	OrderAmountMask  = 0x0fff
	OrderActionShift = 12
)

// Waypoint (18 bytes).
type Waypoint struct {
	X, Y     uint16
	TargetID uint16
	Flags    uint16
	Orders   [5]uint16 // cargo orders for a transport task, else values of the task
}

func (w *Waypoint) Task() uint16        { return w.Flags & WaypointTaskMask }
func (w *Waypoint) SetTask(task uint16) { w.Flags = w.Flags&^WaypointTaskMask | task&WaypointTaskMask }
func (w *Waypoint) Warp() uint16        { return w.Flags & WaypointWarpMask >> WaypointWarpShift }
func (w *Waypoint) SetWarp(warp uint16) {
	w.Flags = w.Flags&^WaypointWarpMask | warp<<WaypointWarpShift&WaypointWarpMask
}

// TargetKind is one of WaypointPlanet, WaypointFleet, WaypointSpace and WaypointMapObject.
func (w *Waypoint) TargetKind() uint16 { return w.Flags & WaypointTargetMask }

// PatrolWarp (0 = the best) and PatrolRange ((n + 1) * 50 light years) share the bytes of Orders.
func (w *Waypoint) PatrolWarp() uint16      { return w.Orders[0] }
func (w *Waypoint) SetPatrolWarp(v uint16)  { w.Orders[0] = v }
func (w *Waypoint) PatrolRange() uint16     { return w.Orders[1] }
func (w *Waypoint) SetPatrolRange(v uint16) { w.Orders[1] = v }

// Categories of parts, one bit each, for DesignSlot.Category.
const (
	PartsEngines       = 1
	PartsScanners      = 2
	PartsShields       = 4
	PartsArmor         = 8
	PartsBeams         = 16
	PartsTorpedoes     = 32
	PartsBombs         = 64
	PartsRobots        = 128
	PartsMineLayers    = 256
	PartsOrbital       = 512
	PartsStarbaseHulls = 1024
	PartsElectrical    = 2048
	PartsMechanical    = 4096
	PartsTerraforming  = 8192
	PartsShipHulls     = 16384
	PartsPlanetary     = 32768
)

// DesignSlot is a part in a design, and how many of it (4 bytes).
type DesignSlot struct {
	Category uint16
	Item     uint8
	Count    uint8
}

const (
	DesignFree        = 2 // ShipDesign.Flags: the slot is free; its other bytes are old
	DesignNumberMask  = 0x7c
	DesignNumberShift = 2
	DockAny           = 0xffff
)

// ShipDesign is a ship or starbase design (141 bytes).
type ShipDesign struct {
	Hull           uint16
	Unknown02      [6]uint8
	Name           Text32
	Mass           uint16
	Resources      uint16
	Minerals       [Minerals]uint16
	Picture        uint16
	DockCapacity   uint16
	Unknown36      [2]uint8
	Strength       uint16 // armor points
	Slots          [DesignSlots]DesignSlot
	SlotCount      uint8
	Version        uint8
	Flags          uint8
	TurnDesigned   uint16
	TotalBuilt     uint32
	TotalRemaining uint32
	Rating         uint32
	SeenByPlayers  uint16
}

func (d *ShipDesign) IsFree() bool { return d.Flags&DesignFree != 0 }

// Kinds of map objects.
const (
	KindMinefield = iota
	KindPacket    // or salvage
	KindWormhole
	KindTrader
)

// Kinds of minefields.
const (
	MineStandard = iota
	MineHeavy
	MineSpeedTrap
)

// Marks and fields in the words of map objects.
const (
	PacketSeen          = 1 << 15 // of PacketTarget
	PacketSizeMask      = 0x3fff
	PacketOverWarpShift = 14
	WormholeSeen        = 1 << 13 // of WormholeState
	TraderWarpMask      = 15      // of TraderMotion
	TraderSeen          = 1 << 4
)

// MapObject is a minefield, packet, wormhole or trader (18 bytes). Data holds bytes 6 to 15, which mean
// something else for each kind; use the accessor methods of the kind.
type MapObject struct {
	IDKind uint16
	X, Y   uint16
	Data   [5]uint16
	Turn   uint16
}

func (m *MapObject) Kind() uint16   { return m.IDKind >> 13 }
func (m *MapObject) Owner() uint16  { return m.IDKind >> 9 & 15 }
func (m *MapObject) Serial() uint16 { return m.IDKind & 511 }

// Minefield. The number of mines is the square of the radius.
func (m *MapObject) MineCount() int32 { return int32(uint32(m.Data[0]) | uint32(m.Data[1])<<16) }
func (m *MapObject) SetMineCount(n int32) {
	m.Data[0], m.Data[1] = uint16(n), uint16(uint32(n)>>16)
}
func (m *MapObject) KnownToMask() *uint16   { return &m.Data[2] }
func (m *MapObject) MineType() uint8        { return uint8(m.Data[3]) }
func (m *MapObject) SetMineType(t uint8)    { m.Data[3] = m.Data[3]&0xff00 | uint16(t) }
func (m *MapObject) Detonating() uint8      { return uint8(m.Data[3] >> 8) }
func (m *MapObject) SetDetonating(on uint8) { m.Data[3] = m.Data[3]&0xff | uint16(on)<<8 }
func (m *MapObject) SeenByMask() *uint16    { return &m.Data[4] }

// Packet or salvage. The target is a planet id without + 1.
func (m *MapObject) PacketTarget() *uint16          { return &m.Data[0] }
func (m *MapObject) Mineral(n int) int16            { return int16(m.Data[1+n]) }
func (m *MapObject) SetMineral(n int, amount int16) { m.Data[1+n] = uint16(amount) }
func (m *MapObject) PacketSize() *uint16            { return &m.Data[4] }

// Wormhole.
func (m *MapObject) WormholeState() *uint16   { return &m.Data[0] }
func (m *MapObject) SeenMask() *uint16        { return &m.Data[1] }
func (m *MapObject) TraversedMask() *uint16   { return &m.Data[2] }
func (m *MapObject) WormholePartner() *uint16 { return &m.Data[3] }

// Mystery trader.
func (m *MapObject) TraderTargetX() *uint16 { return &m.Data[0] }
func (m *MapObject) TraderTargetY() *uint16 { return &m.Data[1] }
func (m *MapObject) TraderMotion() *uint16  { return &m.Data[2] }
func (m *MapObject) TraderMetMask() *uint16 { return &m.Data[3] }
func (m *MapObject) TraderOffer() *uint16   { return &m.Data[4] }

const (
	BattlePlanDeleted   = 0x40 // of BattlePlan.Flags
	BattlePlanDumpCargo = 0x80
	BattlePlanWhoMask   = 31 // of BattlePlan.AttackWho
)

// BattlePlan (36 bytes).
type BattlePlan struct {
	OwnerAndNumber uint8
	Flags          uint8
	Targets        uint8
	AttackWho      uint8
	Name           Text32
}

func (b *BattlePlan) Tactic() uint8          { return b.Flags & 15 }
func (b *BattlePlan) PrimaryTarget() uint8   { return b.Targets & 15 }
func (b *BattlePlan) SecondaryTarget() uint8 { return b.Targets >> 4 }

// Bits of ScoreRecord.IDFlags.
const (
	ScorePlayerMask     = 0x1f
	ScoreValid          = 0x20
	ScoreMetPlanets     = 0x40
	ScoreMetTech        = 0x80
	ScoreMetScore       = 0x100
	ScoreMetSecondPlace = 0x200
	ScoreMetCapacity    = 0x400
	ScoreMetCapitals    = 0x800
	ScoreMetHighest     = 0x1000
	ScoreMetMask        = 0x3fc0
	ScoreWinner         = 0x4000
)

// ScoreRecord (24 bytes). Ships holds unarmed, escort and capital ships as PackScoreCount packs them.
type ScoreRecord struct {
	IDFlags   uint16
	Rank      uint16
	Score     uint32
	Resources uint32
	Planets   uint16
	Starbases uint16
	Ships     [3]uint16
	Tech      uint16
}

// Landing is a group of colonists dropped on a planet of somebody else; it is settled when the turn is made.
type Landing struct {
	Fleet, Owner, Planet uint16
	Flags                uint16 // LandingMaySettle
	Colonists            int32
}

// LandingMaySettle: the planet had an owner, or the fleet has the order to colonize it.
const LandingMaySettle = 1

// ForeignTransfer is cargo given to a thing of another player. Kinds has the Object... kind of From in the
// low 4 bits and that of To in the high ones.
type ForeignTransfer struct {
	From, To uint16
	Kinds    uint8
	Amounts  [5]int32
}

// FreightHub is a planet of a computer player and the freighter fleets assigned to it (20 bytes).
type FreightHub struct {
	PlanetID   uint16
	FleetCount int16
	FleetIDs   [8]uint16
}

// Comment is what a player wrote to others. Length is that of the packed text, or below 0 that of plain text.
type Comment struct {
	From   uint16
	To     uint16 // 0 everybody, else the player + 1
	About  uint16
	Length int16
	Text   []byte
}

// BattleRecord is the head of a battle's recording (14 bytes).
type BattleRecord struct {
	ID         uint16
	SideCount  uint8
	TokenCount uint8
	Players    uint16 // one bit for each that took part
	Size       uint16 // bytes with the tokens and steps
	PlanetID   uint16
	X, Y       uint16
}

// BattleToken is a stack of ships, or a starbase, in a battle (29 bytes).
type BattleToken struct {
	ObjectID         uint16
	Owner            uint8
	Kind             uint8 // 1 a starbase, else a fleet
	DesignSlot       uint8
	Square           uint8 // x in the low 4 bits, y in the high ones
	Initiative       uint8
	FirstInitiative  uint8 // 0xff without weapons
	LastInitiative   uint8
	Unknown09        [2]uint8
	Jamming          uint8
	ComputerAccuracy uint8
	BeamPower        uint8
	BeamDamageTaken  uint8
	Mass             uint16
	Shields          uint16
	ShipCount        uint16
	Damage           uint16 // as Fleet.Damage
	Targets          uint8
	TacticAndRole    uint8
	WeaponRanges     uint8
	Speed            uint8
	Flags            uint16
}

// BattleStep is what a stack did in one phase (6 bytes); HitCount records of BattleHit follow it.
type BattleStep struct {
	Stack         uint8
	Square        uint8
	HitCount      uint16
	RoundAndMoves uint8
	Target        uint8
}

// BattleHit (8 bytes).
type BattleHit struct {
	Stack        uint8
	Effects      uint8
	Killed       uint16
	ShieldDamage uint16 // packed as by PackScoreCount
	Damage       uint16
}
