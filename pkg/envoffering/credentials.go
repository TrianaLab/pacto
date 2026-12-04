package envoffering

import "slices"

// Federation is how a ProviderConfig holds its credentials: federated
// (an identity the cloud trusts, no key at rest), static (a key in a
// Secret) or unknown, which never counts as federated.
type Federation string

// The federation values.
const (
	Federated         Federation = "federated"
	Static            Federation = "static"
	FederationUnknown Federation = "unknown"
)

// staticSource is the credential source of a key held in a Secret.
const staticSource = "Secret"

// federatedSources are the spec.credentials.source values providers use
// for an identity the cloud trusts.
// ponytail: a provider with a new federated source name reads unknown until
// a row is added here.
var federatedSources = []string{
	"InjectedIdentity", "IRSA", "WebIdentity", "PodIdentity", "Upbound", "OIDCTokenFile",
	"ImpersonateServiceAccount", "UserAssignedManagedIdentity", "SystemAssignedManagedIdentity",
}

// FederationOf is the federation of a ProviderConfig whose
// spec.credentials.source is source; an empty or unlisted source is unknown.
func FederationOf(source string) Federation {
	switch {
	case source == staticSource:
		return Static
	case slices.Contains(federatedSources, source):
		return Federated
	}
	return FederationUnknown
}

// MaxProviderConfigs bounds the ProviderConfig rows one installation
// advertises.
const MaxProviderConfigs = 100

// ProviderConfigRow is one ProviderConfig an installation read: its kind,
// name, credential source and federation, and whether the installation
// lets it use static keys (platform.environments.allowStaticCredentials). It
// carries no credential.
type ProviderConfigRow struct {
	APIVersion    string     `json:"apiVersion"`
	Kind          string     `json:"kind"`
	Name          string     `json:"name"`
	Source        string     `json:"source,omitempty"`
	Federation    Federation `json:"federation"`
	StaticAllowed bool       `json:"staticAllowed,omitempty"`
}

// KindOf is the "<apiVersion>/<kind>" an installation lists read kinds by.
func KindOf(apiVersion, kind string) string { return apiVersion + "/" + kind }
