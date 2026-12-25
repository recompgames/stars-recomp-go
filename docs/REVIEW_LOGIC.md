# Review of the logic: rules, files, turn, computer players, network

Task stars-recomp-go-kkk.42. The reviewer wrote none of the code and changed none of it. All scratch work was done in a copy outside the repository.

## Commit

Base commit 1b537a710b02404a73a700f6ba41809855c16388 plus the uncommitted changes in the working tree on 25 December 2026. Other tasks were changing the interface, the packaging and the tests while this review ran, so it was not the clean checkout that the task asks for. The reviewed packages (engine, gamedata, files, turn, newgame, ai, host, client, netplay, cmd/starshost) were stable. `mobile/` and the Android worklet were read last. The decomp was at 15d7227.

## Gates

| check | result |
|---|---|
| `go build ./...`, `go vet ./...`, `gofmt -l .` | clean (gofmt was run on the copy of the tree) |
| `go test ./...` without the variables | ok, apart from one test that failed because the first copy lacked node_modules |
| `go test ./...` with STARS_DECOMP and STARS_EXE | ok in all packages, at the start in the copy and at the end in the shared tree, there with STARS_GOLDEN_GAMES=1 |
| `STARS_GOLDEN_GAMES=1 go test ./turn ./ai ./newgame -run Golden` | ok |
| the same rules on amd64 (Rosetta) and arm64 | `./engine ./turn` ok on both; the golden games of `./turn` and `./ai` ok on amd64 |
| planted mistake (40014 → 40015 in engine/random.go) | reported by more than 20 tests |
| Pear tests with STARS_NET_TESTS=1 (one machine) | ok, no `bare` process left |
| `make check-clean`; tracked files with data of the original; absolute paths | nothing found; the three JSON files are those of the network worklet |
| `TestOriginalReadsPortFiles` | ok: the original opens turn files that the port made and knows the same |

Skipped: TestF80AgainstProcessor (needs an Intel processor), TestNetworkGameOverInternet (needs a second network), the game `people` in the tests with own orders (its orders are not from package ai), TestWritePeopleGame.

## Claims of the tasks

"Shown again" means that the tests behind the claim were run here and that a change of the code makes them fail (see the mutations). The tick boxes were not all repeated one by one.

| tasks | claim | result |
|---|---|---|
| 1 to 3, 11 to 13 | engine: generator, 80-bit numbers, records, races, economy, costs | shown again, on two processors |
| 4 to 6 | gamedata: tables, texts, pictures | shown again by its tests only |
| 7 to 9 | files, read and written | shown again; the original opens the port's files. One part is wrong: designs of a player who is out (stars-recomp-go-kkk.47) |
| 10, 15 | vectors and golden games | shown again; five more games were ordered from the original here, four finished |
| 14, 16 to 19, 21 | the turn | shown again; also equal in 768 of 770 years of the new games, in all 770 with the one-line change of stars-recomp-go-kkk.47 |
| 20 | replay of orders | shown again; the C was read against it. Untrusted orders: stars-recomp-go-kkk.48 |
| 22, 23 | battles and bombing | shown again |
| 24 to 26 | computer players | shown again for kinds 0 to 3 in 2020 more turns of a player with one difference that has no meaning (table below). Kinds 4 and 5: the claim "all years" holds only for the games it was made from (stars-recomp-go-kkk.49) |
| 27, 28 | new games | shown again |
| 29 | starshost | shown again |
| 38, 39 | network play on a desktop | shown again on one machine; stars-recomp-go-kkk.50 |
| 40 | network play on Android | see the section Android |

### New games made by the original

These are the strongest evidence of this review, because nobody tuned the port to them. Each year starts from the original's files; one `ai.Session` was kept for the whole game, as in the original.

| game | kinds of the players | years | turns equal | orders of the computer players equal |
|---|---|---|---|---|
| kinds12 | 1 2 1 2 1 2 | 170 | 170 | all players, all years |
| lonely | 1 5 4 | 200 | 200 | kind 1: 200, kind 5: 93, kind 4: 188 |
| mixfar | 1 2 3 4 5 0 | 200 | 199 | kinds 1, 2, 3: 200, kind 0: 199, kind 4: 177, kind 5: 116 |
| tiny45 | 4 5 | 200 | 199 | kind 4: 198, kind 5: 140 |

A fifth game, with only kinds 3, 4 and 5, was cut off by its time limit and not used.

The two years of the column "turns" are stars-recomp-go-kkk.47. The differences of kinds 4 and 5 come from variables that the original never sets: with other values in those variables every differing year of kind 4 and most of the examined years of kind 5 become equal, but for garbage bytes (stars-recomp-go-kkk.49). In the one year of kind 0 that differs (172) the original wrote one order that changes nothing, for the same reason.

## Mutations

136 changes were made one at a time and the tests of the package were run with everything switched on. 39 survived, and are filed as stars-recomp-go-kkk.52. One of the others has no effect. Per task: engine/ rows belong to tasks 1 to 3 and 11 to 13, gamedata/ to 4 to 6, files/ to 7 to 9, turn/ to 14 and 16 to 23 (orders.go is 20, transport.go and patrol.go 21, battle_*.go 22 and 23), ai/ to 24 to 26, newgame/ to 27 and 28, host/ to 29, netplay/ to 38 (Pear, 39: `maxConnsOfRemote` and the tests named above; no change was made in pear.go). client/ belongs to task 31. Tasks 10 and 15 made the evidence itself; the planted mistake shows that it works. ⏎ stands for a new line.

| place | change | result |
|---|---|---|
| engine/random.go:13 | `40014` → `40015` | caught by TestMining TestVectorsMineralOutput |
| engine/random.go:14 | `40692` → `40691` | caught by TestMining TestVectorsMineralOutput |
| engine/design.go:409 | `return min(percent, 95)` → `return min(percent, 96)` | caught by TestVectorsJamPercent |
| engine/design.go:406 | `if d.Hull > FirstStarbaseHull {` → `if d.Hull >= FirstStarbaseHull {` | caught by TestVectorsJamPercent |
| engine/geometry.go:19 | `const large = 500000` → `const large = 50000000` | caught by TestVectorsRouteInCircle |
| engine/fleet_rules.go:400 | `if reach*over < int32(distance) {` → `if reach*over <= int32(distance) {` | caught by TestStargateLimits |
| engine/fleet_rules.go:423 | `arrives = p * arrives / whole` → `arrives = arrives * p / whole + 1` | caught by TestVectorsMoveFleets |
| engine/fleet_changes.go:110 | `const mostShips = 32766` → `const mostShips = 32765` | caught by TestMergeFleets |
| files/open.go:41 | `2624` → `2623` | survived |
| files/turnfile.go:47 | `if le.Uint16(end) != 2 {` → `if le.Uint16(end) == 9 {` | caught by TestTurnYears |
| files/orders.go:37 | `logSize        = 32000` → `logSize        = 32002` | caught by TestLogLimit |
| files/orders.go:444 | `case h.GameID != want.GameID, h.Turn < want.Turn:` → `case h.GameID != want.GameID, h.Turn <= want.Turn:` | caught by TestDamagedBlocks TestTutorialOrdersDecode |
| files/orders.go:498 | `int(m.From) != o.Header.Player()` → `int(m.From) < 0` | caught by TestDamagedBlocks |
| turn/trader.go:27 | `w.Random.Below(25) == 0` → `w.Random.Below(24) == 0` | caught by TestGoldenGames TestGoldenGamesOwnOrders |
| turn/packets.go:115 | `caught, resistance := int16(0), catcher` → `caught, resistance := int16(0), power` | survived |
| turn/movement.go:224 | `warp > 6 && warp` → `warp > 5 && warp` | caught by TestGoldenGames TestGoldenGamesOwnOrders |
| turn/production.go:71 | `return resources + engine.Idiv32(scrap*resources, scrap+resources)` → `return resources + engine.Idiv32(scrap*resources, scrap+resources+1)` | caught by TestGoldenGames TestGoldenGamesOwnOrders |
| turn/minefields.go:341 | `const least, most = 10, 50` → `const least, most = 11, 50` | caught by TestGoldenGames TestGoldenGamesOwnOrders |
| turn/stargates.go:155 | `if arriving.ShipCount[slot] == 0 { ⏎ designs--` → `if arriving.ShipCount[slot] == 0 && loss != 100 { ⏎ designs--` | caught by TestStargateLosses |
| turn/deliver.go:91 | `const mostShips = 0x7ffe` → `const mostShips = 0x7ffd` | caught by TestNoRoomForFleets |
| turn/deliver.go:117 | `/ 10 * damaged / 50` → `* damaged / 500` | survived |
| turn/deliver.go:328 | `value := y.Random.Below(50) ⏎ value += y.Random.Below(50) + 1` → `value := y.Random.Below(49) ⏎ value += y.Random.Below(51) + 1` | caught by TestGenesisDevice |
| turn/deliver.go:332 | `minerals += y.Random.Below(40) + 25` → `minerals += y.Random.Below(40) + 24` | caught by TestGenesisDevice |
| turn/movement.go:56 | `pass < 8 && changed` → `pass < 7 && changed` | survived |
| turn/movement.go:73 | `next.Orders = f.Waypoints[0].Orders` → `(removed)` | caught by TestFollowers |
| turn/orders.go:50 | `mostLandings  = 1000` → `mostLandings  = 999` | survived |
| turn/patrol.go:32 | `if free {` → `if free && distance <= 250000 {` | survived |
| turn/patrol.go:25 | `from = engine.Point{X: next.X, Y: next.Y}` → `(removed)` | caught by TestPatrolOnTheWay |
| turn/minefields.go:257 | `b.salvage = m` → `_ = m` | caught by TestMineSalvage |
| turn/salvage.go:19 | `full, unit = 3000, 10` → `full, unit = 2999, 10` | caught by TestVectorsMoveFleets TestSalvageWithoutRoom |
| turn/visibility.go:445 | `v.Random.Below(100) >= cloak` → `v.Random.Below(100) > cloak` | survived |
| turn/visibility.go:361 | `if scan.StealsFromPlanets && inOrbit {` → `if scan.StealsFromPlanets && inOrbit && false {` | survived |
| turn/visibility.go:28 | `if y.unrated {` → `if false && y.unrated {` | survived |
| turn/battle_fire.go:195 | `int32((d.Resources+d.Minerals[engine.CargoBoranium])*target.ShipCount) * 100` → `int32(d.Resources+d.Minerals[engine.CargoBoranium])*int32(target.ShipCount) * 100` | caught by TestVectorsBattles |
| turn/battle_move.go:86 | `min(damage, ships*int32(target.Shields))` → `min(damage, int32(target.ShipCount)*int32(target.Shields))` | caught by TestVectorsBattles TestVectorsSquareRating |
| turn/battle_move.go:414 | `starbaseMass, moreThanAny = 0xffff, 30000` → `starbaseMass, moreThanAny = 0xffff, 65534` | survived |
| turn/events.go:89 | `step := int16(y.Random.Below(3) + 3)` → `step := int16(y.Random.Below(4) + 3)` | caught by TestGoldenGames TestGoldenGamesOwnOrders |
| turn/events.go:126 | `if y.Header.Turn < 10 {` → `if y.Header.Turn < 11 {` | caught by TestGoldenGames TestGoldenGamesOwnOrders |
| turn/production.go:50 | `case len(p.Queue) != 0:` → `default:` | survived |
| turn/production.go:410 | `change := int32(0) ⏎ for n := range y.Planets {` → `for n := range y.Planets { ⏎ change := int32(0)` | survived |
| turn/trader.go:29 | `w.turnedBack = false` → `_ = 0` | survived |
| turn/trader.go:153 | `return part, tries > 0` → `return part, tries > 0 \|\| p.SpecialParts&part == 0` | survived |
| turn/packets.go:252 | `y.send(sender, id+1,` → `y.send(p.Owner, id+1,` | caught by TestVectorsMoveObjects |
| turn/packets.go:305 | `for n := 0; n < end; n++ {` → `for n := 0; n < len(y.MapObjects); n++ {` | survived |
| turn/orders.go:142 | `p.ResearchPercent = int8(c.Percent) // QUIRK: it stays when the fields are refused ⏎ if c.Field` → `if c.Fields&15 >= engine.TechFields \|\| c.Fields>>4 > engine.TechFields+1 { ⏎ return errResear` | survived |
| turn/movement.go:235 | `m.radiates = false ⏎ if !m.entersStargate` → `m.radiates, m.enoughFuel = false, false ⏎ if !m.entersStargate` | survived |
| turn/transport.go:217 | `const most = 2000000` → `const most = 65535` | caught by TestLargeFleetPercent TestVectorsOrders2 |
| turn/minefields.go:465 | `message := uint16(msgMinesLaid) // QUIRK: once a field was added to, it says so for the later t` → `for mineType := range uint8(3) { ⏎ message := uint16(msgMinesLaid)` | caught by TestVectorsLayMines TestVectorsOrders3 |
| turn/gifts.go:26 | `if k == engine.CargoFuel {` → `if k == engine.CargoColonists {` | caught by TestVectorsGifts |
| turn/wreckage.go:96 | `send(player, trader+msgPartFromWreckage, name, x, y)` → `send(player, trader+msgPartFromWreckage, name, y, x)` | caught by TestVectorsBattles |
| turn/orders.go:693 | `lastTactic, lastTarget = 6, 8` → `lastTactic, lastTarget = 6, 9` | caught by TestOrderRefused |
| turn/orders.go:703 | `if number == 0 \|\| number == len(*plans) {` → `if number == len(*plans) {` | caught by TestOrderRefused |
| ai/targets.go:99 | `int32(int16(squareBetween(place, objectPlace(m))))` → `squareBetween(place, objectPlace(m))` | caught by TestGoldenOrders |
| ai/kind0.go:270 | `&& int32(minerals[2]) < much` → `&& int32(minerals[2]) >= much` | caught by TestGoldenOrders TestRichPlanetBuildsMoreBombers |
| ai/kind0.go:183 | `if !c.createFromList(raider0, hullNubian, kind0Lists, nubians) && random(raider0, hullDestroyer` → `if c.createFromList(raider0, hullNubian, kind0Lists, nubians) \|\| random(raider0, hullDestroye` | survived in the suite; the new games of this review tell it from the original |
| ai/kind1.go:212 | `bombers1(f) >= int16(c.limits.attackBombers)` → `bombers1(f) < int16(c.limits.attackBombers)` | caught by TestBuildBombers |
| ai/kind1.go:212 | `c.attackFleetAt(p.ID, strength0)` → `c.attackFleetAt(p.ID, func(f *engine.Fleet) int16 { return int16(f.ShipCount[battleship1]) })` | survived |
| ai/kind5.go:854 | `t.weakStrength = -1 ⏎ }` → `}` | caught by TestGoldenOrders TestGatheringKind5 |
| ai/kind5.go:154 | `for kind := range engine.Minerals { ⏎ room -= int32(f.Cargo[kind])` → `for kind := range 4 { ⏎ room -= int32(f.Cargo[kind])` | survived |
| ai/kind5.go:384 | `const cleared = 10` → `const cleared = 16` | caught by TestSplitOff |
| ai/kind4.go:430 | `next := uint16(280)` → `next := uint16(281)` | caught by TestGoldenOrders |
| ai/kind5.go:889 | `c.canBuild(engine.PartsEngines, engine.ProdGenesisDevice)` → `c.canBuild(engine.PartsPlanetary, engine.ProdGenesisDevice)` | survived in the suite; the new games of this review tell it from the original |
| ai/plans.go:210 | `const stillWorthIt = 4` → `const stillWorthIt = 5` | caught by TestMinersGoOn |
| ai/kind0.go:102 | `if headsFor(f, engine.WaypointMapObject) && squareBetween` → `if f.Owner == c.me && headsFor(f, engine.WaypointMapObject) && squareBetween` | survived |
| ai/kind5.go:900 | `if headsFor(f, engine.WaypointMapObject) && squareBetween` → `if f.Owner == c.me && headsFor(f, engine.WaypointMapObject) && squareBetween` | survived |
| ai/production.go:188 | `if c.cursor.Installations2&` → `if p.Installations2&` | caught by TestResourcesForQueue |
| ai/plans.go:243 | `fleetPlace(e) == fleetPlace(f) && c.hasWarship(e)` → `fleetPlace(e) == fleetPlace(f)` | caught by TestBombersWait |
| ai/freight.go:81 | `const reach = 200 ⏎ for _, m := range c.MapObjects {` → `const reach = 199 ⏎ for _, m := range c.MapObjects {` | caught by TestGoldenOrders |
| ai/kind4.go:646 | `*marks -= markPacketTurn` → `*marks -= 0` | caught by TestGoldenOrders |
| ai/kind4.go:644 | `t.fleetNeeds = t.needsTable() + 2*int(p.ID)` → `(removed)` | caught by TestGoldenOrders |
| ai/kind4.go:485 | `first+c.below(count)` → `first+c.below(max(count, 2)-1)` | caught by TestGoldenOrders |
| ai/kind5.go:845 | `ships := int16(f.Y)` → `ships := int16(f.X)` | survived |
| ai/kind5.go:552 | `t.design(t.miner).TotalRemaining < mostShips` → `t.design(mineLayer5).TotalRemaining < mostShips` | survived |
| ai/kind2.go:107 | `home := new(engine.Planet)` → `home := &engine.Planet{ID: 1}` | survived |
| ai/kind3.go:62 | `&& !c.orderFleet3(f, &home, &lists) { ⏎ break` → `&& !c.orderFleet3(f, &home, &lists) { ⏎ continue` | caught by TestFreighterWithoutHomeEndsOrders |
| ai/kind2.go:109 | `&& !c.orderFleet2(f, &home, &lists) { ⏎ break` → `&& !c.orderFleet2(f, &home, &lists) { ⏎ continue` | caught by TestFreighterWithoutHomeEndsOrders |
| ai/kind4.go:839 | `warships, pressOn := int16(c.limits.attackWarships), int16(c.limits.pressOnWarships)` → `warships, pressOn := int16(c.limits.attackWarships)+1, int16(c.limits.pressOnWarships)` | caught by TestDecideWarfleet |
| ai/runner.go:54 | `table[slot] = s.designs[slot]` → `(removed)` | caught by TestGoldenOrders TestKeepOldDesigns |
| ai/fleets.go:229 | `leftIndex := 0` → `leftIndex := 1` | survived |
| newgame/opponents.go:135 | `player < count-1` → `player < count` | caught by TestChooseOpponents |
| host/host.go:438 | `if want.Turn == 0 {` → `if want.Turn == 99 {` | caught by TestOrdersFromTheFutureInFirstYear |
| host/host.go:135 | `p.State != TurnedIn && p.State != Dead` → `p.State != TurnedIn` | caught by TestStates |
| host/host.go:24 | `const MaxOrdersFile = 64 << 10` → `const MaxOrdersFile = 65 << 10` | survived |
| host/host.go:540 | `if h.Backups > 1 {` → `if h.Backups > 0 {` | survived |
| host/host.go:568 | `if p := recover(); p != nil {` → `if p := any(nil); p != nil {` | caught by TestTurnThatPanics |
| host/host.go:462 | `if message == files.NoMessage && want.Turn != y.Header.Turn {` → `if false {` | caught by TestOrdersFromTheFutureInFirstYear |
| host/host.go:573 | `_, _, err = files.ReadHost(r.Host, y.universe, tables)` → `(removed)` | survived |
| netplay/deadline.go:25 | `maxFailures = 5` → `maxFailures = 6` | caught by TestWrongPassword TestRateLimit |
| netplay/hostside.go:15 | `maxConnsOfRemote = 8` → `maxConnsOfRemote = 9` | survived |
| netplay/protocol.go:155 | `m.Write(hostNonce)` → `(removed)` | survived |
| netplay/protocol.go:156 | `m.Write(binding)` → `(removed)` | caught by TestProofIsBound |
| netplay/hostside.go:246 | `if size > limit {` → `if size > limit+1 {` | survived |
| netplay/deadline.go:22 | `!now.Before(t.at)` → `now.After(t.at)` | caught by TestDeadline TestFailedTurn |
| netplay/hostside.go:470 | `if p.Computer \|\| p.State == Dead {` → `if p.Computer {` | caught by TestExchange TestAllInMakesTurn |
| netplay/hostside.go:364 | `if named != player {` → `if false && named != player {` | caught by TestOrdersForOtherPlayer |
| netplay/hostgame.go:15 | `g.StrictOrders = true` → `(removed)` | caught by TestNetGameEqualsFileGame TestHostGame |
| netplay/hostside.go:286 | `t.player = -1` → `(removed)` | caught by TestWrongPassword |
| netplay/hostside.go:203 | `if err != nil \|\| s.failures.blocked(c.RemoteID(), s.now()) {` → `if err != nil {` | survived |
| turn/landings.go:138 | `if strength < v.best {` → `if strength < v.best { ⏎ v.second = max(v.second, strength)` | caught by TestGoldenGames TestGoldenGamesOwnOrders |
| newgame/planets.go:50 | `places[n].X = g.Random.Below(reach)` → `places[n].X = g.Random.Below(reach-1)` | caught by TestCreationEqualsGolden TestTutorialGameEqualsGolden |
| newgame/definition.go:215 | `mostRace, mostLevel, kinds, levels = 4, 6,` → `mostRace, mostLevel, kinds, levels = 6, 4,` | caught by TestParseDefinition TestComputerPlayerBehindTheTable |
| newgame/newgame.go:110 | `persons > 1 { ⏎ return false` → `persons > 1 { ⏎ continue` | caught by TestCreationEqualsGolden TestCreationWithAllSettings |
| newgame/random_race.go:89 | `if keep { ⏎ m.roll(4)` → `if keep {` | caught by TestRandomRaces |
| newgame/races.go:64 | `rnd.Below(2) != 0` → `rnd.Below(2) == 0` | caught by TestCreationEqualsGolden TestCreationWithAllSettings |
| newgame/opponents.go:91 | `return int(rnd.Below(2)) + 14` → `return int(rnd.Below(3)) + 14` | caught by TestChooseOpponents |
| files/open.go:106 | `case end.Type != blkEnd && len(end.Data) != 2, want` → `case end.Type != blkEnd \|\| len(end.Data) != 2, want` | caught by TestCheckFileYears TestHeaderOfFile |
| files/open.go:45 | `minor > 2624` → `minor >= 2624` | caught by TestHeaderWrongVersion |
| engine/fleet_changes.go:152 | `ships-1` → `ships-2` | survived |
| engine/fleet_rules.go:214 | `return found != (target == TargetUnarmed)` → `return found` | caught by TestVectorsRetarget TestPatrol |
| engine/fleet_rules.go:517 | `own.Flags&(DesignFree\|old) == old` → `own.Flags&DesignFree == 0` | caught by TestEqualDesign TestGoldenGames |
| turn/deliver.go:256 | `case mixed && physics: ⏎ each = 25` → `case mixed && physics: ⏎ each = 26` | caught by TestPacketsFromPlanets |
| turn/deliver.go:341 | `scanner = y.BestPlanetScanner(p.Owner)` → `scanner = 0` | survived |
| turn/research.go:94 | `uint32(part / 2)` → `uint32(part)` | caught by TestSlowGeneralResearch |
| turn/patrol.go:85 | `here.SetWarp(uint16(y.BestWarp(f, false)))` → `(removed)` | caught by TestPatrolRepeats |
| turn/deliver.go:276 | `over < mostOver` → `over <= mostOver` | caught by TestPacketsFromPlanets |
| turn/production.go:242 | `y.PopulationChange(p) >= 0` → `y.PopulationChange(p) > 0` | survived |
| client/reports.go:826 | `F80FromFloat64(10000)` → `F80FromFloat64(1000)` | caught by TestPlanetCells |
| client/production.go:248 | `if item := v & templateItem; !p.c.useless(item) {` → `if item := v & templateItem; true {` | caught by TestTemplates |
| client/messages.go:437 | `if comment.Length < 0 \|\| old.To` → `if old.To` | caught by TestComments |
| turn/battle_report.go:366 | `if r.planet != nil && r.planet.Owner == r.player {` → `if r.planet != nil && r.planet.Owner != r.player {` | caught by TestGoldenGames TestGoldenGamesOwnOrders |
| engine/routes.go:57 | `g.ShipDesigns[player][slot].Hull; f.Ships` → `g.ShipDesigns[f.Owner][slot].Hull; f.Ships` | caught by TestFuelMadeOnTheWay |
| engine/routes.go:220 | `Hull != FirstStarbaseHull {` → `Hull == FirstStarbaseHull {` | caught by TestGoldenGamesOwnOrders |
| turn/battle_tokens.go:212 | `if f.present&playerBit(other) != 0 {` → `if f.present&playerBit(other+1) != 0 {` | caught by TestGoldenGames TestGoldenGamesOwnOrders |
| gamedata/ne.go:92 | `func cText(b []byte) string {` → `func cText(b []byte) string { ⏎ if len(b) > 0 { ⏎ b = b[:len(b)-1] ⏎ }` | no effect: a text ends at its zero byte before that |
| turn/battle_report.go:182 | `const before = 6 // words` → `const before = 5 // words` | caught by TestBattleNumbers TestGoldenGames |
| newgame/definition.go:202 | `chosen = race ⏎ case message` → `chosen = race ⏎ case err != nil: ⏎ return nil, d.wrong(msgBadPlayer, err.Error()) ⏎ case messag` | caught by TestParseDefinition |
| turn/events.go:88 | `for axis := range changes { // QUIRK` → `for axis := range changes { ⏎ axis = 2 - axis // QUIRK` | caught by TestGoldenGames TestGoldenGamesOwnOrders |
| turn/minefields.go:392 | `last := y.Fleets[len(y.Fleets)-1].Owner` → `last := y.Fleets[0].Owner` | caught by TestGoldenGames TestGoldenGamesOwnOrders |
| turn/battle.go:179 | `b.addEnemies(s, planet.Owner, who, b.staleWord)` → `b.addEnemies(s, planet.Owner, who, planet.Owner)` | caught by TestVectorsBattles |
| ai/designs.go:203 | `if newest == noDesign \|\| c.design(newest).TurnDesigned < d.TurnDesigned {` → `if (newest == noDesign \|\| c.design(newest).TurnDesigned < d.TurnDesigned) && d.TotalRemaining` | caught by TestGoldenOrders |
| ai/freight.go:51 | `scarce, lowest, second = kind, amount, lowest ⏎ }` → `scarce, lowest, second = kind, amount, lowest ⏎ } else if amount < second { ⏎ second = amount ⏎` | caught by TestScarceMineral TestGoldenOrders |
| turn/wormholes.go:51 | `if w.crowding != 0 {` → `if w.crowding > 1 {` | caught by TestVectorsMoveObjects |
| engine/fleet_changes.go:152 | `(hurt*100 + int32(int16(ships-1))) / ships` → `(hurt*100 + int32(int16(hurt-1))) / ships` | survived |
| files/design.go:108 | `if l.t.Data != nil && (known.Version` → `if false && l.t.Data != nil && (known.Version` | caught by TestDesignsAreReckoned |
| turn/orders.go:560 | `o.ShareOutDamageAndCargo(&first, &second)` → `o.ShareOutDamageAndCargo(&second, &first)` | survived |
| ai/targets.go:412 | `10.5` → `10` | caught by TestGoldenOrders |

## Quirks

`grep -c QUIRK` over the chapters gives 100: ai 32, files 15, ui 13, turn 12, combat 11, new-game 9, foundations 4, economy 3, data-tables 1. The 13 of ui.md belong to the reviews of the interface. The other 87:

| chapter:line | quirk | evidence |
|---|---|---|
| foundations.md:93 | target bits in a packet | no change of its own tried; whole years are compared with the original by TestGoldenGames |
| foundations.md:318 | unused fields of computer waypoints | left out of comparisons on purpose (docs/GOLDEN_GAMES.md); see kkk.49 |
| foundations.md:554 | route straight up or down | not changed separately; the function is pinned by TestVectorsRouteInCircle (E4) |
| foundations.md:617 | random_below leaves words behind | seen in the new games as noise in waypoints; kkk.49 |
| turn.md:208 | cargo is never taken from others | no change of its own tried; whole years are compared with the original by TestGoldenGames |
| turn.md:232 | load types 5 and 6 | T35: caught by TestLargeFleetPercent TestVectorsOrders2 |
| turn.md:349 | texts for a gift of fuel | T37: caught by TestVectorsGifts |
| turn.md:373 | stale fuel answer at a stargate | T34: survived (kkk.52) |
| turn.md:522 | sum divided by all ships | Y8: survived (kkk.52) |
| turn.md:590 | mine salvage is what is left | read against the C in this review; TestMineSalvage (T16) |
| turn.md:617 | sweeping starbase, last fleet of the table | Y3: caught by TestGoldenGames TestVectorsSweepMines |
| turn.md:674 | message goes to the sender | T31: caught by TestVectorsMoveObjects |
| turn.md:706 | crowding is not reset | Y7: caught by TestVectorsMoveObjects |
| turn.md:735 | trader stops by the last message | T29: survived (kkk.52) |
| turn.md:759 | limit of the trader part | T30: survived (kkk.52) |
| turn.md:796 | second is the best before the winner | T28: caught by TestGoldenGames TestGoldenGamesOwnOrders |
| files.md:111 | file salts come from the generator | TestGoldenTurn2Salts |
| files.md:136 | length when packing fails | not checked separately |
| files.md:162 | 2624 refused as older | F2: survived (kkk.52) |
| files.md:167 | end block | F3: caught by TestTurnYears |
| files.md:297 | mass of a bare hull | Y9: caught by TestDesignsAreReckoned |
| files.md:313 | planet id equal to the count | the port refuses such a file or order (files/, turn/orders.go setWaypoint) and says so; harmless |
| files.md:351 | target marked when out of range | T14: survived (kkk.52) |
| files.md:399 | each side cut by itself | order log replay read against the C; StrictOrders refuses it |
| files.md:404 | research percent stays | T33: survived (kkk.52) |
| files.md:417 | missing checks of the owner | kept for local games; StrictOrders in network games: kkk.48 |
| files.md:427 | no room: the rest is lost | order log replay read against the C; not changed separately |
| files.md:431 | high word of the fifth amount | kept in client/changes.go; not changed separately |
| files.md:512 | folder made in the current directory | not kept: the port has its own folder handling (host) |
| files.md:555 | batch file line ends | not checked separately |
| files.md:574 | text of Wait | not in the port |
| data-tables.md:336 | word before the research table | no change of its own tried; whole years are compared with the original by TestGoldenGames |
| new-game.md:101 | products wrap at 16 bits | N1: caught by TestCreationEqualsGolden TestTutorialGameEqualsGolden |
| new-game.md:136 | minerals stay | no change of its own tried; new games are compared by TestCreationEqualsGolden |
| new-game.md:190 | population estimate | no change of its own tried; new games are compared by TestCreationEqualsGolden |
| new-game.md:285 | flag computed afterwards | no change of its own tried; new games are compared by TestCreationEqualsGolden |
| new-game.md:340 | nobody keeps the first place | N2: caught by TestChooseOpponents |
| new-game.md:359 | stops at the second person | N4: caught by TestCreationEqualsGolden TestCreationWithAllSettings |
| new-game.md:389 | limits of race and level swapped | N3: caught by TestParseDefinition TestComputerPlayerBehindTheTable |
| new-game.md:390 | file of another version | Y1: caught by TestParseDefinition |
| new-game.md:576 | negative changes | N5: caught by TestRandomRaces |
| ai.md:34 | leftover stack bytes | shown in this review: kkk.49 |
| ai.md:67 | limits swapped | N3: caught by TestParseDefinition TestComputerPlayerBehindTheTable |
| ai.md:179 | square of the minefields | Y11: caught by TestGoldenOrders |
| ai.md:186 | distance of wormholes in 16 bits | A1: caught by TestGoldenOrders |
| ai.md:206 | limits of kind 4 | A25: caught by TestDecideWarfleet |
| ai.md:207 | slots of kind 0 in kind 1 | A5: survived (kkk.52) |
| ai.md:256 | signed difference as reach | A16: caught by TestGoldenOrders |
| ai.md:342 | nubian five times | A3: survived in the suite (kkk.52); told apart by the new games |
| ai.md:358 | rich planet | A2: caught by TestGoldenOrders TestRichPlanetBuildsMoreBombers |
| ai.md:368 | foreign fleets stopped | A12: survived (kkk.52); A13: survived (kkk.52) |
| ai.md:424 | reverse of kind 0 | A4: caught by TestBuildBombers |
| ai.md:435 | walk ends without a planet | A24: caught by TestFreighterWithoutHomeEndsOrders |
| ai.md:442 | no cruiser designs | no change of its own tried; all orders of kinds 0 to 5 are compared by TestGoldenOrders; 170 years of kinds 1 and 2 are equal |
| ai.md:450 | bombers when it has enough | A4: caught by TestBuildBombers |
| ai.md:453 | orders end without a starbase | no change of its own tried; all orders of kinds 0 to 5 are compared by TestGoldenOrders |
| ai.md:454 | home of kind 2 | A22: survived (kkk.52) |
| ai.md:459 | queue closed as unchanged | no change of its own tried; all orders of kinds 0 to 5 are compared by TestGoldenOrders |
| ai.md:462 | home of kind 3 | A23: caught by TestFreighterWithoutHomeEndsOrders |
| ai.md:472 | needs of the last planet | A18: caught by TestGoldenOrders |
| ai.md:481 | last list dropped | A19: caught by TestGoldenOrders |
| ai.md:517 | limits of the other kinds | A25: caught by TestDecideWarfleet |
| ai.md:522 | warfleets by a leftover value | A17: caught by TestGoldenOrders |
| ai.md:551 | marks of another planet | A9: caught by TestGoldenOrders |
| ai.md:561 | condition always true | no change of its own tried; all orders of kinds 0 to 5 are compared by TestGoldenOrders |
| ai.md:562 | 10 of 16 bytes cleared | A8: caught by TestSplitOff |
| ai.md:580 | engine 13 | A10: survived in the suite (kkk.52); told apart by the new games |
| ai.md:593 | miners asked, not layers | A21: survived (kkk.52) |
| ai.md:601 | as kind 0 | A11: caught by TestMinersGoOn |
| ai.md:624 | waypoints not cleared | shown in this review: kkk.49 |
| ai.md:627 | raiders without a design | A20: survived (kkk.52) |
| ai.md:628 | undefined strength | A6: caught by TestGoldenOrders TestGatheringKind5; kkk.49 |
| ai.md:629 | size of the notes of kind 4 | read; histories of kind 4 compared |
| economy.md:136 | which text comes | T27: survived (kkk.52) |
| economy.md:209 | queue with 0 entries | T26: survived (kkk.52) |
| economy.md:443 | names of the axes | Y2: caught by TestGoldenGames TestVectorsEvents |
| combat.md:57 | player for a starbase's enemies | Y4: caught by TestVectorsBattles |
| combat.md:82 | uninitialised player | Y4: caught by TestVectorsBattles |
| combat.md:85 | owner of a starbase without a fleet | X4: caught by TestVectorsBattleTokens |
| combat.md:127 | row n + 1 | X4: caught by TestVectorsBattleTokens |
| combat.md:226 | mass above 30000 | T23: survived (kkk.52) |
| combat.md:300 | ships of the shooter | T22: caught by TestVectorsBattles TestVectorsSquareRating |
| combat.md:308 | 200 shots | TestVectorsBattles (states of the generator) |
| combat.md:340 | cost of a target in 16 bits | T21: caught by TestVectorsBattles |
| combat.md:466 | onlookers by number | X1: caught by TestVectorsBattles |
| combat.md:532 | last fleet of the table | Y3: caught by TestGoldenGames TestVectorsSweepMines |
| combat.md:601 | second | T28: caught by TestGoldenGames TestGoldenGamesOwnOrders |

No quirk of the rules was found "repaired" without an option.

## Hostile input

- Host, turn and orders files of a game of six players cut at every block boundary: all refused, no panic, at most 6 ms.
- Bad definition files (empty, negative numbers, 99999 players, unknown races): refused with a message.
- Fuzzing, not the 10 minutes that the task asks for but 5 minutes for each target on 4 processes: FuzzMessages 4.4 million runs, FuzzApplyOrders 7.1 million, FuzzReadHost 15.4 million, FuzzReadOrders 25.4 million. No crash.
- Network on one machine: wrong code and wrong password are refused; after five tries the device is blocked for a minute and works again later; the orders file of another player, 65 KiB of data, a login as a computer player or as player 99, and asking for a turn without a login are refused; a silent client is dropped after 10 seconds; the files of the game stay as they were.
- What a changed client can do with well-formed orders: stars-recomp-go-kkk.48.

## Read in the code

- No `math/rand` in engine, turn, ai, newgame; no map is iterated where the order matters; package variables there are constants in effect.
- No code looks at a serial number or registration; `punish_bad_keys` has no counterpart, and turn/turn.go says so.
- Order of the draws: `TestGoldenGames` compares the stages of every year (Options.Trace) with those of the original.
- Compared with the C line by line, without a difference: replay of orders, stargates, salvage, followers, delivery of production, patrols, mine salvage, and what players see (visibility).

## Not proven

No game of the original and no vector reaches these places; there are only unit tests written from the C:

- Turn: ships joining a fleet with damage, the genesis device, the best planet scanner as an item, alchemy, patrols that repeat or have no limit of range, cloaked fleets in the minefields of Space Demolition, stealing scanners after the first year, some refusals of stargates, a table that is full (512 fleets of a player, 1000 landings).
- Computer players: kinds 3, 4 and 5 only in games with other kinds; foreign fleets that go to a map object far away.
- Orders files made by a real person with the original program.
- Two computers in one network, two networks over the internet, Linux and Windows, and a real Android device.

## Not confirmed

- Some years of kind 5 (for example mixfar 104 to 109) did not become equal by changing one weak fleet after the other. The orders looked at differ by a waypoint that changes nothing. Combinations were not tried.
- A blocked network client gets the bare text "EOF". Whether the screen explains it was not looked at; noted in stars-recomp-go-kkk.50.
- `RelationsOrder` accepts values that do not exist, such as 255. No effect was seen.

## Re-check

Second round, 25 December 2026, on commit c536f42 plus the uncommitted changes in the working tree (issue .86). The Android code was reviewed last, see the section Android.

| id | state | what was checked |
|---|---|---|
| stars-recomp-go-kkk.47 | fixed | The changed line of `files/loader.go` is the one that made all four new games equal in the first round. TestHostForgetsDesignsOfPlayerOut passes. |
| stars-recomp-go-kkk.48 | fixed | See the next list. |
| stars-recomp-go-kkk.49 | document corrected | docs/GOLDEN_GAMES.md now says for which games the rules hold, with a table. The rules themselves were not changed, as the issue allows. |
| stars-recomp-go-kkk.50 | fixed | Read: the host now sends its hello before it looks at the version. The netplay tests pass. |
| stars-recomp-go-kkk.52 | fixed | All 39 changes that survived in the first round were made again, one at a time: 33 are caught now. The other six (files/open.go:41, turn/packets.go:115 and :305, turn/movement.go:235, turn/orders.go:560, ai/fleets.go:229) still survive; the issue gives for each a reason why it cannot be noticed, two of them only from reading the code. Eight new changes in the code for .47, .48 and .86 and in the size limit of an orders file are all caught. |
| stars-recomp-go-kkk.62, .63 | no defect found | `ui/netplay_join.go` was read; TestJoinAfterMissedYear, TestMissedYearsInMemory and TestOrdersSentAfterRejoin pass. The hand test with two running programs was done by the implementer and has passed; it was not repeated here. |
| stars-recomp-go-kkk.86 | no defect found | `client.Open` takes the tag of the last year when the turn file has several, and tries the tag of the first year only when the orders do not have the last one. The host's check is unchanged. The tests in `client/missedyears_test.go` pass. |

`STARS_GOLDEN_GAMES=1 go test` passes for turn, ai, host, client, netplay, files, engine and newgame.

A changed client against a host with StrictOrders, with the golden games `ai_all` (year 50) and `trait_it` (year 25). Refused with a warning and without effect: merging fleets far apart, a list with a fleet that does not exist, moving ships to a far fleet, a merge task at a far fleet, taking cargo from a far planet, landing on a far enemy planet, 40 armor on a Scout, a jump from a stargate where the fleet is not, detonating without Space Demolition, a ship too heavy for the dock.

Two gaps were followed and are no defects:

- `checkFirstWaypoint` lets the first waypoint keep its target, even a fleet that has left. With such a state planted in the host file a merge over 400 light years works. Orders alone did not lead there in two tries over two years (at a planet and in deep space): `updateOrders` aims every first waypoint that names a fleet at the place itself at the end of each year.
- A light design can be put into production and then be changed to one that is too heavy for the dock (246 at a dock of 200 was built). The normal client allows the same as long as no work has begun (`Client.CanEditDesign`), so a changed client gains nothing.

## Android

Read in full: `netplay/pear_worklet.go` (the former `pear_android.go`), `netplay/pear.go`, `netplay/worklet/index.js`, `mobile/*.go`, the three Kotlin files and the manifest; from `ui` the draft, the import of files and the keys from the activity. The licence texts, the Makefile and the Gradle files were left out. No emulator and no device was used for this review, so what is said about the Kotlin code is from reading only; there are no tests for it.

| question | result |
|---|---|
| an old session disturbs a new one (stars-recomp-go-kkk.51) | Fixed. Every start has a number, and news and writes with an old number are dropped. In Kotlin all work on the worklet is on one thread, and late answers are compared with the present connection. |
| lost orders (stars-recomp-go-kkk.61) | No defect found. `onPause` writes the orders to a draft beside the turn, in one step and under the lock of the game loop; the submitted orders are not touched. A draft of another year is refused. |
| damaged imports (stars-recomp-go-kkk.84) | Fixed. The bytes are copied before Kotlin gets them back. |
| pause, resume, rotation | No defect found by reading. The worklet sleeps after 5 seconds in the background and is woken at the return; a rotation does not make a new activity. |
| a file that the app may not read | Fixed (stars-recomp-go-kkk.90). On the phone emulator the app ended before; now it says that the file cannot be read, and an order that was not saved is still there. |

`go test -race` passes for mobile and netplay, and for the tests of ui about drafts, imports, the activity and its keys. The test of the worklet passes. Six changes, one at a time, are all caught: the number of the session, the order of closing and stopping, both copies of imported bytes, the draft only for changed games, and the lock of the draft.

Limits seen: `onPause` waits for the game loop, and the next year of a local game is made in that loop. On a slow device with a large game, leaving the app at that moment could make the system report that it does not answer. This was not measured.

## Issues filed

| id | priority | title | state |
|---|---|---|---|
| stars-recomp-go-kkk.47 | 1 | Host file keeps the designs of a player who is out of the game; the original drops them | closed |
| stars-recomp-go-kkk.48 | 1 | Network games: a changed client can move ships and cargo across the map and build impossible designs | closed |
| stars-recomp-go-kkk.52 | 2 | Deliberate mistakes in the rules, computer players and network code are noticed by no test | closed |
| stars-recomp-go-kkk.49 | 3 | Computer players of kinds 4 and 5: the rules for unset variables do not hold in longer games | closed |
| stars-recomp-go-kkk.50 | 3 | Network play: the message about another protocol version never appears when the host sees it first | closed |
| stars-recomp-go-kkk.51 | 3 | Android internet play: the end of an old worklet can end the next session | closed |
| stars-recomp-go-kkk.90 | 2 | Android: the app crashes when it is given a file that it may not read | closed |

## Verdict

**Ready for the release of the desktop programs and the Android app.** stars-recomp-go-kkk.47 and stars-recomp-go-kkk.48, which blocked the release in the first round, and stars-recomp-go-kkk.90 are fixed, and no defect is open from this review. The Android app has not been seen on a real device. What no evidence reaches is listed under "Not proven".
