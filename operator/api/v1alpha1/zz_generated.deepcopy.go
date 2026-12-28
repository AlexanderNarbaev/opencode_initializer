// Code in this file is written by hand and not by a generator.
//
// The generator of the deep copies of the types of the API is a program
// that has to be run over the tree, and the program is not here. The
// copies are written by hand, and the gate of the build says when they
// are out of step with the types: a type that is added and a copy that
// is not written does not compile.

package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// DeepCopyInto copies the receiver into the given object.
func (in *TaskSpec) DeepCopyInto(out *TaskSpec) {
	*out = *in
	if in.DependsOn != nil {
		out.DependsOn = make([]string, len(in.DependsOn))
		copy(out.DependsOn, in.DependsOn)
	}
	if in.Acceptance != nil {
		out.Acceptance = make([]string, len(in.Acceptance))
		copy(out.Acceptance, in.Acceptance)
	}
	if in.Criteria != nil {
		out.Criteria = make([]AcceptanceCriterion, len(in.Criteria))
		copy(out.Criteria, in.Criteria)
		for i, criterion := range in.Criteria {
			if criterion.EvidenceRefs != nil {
				out.Criteria[i].EvidenceRefs = append([]string{}, criterion.EvidenceRefs...)
			}
		}
	}
	if in.Artifacts != nil {
		out.Artifacts = make([]string, len(in.Artifacts))
		copy(out.Artifacts, in.Artifacts)
	}
	if in.Command != nil {
		out.Command = make([]string, len(in.Command))
		copy(out.Command, in.Command)
	}
	if in.Checks != nil {
		out.Checks = make([]string, len(in.Checks))
		copy(out.Checks, in.Checks)
	}
	if in.Labels != nil {
		out.Labels = make([]string, len(in.Labels))
		copy(out.Labels, in.Labels)
	}
}

// DeepCopy copies the receiver.
func (in *TaskSpec) DeepCopy() *TaskSpec {
	if in == nil {
		return nil
	}
	out := new(TaskSpec)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyInto copies the receiver into the given object.
func (in *TaskStatus) DeepCopyInto(out *TaskStatus) {
	*out = *in
	if in.Artifacts != nil {
		out.Artifacts = make([]string, len(in.Artifacts))
		copy(out.Artifacts, in.Artifacts)
	}
	if in.Checks != nil {
		out.Checks = make([]CheckResult, len(in.Checks))
		copy(out.Checks, in.Checks)
	}
	if in.StartedAt != nil {
		value := in.StartedAt.DeepCopy()
		out.StartedAt = value
	}
	if in.FinishedAt != nil {
		value := in.FinishedAt.DeepCopy()
		out.FinishedAt = value
	}
}

// DeepCopy copies the receiver.
func (in *TaskStatus) DeepCopy() *TaskStatus {
	if in == nil {
		return nil
	}
	out := new(TaskStatus)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyInto copies the receiver into the given object.
func (in *Task) DeepCopyInto(out *Task) {
	*out = *in
	out.TypeMeta = in.TypeMeta
	in.ObjectMeta.DeepCopyInto(&out.ObjectMeta)
	in.Spec.DeepCopyInto(&out.Spec)
	in.Status.DeepCopyInto(&out.Status)
}

// DeepCopy copies the receiver.
func (in *Task) DeepCopy() *Task {
	if in == nil {
		return nil
	}
	out := new(Task)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyObject copies the receiver as an object of the runtime.
func (in *Task) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// DeepCopyInto copies the receiver into the given object.
func (in *TaskList) DeepCopyInto(out *TaskList) {
	*out = *in
	out.TypeMeta = in.TypeMeta
	in.ListMeta.DeepCopyInto(&out.ListMeta)
	if in.Items != nil {
		out.Items = make([]Task, len(in.Items))
		for i := range in.Items {
			in.Items[i].DeepCopyInto(&out.Items[i])
		}
	}
}

// DeepCopy copies the receiver.
func (in *TaskList) DeepCopy() *TaskList {
	if in == nil {
		return nil
	}
	out := new(TaskList)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyObject copies the receiver as an object of the runtime.
func (in *TaskList) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// DeepCopyInto copies the receiver into the given object.
func (in *IncidentSpec) DeepCopyInto(out *IncidentSpec) {
	*out = *in
}

// DeepCopy copies the receiver.
func (in *IncidentSpec) DeepCopy() *IncidentSpec {
	if in == nil {
		return nil
	}
	out := new(IncidentSpec)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyInto copies the receiver into the given object.
func (in *IncidentStatus) DeepCopyInto(out *IncidentStatus) {
	*out = *in
	if in.LessonRefs != nil {
		out.LessonRefs = make([]string, len(in.LessonRefs))
		copy(out.LessonRefs, in.LessonRefs)
	}
}

// DeepCopy copies the receiver.
func (in *IncidentStatus) DeepCopy() *IncidentStatus {
	if in == nil {
		return nil
	}
	out := new(IncidentStatus)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyInto copies the receiver into the given object.
func (in *Incident) DeepCopyInto(out *Incident) {
	*out = *in
	out.TypeMeta = in.TypeMeta
	in.ObjectMeta.DeepCopyInto(&out.ObjectMeta)
	out.Spec = in.Spec
	in.Status.DeepCopyInto(&out.Status)
}

// DeepCopy copies the receiver.
func (in *Incident) DeepCopy() *Incident {
	if in == nil {
		return nil
	}
	out := new(Incident)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyObject copies the receiver as an object of the runtime.
func (in *Incident) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// DeepCopyInto copies the receiver into the given object.
func (in *IncidentList) DeepCopyInto(out *IncidentList) {
	*out = *in
	out.TypeMeta = in.TypeMeta
	in.ListMeta.DeepCopyInto(&out.ListMeta)
	if in.Items != nil {
		out.Items = make([]Incident, len(in.Items))
		for i := range in.Items {
			in.Items[i].DeepCopyInto(&out.Items[i])
		}
	}
}

// DeepCopy copies the receiver.
func (in *IncidentList) DeepCopy() *IncidentList {
	if in == nil {
		return nil
	}
	out := new(IncidentList)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyObject copies the receiver as an object of the runtime.
func (in *IncidentList) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// DeepCopyInto copies the receiver into the given object.
func (in *LessonSpec) DeepCopyInto(out *LessonSpec) {
	*out = *in
	if in.AppliesTo != nil {
		out.AppliesTo = make([]string, len(in.AppliesTo))
		copy(out.AppliesTo, in.AppliesTo)
	}
	if in.Checklist != nil {
		out.Checklist = make([]string, len(in.Checklist))
		copy(out.Checklist, in.Checklist)
	}
	if in.Rules != nil {
		out.Rules = make([]string, len(in.Rules))
		copy(out.Rules, in.Rules)
	}
}

// DeepCopy copies the receiver.
func (in *LessonSpec) DeepCopy() *LessonSpec {
	if in == nil {
		return nil
	}
	out := new(LessonSpec)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyInto copies the receiver into the given object.
func (in *LessonStatus) DeepCopyInto(out *LessonStatus) {
	*out = *in
	if in.ApprovedAt != nil {
		value := in.ApprovedAt.DeepCopy()
		out.ApprovedAt = value
	}
}

// DeepCopy copies the receiver.
func (in *LessonStatus) DeepCopy() *LessonStatus {
	if in == nil {
		return nil
	}
	out := new(LessonStatus)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyInto copies the receiver into the given object.
func (in *Lesson) DeepCopyInto(out *Lesson) {
	*out = *in
	out.TypeMeta = in.TypeMeta
	in.ObjectMeta.DeepCopyInto(&out.ObjectMeta)
	in.Spec.DeepCopyInto(&out.Spec)
	in.Status.DeepCopyInto(&out.Status)
}

// DeepCopy copies the receiver.
func (in *Lesson) DeepCopy() *Lesson {
	if in == nil {
		return nil
	}
	out := new(Lesson)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyObject copies the receiver as an object of the runtime.
func (in *Lesson) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// DeepCopyInto copies the receiver into the given object.
func (in *LessonList) DeepCopyInto(out *LessonList) {
	*out = *in
	out.TypeMeta = in.TypeMeta
	in.ListMeta.DeepCopyInto(&out.ListMeta)
	if in.Items != nil {
		out.Items = make([]Lesson, len(in.Items))
		for i := range in.Items {
			in.Items[i].DeepCopyInto(&out.Items[i])
		}
	}
}

// DeepCopy copies the receiver.
func (in *LessonList) DeepCopy() *LessonList {
	if in == nil {
		return nil
	}
	out := new(LessonList)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyObject copies the receiver as an object of the runtime.
func (in *LessonList) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// DeepCopyInto copies the receiver into the given object.
func (in *TaskStatusKind) DeepCopyInto(out *TaskStatusKind) {
	*out = *in
	out.TypeMeta = in.TypeMeta
}

// DeepCopy copies the receiver.
func (in *TaskStatusKind) DeepCopy() *TaskStatusKind {
	if in == nil {
		return nil
	}
	out := new(TaskStatusKind)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyObject copies the receiver as an object of the runtime.
func (in *TaskStatusKind) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// DeepCopyInto copies the receiver into the given object.
func (in *IncidentStatusKind) DeepCopyInto(out *IncidentStatusKind) {
	*out = *in
	out.TypeMeta = in.TypeMeta
}

// DeepCopy copies the receiver.
func (in *IncidentStatusKind) DeepCopy() *IncidentStatusKind {
	if in == nil {
		return nil
	}
	out := new(IncidentStatusKind)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyObject copies the receiver as an object of the runtime.
func (in *IncidentStatusKind) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// DeepCopyInto copies the receiver into the given object.
func (in *LessonStatusKind) DeepCopyInto(out *LessonStatusKind) {
	*out = *in
	out.TypeMeta = in.TypeMeta
}

// DeepCopy copies the receiver.
func (in *LessonStatusKind) DeepCopy() *LessonStatusKind {
	if in == nil {
		return nil
	}
	out := new(LessonStatusKind)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyObject copies the receiver as an object of the runtime.
func (in *LessonStatusKind) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// SchemeBuilder adds the types of the operator to a scheme.
var SchemeBuilder = runtime.NewSchemeBuilder(addKnownTypes)

// AddToScheme adds the types of the operator to a scheme.
var AddToScheme = SchemeBuilder.AddToScheme

// addKnownTypes adds the types of the operator to a scheme.
func addKnownTypes(scheme *runtime.Scheme) error {
	scheme.AddKnownTypes(SchemeGroupVersion,
		&Task{}, &TaskList{}, &TaskStatusKind{},
		&Incident{}, &IncidentList{}, &IncidentStatusKind{},
		&Lesson{}, &LessonList{}, &LessonStatusKind{},
	)
	// The meta of the objects of the group.
	//
	// Without it the cluster cannot turn a request of a list into the
	// group of the list, and the controller says that the request is not
	// suitable — and it says it about every task of the machine.
	metav1.AddToGroupVersion(scheme, SchemeGroupVersion)
	return nil
}
