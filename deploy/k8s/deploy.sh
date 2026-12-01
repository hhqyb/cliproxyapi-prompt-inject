#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/../.."

namespace="cliproxyapi"
config_file="${1:-}"

if [ -z "$config_file" ] || [ ! -f "$config_file" ]; then
  echo "usage: $0 <path-to-config.yaml>" >&2
  echo "copy deploy/k8s/config.example.yaml, set access.api-keys and upstream credentials, then rerun." >&2
  exit 1
fi

kubectl apply -f deploy/k8s/namespace.yaml

kubectl -n "$namespace" create secret generic cliproxyapi-config \
  --from-file=config.yaml="$config_file" \
  --dry-run=client -o yaml | kubectl apply -f -

kubectl apply -f deploy/k8s/certificate.yaml
kubectl apply -f deploy/k8s/service.yaml
kubectl apply -f deploy/k8s/pvc.yaml
kubectl apply -f deploy/k8s/deployment.yaml
kubectl apply -f deploy/k8s/ingress.yaml

kubectl -n "$namespace" rollout status deployment/cliproxyapi --timeout=180s
