package files

import ("testing";"os";"fmt";"path/filepath";"bytes")

func TestZZ(t *testing.T) {
	tables := gameTables(t); root := goldenRoot(t); shown := 0; ok := 0
	kinds := map[string]int{}
	for _, game := range []string{"ai_all","crowded","trait_he"} {
		for y := 1; y < 80; y++ { for p := 1; p <= 16; p++ {
			rd := func(y int, ext string) []byte { b, _ := os.ReadFile(filepath.Join(root, game, fmt.Sprintf("year_%d", y), "GOLD."+ext)); return b }
			prev, now, m := rd(y-1, fmt.Sprintf("H%d", p)), rd(y, fmt.Sprintf("H%d", p)), rd(y, fmt.Sprintf("M%d", p))
			if m == nil || now == nil || prev == nil { continue }
			u, _, err := ReadUniverse(rd(0, "XY"), tables)
			if err != nil { u, _, err = ReadUniverse(rd(1, "XY"), tables) }
			if err != nil { t.Fatal(err) }
			g, x, err := ReadTurn(m, u, prev, tables)
			if err != nil { t.Error(err); continue }
			want, h, _ := ReadAll(now, tables.Seeds)
			_, hx, err := ReadHistory(now, u, p-1, tables)
			if err != nil { t.Error(err); continue }
			x.Header, x.Notes, x.Filter = h, hx.Notes, hx.Filter
			got, _, _ := ReadAll(WriteHistory(g, x, tables), tables.Seeds)
			bad := false; got[0] = want[0]; if len(got) != len(want) { ca,cb := map[uint8]int{},map[uint8]int{}; for _,b := range got {ca[b.Type]++}; for _,b := range want {cb[b.Type]++}; t.Log(game,y,p,"got",ca,"want",cb) }
			if len(got) != len(want) { bad = true; kinds["len"]++ }
			for n := range want {
				if bad { break }
				a, b := want[n], got[n]
				if a.Type == blkDesign && len(a.Data) > 6 && a.Data[0] != 7 { a.Data[4], a.Data[5], b.Data[4], b.Data[5] = 0,0,0,0 }
				if a.Type != b.Type || !bytes.Equal(a.Data, b.Data) { bad = true; kinds[fmt.Sprint(a.Type)]++
					if shown < 14 { shown++; t.Logf("%s y%d p%d block %d type %d\n % x\n % x", game, y, p, n, a.Type, a.Data, b.Data) } }
			}
			if !bad { ok++ }
		}}
	}
	t.Log(ok, kinds)
}
