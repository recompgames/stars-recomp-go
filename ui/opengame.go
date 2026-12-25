package ui

import (
	"errors"
	"fmt"
	"image"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/host"
	"github.com/recompgames/stars-recomp-go/newgame"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

const lookEvery = 10 * time.Second // for a new turn or for orders, as the original does

// gameFiles is what the program knows about the files of the open game.
type gameFiles struct {
	random    engine.Random // of the program, for new games and as the host
	passwords passwords

	folder string
	base   string // the name of the files without extension
	host   *host.Game
	busy   bool         // turns are being made
	opened client.Files // that the open turn was read from

	net *netJoined // the open turn is that of a network game, see netplay_join.go
	srv *netHosted // this program is the host of a network game, see netplay_host.go
}

// path is a file of the open game.
func (f *gameFiles) path(ext string) string {
	if path := findFile(f.folder, f.base, ext); path != "" {
		return path
	}
	if xy := filepath.Ext(findFile(f.folder, f.base, "xy")); xy != "" && xy == strings.ToUpper(xy) {
		ext = strings.ToUpper(ext)
	}
	return filepath.Join(f.folder, f.base+"."+ext)
}

// about is the name of the file that a message about the turn of a player means.
func (f *gameFiles) about(message, player int) string {
	ext := numbered("m", player)
	switch message {
	case files.MsgBadUniverse:
		ext = "xy"
	case files.MsgCannotOpen: // of client.Open, where only the history file leads to it
		ext = numbered("h", player)
	case files.MsgBadOrders, files.MsgFromTheFuture:
		ext = numbered("x", player)
	}
	return filepath.Base(f.path(ext))
}

// findFile looks for a file whose name may be written in other letters, "" when there is none.
func findFile(folder, base, ext string) string {
	entries, _ := os.ReadDir(folder)
	for _, e := range entries {
		if strings.EqualFold(e.Name(), base+"."+ext) {
			return filepath.Join(folder, e.Name())
		}
	}
	return ""
}

// readFile reads a file of a player, but none that is far too large.
func readFile(path string) ([]byte, error) {
	const largest = 64 << 20
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.Size() > largest || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is no file of the game", filepath.Base(path))
	}
	return os.ReadFile(path)
}

// optional reads a file that need not be there.
func (f *gameFiles) optional(ext string) ([]byte, error) {
	data, err := readFile(f.path(ext))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return data, err
}

func numbered(ext string, player int) string { return ext + strconv.Itoa(player+1) }

func (a *App) tables() *files.Tables { return files.NewTables(a.Assets.Data) }

func salt() uint16 { return uint16(rand.UintN(2000)) }

// hasPlayer tells whether a player's turn is open and nothing is being made of it.
func (a *App) hasPlayer() bool { return a.Game != nil && !a.files.busy }

func (a *App) forOnePerson() bool {
	return a.Game != nil && a.Game.Game.Header.Options()&engine.GameOnePerson != 0
}

// withOthers is for the commands of games with several people.
func (a *App) withOthers() bool { return a.hasPlayer() && !a.forOnePerson() }

// openCommand lets the player choose a file: a turn, a game to host, or a race.
func (a *App) openCommand() {
	a.chooseFile(fileChoice{title: "Open Game", filter: "m|r|hst", chosen: a.openPath})
}

// openPath opens a file by its extension.
func (a *App) openPath(path string) { a.openFile(path, nil) }

// openFile does so and calls opened when the turn of a player is there.
func (a *App) openFile(path string, opened func()) {
	name := filepath.Base(path)
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))
	base := strings.TrimSuffix(name, filepath.Ext(name))
	if ext == "hst" {
		a.closeTurn(func() {
			a.closeGame()
			a.hostFolder(filepath.Dir(path), base)
		})
		return
	}
	if strings.HasPrefix(ext, raceFilter) {
		if race, ok := a.readRace(path); ok {
			a.askPassword(race.Password, false, func(password string) {
				w := client.NewRaceWizard(race, a.Assets.Data)
				w.Password = password
				a.runRaceWizard(w, false, name, nil)
			}, nil)
		}
		return
	}
	player, err := strconv.Atoi(strings.TrimLeft(ext, "mxh"))
	if err != nil || player < 1 || player > engine.MaxPlayers {
		a.sayFile(files.MsgNotAGame, name)
		return
	}
	a.closeTurn(func() {
		a.closeGame()
		a.openTurn(filepath.Dir(path), base, player-1, opened)
	})
}

// openTurn reads the turn of a player and shows it. opened may be nil; it is called when the turn is there.
func (a *App) openTurn(folder, base string, player int, opened func()) {
	const cannotOpen = 4
	next := a.files
	next.folder, next.base = folder, base
	var f client.Files
	var err error
	name := filepath.Base(next.path(numbered("m", player)))
	if f.Universe, err = readFile(next.path("xy")); err != nil {
		a.sayFile(cannotOpen, base+".xy")
		return
	}
	if f.Turn, err = readFile(next.path(numbered("m", player))); err != nil {
		a.sayFile(cannotOpen, name)
		return
	}
	var errs [2]error
	f.History, errs[0] = next.optional(numbered("h", player))
	f.Orders, errs[1] = next.optional(numbered("x", player))
	if err := errors.Join(errs[:]...); err != nil {
		a.sayError(err)
		return
	}
	c, message, err := client.Open(f, a.tables())
	if err != nil {
		a.sayFile(message, next.about(message, player))
		return
	}
	if int(c.Player) != player {
		a.sayFile(files.MsgDamaged, name)
		return
	}
	if kept := a.withDraft(f, &next, c); kept != nil {
		c = kept
	}
	a.askPassword(c.Me().Password, true, func(string) {
		if folder != a.files.folder || base != a.files.base {
			next.host = nil
		}
		next.passwords, next.random = a.files.passwords, a.files.random
		next.opened = f
		a.files = next
		a.ShowGame(c, name)
		if a.files.net != nil {
			a.files.net.opened(c)
		} else { // the files of a network game are opened by joining again
			a.Settings.AddRecent(a.files.path(numbered("m", player)))
		}
		a.SaveSettings()
		if message != files.NoMessage {
			a.sayFile(message, a.files.about(message, player))
		}
		if c.Extras.BadHistory { // comes last, so it lies on top: the original says it first
			a.sayFile(files.MsgBadHistory, filepath.Base(a.files.path(numbered("h", player))))
		}
		if opened != nil {
			opened()
		}
	}, nil)
}

// openRecent opens one of the games that were played last.
func (a *App) openRecent(n int) {
	const cannotOpen = 4
	if n >= len(a.Settings.RecentFiles) {
		return
	}
	path := a.Settings.RecentFiles[n]
	if _, err := os.Stat(path); err != nil {
		a.sayFile(cannotOpen, filepath.Base(path))
		return
	}
	a.openPath(path)
}

// zipPreset is the default production template as the player's record has it.
func (a *App) zipPreset() (zip [26]uint8) {
	if len(a.Settings.Productions) == 0 {
		return a.Game.Me().ZipProduction // the player has never changed it
	}
	p := &a.Settings.Productions[0]
	items := p.Items[:min(12, len(p.Items))]
	zip[0], zip[1] = p.Kind, uint8(len(items))
	for n, item := range items {
		zip[2+2*n], zip[3+2*n] = uint8(item), uint8(item>>8)
	}
	return zip
}

// saveTurn writes the orders and what the player knows. turnedIn says that the turn is done. In a network game that
// also sends the orders to the host.
func (a *App) saveTurn(turnedIn bool) error {
	c, f := a.Game, &a.files
	changed := c.Changed
	data := c.Save(a.zipPreset(), turnedIn, salt())
	player := int(c.Player)
	err := writeFile(f.folder, filepath.Base(f.path(numbered("x", player))), data)
	if err == nil {
		err = writeFile(f.folder, filepath.Base(f.path(numbered("h", player))), c.History(salt()))
	}
	if err != nil {
		c.Changed = changed
		return err
	}
	f.dropDraft(player)
	if f.net != nil && (turnedIn || f.net.submitted) { // the latter takes the submitted orders back
		f.net.send(data)
		f.net.submitted = turnedIn
	}
	return nil
}

// save is the command; turnedIn is that of "Save and Submit".
func (a *App) save(turnedIn bool) {
	if a.newerTurn() {
		a.takeNewTurn()
		return
	}
	if err := a.saveTurn(turnedIn); err != nil {
		a.sayError(err)
	}
	a.Refresh()
}

// newerTurn tells whether the file of the turn is newer than the open one.
func (a *App) newerTurn() bool {
	data, err := readFile(a.files.path(numbered("m", int(a.Game.Player))))
	if err != nil {
		return false
	}
	h, _, ok := files.CheckFile(data, a.tables().Seeds, files.Want{Kind: files.KindTurn, Player: int(a.Game.Player), GameID: a.Game.Game.Header.GameID, LastYear: true})
	return ok && h.Turn > a.Game.Game.Header.Turn
}

// takeNewTurn loads the turn that was made while the player was still busy with the old one.
func (a *App) takeNewTurn() {
	const changesAreLost, isThere = 695, 694
	f := &a.files
	if err := writeFile(f.folder, filepath.Base(f.path(numbered("h", int(a.Game.Player)))), a.Game.History(salt())); err != nil {
		a.sayError(err)
		return
	}
	if a.Game.Changed {
		widget.Message(a.Stack, "Stars!", a.Text(changesAreLost), []string{"OK", "Cancel"}, func(n int) {
			if n == 0 {
				a.reopen(nil)
			}
		})
		return
	}
	a.reopen(func() { a.Say(isThere) })
}

// reopen reads the files of the open turn again.
func (a *App) reopen(opened func()) {
	a.Game.Changed = false
	a.files.dropDraft(int(a.Game.Player))
	a.openTurn(a.files.folder, a.files.base, int(a.Game.Player), opened)
}

// closeTurn asks whether to save the open turn, and goes on with then.
func (a *App) closeTurn(then func()) {
	const saveIt, submit, doNotSave = 1065, 1066, 1067
	if a.Game == nil || a.files.busy {
		if !a.files.busy {
			then()
		}
		return
	}
	a.rememberSelection()
	closeIt := then
	then = func() { a.afterSending(closeIt) }
	if a.files.base == "" || !a.Game.Changed {
		then()
		return
	}
	id := "1068"
	if a.forOnePerson() {
		id = "2025"
	}
	d := a.dialog(id)
	d.OnEscape = func() { a.Stack.Close(d) } // the original has no way back
	save := func(turnedIn bool) func() {
		return func() {
			a.Stack.Close(d)
			if err := a.saveTurn(turnedIn); err != nil {
				a.sayError(err) // and the turn stays open
				return
			}
			then()
		}
	}
	button(d, saveIt).OnClick = save(false)
	if b := button(d, submit); b != nil {
		b.OnClick = save(true)
	}
	button(d, doNotSave).OnClick = func() {
		a.Stack.Close(d)
		a.files.dropDraft(int(a.Game.Player))
		then()
	}
	d.Show(a.Stack)
}

// closeGame shows the empty window.
func (a *App) closeGame() {
	a.files.leave()
	a.ShowGame(nil, "")
}

// leave forgets the open game.
func (f *gameFiles) leave() {
	if f.net != nil {
		go f.net.close() // it waits for its goroutine
	}
	f.net, f.host, f.folder, f.base, f.opened = nil, nil, "", "", client.Files{}
}

// createGame makes the files of a new game and opens it: the turn of the only person, or the host's window. The player
// has said yes to replacing a game of the same name. When it cannot be made, all files stay as they are and failed is
// called before the message.
func (a *App) createGame(folder string, s newgame.Settings, races []engine.Player, failed func()) {
	a.closeTurn(func() {
		var made *host.Game
		random, tables := a.files.random, a.tables()
		a.work("", func(*atomic.Bool) error {
			store, err := host.OpenDir(folder)
			if err != nil {
				return err
			}
			made, err = host.Replace(store, s, races, tables, random, time.Now())
			return err
		}, func(err error) {
			if err != nil {
				failed()
				a.sayError(err)
				return
			}
			a.closeGame()
			a.files.random = made.Random
			all, err := made.Status()
			if err != nil {
				a.sayError(err)
				return
			}
			person := slices.IndexFunc(all, func(p host.PlayerStatus) bool { return !p.Computer })
			if people(all) != 1 {
				a.hostFolder(folder, s.FileName)
				return
			}
			a.openTurn(folder, s.FileName, person, func() { a.files.host = made })
		})
	})
}

// work does something long outside of the drawing loop, with a window that says so. text is empty for the original's
// words about the next year. stop is set when the player wants no more turns.
func (a *App) work(text string, run func(stop *atomic.Bool) error, done func(error)) *widget.Dialog {
	const idText = 1071
	d := a.dialog("393")
	if text != "" {
		widget.Find[*widget.Label](d, idText).Text = text
	}
	stop := new(atomic.Bool)
	d.OnEscape = func() { stop.Store(true) }
	d.Show(a.Stack)
	a.files.busy = true
	go func() {
		err := run(stop)
		a.Do(func() {
			a.Stack.Close(d)
			a.files.busy = false
			done(err)
		})
	}()
	return d
}

// openHost opens the game of the open turn as its host.
func (a *App) openHost() (*host.Game, error) {
	if a.files.host != nil {
		return a.files.host, nil
	}
	store, err := host.OpenDir(a.files.folder)
	if err != nil {
		return nil, err
	}
	h, err := host.Open(store, a.files.base, a.tables())
	if err != nil {
		return nil, err
	}
	h.Random, h.Backups = a.files.random, a.Settings.Backups
	a.files.host = h
	return h, nil
}

// yearText is what the progress window says about the year that is being made.
func (a *App) yearText(turn int) string {
	template, err := a.Assets.Data.Image.Dialog("393")
	if err != nil {
		panic(err) // the program was checked when it was imported
	}
	return strings.Replace(template.Controls[0].Text, "2400", strconv.Itoa(2400+turn), 1)
}

// makeTurns makes several turns, and says before each which one.
func (a *App) makeTurns(h *host.Game, count int, done func(error)) {
	const idText = 1071
	var d *widget.Dialog
	d = a.work("", func(stop *atomic.Bool) error {
		for n := 0; n < count && (n == 0 || !stop.Load() && !a.stopKeys()); n++ {
			if t, err := h.Turn(); err == nil {
				text := a.yearText(t + 1)
				a.Do(func() { widget.Find[*widget.Label](d, idText).Text = text })
			}
			if err := h.Generate(time.Now()); err != nil {
				return err
			}
		}
		return nil
	}, func(err error) {
		if err == nil && a.line.generate {
			a.ExitCode = 1
		}
		done(err)
	})
}

// generate ends the turn. With one person the program is the host itself; else the player waits for the others.
func (a *App) generate(count int) {
	const manyTurns, isHosted = 1312, 98
	if !a.forOnePerson() || a.files.net != nil {
		a.waitForTurn()
		return
	}
	run := func() {
		h, err := a.openHost()
		if err != nil {
			a.sayHost(err)
			return
		}
		if used, err := h.InUse(); err != nil || used {
			if err != nil {
				a.sayHost(err)
				return
			}
			a.Ask(isHosted, a.waitForTurn)
			return
		}
		if err := a.saveTurn(false); err != nil {
			a.sayError(err)
			return
		}
		a.rememberSelection()
		a.makeTurns(h, count, func(err error) {
			a.files.random = h.Random
			if err != nil {
				a.sayHost(err)
			}
			a.reopen(nil)
		})
	}
	if count == 1 {
		run()
		return
	}
	widget.Message(a.Stack, "Stars!", a.Text(manyTurns, count), []string{"Yes", "No"}, func(n int) {
		if n == 0 {
			run()
		}
	})
}

// sayHost shows an error of package host: the text of the original when there is one.
func (a *App) sayHost(err error) {
	var e *host.Error
	if errors.As(err, &e) && e.Err == nil {
		a.sayFile(e.Message, e.File)
		return
	}
	a.sayError(err)
}

// waitForTurn turns in and waits for the next turn.
func (a *App) waitForTurn() {
	const unsubmit, isBeingMade, isThere = 394, 395, 694
	if a.newerTurn() {
		a.takeNewTurn()
		return
	}
	if err := a.saveTurn(true); err != nil {
		a.sayError(err)
		return
	}
	d := widget.NewDialog("Stars!", image.Pt(280, 86))
	in := d.Body().Inset(12)
	words := &widget.Label{Text: "Waiting for the new turn...", Style: widget.Style{Align: 1}}
	words.Rect = image.Rect(in.Min.X, in.Min.Y+4, in.Max.X, in.Min.Y+22)
	stop := func() {
		if a.newerTurn() {
			return // the clock takes it
		}
		widget.Message(a.Stack, "Stars!", a.Text(unsubmit), []string{"Yes", "No", "Cancel"}, func(n int) {
			switch n {
			case 1:
				a.Stack.Close(d)
			case 0:
				a.Stack.Close(d)
				if a.newerTurn() {
					a.reopen(func() { a.Say(isBeingMade) })
				} else if err := a.saveTurn(false); err != nil {
					a.sayError(err)
				}
			}
		})
	}
	middle := (in.Min.X + in.Max.X) / 2
	d.Cancel = widget.NewButton(image.Rect(middle-50, in.Max.Y-23, middle+50, in.Max.Y), "Stop Waiting", stop)
	d.Default = d.Cancel
	d.Add(words, d.Cancel, &clock{every: a.lookEvery(), run: func() {
		if n := a.files.net; n != nil {
			words.Text = "Waiting for the new turn..."
			if n.waiting() != nil {
				words.Text = "The host does not have your orders yet..."
			}
		}
		if a.Stack.Top() != widget.Widget(d) || !a.newerTurn() {
			return
		}
		a.Stack.Close(d)
		a.Game.Changed = false
		a.reopen(func() { a.Say(isThere) })
	}})
	d.Show(a.Stack)
}

// lookEvery is shorter where the files of a network game come in anyway.
func (a *App) lookEvery() time.Duration {
	if a.files.net != nil {
		return time.Second
	}
	return lookEvery
}

// changePassword gives an order for a new password of the race.
func (a *App) changePassword() {
	a.askPassword(a.Game.Me().Password, true, func(string) {
		a.newPassword(false, func(text string) {
			hash := engine.PasswordHash(client.Bytes(text))
			if err := a.Game.Do(files.PasswordOrder{Hash: hash}); err != nil {
				a.sayError(err)
			} else if a.files.net != nil {
				a.files.net.newHash.Store(hash)
			}
			a.Refresh()
		})
	}, nil)
}

// people counts those who are not played by the computer.
func people(all []host.PlayerStatus) int {
	return len(slices.DeleteFunc(slices.Clone(all), func(p host.PlayerStatus) bool { return p.Computer }))
}
