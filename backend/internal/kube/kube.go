// Package kube reads the SoftwareProject and ReleasePlan custom resources, which are the
// source of truth, and writes SoftwareProject status. Creating and editing them is left to
// the UI and kubectl, so Kubernetes RBAC applies to the actual user.
package kube

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"slices"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/watch"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/cache"
	"k8s.io/client-go/tools/clientcmd"
)

const (
	Group      = "workbench.cattle.io"
	Version    = "v1alpha1"
	APIVersion = Group + "/" + Version

	// LegacyIDAnnotation links an imported project to its row in the old database.
	LegacyIDAnnotation = Group + "/legacy-id"

	ConditionSynced = "Synced"
)

var (
	projectsGVR = schema.GroupVersionResource{Group: Group, Version: Version, Resource: "softwareprojects"}
	workflowGVR = schema.GroupVersionResource{Group: Group, Version: Version, Resource: "developmentworkflows"}
	plansGVR    = schema.GroupVersionResource{Group: Group, Version: Version, Resource: "releaseplans"}

	ErrNotReady = errors.New("not connected to the Kubernetes API yet")
)

type SoftwareProject struct {
	metav1.ObjectMeta `json:"metadata"`
	Spec              ProjectSpec   `json:"spec"`
	Status            ProjectStatus `json:"status"`
}

type ProjectSpec struct {
	Repository   string           `json:"repository"`
	DisplayName  string           `json:"displayName,omitempty"`
	BoardURL     string           `json:"boardURL,omitempty"`
	ReleasePlan  string           `json:"releasePlan,omitempty"` // no longer used: milestones have their own dates
	GitHubToken  string           `json:"githubToken,omitempty"` // name of a token kept by the backend
	ReleaseDates []ReleaseDate    `json:"releaseDates,omitempty"`
	Reports      *Reports         `json:"reports,omitempty"`
	Workflow     *ProjectWorkflow `json:"workflow,omitempty"`
	Issues       *IssueSource     `json:"issues,omitempty"`
}

// Reports says how the project's labels are read by the issue reports. An absent list
// means the UI's default.
type Reports struct {
	BugLabels     []string `json:"bugLabels,omitempty"`
	FeatureLabels []string `json:"featureLabels,omitempty"`
	DebtLabels    []string `json:"debtLabels,omitempty"`
	TrackedLabels []string `json:"trackedLabels,omitempty"`
	AreaPrefixes  []string `json:"areaPrefixes,omitempty"`
}

// WorkflowName is the name of the one DevelopmentWorkflow in the namespace.
const WorkflowName = "default"

// DevelopmentWorkflow is the statuses issues go through, whatever each project's board calls
// them.
type DevelopmentWorkflow struct {
	metav1.ObjectMeta `json:"metadata"`
	Spec              WorkflowSpec `json:"spec"`
}

type WorkflowSpec struct {
	Statuses []WorkflowStatus `json:"statuses"`
}

type WorkflowStatus struct {
	ID   string `json:"id"` // what projects refer to; stays the same when renamed
	Name string `json:"name"`
	Kind string `json:"kind"` // waiting, active, done
	// Limit is how many issues of a project should have it at most; 0 for no limit
	Limit int64 `json:"limit,omitempty"`
}

// ProjectWorkflow maps the statuses of the project's board to those of the workflow.
type ProjectWorkflow struct {
	Field      string          `json:"field,omitempty"`      // of the board; default Status
	Statuses   []StatusMapping `json:"statuses,omitempty"`   // board statuses not listed map by name
	NoStatus   string          `json:"noStatus,omitempty"`   // for issues without a status on the board
	NotOnBoard string          `json:"notOnBoard,omitempty"` // for open issues that are not on it
	Limits     []StatusLimit   `json:"limits,omitempty"`
}

// StatusLimit replaces the workflow's limit in one project; 0 for no limit.
type StatusLimit struct {
	Status string `json:"status"`
	Limit  int64  `json:"limit"`
}

type StatusMapping struct {
	Option   string `json:"option"`             // name of the status on the board
	OptionID string `json:"optionID,omitempty"` // finds it when it is renamed
	Status   string `json:"status,omitempty"`   // empty: not part of the workflow
}

// IssueSource says which issues belong to the project: those of another repository, or only
// those with certain labels.
type IssueSource struct {
	Repository string   `json:"repository,omitempty"` // owner/name; empty for the project's own
	Labels     []string `json:"labels,omitempty"`     // issues need one of these; empty for all
}

// IssueRepo is the repository the issues are in if it is not the project's own; "" if it is.
func (p SoftwareProject) IssueRepo() string {
	if s := p.Spec.Issues; s != nil && s.Repository != "" && !strings.EqualFold(s.Repository, p.Spec.Repository) {
		return s.Repository
	}
	return ""
}

// IssueLabels are those that issues need one of, sorted; none for all.
func (p SoftwareProject) IssueLabels() []string {
	out := []string{}
	if p.Spec.Issues != nil {
		for _, l := range p.Spec.Issues.Labels {
			if l = strings.TrimSpace(l); l != "" && !slices.Contains(out, l) {
				out = append(out, l)
			}
		}
	}
	slices.Sort(out)
	return out
}

// ReleaseDate holds the dates of a milestone. Each is optional: without Date the due date on
// GitHub is the release date.
type ReleaseDate struct {
	Milestone       string `json:"milestone"`
	Date            string `json:"date,omitempty"` // of the release
	FeatureComplete string `json:"featureComplete,omitempty"`
	BugComplete     string `json:"bugComplete,omitempty"`
	CodeComplete    string `json:"codeComplete,omitempty"`
	CodeFreeze      string `json:"codeFreeze,omitempty"`
}

// StepKeys are the key dates before a release, in the order they normally come.
var StepKeys = []string{"featureComplete", "bugComplete", "codeComplete", "codeFreeze"}

// Steps returns the key dates that are set, by StepKeys.
func (d ReleaseDate) Steps() map[string]time.Time {
	out := map[string]time.Time{}
	for i, v := range []string{d.FeatureComplete, d.BugComplete, d.CodeComplete, d.CodeFreeze} {
		if t, err := time.Parse(time.DateOnly, v); err == nil {
			out[StepKeys[i]] = t
		}
	}
	return out
}

type ProjectStatus struct {
	ObservedGeneration int64              `json:"observedGeneration,omitempty"`
	OpenIssues         int64              `json:"openIssues"`
	OpenPullRequests   int64              `json:"openPullRequests"`
	LastSyncTime       *metav1.Time       `json:"lastSyncTime,omitempty"`
	Conditions         []metav1.Condition `json:"conditions,omitempty"`
}

func (p SoftwareProject) OwnerRepo() (owner, repo string) {
	owner, repo, _ = strings.Cut(p.Spec.Repository, "/")
	return owner, repo
}

func (p SoftwareProject) Title() string { return first(p.Spec.DisplayName, p.Name) }

// Steps returns the key dates before the release, by milestone title.
func (p SoftwareProject) Steps() map[string]map[string]time.Time {
	out := map[string]map[string]time.Time{}
	for _, d := range p.Spec.ReleaseDates {
		if s := d.Steps(); len(s) > 0 {
			out[d.Milestone] = s
		}
	}
	return out
}

// Dates returns the release dates by milestone title.
func (p SoftwareProject) Dates() map[string]time.Time {
	out := map[string]time.Time{}
	for _, d := range p.Spec.ReleaseDates {
		if t, err := time.Parse(time.DateOnly, d.Date); err == nil {
			out[d.Milestone] = t
		}
	}
	return out
}

type ReleasePlan struct {
	metav1.ObjectMeta `json:"metadata"`
	Spec              PlanSpec `json:"spec"`
}

type PlanSpec struct {
	DisplayName  string `json:"displayName,omitempty"`
	Description  string `json:"description,omitempty"`
	PlanSchedule `json:",inline"`
	// Schedules of releases that differ, by kind: major, minor, patch
	Overrides map[string]PlanSchedule `json:"overrides,omitempty"`
}

type PlanSchedule struct {
	Mode                string `json:"mode"`
	FeatureCompleteDays *int64 `json:"featureCompleteDays,omitempty"`
	BugCompleteDays     *int64 `json:"bugCompleteDays,omitempty"`
	CodeCompleteDays    *int64 `json:"codeCompleteDays,omitempty"`
	CodeFreezeDays      int64  `json:"codeFreezeDays"`
}

func (p ReleasePlan) Title() string { return first(p.Spec.DisplayName, p.Name) }

func first(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// Catalog is a watched, in-memory copy of the resources in one namespace.
type Catalog struct {
	Namespace  string
	dyn        dynamic.Interface
	projects   cache.SharedIndexInformer
	plans      cache.SharedIndexInformer
	workflows  cache.SharedIndexInformer
	noWorkflow atomic.Bool  // could not be read, e.g. because the CRD is missing
	lastErr    atomic.Value // string
	failed     error        // could not even be configured
	log        *slog.Logger
}

// Config is the in-cluster configuration, or the local kubeconfig outside a cluster.
func Config() (*rest.Config, error) {
	cfg, err := rest.InClusterConfig()
	if errors.Is(err, rest.ErrNotInCluster) {
		cfg, err = clientcmd.NewNonInteractiveDeferredLoadingClientConfig(
			clientcmd.NewDefaultClientConfigLoadingRules(), &clientcmd.ConfigOverrides{}).ClientConfig()
	}
	if err != nil {
		return nil, err
	}
	cfg.UserAgent = "workbench-backend"
	return cfg, nil
}

// Namespace the backend works in: POD_NAMESPACE, else the pod's own.
func Namespace() string {
	if ns := os.Getenv("POD_NAMESPACE"); ns != "" {
		return ns
	}
	if b, err := os.ReadFile("/var/run/secrets/kubernetes.io/serviceaccount/namespace"); err == nil {
		return strings.TrimSpace(string(b))
	}
	return "workbench-dev"
}

func New(dyn dynamic.Interface, namespace string, log *slog.Logger) *Catalog {
	c := &Catalog{Namespace: namespace, dyn: dyn, log: log}
	c.projects, c.plans, c.workflows = c.informer(projectsGVR), c.informer(plansGVR), c.informer(workflowGVR)
	return c
}

// Unavailable is a Catalog that only reports err. The backend still starts, so it can say
// what is wrong and export data from before the custom resources.
func Unavailable(err error) *Catalog { return &Catalog{failed: err} }

func (c *Catalog) informer(gvr schema.GroupVersionResource) cache.SharedIndexInformer {
	r := c.dyn.Resource(gvr).Namespace(c.Namespace)
	inf := cache.NewSharedIndexInformer(&cache.ListWatch{
		ListWithContextFunc: func(ctx context.Context, o metav1.ListOptions) (runtime.Object, error) { return r.List(ctx, o) },
		WatchFuncWithContext: func(ctx context.Context, o metav1.ListOptions) (watch.Interface, error) {
			return r.Watch(ctx, o)
		},
	}, &unstructured.Unstructured{}, 0, cache.Indexers{})
	inf.SetWatchErrorHandlerWithContext(func(_ context.Context, _ *cache.Reflector, err error) {
		if gvr == workflowGVR {
			c.noWorkflow.Store(true)
		} else {
			c.lastErr.Store(err.Error())
		}
		c.log.Warn("watching "+gvr.Resource, "err", err)
	})
	return inf
}

// Start watches until ctx ends and calls changed after every change.
func (c *Catalog) Start(ctx context.Context, changed func()) {
	if c.failed != nil {
		return
	}
	for _, inf := range []cache.SharedIndexInformer{c.projects, c.plans, c.workflows} {
		inf.AddEventHandler(cache.ResourceEventHandlerFuncs{
			AddFunc:    func(any) { changed() },
			UpdateFunc: func(any, any) { changed() },
			DeleteFunc: func(any) { changed() },
		})
		go inf.RunWithContext(ctx)
	}
}

// Ready reports whether the lists have been read completely. The workflow is optional:
// without its CRD there is the default one.
func (c *Catalog) Ready() error {
	if c.failed != nil {
		return c.failed
	}
	if c.projects.HasSynced() && c.plans.HasSynced() && (c.workflows.HasSynced() || c.noWorkflow.Load()) {
		return nil
	}
	if msg, _ := c.lastErr.Load().(string); msg != "" {
		return errors.New(msg)
	}
	return ErrNotReady
}

func list[T any](inf cache.SharedIndexInformer, name func(T) string) []T {
	out := []T{}
	for _, o := range inf.GetStore().List() {
		var t T
		if runtime.DefaultUnstructuredConverter.FromUnstructured(o.(*unstructured.Unstructured).Object, &t) == nil {
			out = append(out, t)
		}
	}
	sort.Slice(out, func(i, j int) bool { return name(out[i]) < name(out[j]) })
	return out
}

func (c *Catalog) Projects() []SoftwareProject {
	return list(c.projects, func(p SoftwareProject) string { return strings.ToLower(p.Title()) + "\x00" + p.Name })
}

func (c *Catalog) Plans() []ReleasePlan {
	return list(c.plans, func(p ReleasePlan) string { return strings.ToLower(p.Title()) + "\x00" + p.Name })
}

// Workflow returns the configured workflow, if there is one.
func (c *Catalog) Workflow() (DevelopmentWorkflow, bool) {
	for _, w := range list(c.workflows, func(w DevelopmentWorkflow) string { return w.Name }) {
		if w.Name == WorkflowName {
			return w, true
		}
	}
	return DevelopmentWorkflow{}, false
}

func (c *Catalog) Project(name string) (SoftwareProject, bool) {
	var p SoftwareProject
	o, ok, _ := c.projects.GetStore().GetByKey(c.Namespace + "/" + name)
	if !ok {
		return p, false
	}
	err := runtime.DefaultUnstructuredConverter.FromUnstructured(o.(*unstructured.Unstructured).Object, &p)
	return p, err == nil
}

// UpdateStatus replaces the status of exactly this project (not one recreated under its name).
func (c *Catalog) UpdateStatus(ctx context.Context, p SoftwareProject, st ProjectStatus) error {
	body, err := json.Marshal(map[string]any{"metadata": map[string]any{"uid": p.UID}, "status": st})
	if err != nil {
		return err
	}
	_, err = c.dyn.Resource(projectsGVR).Namespace(c.Namespace).Patch(ctx, p.Name, types.MergePatchType, body, metav1.PatchOptions{}, "status")
	return err
}
