package entity

// RoleHolder — user pemegang suatu role di satu company.
type RoleHolder struct {
	CompanyID string
	UserID    string
}

// SolutionGrant — satu grant beserta solution pemiliknya.
type SolutionGrant struct {
	SolutionID string
	Grant      Grant
}

// UserGrant — satu grant beserta pemegangnya.
type UserGrant struct {
	UserID   string
	UserName string
	Grant    Grant
}
