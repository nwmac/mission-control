# Workbench: Rancher UI extension (extension/) + Go backend (backend/),
# shipped as ONE image and ONE Helm chart (deploy/chart).
#
# Settings come from .env (copy .env.example) or the command line.
# An API already exported in your shell beats the one in .env.
ifeq ($(origin API),environment)
  _API_FROM_ENV := $(API)
endif
-include .env
ifdef _API_FROM_ENV
  API := $(_API_FROM_ENV)
endif
export

# docker or podman
CONTAINER     ?= docker
REGISTRY      ?= ghcr.io/nwmac
IMAGE         ?= $(REGISTRY)/mission-control
PLATFORM      ?= linux/amd64
KUBE_CONTEXT  ?= $(shell kubectl config current-context)
NAMESPACE     ?= workbench
DEV_NAMESPACE ?= workbench-dev
RELEASE       ?= workbench
# Rancher URL for `yarn dev`. API is the extension kit's own variable; it wins
# if set in your shell or .env. RANCHER_URL is accepted as a fallback.
API           ?= $(RANCHER_URL)

PKG_JSON      := extension/pkg/workbench/package.json
VERSION       ?= $(shell node -p "require('./$(PKG_JSON)').version")
BUILD         := $(shell date -u +%Y%m%d.%H%M%S)
PLUGIN_META   := $(shell node -p "JSON.stringify(require('./$(PKG_JSON)').rancher.annotations)")

HELM := helm --kube-context $(KUBE_CONTEXT)

.DEFAULT_GOAL := help
.PHONY: help setup test backend-run ui-dev image push deploy release bump \
        dev-deploy dev-up dev-down dev-logs dev-check crds import status rollback uninstall

help: ## Show targets
	@grep -hE '^[a-zA-Z_-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  \033[36m%-12s\033[0m %s\n", $$1, $$2}'
	@echo "\n  version=$(VERSION) image=$(IMAGE) context=$(KUBE_CONTEXT)"

# ---- Local -----------------------------------------------------------------

setup: ## Install dependencies
	cd extension && yarn install
	cd backend && go mod download

test: ## Go tests + extension lint + extension build
	cd backend && go vet ./... && go test ./...
	cd extension && yarn lint && yarn test:ci && yarn build-pkg workbench

backend-run: ## Run the backend on your machine (curl localhost:8080/api/items)
	cd backend && DB_PATH=./workbench.db LOG_LEVEL=debug PLUGIN_DIR= go run -ldflags "-X main.build=$(BUILD)" ./cmd/server

ui-dev: ## Run the extension against the shared Rancher, hot reload, https://127.0.0.1:8005
	@test -n "$(API)" || { echo "API is not set. Run: API=https://your-rancher make ui-dev (or set API in .env)"; exit 1; }
	@curl -sk -o /dev/null --max-time 5 "$(API)/ping" || { echo "Cannot reach $(API) (DNS/VPN?)"; exit 1; }
	@echo "Rancher: $(API)"
	@echo "Backend namespace override (browser console):"
	@echo "  localStorage.setItem('workbench.backend', JSON.stringify({ namespace: '$(DEV_NAMESPACE)' }))"
	cd extension && API=$(API) yarn dev

# ---- Dev on the shared cluster ---------------------------------------------

crds: ## Install or update the SoftwareProject and ReleasePlan CRDs
	kubectl --context $(KUBE_CONTEXT) apply --server-side -f deploy/chart/crds

import: ## Turn projects and plans from the old database into resources in $(DEV_NAMESPACE)
	@kubectl --context $(KUBE_CONTEXT) get --raw /api/v1/namespaces/$(DEV_NAMESPACE)/services/http:$(RELEASE):8080/proxy/api/legacy > .import.json
	@if grep -q '"kind":"SoftwareProject"\|"kind":"ReleasePlan"' .import.json; then \
	  echo "Saved a copy in .import.json"; kubectl --context $(KUBE_CONTEXT) -n $(DEV_NAMESPACE) create -f .import.json; \
	else echo "Nothing to import"; rm -f .import.json; fi

dev-deploy: crds ## Deploy the dev env into $(DEV_NAMESPACE) (no image build; run dev-up next)
	$(HELM) upgrade --install $(RELEASE) deploy/chart -n $(DEV_NAMESPACE) --create-namespace \
	  -f deploy/chart/values-dev.yaml --set version=$(VERSION) \
	  --wait --timeout 5m

dev-up: ## Okteto: sync ./backend into the dev pod and run it with auto-rebuild
	okteto up workbench -n $(DEV_NAMESPACE) -c $(KUBE_CONTEXT)

dev-logs: ## Tail the dev backend's logs
	kubectl --context $(KUBE_CONTEXT) -n $(DEV_NAMESPACE) logs -f deploy/$(RELEASE) -c workbench

dev-check: ## Call the dev backend through Rancher's service proxy (same path as the UI)
	kubectl --context $(KUBE_CONTEXT) get --raw \
	  /api/v1/namespaces/$(DEV_NAMESPACE)/services/http:$(RELEASE):8080/proxy/api/version; echo

dev-down: ## Okteto: restore the dev pod
	okteto down workbench -n $(DEV_NAMESPACE) -c $(KUBE_CONTEXT)

# ---- Release ---------------------------------------------------------------

bump: ## Set the release version: make bump V=0.2.0
	@test -n "$(V)" || (echo "usage: make bump V=x.y.z" && exit 1)
	node -e "const f='./$(PKG_JSON)',p=require(f);p.version='$(V)';require('fs').writeFileSync(f,JSON.stringify(p,null,2)+'\n')"
	@echo "version -> $(V)"

image: ## Build the image for $(PLATFORM)
	$(CONTAINER) build --platform $(PLATFORM) --build-arg VERSION=$(VERSION) --build-arg BUILD=$(BUILD) \
	  -t $(IMAGE):$(or $(TAG),$(VERSION)) .

push: image ## Build and push the image
	$(CONTAINER) push $(IMAGE):$(or $(TAG),$(VERSION))

deploy: crds ## Deploy $(VERSION) (image must already be pushed)
	$(HELM) upgrade --install $(RELEASE) deploy/chart -n $(NAMESPACE) --create-namespace \
	  --set image.repository=$(IMAGE) --set version=$(VERSION) \
	  --set-json 'plugin.metadata=$(PLUGIN_META)' \
	  --wait --timeout 5m

release: ## test -> build -> push -> deploy. Bump the version first.
	@if $(CONTAINER) manifest inspect $(IMAGE):$(VERSION) >/dev/null 2>&1; then \
	  echo "$(IMAGE):$(VERSION) already exists. Rancher caches extensions by version: run 'make bump V=...' first."; exit 1; fi
	$(MAKE) test
	$(MAKE) push
	$(MAKE) deploy

status: ## Show release history
	$(HELM) history $(RELEASE) -n $(NAMESPACE) --max 10

rollback: ## Roll back to the previous release (or REVISION=n)
	$(HELM) rollback $(RELEASE) $(REVISION) -n $(NAMESPACE) --wait

uninstall: ## Remove the release and the UIPlugin (projects and plans are kept)
	$(HELM) uninstall $(RELEASE) -n $(NAMESPACE)
