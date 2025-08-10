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

package v1alpha1

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// EDIT THIS FILE!  THIS IS SCAFFOLDING FOR YOU TO OWN!
// NOTE: json tags are required.  Any new fields you add must have json tags for the fields to be serialized.

type JobThumbnailSpec struct {
	Path      string `json:"path"`
	Page      int    `json:"page,omitempty"`
	Highlight string `json:"highlight,omitempty"`
	Width     int    `json:"width,omitempty"`
	Height    int    `json:"height,omitempty"`
	Format    string `json:"format,omitempty"`
}

func (ts *JobThumbnailSpec) Name() string {
	// calculate md5 of highlight text
	var hash string
	if ts.Highlight != "" {
		h := md5.New()
		h.Write([]byte(ts.Highlight))
		hash = hex.EncodeToString(h.Sum(nil))
	}
	name := fmt.Sprintf(
		"%s-%d-%dx%d-%s",
		ts.Path,
		ts.Page,
		ts.Width,
		ts.Height,
		ts.Format,
	)
	if hash != "" {
		name = fmt.Sprintf("%s-%s", name, hash)
	}
	return name
}

type JobS3Spec struct {
	Bucket   string `json:"bucket"`
	Key      string `json:"key,omitempty"`
	Region   string `json:"region,omitempty"`
	Endpoint string `json:"endpoint,omitempty"`
	Secret   string `json:"secret,omitempty"`
}

type JobRedisSpec struct {
	Key    string `json:"key"`
	Secret string `json:"secret"`
}

// JobSpec defines the desired state of Job.
type JobSpec struct {
	Thumbnail JobThumbnailSpec `json:"thumbnail"`
	S3        JobS3Spec        `json:"s3"`
	Redis     JobRedisSpec     `json:"redis"`
}

type JobPhase string

const (
	JobPending   JobPhase = "Pending"
	JobRunning   JobPhase = "Running"
	JobFailed    JobPhase = "Failed"
	JobSucceeded JobPhase = "Succeeded"
)

// JobStatus defines the observed state of Job.
type JobStatus struct {
	Phase       JobPhase `json:"phase,omitempty"`
	StartedAt   string   `json:"startedAt,omitempty"`
	CompletedAt string   `json:"completedAt,omitempty"`
	FailedAt    string   `json:"failedAt,omitempty"`
	Error       string   `json:"error,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status

// Job is the Schema for the jobs API.
type Job struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   JobSpec   `json:"spec,omitempty"`
	Status JobStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// JobList contains a list of Job.
type JobList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Job `json:"items"`
}

func init() {
	SchemeBuilder.Register(&Job{}, &JobList{})
}
