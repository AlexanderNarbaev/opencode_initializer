// Package v1alpha1 is the first version of the API of the operator.
//
// The group of the resources of the operator is the domain of the
// project, and the version of the API is the first one.
package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// GroupVersion is the group and the version of the API.
var GroupVersion = schema.GroupVersion{Group: "aipdlc.opencode-initializer.dev", Version: "v1alpha1"}

// SchemeGroupVersion is the group and the version of the API, as the
// runtime of the cluster wants it.
var SchemeGroupVersion = GroupVersion

// Resource takes an unqualified resource and returns a group-qualified
// one.
func Resource(resource string) schema.GroupResource {
	return GroupVersion.WithResource(resource).GroupResource()
}

// Kind takes an unqualified kind and returns a group-qualified one.
func Kind(kind string) schema.GroupKind {
	return GroupVersion.WithKind(kind).GroupKind()
}

// knownTypes is the list of the kinds of the API.
var knownTypes = []runtime.Object{
	&Task{}, &TaskList{},
	&Incident{}, &IncidentList{},
	&Lesson{}, &LessonList{},
}

var _ = metav1.AddToGroupVersion
