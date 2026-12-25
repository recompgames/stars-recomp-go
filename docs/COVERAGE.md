# Test coverage

`make cover` runs all tests, with the golden games and with the packages counted across test programs, and then `tools/coverage`. That prints every
block of statements that no test ran and fails when one lies in a function that is not in the list below. It needs `STARS_DECOMP` and `STARS_EXE`.

A block goes into the list only when no test can reach it: it needs a window or a device, belongs to another system, or handles a state that
cannot come about. A test that only runs code and checks nothing is no reason to take a line out.

| Package | Statements run |
|--|--:|
| engine | 100 % |
| files | 100 % |
| ai | 100 % |
| host | 100 % |
| internal/vectors | 100 % |
| turn | 99.98 % (1 of 5135 not run) |
| client | 99.98 % (1 of 4437) |
| newgame | 99.9 % (1 of 932) |
| gamedata | 99.8 % (1 of 405) |
| netplay | 99.3 % (5 of 693) |
| cmd/starshost | 98.2 % (2 of 113) |
| tools/coverage | 99.2 % (1 of 120) |
| tools/icon | 94.0 % (3 of 50) |
| tools | 88.6 % (9 of 79) |
| ui, ui/widget, ui/font, mobile, cmd/stars | not finished: their blocks are not in the list yet, so make cover fails on them |

## Functions with blocks that no test runs

| Function | Why |
|--|--|
| `client.Client.SplitAll` | The error of moving one ship into a fleet that was made for it a line before cannot happen |
| `gamedata.values` | Reading numbers of fixed size out of a slice of their size cannot fail |
| `newgame.Create` | The error that no home worlds were found: 1000 rounds of wider limits always find them |
| `turn.flyTo` | The step that is rounded onto the target. `object_step_toward` of the original has the branch, but at least one light year is left then, and rounding moves by half a one at most |
| `netplay.DeriveKeys` | The key derivation of the standard library fails only in its FIPS mode |
| `netplay.PearDir` | The system does not know which program runs |
| `netplay.launchBare` | The name of the program on Windows, and pipes that cannot be made because the process has no file handles left |
| `cmd/starshost.main` | Only starts `program.run`, which the tests call |
| `tools.main` | Only reads the command line and calls `fetch` |
| `tools.thisHost` | The names of Windows and of Intel processors, run only there |
| `tools/coverage.main` | Only calls `run` |
| `tools/icon.main` | Only calls `run` |
