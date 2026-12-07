# Set up certificate-cert-manager on AWS

cert-manager gets certificates from an ACME certificate authority such as
Let's Encrypt and validates each host through a DNS-01 challenge in Route 53. It
reaches the zone through an IAM role bound to its ServiceAccount
(`cert-manager` in the `cert-manager` namespace), so no static key is
stored in the cluster.

1. Install cert-manager through the Pacto operator chart:

   ```bash
   helm upgrade pacto-operator oci://ghcr.io/trianalab/pacto-operator/charts/pacto-operator -n pacto-operator-system --reuse-values \
     --set platform.certManager.install=true
   ```

2. Create a policy that lets cert-manager answer challenges in the zone and
   bind it to the cert-manager ServiceAccount:

   ```bash
   ZONE_ID=$(aws route53 list-hosted-zones-by-name --dns-name apps.example.com --query 'HostedZones[0].Id' --output text | cut -d/ -f3)
   cat > cert-manager-policy.json <<EOF
   {"Version": "2012-10-17", "Statement": [
     {"Effect": "Allow", "Action": ["route53:GetChange"], "Resource": ["arn:aws:route53:::change/*"]},
     {"Effect": "Allow", "Action": ["route53:ChangeResourceRecordSets", "route53:ListResourceRecordSets"], "Resource": ["arn:aws:route53:::hostedzone/${ZONE_ID}"]},
     {"Effect": "Allow", "Action": ["route53:ListHostedZonesByName"], "Resource": ["*"]}]}
   EOF
   aws iam create-policy --policy-name pacto-cert-manager --policy-document file://cert-manager-policy.json
   eksctl create iamserviceaccount --cluster my-cluster --namespace cert-manager --name cert-manager \
     --attach-policy-arn "arn:aws:iam::<account>:policy/pacto-cert-manager" --override-existing-serviceaccounts --approve
   ```

3. Create the ClusterIssuer and allow it:

   ```bash
   kubectl apply -f - <<EOF
   apiVersion: cert-manager.io/v1
   kind: ClusterIssuer
   metadata: {name: letsencrypt}
   spec:
     acme:
       server: https://acme-v02.api.letsencrypt.org/directory
       email: platform@example.com
       privateKeySecretRef: {name: letsencrypt-account}
       solvers:
         - dns01: {route53: {region: us-east-1}}
   EOF
   helm upgrade pacto-operator oci://ghcr.io/trianalab/pacto-operator/charts/pacto-operator -n pacto-operator-system --reuse-values \
     --set 'platform.allowed.issuers={letsencrypt}' --set 'platform.allowed.domains={apps.example.com}'
   ```

## Check the setup

Request a certificate with the certificate offering for a host under an
allowed domain and wait until it is Ready:

```bash
kubectl wait --for=condition=Ready tlscertificates.catalog.pacto.trianalab.io/<name> -n <namespace> --timeout=10m
```

When it is Ready, mark the readiness claim `setup-acme-issuer` done.
