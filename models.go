package address

// Region is a PSGC region. ID is the database key, RegionID is the two-digit code.
type Region struct {
	ID                 int64  `json:"id"`
	Code               string `json:"code"`
	Name               string `json:"name"`
	RegionID           string `json:"region_id"`
	CorrespondenceCode string `json:"correspondence_code"`
}

// Province includes districts, highly urbanized cities and NCR municipalities.
type Province struct {
	ID                 int64  `json:"id"`
	Code               string `json:"code"`
	Name               string `json:"name"`
	RegionID           string `json:"region_id"`
	ProvinceID         string `json:"province_id"`
	CorrespondenceCode string `json:"correspondence_code"`
}

// City represents a city, municipality or submunicipality.
type City struct {
	ID                 int64  `json:"id"`
	Code               string `json:"code"`
	Name               string `json:"name"`
	RegionID           string `json:"region_id"`
	ProvinceID         string `json:"province_id"`
	CityID             string `json:"city_id"`
	CorrespondenceCode string `json:"correspondence_code"`
}

// Barangay uses the full ten-digit Code as the application's barangay_id.
type Barangay City
