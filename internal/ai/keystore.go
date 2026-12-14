package ai

// CredentialStore securely stores and retrieves the optional AI provider API key
// outside project files and SQLite databases.
type CredentialStore interface {
	GetAPIKey() (string, error)
	SetAPIKey(key string) error
	DeleteAPIKey() error
	BackendName() string
}

const credentialTargetName = "SVGAnimatorStudio:AI:APIKey"
