package models

type Category struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	Slug      string `json:"slug"`
	Type      string `json:"type"`      // "food" or "meal"
	SourceURL string `json:"source_url"`
}

type Product struct {
	ID         int        `json:"id"`
	CategoryID int        `json:"category_id"`
	Name       string     `json:"name"`
	Calories   float64    `json:"calories"`
	Proteins   float64    `json:"proteins"`
	Fats       float64    `json:"fats"`
	Carbs      float64    `json:"carbs"`
	Fiber      float64    `json:"fiber"`
	Water      float64    `json:"water"`
	SourceURL  string     `json:"source_url"`
	Nutrients  []Nutrient `json:"nutrients"`
}

type Nutrient struct {
	ID               int     `json:"id"`
	ProductID        int     `json:"product_id"`
	NutrientName     string  `json:"nutrient_name"`
	NutrientGroup    string  `json:"nutrient_group"` // vitamin, mineral, amino_acid, fatty_acid, carb_profile, sterol
	Amount           float64 `json:"amount"`
	Unit             string  `json:"unit"`
	DailyNormPercent float64 `json:"daily_norm_percent"`
}
