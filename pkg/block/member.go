package block

// predicateClusterJoin is the predicate of a person's signed decision on a
// member (pkg/delivery PredicateClusterJoin, spelled here so the kernel
// imports no delivery package).
const predicateClusterJoin = "delivery.pacto.trianalab.io/cluster-join/v1"

// memberDocument is the cluster-member kind's document: the ClusterMember
// declaration of one member of a hub, by name, uid and the key a person
// checked. Its approval is always required: a member joins with its own
// signed snapshot and a person's approval (pacto cluster approve), never by
// a plan an agent publishes.
var memberDocument = []byte(`{"$schema":"https://json-schema.org/draft/2020-12/schema","title":"cluster-member",` +
	`"type":"object","additionalProperties":false,"required":["name","approval"],"properties":{` +
	`"name":{"type":"string","pattern":"^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$"},` +
	`"uid":{"type":"string","minLength":1,"maxLength":128},` +
	`"keyID":{"type":"string","pattern":"^sha256:[a-f0-9]{64}$"},` +
	`"approval":{"const":"required"}}}`)
