# Set up dns-record-external-dns on AWS

external-dns publishes records in a Route 53 hosted zone. It reaches the
zone through an IAM role bound to its ServiceAccount (`external-dns` in the
`external-dns` namespace) by IAM Roles for Service Accounts, so no static
key is stored in the cluster.

1. Create the hosted zone for each allowed domain, or reuse the one you
   have:

   ```bash
   aws route53 create-hosted-zone --name apps.example.com --caller-reference "$(date +%s)"
   ```

2. Create a policy that lets external-dns change records in that zone:

   ```bash
   ZONE_ID=$(aws route53 list-hosted-zones-by-name --dns-name apps.example.com --query 'HostedZones[0].Id' --output text | cut -d/ -f3)
   cat > external-dns-policy.json <<EOF
   {"Version": "2012-10-17", "Statement": [
     {"Effect": "Allow", "Action": ["route53:ChangeResourceRecordSets"], "Resource": ["arn:aws:route53:::hostedzone/${ZONE_ID}"]},
     {"Effect": "Allow", "Action": ["route53:ListHostedZones", "route53:ListResourceRecordSets", "route53:ListTagsForResource"], "Resource": ["*"]}]}
   EOF
   aws iam create-policy --policy-name pacto-external-dns --policy-document file://external-dns-policy.json
   ```

3. Bind the policy to the external-dns ServiceAccount (EKS with an OIDC
   provider):

   ```bash
   eksctl create iamserviceaccount --cluster my-cluster --namespace external-dns --name external-dns \
     --attach-policy-arn "arn:aws:iam::<account>:policy/pacto-external-dns" --role-only --role-name pacto-external-dns --approve
   ```

4. Install external-dns through the Pacto operator chart:

   ```bash
   helm upgrade pacto-operator oci://ghcr.io/trianalab/pacto-operator/charts/pacto-operator -n pacto-operator-system --reuse-values \
     --set platform.externalDNS.install=true --set platform.externalDNS.provider=aws \
     --set 'platform.allowed.domains={apps.example.com}' \
     --set-string 'platform.externalDNS.serviceAccountAnnotations.eks\.amazonaws\.com/role-arn=arn:aws:iam::<account>:role/pacto-external-dns'
   ```

## Check the setup

Create a TXT dns-record under the allowed domain and look it up:

```bash
dig +short TXT pacto-check.apps.example.com
```

When the record answers, mark the readiness claim `setup-dns-zone` done.
