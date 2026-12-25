package client
import ("testing";"os";"path/filepath";"fmt")
func TestZZ(t *testing.T){
 dirs,_:=filepath.Glob(os.Getenv("STARS_DECOMP")+"/tests/golden/*")
 more,_:=filepath.Glob(os.Getenv("STARS_DECOMP")+"/tests/golden/*/*")
 tables:=gameTables(t)
 for _,d:=range append(dirs,more...) {
  for p:=1;p<=16;p++{
   u,e1:=os.ReadFile(d+"/GOLD.XY"); m,e2:=os.ReadFile(d+fmt.Sprintf("/GOLD.M%d",p)); if e1!=nil||e2!=nil {continue}
   h,_:=os.ReadFile(d+fmt.Sprintf("/GOLD.H%d",p))
   c,_,err:=Open(Files{Universe:u,Turn:m,History:h},tables); if err!=nil {continue}
   if len(c.Extras.Battles)>0 {t.Log(filepath.Base(filepath.Dir(d)),filepath.Base(d),p,len(c.Extras.Battles),c.Game.Header.Flags80, len(c.Messages))}
  }}
}
