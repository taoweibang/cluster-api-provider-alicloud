package scope

import (
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
)

func TestMachineScopeIsControlPlane(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		labels map[string]string
		want   bool
	}{
		{
			name:   "CAPI style empty value",
			labels: map[string]string{clusterv1.MachineControlPlaneLabel: ""},
			want:   true,
		},
		{
			name:   "legacy non-empty value",
			labels: map[string]string{clusterv1.MachineControlPlaneLabel: "true"},
			want:   true,
		},
		{
			name:   "worker",
			labels: map[string]string{"cluster.x-k8s.io/deployment-name": "md-0"},
			want:   false,
		},
		{
			name:   "nil labels",
			labels: nil,
			want:   false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			m := &MachineScope{
				Machine: &clusterv1.Machine{
					ObjectMeta: metav1.ObjectMeta{Labels: tt.labels},
				},
			}
			if got := m.IsControlPlane(); got != tt.want {
				t.Fatalf("IsControlPlane() = %v, want %v", got, tt.want)
			}
		})
	}
}
