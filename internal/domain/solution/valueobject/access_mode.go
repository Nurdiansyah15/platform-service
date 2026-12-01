package valueobject

// AccessMode menentukan apakah company wajib berlangganan untuk memakai solution.
type AccessMode string

const (
	AccessModeOpen         AccessMode = "open"
	AccessModeSubscription AccessMode = "subscription"
)
