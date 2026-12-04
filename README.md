# Mission Control

Shown in Rancher as **Mission Control**. In code, resources and URLs it keeps its original
name, `workbench` (API group `workbench.cattle.io`, Helm release, namespaces), so existing
deployments and data carry on.

A Rancher UI extension (Vue 3, `extension/`) backed by a Go API with a SQLite
cache (`backend/`). Both ship as **one image and one Helm chart**: the Go
server also serves the built extension, and the chart registers it with
Rancher. Deploying or rolling back is one `helm upgrade`, and the UI and API
are always the same version.

```
extension/      Rancher UI extension (@rancher/shell 3, Rancher >= 2.15)
  pkg/workbench/  the extension: index.ts, pages/, composables/, config/backend.ts
backend/        Go API: cmd/server, internal/api, internal/store (SQLite)
deploy/chart/   Deployment, Service, UIPlugin, RBAC, optional NetworkPolicy
Dockerfile      builds extension + backend into one distroless image
okteto.yml      backend inner loop on the shared cluster
Makefile        everything you run (make help)
```

## Installing

Mission Control runs in Rancher's own (**local**) cluster, Rancher 2.15 or later. Its chart
installs the backend and registers the extension with Rancher.

**From Rancher:** in the local cluster, **Apps > Repositories > Create**, with the URL
`https://nwmac.github.io/mission-control`. Then install **Mission Control** from
**Apps > Charts**. It always goes into namespace `workbench`, where the extension looks for
its backend.

**With Helm**, against the local cluster:

```sh
helm install workbench oci://ghcr.io/nwmac/charts/mission-control --version 0.2.0 \
  -n workbench --create-namespace
```

Reload Rancher: **Mission Control** is in the main menu. Add a GitHub token in its settings,
then add projects. Admins can use it straight away; to let others in, list them under
`rbac.subjects` (see [How auth works](#how-auth-works)).

**Upgrading:** Helm never updates CRDs, so apply those of the new version first, from its
GitHub release, then upgrade:

```sh
kubectl apply --server-side -f https://github.com/nwmac/mission-control/releases/download/v0.2.0/mission-control-crds-0.2.0.yaml
helm upgrade workbench oci://ghcr.io/nwmac/charts/mission-control --version 0.2.0 -n workbench
```

## Projects, workflows and release plans are Kubernetes resources

`SoftwareProject`, `ReleasePlan` and `DevelopmentWorkflow` (`workbench.cattle.io/v1alpha1`, namespaced) are the
source of truth. SQLite caches GitHub data, and holds the GitHub tokens and the history of
board statuses.

```yaml
apiVersion: workbench.cattle.io/v1alpha1
kind: ReleasePlan
metadata: { name: minor, namespace: workbench-dev }
spec:
  displayName: Minor release
  mode: separate            # or combined, with codeCompleteDays
  featureCompleteDays: 25   # working days before the release
  bugCompleteDays: 15
  codeFreezeDays: 5
  overrides:                # optional: major, minor, patch
    patch: { mode: combined, codeCompleteDays: 4, codeFreezeDays: 2 }
---
apiVersion: workbench.cattle.io/v1alpha1
kind: SoftwareProject
metadata: { name: dashboard, namespace: workbench-dev }
spec:
  repository: rancher/dashboard   # cannot be changed later
  displayName: Rancher Dashboard
  boardURL: https://github.com/orgs/rancher/projects/1
  githubToken: team               # name of a token in the Mission Control settings
  releaseDates:                   # each date is optional
    - milestone: v2.17.0
      date: 2027-01-27            # the release; overrides GitHub's due date
      codeFreeze: 2027-01-20      # key dates: featureComplete, bugComplete,
      codeComplete: 2027-01-13    # codeComplete, codeFreeze
    - { milestone: v2.16.1, codeFreeze: 2026-12-14 }   # released on GitHub's due date
```

Every milestone has its own key dates, as many or as few as that release has; set them on a
project's Releases page. A `ReleasePlan` is a template that fills them in from the release
date, and is not tied to a project. Projects that still name a plan in `releasePlan` (an older
version used one per project) get a button on their Releases page that copies the plan's dates to
their milestones and stops using it.

`kubectl get softwareprojects` (short name `swp`) shows sync state and open issue counts.
Use `-o wide` for the reason when a sync failed. Changes show up in the UI within seconds.

The UI edits these through Rancher's Kubernetes API as the signed-in user. The backend can
only read them and write status. Helm does not update CRDs, so `make deploy` and
`make dev-deploy` apply them first (`make crds`).

### Issues in another repository

Some projects keep their issues apart from their code. Then `repository` is the code, for pull
requests and releases, and `issues` says where the issues are and which of them belong to the
project. Milestones and labels come from there too. Both can be set in the project's edit dialog.

```yaml
spec:
  repository: harvester/harvester-ui-extension
  issues:
    repository: harvester/harvester   # leave out for the project's own repository
    labels: [area/ui]                 # issues need one of these; leave out for all
```

Changing either reads the issues again. An issue whose label is removed on GitHub leaves the
project with the next sync. With labels, a milestone's open and closed counts are worked out from
the project's own issues and pull requests, not taken from GitHub. The token needs to be able to
read both repositories.

## GitHub tokens and syncing

Every project is read with a GitHub token. Add tokens in the Mission Control settings, then choose
one when adding or editing a project (`spec.githubToken` holds its *name*). A classic token
needs `repo` (`public_repo` for public repositories) and, for boards, `read:project`.

Tokens are stored in the database, encrypted with the key in the Secret `workbench-token-key`,
which the chart generates once. No API returns them. Losing the database or that Secret means
entering them again. Anyone who may use the backend can use, replace and delete every token,
so add tokens that can only read. Tokens are sent through Rancher when they are added: if
Rancher's audit log records request bodies (level 2 and up), they end up in there.

The first sync reads every issue, pull request, label, milestone, release and board item
(about 300 requests for rancher/dashboard) and resumes if interrupted. After that only
changes are read, every 15 minutes (`github.syncIntervalMinutes`) or on request. Issues that
were deleted or moved on GitHub are only noticed by *Read everything from GitHub again* in the
project's edit dialog.

The backend logs each step of a sync and, during long ones, the progress every 10 seconds.
`githubWait` is time until GitHub answered, `download` the transfer, and `local` our own work
(decoding, the database). `LOG_LEVEL=debug` logs every request to GitHub too. Requests to the
backend that take over a second are logged as warnings.

## Development workflow

Every project's board has its own statuses. Mission Control translates them into one workflow, a
`DevelopmentWorkflow` resource called `default`, edited in the settings. Without it the
statuses are Triage, Backlog, Working, Review, QA and Done.

```yaml
apiVersion: workbench.cattle.io/v1alpha1
kind: DevelopmentWorkflow
metadata: { name: default, namespace: workbench-dev }
spec:
  statuses:                                   # 2 to 8, in order
    - { id: triage, name: Triage, kind: waiting }  # waiting, active or done
    - { id: working, name: Working, kind: active } # keep the id when renaming
    - { id: done, name: Done, kind: done }
---
# in a SoftwareProject (Map statuses on its Workflow page):
spec:
  workflow:
    field: Status                             # single-select field of the board
    statuses:
      - { option: To Test, optionID: abc123, status: working }  # optionID survives renames on GitHub
      - { option: Epics }                     # no status: not part of the workflow
    noStatus: triage                          # on the board without a status
    notOnBoard: triage                        # open issues that are not on the board
```

A board status that is not listed is mapped to the one of the same name, if there is one.
Closed issues are always done (those closed as not planned are left out), and are included for
14 days. Pull requests, drafts and issues of other repositories on the board do not count.
The backend does the translation (`internal/workflow`); the UI only knows workflow statuses.

GitHub keeps since when an issue has its current status, but not the earlier ones. So every
change that a sync sees is recorded in the table `board_changes`, with the board's own status
names. Unlike the rest of the database this cannot be read from GitHub again.

### Views

| View | Where | Needs recorded changes |
|---|---|---|
| Statuses, Standup, Workload, Board health | Workflow tab on the home page (all projects); Workflow section of a project | Standup, to know where issues came from |
| Limits | `limit` of a status, `spec.workflow.limits` of a project; shown on the board, overview and Board health | no |
| Release readiness and forecasts | Releases, Cycle time | no |
| Cumulative flow | Workflow section | yes, from two days on |
| Cycle time | Workflow section | yes; lead time does not |

Everything is computed in the browser (`pkg/workbench/utils/flow`, plain functions with tests).
Forecasts replay the last 40 working days at random, 4000 times (Monte Carlo): the release's own
pace if at least 10 of its issues were completed in that time, else the whole project's, which is
optimistic. They assume that no work is added, and treat each release as if it were the only one.
Cycle time only includes issues whose start was recorded.

## Issue reports

A project's **Issues** section has four reports: Trends, People, Delivery and Compare
releases. They never call GitHub: the browser loads the cached issues and pull requests
once (`GET /api/projects/{name}/history`), shares them between the reports and computes
everything itself (`pkg/workbench/utils/reports`, plain functions).

A project's history is complete after its first sync; until then its pages show the progress.

Which labels mean bug, enhancement and so on is set with the gear on Delivery and Compare,
and stored in the project's `spec.reports`.

## How auth works

The backend has no Ingress and no auth code of its own. The extension calls it
through Rancher and the Kubernetes API **service proxy**:

```
browser ─(Rancher session)─▶ Rancher ─(impersonates user)─▶ kube-apiserver
        ─(RBAC: services/proxy on "workbench")─▶ ClusterIP Service ─▶ Go backend
```

* Users need `get/create/delete` on `services/proxy` for the `workbench` Service.
  Cluster owners have that already. For others, add groups or users under
  `rbac.subjects` in the chart values (Rancher group principal IDs or `u-xxxxx`).
* The path is the same in `yarn dev` and in production, so auth behaves the
  same everywhere. There is no dev-only bypass.
* The backend does not know *who* the user is (gate-level auth). If you need
  per-user identity later, add it as middleware in `backend/internal/api`.
* Any pod in the cluster can still reach the ClusterIP directly. Set
  `networkPolicy.enabled=true` and fill in your control-plane CIDRs to close that.

## One-time setup

1. `cp .env.example .env` and fill in `REGISTRY`, `API` (your Rancher URL; an `API` already set in your shell takes precedence), and the
   `KUBE_CONTEXT` for Rancher's **local** cluster. Rancher only loads extensions
   from its own cluster, so this release must be installed there.
2. Log in to your registry with `docker login`, or `podman login`.
3. `make setup`

## Day to day

```sh
./dev
```

Splits the terminal: backend (Okteto) on top, frontend below, and a small control
pane at the bottom. **s** stops both, restores the dev pod and gives you
your normal terminal back; `b` / `f` restart one side. Needs tmux (it offers to install it).

Individual commands:

| What | Command |
|---|---|
| Backend tests, extension lint + build | `make test` |
| Backend on your Mac (`curl localhost:8080/api/items`) | `make backend-run` |
| Deploy your own dev backend into `workbench-dev` | `make dev-deploy` |
| Edit Go and run it inside that pod (Okteto) | `make dev-up`, then `go run ./cmd/server` |
| Extension with hot reload against the shared Rancher | `make ui-dev` → https://127.0.0.1:8005 |

`make ui-dev` prints a one-line `localStorage` snippet that points the UI at
your `workbench-dev` backend instead of the shared one.

## Adding pages to a project from another UI extension

A software project is its own extendable product, so any extension can add to its
side nav (Dashboard, Releases, Workflow and Issues have weights 1000, 900, 850 and 800):

```ts
extension.extendProduct('workbenchproject', [{
  name: 'security', label: 'Security', component: () => import('./Security.vue'), sideMenu: { weight: 50 },
}]);
```

The page reads the project's ID from `route.query.project`. See `config/nav.ts`.

## Releasing

```sh
scripts/release.sh 0.2.0
```

From a clean `main` that is in sync with GitHub, this sets the version (in
`extension/pkg/workbench/package.json` and `deploy/chart/Chart.yaml`), runs `make test`,
commits "Release v0.2.0", tags `v0.2.0` and, after asking, pushes both. `--no-push` stops
before pushing, `--yes` doesn't ask, and `--skip-tests` skips the tests. Rancher caches
extensions by version, so every release needs a new one.

The tag starts `.github/workflows/release.yml`, which:

- runs the tests again;
- builds the image for `linux/amd64` and `linux/arm64` and pushes it as
  `ghcr.io/nwmac/mission-control:0.2.0` and `:latest`;
- packages the chart with that version and image (`scripts/package-chart.sh`), and pushes it to
  `oci://ghcr.io/nwmac/charts/mission-control` and to the Helm repository on the `gh-pages`
  branch;
- creates a GitHub release with the chart and its CRDs.

Once, after the first release:

- make the packages `mission-control` and `charts/mission-control` public (GitHub, your
  profile, **Packages**, the package, **Package settings**). New packages start private.
- enable GitHub Pages for the `gh-pages` branch (repository **Settings**, **Pages**), so that
  `https://nwmac.github.io/mission-control` serves the Helm repository.

To deploy a build of your own without a release, `make release` still builds and pushes the
image from your machine, and installs it with Helm (see `make help`).

## Release from your own machine

```sh
make bump V=0.2.0     # sets extension/pkg/workbench/package.json version
make release          # test → build → push → helm upgrade --wait
make status           # history
make rollback         # previous revision (UI + API together)
```

Rancher caches extensions by version, so `make release` refuses to reuse a
version that already exists in the registry. Users see the new UI after a
browser reload.
