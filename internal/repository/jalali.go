package repository

import "time"

// jalaliDay returns a zero-based ordinal. The months before Esfand
// have fixed lengths, so this also compares month/day across leap years.
// Esfand 30 matches only in leap years. Use civil dates, never UTC instants.
func jalaliDay(d time.Time) int {
	y, m, day := d.Date()
	date := time.Date(y, m, day, 0, 0, 0, 0, time.UTC)
	if y < 1800 || y > 2200 {
		return -1
	}
	start := nowruz(y)
	if date.Before(start) {
		start = nowruz(y - 1)
	}
	return int(date.Sub(start) / (24 * time.Hour))
}

// Borkowski break years through 1635 SH, covering the range above.
func nowruz(year int) time.Time {
	jy := year - 621
	leaps, previous := -14, -61
	for _, next := range [...]int{9, 38, 199, 426, 686, 756, 818, 1111, 1181, 1210, 1635} {
		span := next - previous
		if jy < next {
			n := jy - previous
			leaps += n/33*8 + (n%33+3)/4
			if span%33 == 4 && span-n == 4 {
				leaps++
			}
			break
		}
		leaps += span/33*8 + span%33/4
		previous = next
	}
	gregorian := year/4 - (year/100+1)*3/4 - 150
	return time.Date(year, time.March, 20+leaps-gregorian, 0, 0, 0, 0, time.UTC)
}
