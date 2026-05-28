package models

// ProviderInfo describes a configured LLM provider for the UI's provider picker.
type ProviderInfo struct {
	Name    string `json:"name"`
	Model   string `json:"model"`
	Default bool   `json:"default"`
}

type ProvidersResModel struct {
	Providers []ProviderInfo `json:"providers"`
}
