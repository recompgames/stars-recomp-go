# Golden games

Games that the original program made and played by itself, saved year by year with the state of its random generator. The turn (`turn`), the
computer players (`ai`) and the creation of a game (`newgame`) are compared with them. The files are made by the original, so they stay in the
decomp (`$STARS_DECOMP/tests/golden/`, not in git there) and are never copied into this repository.

## How to make them

In the decomp, with the original program in its place:

```
make golden-games                                                             # all games, about two minutes
make build/tests/tests_scenarios_test_golden_games                            # the program that does it
build/tests/tests_scenarios_test_golden_games crowded                         # one game
build/tests/tests_scenarios_test_golden_games --replay crowded                # make each turn again with the C and compare
```

The orders of the game `people` are written by this repository, so it takes three steps (the first is part of `make golden-games`):

```
build/tests/tests_scenarios_test_golden_games people                          # in the decomp: only year_0, there are no orders yet
STARS_WRITE_PEOPLE=1 go test ./turn -run TestWritePeopleGame                  # here: writes tests/golden/people/orders/ in the decomp
build/tests/tests_scenarios_test_golden_games people                          # in the decomp: the original makes the 20 turns
```

`turn/people_test.go` gives all players technology, planets, starbases and fleets, writes that as the host file to start from, and then draws the
orders of 20 years at random, always the same ones. Run the three steps again after a change of that test or of `people.def`.

`tests/scenarios/test_golden_games.c` is the program; `tests/golden_defs/` has the games: `games.txt` (name, years, who gives the orders),
a definition file (`.def`) for each game, and `.players` with what a definition file cannot say. A definition file cannot make the first player a
computer player nor choose the kinds 4 and 5, so the program changes those players at the start of `create_game`, before anything has been made:
kind and level in the status flags, and for `table` also the race (from the environment to the traits) that the program has for that kind and
level. A port that repeats the creation has to do the same.

The race files `T0.R1` to `T9.R1` are the first standard race with primary trait 0 to 9. The growth is lower where the race would have negative
points. The clock stands at 15 June 1995, 12:00. The key check is out of play: the scenario stops if it touches a player, and it never does.

## What is in a folder

| File | Content |
|---|---|
| `year_N/` | All files after N turns (`GOLD.XY`, `.HST`, `.M1`, `.H1` ...) and the orders files `.X1` ... that the computer players then made in year N. `year_0` is the new game and also has the race files. |
| `state.tsv` | `year draws a b draws_before_ai a_before_ai b_before_ai`: the generator before the turn from year N to N + 1, that is after the computer players, and before the computer players. Draws count from the seed. The last year has no orders and no turn; its state is the one after the last turn. |
| `stages.tsv` | `year phase stage draws a b` (no header): the state after each stage that drew numbers. Phase `create`: the stage is the function that drew. Phase `ai`: the player, from 0. Phase `turn`: the function that `generate_turn` calls, in order; `random_below` is the tag of the turn, drawn by `generate_turn` itself. `move_map_objects` and `run_fleet_order_phases` run twice. A stage that is not listed drew nothing. |
| `draws.tsv` | `year phase draw limit result stage caller` (no header): the single draws, with the function that asked. Of a run with the same limit and caller only the first 40 are listed; the number of the next draw shows how long the run was. |

To find a mistake in a turn: compare the state after each stage with `stages.tsv`; in the first stage that differs compare limit, result and
caller of each draw with `draws.tsv`.

## The games

Only `empty` and the fourth player of `people` are people; they give no orders. `own` = the race of the race file, `table` = the race of the program for that kind and level.

| Game | Universe | Players | Years | Draws |
|---|---|---|---:|---:|
| `empty` | tiny, no random events, public scores | two people without orders, traits 9 and 6 | 60 | 1,123 |
| `trait_he` | small, close | two computer players of kind 0, expert, own race with trait 0 | 40 | 9,775 |
| `trait_ss` | the same | trait 1 | 40 | 6,890 |
| `trait_wm` | the same | trait 2 | 40 | 5,783 |
| `trait_ca` | the same | trait 3 | 40 | 7,624 |
| `trait_is` | the same | trait 4 | 40 | 7,457 |
| `trait_sd` | the same | trait 5 | 40 | 5,815 |
| `trait_pp` | the same | trait 6 | 40 | 7,621 |
| `trait_it` | the same | trait 7 | 40 | 6,701 |
| `trait_ar` | the same | trait 8 | 40 | 7,929 |
| `trait_jt` | the same | trait 9 | 40 | 14,820 |
| `ai_all` | medium | six computer players, kinds 0 to 5, expert, table | 80 | 14,984,430 |
| `ar` | tiny, dense, accelerated start, public scores | alternate reality (kind 0) against trait 9 (kind 1), level 2, own | 60 | 241,879 |
| `crowded` | tiny, packed, close, maximum minerals, accelerated start | 16 computer players, kinds 0 to 5 in turn, levels 3 to 1, table | 60 | 20,237,565 |
| `away` | small | three of kind 7 (a person who is away), traits 9, 7 and 8, own, against kind 0, level 2 | 60 | 190,215 |
| `people` | tiny | three of kind 7, traits 5, 7 and 6, own, who play from the orders files of `turn/people_test.go`, and a person with trait 9 | 20 | 3,836 |
| `tiny45` | tiny, packed, maximum minerals, accelerated start | two computer players, kinds 4 and 5, level 3, table | 200 | 23,382,178 |

In `people` the players who give orders are of kind 7, not people: the original checks the key of a person who hands in orders, that check is not part of
this project, and it does not concern computer players. The original refuses gifts to computer players, so the fourth player is a person without orders.

Random events are on except in `empty`. The seeds are the fourth number of line 2 of the definition files.

## What they reach

Messages of each kind that the turns of a game sent, counted by `--replay`. The turn files hold no messages of battles and most other events for
computer players, so counting in the files gives far less.

| Game | battles | wreckage | bombs | landings | mines hit | mines swept | packets flung | packets arrived | trader | comets |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| `empty` | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| `trait_he` | 12 | 6 | 0 | 304 | 0 | 0 | 0 | 0 | 0 | 2 |
| `trait_ss` | 10 | 7 | 0 | 155 | 0 | 0 | 0 | 0 | 0 | 0 |
| `trait_wm` | 0 | 5 | 0 | 172 | 0 | 0 | 0 | 0 | 0 | 0 |
| `trait_ca` | 0 | 3 | 0 | 126 | 0 | 0 | 0 | 0 | 0 | 0 |
| `trait_is` | 4 | 0 | 0 | 130 | 0 | 0 | 0 | 0 | 0 | 6 |
| `trait_sd` | 0 | 4 | 0 | 120 | 0 | 0 | 0 | 0 | 0 | 4 |
| `trait_pp` | 0 | 8 | 0 | 152 | 0 | 0 | 0 | 0 | 0 | 4 |
| `trait_it` | 6 | 5 | 0 | 126 | 0 | 0 | 0 | 0 | 0 | 2 |
| `trait_ar` | 8 | 0 | 0 | 63 | 0 | 0 | 0 | 0 | 0 | 4 |
| `trait_jt` | 24 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 4 |
| `ai_all` | 642 | 8 | 146 | 383 | 64 | 196 | 186 | 127 | 18 | 42 |
| `ar` | 80 | 1 | 0 | 40 | 0 | 0 | 0 | 0 | 0 | 4 |
| `crowded` | 788 | 11 | 108 | 203 | 62 | 750 | 102 | 174 | 0 | 16 |
| `away` | 50 | 1 | 0 | 104 | 0 | 2 | 0 | 0 | 0 | 0 |
| `people` | 15 | 0 | 0 | 0 | 399 | 230 | 0 | 0 | 0 | 0 |
| `tiny45` | 386 | 1 | 94 | 72 | 50 | 296 | 213 | 195 | 34 | 6 |

Landings include the settling of empty planets. Wormholes send no message; the host files of every game
except `empty` have some.

Only `people` has, counted in the files: 147 orders to jump through a stargate, of which 68 brought the fleet there in that year (65 messages of refusals and
losses), 339 messages of detonated minefields, 71 patrols at work, 13 merge tasks, 10 tasks to give a fleet away (8 fleets went), and in the orders files 18 merges,
70 splits and 52 moves of ships between fleets.

Only in `tiny45` a player goes out, and one year later the host file has lost that player's designs. The final review made it, and three more with the
original that are not kept in the decomp: `kinds12` (170 years), `lonely` and `mixfar` (200 years each). Every year of all four matched.

Not reached by any game: orders files of a real person, and a person's gift to a player who also gives orders.

## What need not be equal

- **What was on the stack.** The original sometimes writes a waypoint without setting all of it. Known in the turn: bit 13 of the flags of a waypoint
  that aims at a planet (`WAYPOINT_KEEPS_PLACE`, which has a meaning only when a fleet is followed). The C of the decomp differs from the original in
  this bit in `trait_ar` (years 7, 8), `trait_pp` (year 7), `ar` (years 6, 34 to 37) and many of `tiny45`. Apart from that each turn of all games gives the same
  `.HST` and `.M` files and the same state in the C (`--replay`).
- **What was in the memory.** The original makes the waypoint of a new fleet without clearing it, so bits 14 and 15 of its flags and the words of the
  orders (which its task does not use) can hold anything. It happens in `ai_all` and `crowded`. `TestGoldenGames` leaves these and bit 13 out of the
  comparison: its column "matched" counts the years that are equal without them, "exact" those that are equal in everything.
- The orders files of the computer players hold more such remains: the last words of waypoint orders whose task does not use them (so also the length of
  the order, because zeros at the end are cut off), and the high bits of the slot in a design order.
- The C of the computer players is right; where its orders differ from the original's, both read memory that was never set. See the last section.

So compare year by year, each time starting from the saved files. For a turn: the files and state of year N, orders included, against the `.HST` and `.M`
files of year N + 1. For the computer players: the `.HST` and `.M` files of year N, the `.H` files of year N - 1 (they write them) and the state
before them, against the `.X` and `.H` files of year N.

- A jump through a stargate can leave a fleet with -1 ships of a design (`people`, year 5). The file leaves them out, but the number of ships of the design
  counts them, so `CheckInvariants` complains about the original's file too. `TestGoldenGames` wants the same answer for both.
- The salts in the file headers come from the generator and the clock, and the cipher follows from them: compare decrypted records.

## Computer players: where the C differs

Checked for every year of `crowded` and `ai_all` (kinds 0 to 5), the ten `trait_` games (kind 0) and `ar` (kinds 0 and 1). Each year was played from its saved
files, by the original and by the C. No mistake was found in the C. The files and the generator's state are enough to repeat a year: the original
itself, started again for each year, makes the same `.X` and `.H` files (but for a few bits of the noise below). Kind 7 (`away`) was checked in the same way: no difference in 60 years.

Two variables are read before they are set. They change what a player does, so a port has to choose their value:

1. **`ai5_order_fleet`, 20:0x2998 (kind 5): the strength of a fleet that is too weak.** `ai5_fleet_strong_enough` (20:0x2cbc) answers 0 without storing a
   strength, and the caller goes on with what its local at bp - 10 held. This is the difference in `ai_all` from year 49 and in `crowded` from year 45.
   What the original had there, in 89 cases of the two games: negative (-23392, a saved frame pointer) or large (75 and more). What is left there follows this rule:
   - large, say 1000, at the start of `ai5_turn`: so a weak fleet counts as very strong;
   - negative, say -1, after each call of `order_attack` (18:0x1434) in the last loop over the fleets (raiders): from then on a weak fleet is weak;
   - large again after a fleet is scrapped in that loop (`retire_fleet` in the C).

   With this rule the C makes the same orders as the original in every year of both games, but not in all games: see below. A strength that was stored for an earlier fleet did not matter
   in any of them.
2. **`ai4_throw_packets`, 21:0x123e (kind 4): the planet to explore.** A planet with `MARK_AIMED` does not look for a planet but uses the local at
   bp - 314. If an earlier planet looked for one in the same call, that is its result (also "none", 0xffff): keep the variable outside the loop. Else it is
   what the stack held: 280 in 138 of 200 calls, 4 in the others. This is the difference in the notes (`.H5`, `.H11`), from year 2 of `crowded` on. The C held
   0 there and so marked planet 0. Start the variable with 280 in every call. Then the C makes the same `.X` and `.H` files as the original, but for one mark
   in `.H5` of `ai_all`, year 48, where the original had 4.
   280 can be more than the number of planets: it is an offset into the table of 8192 bytes (marks at 2 + 2 * id, needs behind them), not an error. In
   `crowded` it lands behind everything that is used, outside of what is saved; take the mark there as 0.

Both rules were made from `ai_all` and `crowded` and hold there. They do not hold in general. In three longer games that the original made for the final
review, with one `ai.Session` for the whole game, so many years have equal orders:

| Game | kind | years | orders equal | first difference in year |
|---|---:|---:|---:|---:|
| `tiny45` | 5 | 200 | 140 | 71 |
| `mixfar` | 5 | 200 | 116 | 94 |
| `lonely` | 5 | 200 | 93 | 46 |
| `tiny45` | 4 | 200 | 198 | 75 |
| `mixfar` | 4 | 200 | 177 | 35 |
| `lonely` | 4 | 200 | 188 | 46 |

Kinds 0 to 3 were equal in every year of these games. For kind 4 another start value than 280 (0, 1, 2 or 4) makes the years equal, but for eight in which
only the noise behind a lay-mines task differs. For kind 5 most of the first years that differ (12 of 14 in `tiny45`, 8 of 14 in `mixfar`, 4 of 14 in
`lonely`) become equal when one weak fleet gets the other of the two strengths; the rest was not explained one by one. So a computer player of these kinds plays
by the rules of the original, but whether a weak fleet attacks, or which planet is explored, can differ from what the original's stack made of it.

With both variables pinned to the same value in the original and in the C, all orders and notes and the generator's state were the same in every year. Only this
noise in the order records (types 4 and 5: a waypoint, flags in bytes 10 and 11; type 27: a design) was left. Leave it out of a comparison:

- Bits 13 to 15 of the flags of a waypoint. With a fleet as the target bit 13 has a meaning (`WAYPOINT_KEEPS_PLACE`): `follow_nearest_fleet` (18:0x5e82) does not
  clear it. The original had it set in two orders of `crowded` (`.X11`). Clear the bits in a port.
- The words behind the flags when the task does not use them.
- `ai5_turn`, mine layers sent to another planet: the words behind a lay-mines task are not set. The original always has 0, 0, 0, 0x10, 0x4dbe there (7 orders); the first
  is the number of years, so it must be 0 and not the 5 of a fleet that lays mines where it is.
- The high bits of the slot (second byte) in a design order, and the length in the first two bytes of the first record (type 9), which follows from the rest.

## What the port reaches

With `STARS_GOLDEN_GAMES=1`:

- `TestGoldenGames` (package turn): every turn from the saved files and orders of its year. Every year of every game matches.
- `TestGoldenOrders` (package ai): every turn of every computer player from the saved files of its year. Orders, notes and generator match for all years
  of the games but `tiny45`: there the orders of kind 4 differ in 2 years and those of kind 5 in 60, as told in the section before. The test lists these
  years (`stackYears`) and fails when another one differs, or when one of them does not.
- `TestGoldenGamesOwnOrders` (package turn): the whole games from the files of year 0 on, with the orders of package ai and each year made from the one
  before. All host and turn files match to the last year. `people` is left out: its orders do not come from package ai. `tiny45` is played up to year 71, the
  first one in which the orders differ.

One place of the second kind above cannot follow from the files: the mark of `ai_all`, year 48, player 5, where the original's stack held 4 and not 280.
It stays, because nobody counts down the mark of a planet that is not known, and changes a mineral packet in year 62. `TestGoldenOrders` leaves the mark out,
and `TestGoldenGamesOwnOrders` goes on with the original's `.H5` of that year.

A computer player also depends on the one before it in the same run of the program: the original reads the ship designs of each player into the same table and
only marks the slots as free, and the kinds look at the age, hull and parts of free designs. `ai.Session` keeps that table and the limits for attacks.
