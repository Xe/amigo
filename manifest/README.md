# Amigo on Alrest

Render the five resources with `kubectl kustomize ./manifest`. The Ingress
serves https://amigo.automuse.art through nginx and letsencrypt-prod.
Point DNS at the ingress controller before requesting a certificate.

After checks pass on main, GitHub Actions publishes linux/amd64 images at
`ghcr.io/xe/amigo` tagged with the full commit SHA and latest. Ensure the
package is pullable by Alrest. For repeatable deployments set newTag in
kustomization.yaml to a full commit SHA. Publishing an image alone does
not restart a running pod.

Create the namespace and provision the amigo-auth Secret privately. Use an
ignored secrets/amigo-auth.env containing only SESSION_KEY (32 random bytes
encoded as hex), TWILIO_ACCOUNT_SID, TWILIO_AUTH_TOKEN and
TWILIO_VERIFY_SERVICE_SID. Sign-in can send billable WhatsApp codes.

```sh
kubectl --context alrest apply -f manifest/namespace.yaml
kubectl --context alrest -n amigo create secret generic amigo-auth --from-env-file=secrets/amigo-auth.env
kubectl --context alrest apply -k ./manifest
kubectl --context alrest -n amigo rollout status deployment/amigo
```

Peat provisions PostgreSQL 18. Both containers read DATABASE_URL from the
url key of amigo-login and verify the server using peat-ca. The migration
init container waits for those resources. Use a fresh database. Restart
the deployment after rotating credentials.

Keep one replica for the in-memory OTP limits and outbox wake signals.
The probes use /healthz so they cannot wake Peat. A direct /readyz request
checks the database and may wake it. Restrict access to the application
port to the trusted ingress controller. The app trusts forwarded HTTPS
and client address headers.
