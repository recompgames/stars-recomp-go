package turn

import (
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
)

func TestForecast(t *testing.T) {
	y := smallYear(3)
	race, p := &y.Players[0], &y.Planets[0]
	race.Attrs[engine.RaceAttrMineCost] = 5
	p.SurfaceCargo[engine.CargoColonists] = 1000
	p.Installations2 |= engine.PlanetLeftoverResearchOnly
	each := y.PlanetResources(p, 0) // a year, of 5 for each mine
	mines := uint16(each) / 5
	if mines == 0 || mines > 300 {
		t.Fatalf("%d mines a year", mines)
	}
	p.Queue = []engine.ProdItem{
		engine.PackProdItem(engine.ProdMine, mines*2, engine.ProdClassPlanet),
		engine.PackProdItem(engine.ProdMine, 1, engine.ProdClassPlanet),
	}
	before := *p
	if first, last := Forecast(y.Game, p, 0); first != 1 || last < 2 {
		t.Errorf("two years of mines: from year %d to %d", first, last)
	}
	if first, _ := Forecast(y.Game, p, 1); first < 2 {
		t.Errorf("the entry behind them is done in year %d", first)
	}
	if p.Mines() != before.Mines() || p.SurfaceCargo != before.SurfaceCargo || p.Queue[0] != before.Queue[0] {
		t.Error("the forecast changed the planet")
	}
	p.SurfaceCargo[engine.CargoColonists] = 1 // one resource a year, and a unit of alchemy costs 100
	p.Queue = []engine.ProdItem{engine.PackProdItem(engine.ProdAlchemy, 5, engine.ProdClassPlanet)}
	if first, last := Forecast(y.Game, p, 0); first != ForecastNever || last != ForecastNever {
		t.Errorf("too dear: %d, %d, want never", first, last)
	}
	p.Queue = []engine.ProdItem{engine.PackProdItem(engine.ProdAutoAlchemy, 1, engine.ProdClassPlanet), p.Queue[0]}
	if first, last := Forecast(y.Game, p, 0); first != -1 || last != -1 {
		t.Errorf("automatic alchemy in front: %d, %d, want -1, -1", first, last)
	}
	if first, _ := Forecast(y.Game, p, 1); first != ForecastNever {
		t.Errorf("behind automatic alchemy: %d", first)
	}
}
