package controller

import (
	"context"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	platformv1 "github.com/lucasepe/workspace-syncer/api/v1alpha1"
	"github.com/lucasepe/workspace-syncer/internal/ownership"
	"github.com/lucasepe/workspace-syncer/internal/status"
	"github.com/lucasepe/workspace-syncer/internal/syncer"
)

// WorkspaceFinalizer keeps a Workspace around long enough to remove managed resources.
const WorkspaceFinalizer = "workspace-syncer.example.io/finalizer"

// WorkspaceReconciler reconciles Workspace custom resources.
type WorkspaceReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// Reconcile drives the Workspace toward its desired state.
func (r *WorkspaceReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx).WithValues("workspace", req.NamespacedName.String())
	logger.Info("starting reconcile")

	workspace := &platformv1.Workspace{}
	if err := r.Get(ctx, req.NamespacedName, workspace); err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}

	if !workspace.DeletionTimestamp.IsZero() {
		return r.reconcileDelete(ctx, workspace)
	}

	if err := r.ensureFinalizer(ctx, workspace); err != nil {
		return ctrl.Result{}, err
	}

	targetNamespace := ownership.TargetNamespaceFor(workspace)
	if err := r.ensureTargetNamespace(ctx, workspace, targetNamespace); err != nil {
		return r.markFailure(ctx, workspace, "TargetNamespaceError", err)
	}

	configMapSyncer := &syncer.ConfigMapSyncer{Client: r.Client}
	synced, err := configMapSyncer.Sync(ctx, workspace)
	if err != nil {
		return r.markFailure(ctx, workspace, "SyncFailed", err)
	}

	before := workspace.DeepCopy()
	status.MarkReady(workspace, synced)
	if err := r.Status().Patch(ctx, workspace, client.MergeFrom(before)); err != nil {
		return ctrl.Result{}, err
	}

	logger.Info("finished reconcile", "syncedConfigMaps", synced)
	return ctrl.Result{}, nil
}

// ensureFinalizer adds the finalizer before the controller creates managed state.
func (r *WorkspaceReconciler) ensureFinalizer(ctx context.Context, workspace *platformv1.Workspace) error {
	if controllerutil.ContainsFinalizer(workspace, WorkspaceFinalizer) {
		return nil
	}

	before := workspace.DeepCopy()
	controllerutil.AddFinalizer(workspace, WorkspaceFinalizer)
	return r.Patch(ctx, workspace, client.MergeFrom(before))
}

// reconcileDelete removes managed resources before allowing the Workspace deletion to finish.
func (r *WorkspaceReconciler) reconcileDelete(ctx context.Context, workspace *platformv1.Workspace) (ctrl.Result, error) {
	if !controllerutil.ContainsFinalizer(workspace, WorkspaceFinalizer) {
		return ctrl.Result{}, nil
	}

	configMapSyncer := &syncer.ConfigMapSyncer{Client: r.Client}
	if _, err := configMapSyncer.Sync(ctx, &platformv1.Workspace{
		ObjectMeta: workspace.ObjectMeta,
		Spec: platformv1.WorkspaceSpec{
			SourceNamespace: workspace.Spec.SourceNamespace,
			TargetNamespace: ownership.TargetNamespaceFor(workspace),
			Sync: platformv1.WorkspaceSyncSpec{
				ConfigMaps: false,
			},
		},
	}); err != nil {
		return ctrl.Result{RequeueAfter: 5 * time.Second}, err
	}

	before := workspace.DeepCopy()
	controllerutil.RemoveFinalizer(workspace, WorkspaceFinalizer)
	return ctrl.Result{}, r.Patch(ctx, workspace, client.MergeFrom(before))
}

// ensureTargetNamespace creates the managed target namespace or verifies ownership.
func (r *WorkspaceReconciler) ensureTargetNamespace(ctx context.Context, workspace *platformv1.Workspace, name string) error {
	namespace := &corev1.Namespace{}
	err := r.Get(ctx, types.NamespacedName{Name: name}, namespace)
	if apierrors.IsNotFound(err) {
		namespace = &corev1.Namespace{
			ObjectMeta: metav1.ObjectMeta{
				Name: name,
				Labels: map[string]string{
					ownership.LabelManagedBy: ownership.ManagedByValue,
					ownership.LabelWorkspace: workspace.Name,
				},
			},
		}
		return r.Create(ctx, namespace)
	}
	if err != nil {
		return err
	}

	if namespace.Labels[ownership.LabelManagedBy] == ownership.ManagedByValue {
		return nil
	}

	return fmt.Errorf("target namespace %q exists but is not managed by workspace-syncer", name)
}

// markFailure records a user-visible failure condition and asks controller-runtime to retry later.
func (r *WorkspaceReconciler) markFailure(ctx context.Context, workspace *platformv1.Workspace, reason string, err error) (ctrl.Result, error) {
	before := workspace.DeepCopy()
	status.MarkNotReady(workspace, reason, err.Error())
	patchErr := r.Status().Patch(ctx, workspace, client.MergeFrom(before))
	if patchErr != nil {
		return ctrl.Result{}, patchErr
	}
	return ctrl.Result{RequeueAfter: 10 * time.Second}, nil
}

// SetupWithManager wires the reconciler into controller-runtime.
func (r *WorkspaceReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&platformv1.Workspace{}).
		Owns(&corev1.Namespace{}).
		Watches(&corev1.ConfigMap{}, handler.EnqueueRequestsFromMapFunc(r.requestsForSourceConfigMap)).
		Complete(r)
}

// requestsForSourceConfigMap maps source ConfigMap events back to interested Workspaces.
func (r *WorkspaceReconciler) requestsForSourceConfigMap(ctx context.Context, obj client.Object) []reconcile.Request {
	var workspaces platformv1.WorkspaceList
	if err := r.List(ctx, &workspaces); err != nil {
		return nil
	}

	requests := make([]reconcile.Request, 0, len(workspaces.Items))
	for i := range workspaces.Items {
		workspace := &workspaces.Items[i]
		if workspace.Spec.SourceNamespace != obj.GetNamespace() || !workspace.Spec.Sync.ConfigMaps {
			continue
		}
		requests = append(requests, reconcile.Request{
			NamespacedName: types.NamespacedName{Name: workspace.Name},
		})
	}

	return requests
}
