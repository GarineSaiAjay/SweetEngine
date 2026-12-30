# Kubernetes

Inside a cluster, `--input-raw` can follow pods by name instead of by address:

```sh
sweet --input-raw k8s://default/deployment/nginx:80 --output-http http://staging
```

`sweet` asks the Kubernetes API for the pods' addresses and updates its capture
filter when they change.

## Selecting pods

| Value | Selects |
|---|---|
| `k8s://[namespace/]pod/NAME` | One pod |
| `k8s://[namespace/]deployment/NAME` | Pods labelled `app=NAME` |
| `k8s://[namespace/]labelSelector/SELECTOR` | Pods matching the selector, such as `app=nginx` |
| `k8s://[namespace/]fieldSelector/SELECTOR` | Pods matching the field selector |

Without a namespace, all namespaces are searched. There is also a `daemonset/`
form, which depends on particular pod labels; `labelSelector/` is more reliable.
End the value with `:port`.

## Deploying

`sweet` runs as a DaemonSet, one pod on each node, using the node's network. It
needs permission to list pods. The manifests are in [`k8s/`](../k8s):

```sh
kubectl create namespace sweetengine
kubectl create serviceaccount sweetengine --namespace sweetengine
kubectl apply -f k8s/clusterrole.yaml -f k8s/rolebinding.yaml
kubectl apply --namespace sweetengine -f k8s/sweetengine.yaml
```

Before the last command, edit `k8s/sweetengine.yaml`: set what to capture, and
replace `--output-stdout` with where to send it. Each option and each value is a
separate item in `args`.

`k8s/nginx.yaml` is a small application to try it on. To check what `sweet` sees:

```sh
kubectl logs --namespace sweetengine daemonset/sweetengine-daemon
```

The Kubernetes support comes from GoReplay and has not been tested on a cluster
in this project.
