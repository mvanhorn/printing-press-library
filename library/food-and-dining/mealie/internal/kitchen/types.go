package kitchen

type Alias struct {
	Name string `json:"name"`
}

type Food struct {
	ID          string  `json:"id,omitempty"`
	Name        string  `json:"name"`
	PluralName  string  `json:"pluralName,omitempty"`
	Aliases     []Alias `json:"aliases,omitempty"`
	RecipeCount int     `json:"recipeCount,omitempty"`
}

type Unit struct {
	ID                 string  `json:"id,omitempty"`
	Name               string  `json:"name"`
	PluralName         string  `json:"pluralName,omitempty"`
	Abbreviation       string  `json:"abbreviation,omitempty"`
	PluralAbbreviation string  `json:"pluralAbbreviation,omitempty"`
	UseAbbreviation    bool    `json:"useAbbreviation,omitempty"`
	Aliases            []Alias `json:"aliases,omitempty"`
}

type Organizer struct {
	ID          string `json:"id,omitempty"`
	GroupID     string `json:"groupId,omitempty"`
	Name        string `json:"name"`
	Slug        string `json:"slug,omitempty"`
	RecipeCount int    `json:"recipeCount,omitempty"`
}

type RecipeRef struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
}

type Ingredient struct {
	Quantity         float64    `json:"quantity"`
	Unit             *Unit      `json:"unit"`
	Food             *Food      `json:"food"`
	Note             string     `json:"note"`
	Display          string     `json:"display"`
	Title            string     `json:"title"`
	OriginalText     string     `json:"originalText"`
	ReferenceID      string     `json:"referenceId"`
	ReferencedRecipe *RecipeRef `json:"referencedRecipe"`
}

type Step struct {
	Title   string `json:"title"`
	Summary string `json:"summary"`
	Text    string `json:"text"`
}

type Note struct {
	Title       string `json:"title"`
	Text        string `json:"text"`
	ReferenceID string `json:"referenceId,omitempty"`
}

type RecipeSummary struct {
	ID                  string      `json:"id"`
	Name                string      `json:"name"`
	Slug                string      `json:"slug"`
	Image               string      `json:"image"`
	RecipeServings      float64     `json:"recipeServings"`
	RecipeYieldQuantity float64     `json:"recipeYieldQuantity"`
	RecipeYield         string      `json:"recipeYield"`
	TotalTime           string      `json:"totalTime"`
	Rating              float64     `json:"rating"`
	OrgURL              string      `json:"orgURL"`
	DateAdded           string      `json:"dateAdded"`
	Tags                []Organizer `json:"tags"`
	Categories          []Organizer `json:"recipeCategory"`
	Tools               []Organizer `json:"tools"`
}

type Recipe struct {
	RecipeSummary
	Ingredients []Ingredient `json:"recipeIngredient"`
	Steps       []Step       `json:"recipeInstructions"`
	Notes       []Note       `json:"notes"`
}

type PlanEntry struct {
	ID          int            `json:"id"`
	Date        string         `json:"date"`
	EndDate     string         `json:"endDate,omitempty"`
	EntryType   string         `json:"entryType"`
	Title       string         `json:"title"`
	Text        string         `json:"text"`
	RecipeID    string         `json:"recipeId"`
	RecipeScale float64        `json:"recipeScale"`
	Recipe      *RecipeSummary `json:"recipe"`
}

type ShoppingList struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type ShoppingItem struct {
	ID             string  `json:"id"`
	ShoppingListID string  `json:"shoppingListId"`
	Note           string  `json:"note"`
	Display        string  `json:"display"`
	Quantity       float64 `json:"quantity"`
	Checked        bool    `json:"checked"`
	Food           *Food   `json:"food"`
	Unit           *Unit   `json:"unit"`
}
