# Deployment

The container image bundles the CLIProxyAPI server and the `prompt-inject`
dynamic plugin for both `linux/amd64` and `linux/arm64`. Kubernetes runs the
server with the plugin already present under `/CLIProxyAPI/plugins`.

- Image: `docker.io/yb95279527/cliproxyapi-prompt-inject:latest` (also published to `ghcr.io/hhqyb/cliproxyapi-prompt-inject`)
- Namespace: `cliproxyapi`
- Host: `cpa.dddbg.com`
- TLS: cert-manager `ClusterIssuer/letsencrypt-dnspod`
- Ingress: Traefik (`web,websecure`)

## Build

The workflow `.github/workflows/container-image.yml` builds and pushes the image
on every push to `main` and on manual dispatch. It publishes to GHCR with the
repository `GITHUB_TOKEN` and to Docker Hub with the `DOCKERHUB_USERNAME` and
`DOCKERHUB_TOKEN` repository secrets.

The k3s cluster pulls the Docker Hub copy through its Docker Hub mirror; the
GHCR copy is a secondary artifact. Every build also receives a `sha-*` tag for
reproducible rollouts.

## Configuration

The server reads `/CLIProxyAPI/config.yaml`, mounted from the
`cliproxyapi-config` Secret. Start from `config.example.yaml`, replace the
placeholder client key, and add upstream credentials or auth files as needed.

```bash
cp deploy/k8s/config.example.yaml /tmp/cliproxyapi-config.yaml
# edit /tmp/cliproxyapi-config.yaml
./deploy/k8s/deploy.sh /tmp/cliproxyapi-config.yaml
```

The configuration is mounted with `subPath`, so Secret changes do not reach a
running pod. After updating the Secret, restart the deployment:

```bash
kubectl -n cliproxyapi rollout restart deployment/cliproxyapi
```

Configuration and auth files live on the `cliproxyapi-data` PVC mounted at
`/data` (`/data/config.yaml` and `/data/auths`). An init container seeds
`config.yaml` from the `cliproxyapi-config` Secret only when the file does not
exist yet, so Management API saves survive restarts. To reset the file from the
Secret, delete the file (or the PVC) and restart the deployment.

## Management API

`/v8/management` is disabled and returns 404 until `management.secret-key` is
set; this is the usual cause of a panel reporting that the v8 Management API was
not found. When the panel is reached through the Ingress, also set
`management.allow-remote: true`.

Open `https://cpa.dddbg.com/management.html` and enter the management key.
Clients can send `Authorization: Bearer <key>` or `X-Management-Key: <key>`.
Keep the key long and random: the management API can read and rewrite the
server configuration and credentials.

## DNS and TLS

`cpa.dddbg.com` must resolve to the cluster entrypoint that serves Traefik
(`124.220.156.97`, the same address as `gitea.dddbg.com`). The Certificate
resource requests a dedicated certificate through the existing DNSPod webhook.

## Plugin

`plugins.enabled` and `plugins.configs.prompt-inject` are already set in the
example config. The prompt text is the default rule; add `rules` entries for
per-model, per-protocol, or per-client-key overrides. A configuration change
requires a rollout restart because the file is mounted with `subPath`.

## Updating

```bash
git push origin local/promptinject:main
kubectl -n cliproxyapi rollout status deployment/cliproxyapi
```

The workflow publishes a new `latest` and a `sha-*` tag. Pin the deployment to
the `sha-*` tag when reproducible rollouts are required.
