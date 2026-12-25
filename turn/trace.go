package turn

// Options of Generate.
type Options struct {
	// Tick is the clock in milliseconds; it only goes into the salts of the file headers.
	Tick uint32
	// Marks go into the headers of the new files: files.FlagTurnedIn, files.FlagInUse.
	Marks uint16
	// HostPassword is the hash of the host's password, which stays in the host file; files.FileExtras.Password.
	HostPassword uint32
	// StrictOrders is for a host who does not trust the players' files. The original believes that an order for
	// a fleet or a minefield comes from its owner, and gives up the whole turn when an order cannot be carried
	// out. With this set such orders are dropped, and Result.Rejected tells of them.
	StrictOrders bool
	// OldTurns are the turn files of the players before this turn, by player, or nil. The new year of a player
	// who sent no orders is put behind the years in the old file.
	OldTurns [][]byte
	// Trace is told the state of the random generator after each step, by the name of the original's function.
	Trace func(stage string, a, b int32)
}

func (y *year) trace(stage string) {
	if y.opt.Trace != nil {
		y.opt.Trace(stage, y.Random.A, y.Random.B)
	}
}
