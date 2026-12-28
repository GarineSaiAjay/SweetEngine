# Native k8s integration

After following steps below, you will be able to capture traffic inside k8s like this:

```
sweet --input-raw k8s://namespace/deployment/app:80 --output-http http://replay.com
```

SweetEngine will running as a daemonset (e.g. on each phisical k8s node. 
It will also require giving required permission to have read access to K8s APIs, so it can dynamically filter traffic for a specific pods.

Supported format for filtering required pods:

```
k8s://[namespace/]pod/[pod_name] - k8s://default/pod/nginx-7848d4b86f-5nxz8
k8s://[namespace/]deployment/[deployment_name] - k8s://default/deployment/nginx
k8s://[namespace/]daemonset/[daemonset_name] - k8s://default/daemonset/nginx
k8s://[namespace/]labelSelector/[selector] - k8s://default/labelSelector/app=nginx
k8s://[namespace/]fieldSelector/[selector] - k8s://default/fieldSelector/metadata.name=nginx-7848d4b86f-5nxz8
```
`namespace` is optional, omit to use all namespaces: `k8s://labelSelector/app=replay`

## 1. Create a namespace
`kubectl create namespace sweetengine`

## 2. Create the Kubernetes service account in the namespace:

`kubectl create serviceaccount sweetengine --namespace sweetengine`

## 3. Create Cluster Role which gives read-only access to the pods:
`kubectl -n sweetengine -f clusterrole.yaml apply`

```yaml
kind: ClusterRole
apiVersion: rbac.authorization.k8s.io/v1
metadata:
  name: pod-reader
rules:
- apiGroups: [""]
  resources: ["pods"]
  verbs: ["get", "watch", "list"]
- apiGroups: [""]
  resources: ["deployments"]
  verbs: ["get", "watch", "list"]
- apiGroups: [""]
  resources: ["daemonset"]
  verbs: ["get", "watch", "list"]
```

## 4. Attach role to sweetengine service account
`kubectl -n sweetengine -f rolebinding.yaml apply`

```yaml
kind: ClusterRoleBinding
apiVersion: rbac.authorization.k8s.io/v1
metadata:
  name: sweetengine-reader-binding
subjects:
- kind: ServiceAccount
  name: sweetengine
  namespace: sweetengine
roleRef:
  kind: ClusterRole
  name: pod-reader
  apiGroup: ""
```

## 5. Start sweetengine daemonset

Build the image with `docker build -t sweetengine:latest .` and make it available to your cluster.

`kubectl -n sweetengine -f sweetengine.yaml apply`

In arguments, specify which service you want to capture. 
Following format supported:


```yaml
apiVersion: apps/v1
kind: DaemonSet
metadata:
  name: sweetengine-daemon
spec:
  selector:
    matchLabels:
      app: sweetengine
  template:
    metadata:
      labels:
        app: sweetengine
    spec:
      hostNetwork: true
      serviceAccountName: sweetengine
      containers:
      - name: sweetengine
        image: sweetengine:latest
        args:
          - "--input-raw"
          - "k8s://deployments/nginx:80"
          - "--output-stdout"
```

## 6. Create a simple http service (Optionally)

`kubectl -n default -f nginx.yaml apply`

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: nginx
  labels:
    app: nginx
spec:
  replicas: 1
  selector:
    matchLabels:
      app: nginx
  template:
    metadata:
      labels:
        app: nginx
    spec:
      containers:
      - name: nginx
        image: nginx
        ports:
        - containerPort: 80
   
---
apiVersion: v1
kind: Service
metadata:
  name: ngnix-service
spec:
  selector:
    app: nginx
  type: NodePort
  ports:
  - protocol: TCP
    port: 80
    targetPort: 80

```


## 7. Verify installation, and debugging tips

Find url for your service using `kubectl get svc` or `minikube service --url ngnix-service -n http`, and make a call to it.

Get SweetEngine logs, and check if it capture traffic of your service.
`kubectl logs -n sweetengine -l app=sweetengine --all-containers`

Describe daemonset:
`kubectl describe daemonset sweetengine-daemon -n sweetengine`

Get SweetEngine pod list:
`kubectl get pods -n sweetengine -l app=sweetengine`

Get logs for specific pod (take data from previous step):
`kubectl logs sweetengine-daemon-<replace> -n sweetengine`

Get related k8s events:
`kubectl get events -n sweetengine --field-selector involvedObject.name=sweetengine-daemon-<replace>`
