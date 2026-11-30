package entity

// RoleHolder — user pemegang suatu role di satu company.
type RoleHolder struct {
	CompanyID string
	UserID    string
}

// UserGrant — satu grant beserta pemegangnya.
type UserGrant struct {
	UserID   string
	UserName string
	Grant    Grant
}
