/*
Copyright 2025.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controller

import (
	"context"
	"fmt"
	"strings"

	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/thavlik/thumby-operator/api/v1alpha1"
	cachev1alpha1 "github.com/thavlik/thumby-operator/api/v1alpha1"
)

// JobReconciler reconciles a Job object
type JobReconciler struct {
	client.Client
	Scheme          *runtime.Scheme
	Image           string
	ImagePullSecret string
	Namespace       string
}

func (r *JobReconciler) podSpec(job *v1alpha1.Job) *v1.Pod {
	outputPath := fmt.Sprintf("/shared/output.%s", job.Spec.Thumbnail.Format)
	command := []string{
		"referencery",
		"render",
		"--output", outputPath,
	}
	if p := job.Spec.Thumbnail.Page; p != 0 {
		command = append(command, "--page", fmt.Sprintf("%d", p))
	}
	if w := job.Spec.Thumbnail.Width; w != 0 {
		command = append(command, "--width", fmt.Sprintf("%d", w))
	}
	if h := job.Spec.Thumbnail.Height; h != 0 {
		command = append(command, "--height", fmt.Sprintf("%d", h))
	}
	command = append(command,
		fmt.Sprintf("/shared/%s", job.Spec.Thumbnail.Path))
	redisCommand := fmt.Sprintf(
		"cat %s | redis-cli -h $REDIS_HOST -p $REDIS_PORT -u $REDIS_USERNAME -a $REDIS_PASSWORD set $REDIS_KEY -",
		outputPath,
	)
	command = []string{
		"bash",
		"-c",
		strings.Join(command, " ") + "&&" + redisCommand,
	}
	env := []v1.EnvVar{
		{
			Name: "REDIS_HOST",
			ValueFrom: &v1.EnvVarSource{
				SecretKeyRef: &v1.SecretKeySelector{
					LocalObjectReference: v1.LocalObjectReference{
						Name: job.Spec.Redis.Secret,
					},
					Key: "host",
				},
			},
		},
		{
			Name: "REDIS_PORT",
			ValueFrom: &v1.EnvVarSource{
				SecretKeyRef: &v1.SecretKeySelector{
					LocalObjectReference: v1.LocalObjectReference{
						Name: job.Spec.Redis.Secret,
					},
					Key: "port",
				},
			},
		},
		{
			Name: "REDIS_USERNAME",
			ValueFrom: &v1.EnvVarSource{
				SecretKeyRef: &v1.SecretKeySelector{
					LocalObjectReference: v1.LocalObjectReference{
						Name: job.Spec.Redis.Secret,
					},
					Key: "username",
				},
			},
		},
		{
			Name: "REDIS_PASSWORD",
			ValueFrom: &v1.EnvVarSource{
				SecretKeyRef: &v1.SecretKeySelector{
					LocalObjectReference: v1.LocalObjectReference{
						Name: job.Spec.Redis.Secret,
					},
					Key: "password",
				},
			},
		},
		{
			Name:  "REDIS_KEY",
			Value: job.Spec.Redis.Key,
		},
	}
	if h := job.Spec.Thumbnail.Highlight; h != "" {
		env = append(env, v1.EnvVar{Name: "HIGHLIGHT", Value: h})
	}
	var imagePullSecrets []v1.LocalObjectReference
	if r.ImagePullSecret != "" {
		imagePullSecrets = append(imagePullSecrets,
			v1.LocalObjectReference{Name: r.ImagePullSecret})
	}
	pod := &v1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      job.Name,
			Namespace: job.Namespace,
		},
		Spec: v1.PodSpec{
			ImagePullSecrets: imagePullSecrets,
			RestartPolicy:    v1.RestartPolicyNever,
			Volumes: []v1.Volume{
				{
					Name: "shared-data",
					VolumeSource: v1.VolumeSource{
						EmptyDir: &v1.EmptyDirVolumeSource{},
					},
				},
			},
			InitContainers: []v1.Container{
				{
					Name:  "awscli",
					Image: "amazon/aws-cli:latest",
					Command: []string{
						"sh",
						"-c",
						fmt.Sprintf(
							"aws s3 cp s3://%s/%s /shared/%s && chmod 666 /shared/%s",
							job.Spec.S3.Bucket,
							job.Spec.Thumbnail.Path,
							job.Spec.Thumbnail.Path,
							job.Spec.Thumbnail.Path,
						),
					},
					Env: []v1.EnvVar{
						{
							Name: "AWS_ACCESS_KEY_ID",
							ValueFrom: &v1.EnvVarSource{
								SecretKeyRef: &v1.SecretKeySelector{
									LocalObjectReference: v1.LocalObjectReference{
										Name: job.Spec.S3.Secret,
									},
									Key: "access_key_id",
								},
							},
						},
						{
							Name: "AWS_SECRET_ACCESS_KEY",
							ValueFrom: &v1.EnvVarSource{
								SecretKeyRef: &v1.SecretKeySelector{
									LocalObjectReference: v1.LocalObjectReference{
										Name: job.Spec.S3.Secret,
									},
									Key: "secret_access_key",
								},
							},
						},
						{
							Name:  "AWS_DEFAULT_REGION",
							Value: job.Spec.S3.Region,
						},
						{
							Name:  "AWS_ENDPOINT_URL_S3",
							Value: job.Spec.S3.Endpoint,
						},
					},
					VolumeMounts: []v1.VolumeMount{
						{
							Name:      "shared-data",
							MountPath: "/shared",
						},
					},
					ImagePullPolicy: v1.PullIfNotPresent,
				},
			},
			Containers: []v1.Container{
				{
					Name:    "render",
					Image:   r.Image,
					Command: command,
					Env:     env,
					VolumeMounts: []v1.VolumeMount{
						{
							Name:      "shared-data",
							MountPath: "/shared",
						},
					},
					ImagePullPolicy: v1.PullAlways,
				},
			},
		},
	}
	if err := ctrl.SetControllerReference(job, pod, r.Scheme); err != nil {
		panic(err)
	}
	return pod
}

// +kubebuilder:rbac:groups=cache.beebs.dev,resources=jobs,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=cache.beebs.dev,resources=jobs/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=cache.beebs.dev,resources=jobs/finalizers,verbs=update

// Reconcile is part of the main kubernetes reconciliation loop which aims to
// move the current state of the cluster closer to the desired state.
// TODO(user): Modify the Reconcile function to compare the state specified by
// the Job object against the actual cluster state, and then
// perform operations to make the cluster state reflect the state specified by
// the user.
//
// For more details, check Reconcile and its Result here:
// - https://pkg.go.dev/sigs.k8s.io/controller-runtime@v0.21.0/pkg/reconcile
func (r *JobReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	_ = logf.FromContext(ctx)
	var job cachev1alpha1.Job
	if err := r.Get(ctx, req.NamespacedName, &job); err != nil {
		if errors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		logf.FromContext(ctx).Error(err, "unable to fetch Job")
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	if job.Status.Phase == "" {
		job.Status.Phase = cachev1alpha1.JobPending
		if err := r.Status().Update(ctx, &job); err != nil {
			logf.FromContext(ctx).Error(err, "unable to update Job status")
			return ctrl.Result{}, err
		}
		return ctrl.Result{}, nil
	}
	pod := new(v1.Pod)
	if err := r.Get(ctx, req.NamespacedName, pod); errors.IsNotFound(err) {
		if err := r.Create(ctx, r.podSpec(&job)); err != nil {
			logf.FromContext(ctx).Error(err, "unable to create Pod")
			return ctrl.Result{}, err
		}
		return ctrl.Result{}, nil
	} else if err != nil {
		return ctrl.Result{}, err
	}
	switch pod.Status.Phase {
	case v1.PodPending:
		job.Status.Phase = cachev1alpha1.JobPending
		if err := r.Status().Update(ctx, &job); err != nil {
			logf.FromContext(ctx).Error(err, "unable to update Job status")
			return ctrl.Result{}, err
		}
	case v1.PodRunning:
		job.Status.Phase = cachev1alpha1.JobRunning
		if err := r.Status().Update(ctx, &job); err != nil {
			logf.FromContext(ctx).Error(err, "unable to update Job status")
			return ctrl.Result{}, err
		}
		return ctrl.Result{}, nil
	case v1.PodSucceeded:
		job.Status.Phase = cachev1alpha1.JobSucceeded
		if err := r.Status().Update(ctx, &job); err != nil {
			logf.FromContext(ctx).Error(err, "unable to update Job status")
			return ctrl.Result{}, err
		}
		if err := r.Delete(ctx, pod); err != nil {
			logf.FromContext(ctx).Error(err, "unable to delete Pod")
			return ctrl.Result{}, err
		}
		return ctrl.Result{}, nil
	case v1.PodFailed:
		job.Status.Phase = cachev1alpha1.JobFailed
		job.Status.Error = pod.Status.Reason
		if err := r.Status().Update(ctx, &job); err != nil {
			logf.FromContext(ctx).Error(err, "unable to update Job status")
			return ctrl.Result{}, err
		}
		return ctrl.Result{}, nil
	default:
		job.Status.Phase = cachev1alpha1.JobFailed
		job.Status.Error = fmt.Sprintf("unexpected pod phase: %s", pod.Status.Phase)
		if err := r.Status().Update(ctx, &job); err != nil {
			logf.FromContext(ctx).Error(err, "unable to update Job status")
			return ctrl.Result{}, err
		}
	}
	return ctrl.Result{}, nil
}

// SetupWithManager sets up the controller with the Manager.
func (r *JobReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&cachev1alpha1.Job{}).
		Named("job").
		Complete(r)
}
