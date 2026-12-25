package files

import (
	"errors"
	"fmt"

	"github.com/recompgames/stars-recomp-go/engine"
)

// Kinds of orders.
const (
	OrderCargoBytes     = 1
	OrderCargoWords     = 2
	OrderDeleteWaypoint = 3
	OrderAddWaypoint    = 4
	OrderChangeWaypoint = 5
	OrderRepeat         = 10
	OrderWaypointTask   = 11
	OrderMoveShips      = 23
	OrderSplitFleet     = 24
	OrderCargoLongs     = 25
	OrderDesign         = 27
	OrderProduction     = 29
	OrderBattlePlan     = 30
	OrderResearch       = 34
	OrderPlanetSettings = 35
	OrderPassword       = 36
	OrderMergeFleets    = 37
	OrderRelations      = 38
	OrderFleetPlan      = 42
	OrderDetonate       = 43
	OrderFleetName      = 44
	OrderZipProduction  = 46
)

const (
	logSize        = 32000
	ordersInfoSize = 17
	mostFleetID    = engine.MaxPlayers*engine.MaxFleetsPerPlayer - 1
	cargoKinds     = 5
)

// Order is an order of the log as it stands in the file.
type Order struct {
	Kind uint8
	Data []byte
}

// Command is an order taken apart: one of the types below.
type Command interface{ Encode() Order }

type (
	// CargoOrder moves cargo. Amounts are the changes of From by cargo kind.
	CargoOrder struct {
		From, To         uint16
		FromKind, ToKind uint8 // engine.ObjectPlanet and so on
		Amounts          [cargoKinds]int32
	}
	// DeleteWaypointOrder deletes a waypoint, and with Two the next one too.
	DeleteWaypointOrder struct {
		Fleet, Number uint16
		Two           bool
	}
	// WaypointOrder adds a waypoint in front of Number or changes that one. Who
	// carries it out clears engine.WaypointKeepsPlace.
	WaypointOrder struct {
		Add           bool
		Fleet, Number uint16
		Waypoint      engine.Waypoint
	}
	// RepeatOrder says whether a fleet repeats its orders: bit 0 of Value.
	RepeatOrder struct{ Fleet, Value uint16 }
	// WaypointTaskOrder changes the task of a waypoint.
	WaypointTaskOrder struct{ Fleet, Waypoint, Task uint16 }
	// MoveShipsOrder moves ships between fleets. Counts are the changes of From by design slot.
	MoveShipsOrder struct {
		From, To         uint16
		FromKind, ToKind uint8 // engine.ObjectFleet
		Counts           [engine.ShipDesignsPerPlayer]int16
	}
	// SplitFleetOrder makes a new empty fleet at the place of another.
	SplitFleetOrder struct{ Fleet uint16 }
	// DesignOrder stores or deletes a design.
	DesignOrder struct {
		Player uint8
		Number uint8             // engine.StarbaseDesignBase + slot for a starbase
		Delete bool              // Design is empty then
		Design engine.ShipDesign // as readDesign leaves it
	}
	// ProductionOrder sets the queue of a planet.
	ProductionOrder struct {
		Planet uint16
		Queue  []engine.ProdItem
	}
	// BattlePlanOrder stores or, by its flag, deletes a battle plan.
	BattlePlanOrder struct{ Plan engine.BattlePlan }
	// ResearchOrder sets Player.ResearchPercent and Player.ResearchFields.
	ResearchOrder struct{ Percent, Fields uint8 }
	// PlanetSettingsOrder sets what the bits of Settings say.
	PlanetSettingsOrder struct {
		Planet   uint16
		Settings uint32
	}
	// PasswordOrder sets the player's password, as a hash.
	PasswordOrder struct{ Hash uint32 }
	// MergeFleetsOrder merges fleets into the first; a single one with all at its place.
	MergeFleetsOrder struct{ Fleets []uint16 }
	// RelationsOrder sets what the player thinks of each player.
	RelationsOrder struct{ Relations []uint8 }
	// FleetPlanOrder sets the battle plan of a fleet.
	FleetPlanOrder struct{ Fleet, Plan uint16 }
	// DetonateOrder makes a minefield go off every year.
	DetonateOrder struct{ Object, Value uint16 }
	// FleetNameOrder gives a fleet a name; empty for none.
	FleetNameOrder struct {
		Fleet, Kind uint16 // Kind is engine.ObjectFleet
		Name        string
	}
	// ZipProductionOrder sets the first bytes of Player.ZipProduction.
	ZipProductionOrder struct{ Data []byte }
	// UnknownOrder is passed over and counts as done.
	UnknownOrder struct{ Order }
)

func words(v ...uint16) []byte {
	b := make([]byte, 0, 2*len(v))
	for _, w := range v {
		b = le.AppendUint16(b, w)
	}
	return b
}

// Encode chooses the smallest of the three kinds that holds all amounts.
func (o CargoOrder) Encode() Order {
	greatest, which := int32(0), uint8(0)
	for n, a := range o.Amounts {
		if a != 0 {
			which |= 1 << n
		}
		greatest = max(greatest, a, -a)
		if a == -1<<31 {
			greatest = 1<<31 - 1
		}
	}
	b := append(words(o.From, o.To), o.FromKind&15|o.ToKind<<4, which)
	kind := uint8(OrderCargoBytes)
	switch {
	case greatest > 0x7fff:
		kind = OrderCargoLongs
	case greatest > 0x7f:
		kind = OrderCargoWords
	}
	for _, a := range o.Amounts {
		switch {
		case a == 0:
		case kind == OrderCargoBytes:
			b = append(b, byte(a))
		case kind == OrderCargoWords:
			b = le.AppendUint16(b, uint16(a))
		default:
			b = le.AppendUint32(b, uint32(a))
		}
	}
	return Order{kind, b}
}

func (o DeleteWaypointOrder) Encode() Order {
	number := o.Number
	if o.Two {
		number |= 0x8000
	}
	return Order{OrderDeleteWaypoint, words(o.Fleet, number)}
}

func (o WaypointOrder) Encode() Order {
	b := appendStruct(words(o.Fleet, o.Number), o.Waypoint)
	for len(b) > 4 && b[len(b)-1] == 0 { // zeros at the end are left out
		b = b[:len(b)-1]
	}
	if o.Add {
		return Order{OrderAddWaypoint, b}
	}
	return Order{OrderChangeWaypoint, b}
}

func (o RepeatOrder) Encode() Order { return Order{OrderRepeat, words(o.Fleet, o.Value)} }

func (o WaypointTaskOrder) Encode() Order {
	return Order{OrderWaypointTask, words(o.Fleet, o.Waypoint, o.Task)}
}

func (o MoveShipsOrder) Encode() Order {
	b, which := append(words(o.From, o.To), o.FromKind&15|o.ToKind<<4, 0, 0), uint16(0)
	for n, c := range o.Counts {
		if c != 0 {
			which |= 1 << n
			b = le.AppendUint16(b, uint16(c))
		}
	}
	le.PutUint16(b[5:], which)
	return Order{OrderMoveShips, b}
}

func (o SplitFleetOrder) Encode() Order { return Order{OrderSplitFleet, words(o.Fleet)} }

func (o DesignOrder) Encode() Order {
	b := []byte{o.Player << 4, o.Number & 31}
	if !o.Delete {
		b[0] |= 1
		d := o.Design
		d.Version = engine.InfoLevelEverything
		b = appendDesign(b, &d, nil)
	}
	return Order{OrderDesign, b}
}

func (o ProductionOrder) Encode() Order {
	return Order{OrderProduction, appendQueue(words(o.Planet), o.Queue)}
}
func (o BattlePlanOrder) Encode() Order {
	return Order{OrderBattlePlan, appendBattlePlan(nil, &o.Plan)}
}
func (o ResearchOrder) Encode() Order { return Order{OrderResearch, []byte{o.Percent, o.Fields}} }
func (o PlanetSettingsOrder) Encode() Order {
	return Order{OrderPlanetSettings, le.AppendUint32(words(o.Planet), o.Settings)}
}
func (o PasswordOrder) Encode() Order    { return Order{OrderPassword, le.AppendUint32(nil, o.Hash)} }
func (o MergeFleetsOrder) Encode() Order { return Order{OrderMergeFleets, words(o.Fleets...)} }
func (o RelationsOrder) Encode() Order {
	return Order{OrderRelations, append([]byte{}, o.Relations...)}
}
func (o FleetPlanOrder) Encode() Order { return Order{OrderFleetPlan, words(o.Fleet, o.Plan)} }
func (o DetonateOrder) Encode() Order  { return Order{OrderDetonate, words(o.Object, o.Value)} }
func (o ZipProductionOrder) Encode() Order {
	return Order{OrderZipProduction, append([]byte{}, o.Data...)}
}
func (o UnknownOrder) Encode() Order { return o.Order }

func (o FleetNameOrder) Encode() Order {
	return Order{OrderFleetName, appendName(words(o.Fleet, o.Kind), o.Name)}
}

// Decode takes an order apart. It checks lengths, and that ids and counts are
// within the limits of the game; whether the order can be carried out is not
// its matter. The tables are needed for designs only.
func (o Order) Decode(t *Tables) (Command, error) {
	c := cursor{b: o.Data}
	var cmd Command
	var err error
	fleet := func() uint16 {
		id := c.u16()
		if id > mostFleetID {
			err = fmt.Errorf("files: order about fleet %d", id)
		}
		return id
	}
	planet := func() uint16 {
		id := c.u16()
		if id >= engine.MaxPlanets {
			err = fmt.Errorf("files: order about planet %d", id)
		}
		return id
	}
	switch o.Kind {
	case OrderCargoBytes, OrderCargoWords, OrderCargoLongs:
		m := CargoOrder{From: c.u16(), To: c.u16()}
		kinds, which := c.u8(), c.u8()
		m.FromKind, m.ToKind = kinds&15, kinds>>4
		for n := range m.Amounts {
			switch {
			case which>>n&1 == 0:
			case o.Kind == OrderCargoBytes:
				m.Amounts[n] = int32(int8(c.u8()))
			case o.Kind == OrderCargoWords:
				m.Amounts[n] = int32(int16(c.u16()))
			default:
				m.Amounts[n] = int32(c.u32())
			}
		}
		if err = checkThing(m.FromKind, m.From); err == nil {
			err = checkThing(m.ToKind, m.To)
		}
		if which>>cargoKinds != 0 {
			err = errors.New("files: order about a kind of cargo that does not exist")
		}
		cmd = m
	case OrderDeleteWaypoint:
		m := DeleteWaypointOrder{Fleet: fleet(), Number: c.u16()}
		m.Number, m.Two = m.Number&0x7fff, m.Number&0x8000 != 0
		cmd = m
	case OrderAddWaypoint, OrderChangeWaypoint:
		m := WaypointOrder{Add: o.Kind == OrderAddWaypoint, Fleet: fleet(), Number: c.u16()}
		var full [18]byte
		if len(c.b) > len(full) {
			return nil, errors.New("files: order with too long a waypoint")
		}
		copy(full[:], c.take(len(c.b)))
		err = errors.Join(err, readStruct(full[:], &m.Waypoint, "a waypoint"))
		cmd = m
	case OrderRepeat:
		cmd = RepeatOrder{fleet(), c.u16()}
	case OrderWaypointTask:
		cmd = WaypointTaskOrder{fleet(), c.u16(), c.u16()}
	case OrderMoveShips:
		m := MoveShipsOrder{From: fleet(), To: fleet()}
		kinds, which := c.u8(), c.u16()
		m.FromKind, m.ToKind = kinds&15, kinds>>4
		for n := range m.Counts {
			if which>>n&1 != 0 {
				m.Counts[n] = int16(c.u16())
			}
		}
		cmd = m
	case OrderSplitFleet:
		cmd = SplitFleetOrder{fleet()}
	case OrderDesign:
		what, number := c.u8(), c.u8()&31 // the original leaves old bits above the number
		m := DesignOrder{Player: what >> 4, Number: number, Delete: what&15 == 0}
		if number >= engine.StarbaseDesignBase+engine.StarbaseDesignsPerPlayer || what&15 > 1 {
			return nil, fmt.Errorf("files: order %d about design %d", what&15, number)
		}
		if !m.Delete {
			if m.Design, err = readDesign(c.b, t); err != nil {
				return nil, err
			}
			if designNumber(&m.Design) != int(number) || m.Design.Version != engine.InfoLevelEverything {
				return nil, fmt.Errorf("files: order about design %d with design %d", number, designNumber(&m.Design))
			}
			c.b = nil
		}
		cmd = m
	case OrderProduction:
		m := ProductionOrder{Planet: planet()}
		var bad error
		if m.Queue, bad = readQueue(c.take(len(c.b))); bad != nil {
			return nil, bad
		}
		cmd = m
	case OrderBattlePlan:
		m := BattlePlanOrder{}
		m.Plan, err = readBattlePlan(o.Data)
		c.b, cmd = nil, m
	case OrderResearch:
		cmd = ResearchOrder{c.u8(), c.u8()}
	case OrderPlanetSettings:
		cmd = PlanetSettingsOrder{planet(), c.u32()}
	case OrderPassword:
		cmd = PasswordOrder{c.u32()}
	case OrderMergeFleets:
		m := MergeFleetsOrder{[]uint16{fleet()}}
		for len(c.b) > 0 && err == nil {
			m.Fleets = append(m.Fleets, fleet())
		}
		cmd = m
	case OrderRelations:
		if len(c.b) > engine.MaxPlayers {
			return nil, fmt.Errorf("files: order with %d relations", len(c.b))
		}
		cmd = RelationsOrder{c.take(len(c.b))}
	case OrderFleetPlan:
		m := FleetPlanOrder{fleet(), c.u16()}
		if m.Plan >= engine.BattlePlansPerPlayer {
			err = fmt.Errorf("files: order with battle plan %d", m.Plan)
		}
		cmd = m
	case OrderDetonate:
		cmd = DetonateOrder{c.u16(), c.u16()}
	case OrderFleetName:
		m := FleetNameOrder{Fleet: fleet(), Kind: c.u16()}
		name, n, bad := takeName(c.b)
		if bad != nil {
			return nil, bad
		}
		m.Name, c.b = name, c.b[n:]
		cmd = m
	case OrderZipProduction:
		if len(c.b) > len(engine.Player{}.ZipProduction) {
			return nil, fmt.Errorf("files: order with a default production of %d bytes", len(c.b))
		}
		cmd = ZipProductionOrder{c.take(len(c.b))}
	default:
		return UnknownOrder{o}, nil
	}
	if err == nil {
		err = c.end(fmt.Sprintf("an order of kind %d", o.Kind))
	}
	if err != nil {
		return nil, err
	}
	return cmd, nil
}

// checkThing checks the kind and the id of a thing that cargo goes to or comes from.
func checkThing(kind uint8, id uint16) error {
	switch {
	case kind == engine.ObjectPlanet && id < engine.MaxPlanets, kind == engine.ObjectFleet && id <= mostFleetID,
		kind == engine.ObjectSpace, kind == engine.ObjectMapObject:
		return nil
	}
	return fmt.Errorf("files: order about thing %d of kind %d", id, kind)
}

// Orders is what an orders file holds.
type Orders struct {
	Header   Header
	Log      []Order
	Comments []Comment // of the player to others
}

// LogLength is the size of the log in the file.
func (o *Orders) LogLength() (n int) {
	for _, order := range o.Log {
		n += 2 + len(order.Data)
	}
	return n
}

// Add puts an order behind the others. When the log is full the order is lost
// and the answer is the number of the message to show, else NoMessage.
func (o *Orders) Add(order Order) (message int) {
	if o.LogLength()+2+len(order.Data) > logSize {
		return MsgLogFull
	}
	o.Log = append(o.Log, order)
	return NoMessage
}

// ReadOrders reads an orders file for the game that want tells of. The orders
// are nil when the file is not for this game and turn: without a message for
// another game or an earlier turn, with one for a later turn, another tag or
// another player. Every record is taken apart once to see that it is whole.
func ReadOrders(data []byte, want Want, t *Tables) (o *Orders, message int, err error) {
	r, err := NewReader(data, t.Seeds)
	if err != nil {
		return nil, MsgBadOrders, err
	}
	b, err := r.Next()
	h := r.Header()
	switch {
	case err != nil:
		return nil, MsgDamaged, err
	case b.Type != blkFileHeader || h.Kind() != KindOrders:
		return nil, MsgNotAGame, errors.New("files: not an orders file")
	case h.GameID != want.GameID, h.Turn < want.Turn:
		return nil, NoMessage, nil
	case h.Turn > want.Turn:
		return nil, MsgFromTheFuture, nil
	}
	want.Kind = KindOrders
	if m, ok := CheckHeader(h, want); !ok && !want.FromProgram {
		return nil, m, nil
	}
	o = &Orders{Header: h}
	if err := o.read(r, t); err != nil {
		return nil, MsgDamaged, err
	}
	return o, NoMessage, nil
}

func (o *Orders) read(r *Reader, t *Tables) error {
	b, err := r.Next()
	if err != nil {
		return err
	}
	// The key and the marks of the computer in this block are of no interest.
	if b.Type != blkOrdersInfo || len(b.Data) != ordersInfoSize {
		return fmt.Errorf("files: the orders begin with a block of type %d", b.Type)
	}
	left := int(int16(le.Uint16(b.Data)))
	for left > 0 {
		if b, err = r.Next(); err != nil {
			return err
		}
		if b.Type == blkFileHeader {
			return errors.New("files: a file header among the orders")
		}
		order := Order{b.Type, b.Data}
		if _, err := order.Decode(t); err != nil {
			return err
		}
		o.Log = append(o.Log, order)
		left -= 2 + len(b.Data)
	}
	if left != 0 {
		return errors.New("files: the log of the orders has a wrong length")
	}
	for {
		if b, err = r.Next(); err != nil {
			return err
		}
		if b.Type != blkComment {
			break
		}
		m, err := readComment(b.Data)
		if err != nil {
			return err
		}
		if int(m.From) != o.Header.Player() {
			return fmt.Errorf("files: a comment of player %d among the orders of %d", m.From, o.Header.Player())
		}
		o.Comments = append(o.Comments, m)
	}
	if b.Type != blkEnd {
		return errors.New("files: the orders file has no end")
	}
	return nil
}

// WriteOrders writes an orders file. The fields for the key and the computer are zeros.
func WriteOrders(o *Orders, seeds Seeds) []byte {
	w := NewWriter(o.Header, seeds)
	info := make([]byte, ordersInfoSize)
	le.PutUint16(info, uint16(o.LogLength()))
	w.Block(blkOrdersInfo, info)
	for _, order := range o.Log {
		w.Block(order.Kind, order.Data)
	}
	for _, m := range o.Comments {
		writeComment(w, m)
	}
	w.Block(blkEnd, nil)
	return w.Bytes()
}

// TutorialOrders cuts the orders file for a turn out of the program's resource
// with the tutorial's orders. ok is false when there is none for that turn: then
// the player's own file counts, as in any game.
func TutorialOrders(resource []byte, turn uint16) (file []byte, ok bool) {
	if len(resource) == 0 || uint16(resource[0]) <= turn {
		return nil, false
	}
	rest, start := resource[1:], -1
	for at, n := 0, -1; at+2 <= len(rest); {
		head := le.Uint16(rest[at:])
		if head>>10 == blkFileHeader {
			if n++; n == int(turn) {
				start = at
			} else if n > int(turn) {
				return rest[start:at], true
			}
		}
		at += 2 + int(head&maxBlock)
		if start >= 0 && head>>10 == blkEnd && at <= len(rest) {
			return rest[start:at], true
		}
	}
	return nil, false
}
