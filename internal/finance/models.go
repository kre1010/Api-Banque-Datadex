package finance

type Transaction struct {
	ID       string
	Name     string
	Category string
	Status   string
	Amount   float64
	Date     string
}

type Filters struct {
	Query       string  
	Category    string  
	Status      string  
	MinAmount   float64 
	Page        int     
	PageSize    int     
}

type PageResult struct {
	Items       []Transaction
	TotalItems  int
	TotalPages  int
	CurrentPage int
	PageSize    int
	Categories  []string
}