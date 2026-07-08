BINARY ?= workspace-syncer
IMAGE ?= workspace-syncer:dev
KIND_CLUSTER ?= workspace-syncer
LOCALBIN ?= $(CURDIR)/bin
CONTROLLER_GEN ?= $(LOCALBIN)/controller-gen
CONTROLLER_GEN_VERSION ?= v0.21.0

.PHONY: build run docker-build kind-create kind-delete kind-load deploy undeploy apply-examples delete-examples test crd controller-gen

build:
	go build -o bin/$(BINARY) ./cmd/workspace-syncer

run:
	go run ./cmd/workspace-syncer

docker-build:
	docker build -t $(IMAGE) .

kind-create:
	kind create cluster --name $(KIND_CLUSTER)

kind-delete:
	kind delete cluster --name $(KIND_CLUSTER)

kind-load:
	kind load docker-image $(IMAGE) --name $(KIND_CLUSTER)

deploy:
	kubectl apply -f config/crd/workspace.yaml
	kubectl apply -f config/rbac/rbac.yaml
	kubectl apply -f config/manager/deployment.yaml

undeploy:
	kubectl delete -f config/manager/deployment.yaml --ignore-not-found
	kubectl delete -f config/rbac/rbac.yaml --ignore-not-found
	kubectl delete -f config/crd/workspace.yaml --ignore-not-found

apply-examples:
	kubectl apply -f examples/source-namespace.yaml
	kubectl apply -f examples/source-configmap.yaml
	kubectl apply -f examples/workspace.yaml

delete-examples:
	kubectl delete -f examples/workspace.yaml --ignore-not-found
	kubectl delete -f examples/source-configmap.yaml --ignore-not-found
	kubectl delete -f examples/source-namespace.yaml --ignore-not-found

crd: controller-gen
	$(CONTROLLER_GEN) crd:crdVersions=v1 paths=./api/... output:crd:stdout > config/crd/workspace.yaml

controller-gen:
	mkdir -p $(LOCALBIN)
	test -s $(CONTROLLER_GEN) || GOBIN=$(LOCALBIN) go install sigs.k8s.io/controller-tools/cmd/controller-gen@$(CONTROLLER_GEN_VERSION)

test:
	go test ./...
