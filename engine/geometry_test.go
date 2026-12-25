package engine

import "testing"

func TestRouteInCircleAcross(t *testing.T) {
	if from, to, inside := RouteInCircle(1000, 1000, 1100, 1000, 1050, 1030, 2500, 100); !inside || from != 10 || to != 90 {
		t.Errorf("%d to %d, %t", from, to, inside)
	}
}

func TestRouteInCircleVerticalQuirk(t *testing.T) {
	if from, to, inside := RouteInCircle(1050, 900, 1050, 1100, 1050, 1030, 2500, 200); inside {
		t.Errorf("%d to %d", from, to)
	}
}

func TestRouteInCircleMore(t *testing.T) {
	for _, c := range []struct {
		name           string
		x1, y1, x2, y2 uint16
		xc, yc         uint16
		radius2        int32
		length         int16
		from, to       int16
		inside         bool
	}{
		{"beyond 500000, in 80 bits", 1000, 1000, 2000, 1000, 1500, 1030, 2500, 1000, 460, 540, true},
		{"the same backwards", 2000, 1000, 1000, 1000, 1500, 1030, 2500, 1000, 460, 540, true},
		{"centre behind the start", 1000, 1000, 1100, 1000, 980, 1000, 900, 100, 0, 10, true},
		{"circle behind the start", 1000, 1000, 1100, 1000, 900, 1000, 900, 100, 0, -70, false},
		{"start in the circle, straight up", 1050, 1000, 1050, 1100, 1050, 1030, 2500, 100, 0, 40, true},
	} {
		if from, to, inside := RouteInCircle(c.x1, c.y1, c.x2, c.y2, c.xc, c.yc, c.radius2, c.length); from != c.from || to != c.to || inside != c.inside {
			t.Errorf("%s: %d to %d, %t", c.name, from, to, inside)
		}
	}
}

func TestDistances(t *testing.T) {
	if got := DistanceSquared(1000, 1004, 1003, 1000); got != 25 {
		t.Errorf("squared distance %d", got)
	}
	if got := DistanceBetween(1000, 1004, 1003, 1000); got != 5 {
		t.Errorf("distance %g", got)
	}
}
