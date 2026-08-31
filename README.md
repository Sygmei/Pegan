# Pegan

Pegan is a small PostgreSQL-backed remote clipboard service. Each user is represented by an opaque, randomly generated token. The server stores only an HMAC-SHA-256 hash of that token, using `TOKEN_PEPPER` as a secret key.

## API

All authentication uses `Authorization: Bearer <token>`.

### Create a user

`POST /admin/users` requires the administrator token and returns a token once:

```sh
curl -sS -X POST https://clipboard.example.com/admin/users \
  -H "Authorization: Bearer $ADMIN_TOKEN"
```

```json
{"token":"..."}
```

### Copy

`POST /copy` replaces the authenticated user's clipboard. The request body is plain text and is limited to 10 MiB. A successful request returns `204 No Content`.

```sh
curl -sS -X POST https://clipboard.example.com/copy \
  -H "Authorization: Bearer $USER_TOKEN" \
  --data-binary 'text to keep'
```

### Paste

`GET /paste` returns the authenticated user's clipboard as `text/plain`. It returns `404` when the user has not copied anything yet.

Operational endpoints `/healthz` and `/readyz` are also provided for Kubernetes probes.

## Nushell modules

The repository includes separate administrator and user modules:

```nu
use ./pegan.admin.nu *
use ./pegan.user.nu *

$env.PEGAN_ADMIN_TOKEN = "..."
$env.PEGAN_USER_TOKEN = (pegan admin create-user)

pegan user copy "text to keep"
pegan user paste
pegan user copy-auto
pegan user paste-auto
```

Set `PEGAN_URL` to override the default `https://pegan.obencorp.dev`. The admin module returns the newly created user token so it can be assigned directly to `PEGAN_USER_TOKEN`; it does not persist or print the administrator token.

When the service is reached through a local LightningBNB TCP tunnel, set its local port instead of changing `PEGAN_URL`. This keeps the public hostname for TLS certificate validation and ingress routing:

```nu
$env.PEGAN_TUNNEL_PORT = "1443"
$env.PEGAN_ADMIN_TOKEN = "..."
$env.PEGAN_USER_TOKEN = (pegan admin create-user)

pegan user copy "text to keep"
pegan user paste
```

Tunnel mode requires `curl`, which Nushell uses only for its hostname-preserving `--connect-to` option. Leave `PEGAN_TUNNEL_PORT` unset for normal direct HTTPS access.

## Configuration

Required environment variables:

- `DATABASE_URL`: PostgreSQL connection string.
- `DATABASE_URL_ADMIN`: optional PostgreSQL connection string used only for startup migrations. The Helm chart maps this to the existing `connection-string-admin` key.
- `ADMIN_TOKEN`: administrator bearer token, at least 32 bytes.
- `TOKEN_PEPPER`: base64-encoded random secret key, at least 32 decoded bytes. Keep this in a Kubernetes Secret; changing it invalidates all user tokens.

## Local development

```sh
go test ./...
go vet ./...
go run ./cmd/pegan
```

## Kubernetes

The Helm chart expects the existing PostgreSQL Secret used by the cluster and a separate Secret containing the administrator token and token pepper:

```sh
kubectl -n pegan create secret generic pegan-secrets \
  --from-literal=admin-token="$(openssl rand -base64 32)" \
  --from-literal=token-pepper="$(openssl rand -base64 32)"
```

Deploy with a real hostname and TLS Secret:

```sh
helm upgrade --install pegan ./helm -n pegan --create-namespace \
  --set ingress.enabled=true \
  --set ingress.domain=clipboard.example.com \
  --set ingress.tls.secretName=clipboard-cert-tls
```

The chart uses the existing cert-manager `ClusterIssuer` named `letsencrypt-prod` and the Traefik `https-redirect-mw` middleware convention used by the cluster.

The container is a static distroless image and runs as UID/GID `65532`, with privilege escalation disabled, all Linux capabilities dropped, a read-only root filesystem, and the default seccomp profile.
