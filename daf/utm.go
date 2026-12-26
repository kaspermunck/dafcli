package daf

import "math"

// utm32ToLonLat converts EPSG:25832 (ETRS89 / UTM zone 32N) to longitude and
// latitude in degrees, using Krüger's series on the GRS80 ellipsoid.
func utm32ToLonLat(easting, northing float64) (lon, lat float64) {
	const (
		a, f          = 6378137.0, 1 / 298.257222101
		k0            = 0.9996
		falseEasting  = 500000.0
		centralMerid  = 9.0
		n             = f / (2 - f)
		n2, n3        = n * n, n * n * n
		meridianScale = a / (1 + n) * (1 + n2/4 + n2*n2/64)
	)
	beta := [3]float64{n/2 - 2*n2/3 + 37*n3/96, n2/48 + n3/15, 17 * n3 / 480}
	delta := [3]float64{2*n - 2*n2/3 - 2*n3, 7*n2/3 - 8*n3/5, 56 * n3 / 15}

	xi := northing / (k0 * meridianScale)
	eta := (easting - falseEasting) / (k0 * meridianScale)
	xi1, eta1 := xi, eta
	for i, b := range beta {
		m := 2 * float64(i+1)
		xi1 -= b * math.Sin(m*xi) * math.Cosh(m*eta)
		eta1 -= b * math.Cos(m*xi) * math.Sinh(m*eta)
	}
	chi := math.Asin(math.Sin(xi1) / math.Cosh(eta1))
	phi := chi
	for i, d := range delta {
		phi += d * math.Sin(2*float64(i+1)*chi)
	}
	lambda := math.Atan2(math.Sinh(eta1), math.Cos(xi1))
	return centralMerid + lambda*180/math.Pi, phi * 180 / math.Pi
}
