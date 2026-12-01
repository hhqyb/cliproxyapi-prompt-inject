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

OAuth auth files live in an `emptyDir` at `/CLIProxyAPI/auths` in the current
manifest. Replace it with a PVC or Secret when persistent credentials are
required.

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
