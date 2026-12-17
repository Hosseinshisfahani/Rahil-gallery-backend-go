package repository

import "time"

// jalaliDay is the zero-based day of the Solar Hijri year. Months
// before Esfand have fixed lengths, so it matches month/day across years.
// Esfand 30 only matches in leap years. The inputs are civil dates.
func jalaliDay(d time.Time) int {
	y, m, day := d.Date()
	if y < 1800 || y > 2200 {
		return -1
	}
	date := time.Date(y, m, day, 0, 0, 0, 0, time.UTC)
	start := nowruz(y)
	if date.Before(start) {
		start = nowruz(y - 1)
	}
	return int(date.Sub(start) / (24 * time.Hour))
}

// Borkowski's break-year calculation of Nowruz for the supported range.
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
