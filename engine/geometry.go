package engine

// DistanceSquared is the square of the distance between two places; it wraps in 32 bits.
func DistanceSquared(x1, y1, x2, y2 uint16) int32 {
	dx, dy := int32(int16(x1-x2)), int32(int16(y1-y2))
	return dy*dy + dx*dx
}

// DistanceBetween is the distance between two places, rounded to a double.
func DistanceBetween(x1, y1, x2, y2 uint16) float64 {
	return F80FromInt32(DistanceSquared(x1, y1, x2, y2)).Sqrt().Float64()
}

// RouteInCircle tells which part of the straight route from (x1, y1) to (x2, y2) lies in the circle around
// (xc, yc): from and to are distances from the start, inside says whether there is such a part.
// Start and end must differ; the original stops with a divide error when they do not.
// QUIRK: on a route straight up or down the start counts as the point nearest to the centre.
func RouteInCircle(x1, y1, x2, y2, xc, yc uint16, radiusSquared int32, length int16) (from, to int16, inside bool) {
	const large = 500000
	startX, startY, endX, endY := int32(int16(x1)), int32(int16(y1)), int32(int16(x2)), int32(int16(y2))
	centreX, centreY := int32(int16(xc)), int32(int16(yc))
	dx, dy, toY := int32(int16(x2-x1)), int32(int16(y2-y1)), int32(int16(yc-y1))
	dxdy, dxdx, dydy := dx*dy, dx*dx, dy*dy
	var nearX int32
	nearY := startY
	if dxdy <= large && dxdx <= large && dydy <= large {
		nearX = Idiv32(toY*dxdy+centreX*dxdx+startX*dydy, dxdx+dydy)
	} else {
		product := func(a, b int32) F80 { return F80FromInt32(a).Mul(F80FromInt32(b)) }
		sum := product(toY, dxdy).Add(product(dxdx, centreX)).Add(product(startX, dydy))
		nearX = sum.Div(F80FromInt32(dxdx + dydy)).Ftol()
	}
	alongX := nearX - startX
	if dx != 0 {
		nearY = Idiv32(alongX*dy, dx) + startY
	}
	alongY, offX, offY := nearY-startY, nearX-centreX, nearY-centreY
	off := offY*offY + offX*offX
	rest := radiusSquared - off
	if radiusSquared <= off || rest <= 0 { // the second test only differs when a product wraps
		return 0, 0, false
	}
	nearest := int16(F80FromInt32(alongY*alongY + alongX*alongX).Sqrt().Ftol())
	half := int16(F80FromInt32(rest).Sqrt().Ftol())
	var behind bool
	switch {
	case endX > startX:
		behind = startX > nearX
	case endX < startX:
		behind = startX < nearX
	case endY > startY:
		behind = startY > nearY
	default:
		behind = startY < nearY
	}
	if behind {
		nearest = -nearest
	}
	from, to = max(nearest-half, 0), min(nearest+half, length)
	return from, to, to > 0 && from < length
}
