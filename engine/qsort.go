package engine

// Qsort is the qsort of the original's compiler. It divides around the first entry and is not stable, so the order
// of equal entries depends on its way of dividing; a list that is sorted already stays as it is.
func Qsort[T any](list []T, compare func(a, b *T) int) {
	for n := 1; n < len(list); n++ {
		if compare(&list[n], &list[n-1]) < 0 {
			qsortPart(list, compare)
			return
		}
	}
}

func qsortPart[T any](p []T, compare func(a, b *T) int) {
	if len(p) < 2 {
		return
	}
	last := len(p) - 1
	up, down, lowerEnd, upperStart := 0, len(p), 0, last
	for {
		for up++; up != last; up++ {
			order := compare(&p[up], &p[0])
			if order > 0 {
				break
			}
			if order < 0 {
				lowerEnd = up
			}
		}
		for down--; ; down-- {
			order := compare(&p[0], &p[down])
			if order > 0 || order == 0 && down == 0 {
				break
			}
			if order < 0 {
				upperStart = down
			}
		}
		if down <= up {
			break
		}
		p[up], p[down] = p[down], p[up]
		upperStart, lowerEnd = down, up
	}
	p[0], p[down] = p[down], p[0]
	qsortPart(p[:lowerEnd+1], compare)
	qsortPart(p[upperStart:], compare)
}
