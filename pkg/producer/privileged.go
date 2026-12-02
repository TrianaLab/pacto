package producer

// privileged is the fields of the managed and wrapping kinds a producer
// creates that grant access, beyond the shared classes of
// schemax.Privileged: an AWS resource's inline and trust policies and its
// public reach, the ServiceAccount and every RBAC path of a
// provider-kubernetes Object's manifest, and a Helm release's RBAC and
// ServiceAccount values.
var privileged = []string{
	"*.forProvider.policy*", "*.assumeRolePolicy*", "*.publiclyAccessible",
	"*.manifest.spec.serviceAccountName", "*.manifest.rules*", "*.manifest.roleRef*", "*.manifest.subjects*",
	"*.values.rbac*", "*.values.serviceAccount*",
}

// Privileged is the producer's privileged field patterns, the extra list
// schemax.Privileged takes.
func Privileged() []string { return append([]string(nil), privileged...) }
