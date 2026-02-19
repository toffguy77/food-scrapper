package models

type Category struct {
	ID        int
	Name      string
	Slug      string
	Type      string // "food" or "meal"
	SourceURL string
}

type Product struct {
	ID         int
	CategoryID int
	Name       string
	Calories   float64
	Proteins   float64
	Fats       float64
	Carbs      float64
	Fiber      float64
	Water      float64
	SourceURL  string
	Nutrients  []Nutrient
}

type Nutrient struct {
	ID               int
	ProductID        int
	NutrientName     string
	NutrientGroup    string // vitamin, mineral, amino_acid, fatty_acid, carb_profile, sterol
	Amount           float64
	Unit             string
	DailyNormPercent float64
}
