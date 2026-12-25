package turn
import ("testing";"fmt";"bytes";"path/filepath";"github.com/recompgames/stars-recomp-go/files")
func TestZZ(t *testing.T){
 folders,tables:=goldenGames(t); dir:=""; for _,f:=range folders{if filepath.Base(f)=="people"{dir=f}}
 now,err:=readYear(yearFolder(dir,6),tables); if err!=nil{t.Fatal(err)}
 next,_:=readYear(yearFolder(dir,7),tables)
 g,x,_:=files.ReadHost(now.host,now.universe,tables)
 o,_:=now.readOrders(g,tables)
 states,_:=readStates(dir)
 g.Random=states[6].random
 r,err:=Generate(g,tables,o,Options{OldTurns:now.turns,HostPassword:x.Password,Marks:x.Header.Flags&(files.FlagTurnedIn|files.FlagInUse)}); if err!=nil{t.Fatal(err)}
 h,_,_:=files.ReadAll(r.Host,tables.Seeds)
 _=h
 a,_,_:=files.ReadAll(next.turns[0],tables.Seeds); b,_,_:=files.ReadAll(r.Turns[0],tables.Seeds)
 fmt.Println(len(a),len(b))
 c,d:=withoutRemains(a),withoutRemains(b)
 for i:=range a { if i<len(b) && (c[i].Type!=d[i].Type || !bytes.Equal(c[i].Data,d[i].Data)) { fmt.Printf("%d want %d %x have %d %x prev %d %x\n",i,a[i].Type,a[i].Data,b[i].Type,b[i].Data,b[i-1].Type,b[i-1].Data) } }
 g2,_,_:=files.ReadHost(now.host,now.universe,tables)
 g3,_,_:=files.ReadHost(next.host,next.universe,tables)
 for _,id:=range []uint16{11,16,550}{ for _,q:=range []interface{}{g2.FleetByID(id),g3.FleetByID(id)}{fmt.Printf("%d %+v\n",id,q)}}
}
