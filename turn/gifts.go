package turn

import "github.com/recompgames/stars-recomp-go/engine"

// deliverGifts: the cargo that players gave to fleets and planets of others arrives (step 1, deliver_gifts).
// What they have no room for is lost.
func (y *year) deliverGifts() {
	const ( // each has a form for colonists behind it; the last two have others for a complete loss
		given, received         = 66, 68
		givenLess, receivedLess = 70, 72
		nothingCame             = 4
	)
	for n := range y.ForeignTransfers {
		gift := &y.ForeignTransfers[n]
		giver, giverOwner := y.nameThing(uint16(gift.Kinds&15), gift.From)
		taker, takerOwner := y.nameThing(uint16(gift.Kinds>>4), gift.To)
		if takerOwner == engine.None && uint16(gift.Kinds>>4) == engine.ObjectFleet {
			continue // it is gone
		}
		for k, amount := range gift.Amounts {
			if amount == 0 {
				continue
			}
			got := y.changeCargo(uint16(gift.Kinds>>4), gift.To, k, amount)
			form := uint16(0)
			if k == engine.CargoFuel { // QUIRK: the form for colonists is used for fuel, not for them
				form = 1
			}
			low, high, kind := uint16(amount), uint16(uint32(amount)>>16), uint16(k)
			gotLow, gotHigh := uint16(got), uint16(uint32(got)>>16)
			switch got {
			case amount:
				y.send(giverOwner, given+form, giver, giver, low, high, kind, taker)
				y.send(takerOwner, received+form, taker, taker, low, high, kind, giver)
			case 0:
				y.send(giverOwner, givenLess+form+nothingCame, giver, giver, low, high, kind, taker, 0, 0)
				y.send(takerOwner, receivedLess+form+nothingCame, taker, taker, low, high, kind, giver)
			default:
				y.send(giverOwner, givenLess+form, giver, giver, low, high, kind, taker, gotLow, gotHigh)
				y.send(takerOwner, receivedLess+form, taker, taker, gotLow, gotHigh, kind, giver, low, high)
			}
		}
	}
}

// nameThing is the name of a fleet or planet in a message, and its owner; None when there is no such fleet.
func (y *year) nameThing(kind, id uint16) (name, owner uint16) {
	if kind != engine.ObjectFleet {
		return id, y.Planets[id].Owner
	}
	if y.FleetByID(id) == nil {
		return id | aboutTheFleet, engine.None
	}
	return id | aboutTheFleet, id >> 9 & 15
}
