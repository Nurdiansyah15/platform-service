package dto

// JWKSResponse adalah JSON Web Key Set (RFC 7517). Dikirim apa adanya, tanpa
// envelope respond, karena dibaca langsung oleh library JWT di sisi solution.
type JWKSResponse struct {
	Keys []JWK `json:"keys"`
}

type JWK struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	Use string `json:"use"`
	Alg string `json:"alg"`
	N   string `json:"n"`
	E   string `json:"e"`
}

// OpenIDConfiguration — metadata issuer (OpenID Connect Discovery / RFC 8414), tanpa envelope.
// token_endpoint hanya melayani client_credentials; kode SSO ditukar di token_exchange_endpoint.
type OpenIDConfiguration struct {
	Issuer                            string   `json:"issuer"`
	JWKSURI                           string   `json:"jwks_uri"`
	AuthorizationEndpoint             string   `json:"authorization_endpoint"`
	TokenEndpoint                     string   `json:"token_endpoint"`
	TokenExchangeEndpoint             string   `json:"token_exchange_endpoint"`
	RefreshEndpoint                   string   `json:"refresh_endpoint"`
	IntrospectionEndpoint             string   `json:"introspection_endpoint"`
	ResponseTypesSupported            []string `json:"response_types_supported"`
	GrantTypesSupported               []string `json:"grant_types_supported"`
	SubjectTypesSupported             []string `json:"subject_types_supported"`
	IDTokenSigningAlgValuesSupported  []string `json:"id_token_signing_alg_values_supported"`
	TokenEndpointAuthMethodsSupported []string `json:"token_endpoint_auth_methods_supported"`
	CodeChallengeMethodsSupported     []string `json:"code_challenge_methods_supported"`
	ClaimsSupported                   []string `json:"claims_supported"`
}
