Set up the envoyGateway adapter of the oidc-auth interface from the Pacto
starter catalog in this installation. Ask which identity provider people
sign in with (Amazon Cognito, Google, Microsoft Entra ID or another OpenID
Connect provider), the hosts of the routes it protects and the namespaces
whose services may use it, then read
`pacto block get adapter/oidc-auth-envoy-gateway --setup <provider> --registry <registry>`
and follow its steps. Keep the client secret in a Secret of the release
namespace and never print it. List only the namespaces I name. Show every
command before you run it and run only the ones I approve. When done, read
the provider's discovery document from inside the cluster and report the
result so the readiness claim `setup-identity-provider` can be marked
done.
