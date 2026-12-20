package kube

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/workload"
	dataplanesapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/api"
)

const pullSecret = "s3cret-token" // pragma: allowlist secret

func authedSpec(image string) workload.Spec {
	s := testSpec()
	s.Image = image
	s.PullAuth = &dataplanesapi.RegistryAuth{Registry: dataplanesapi.RegistryHost(image), Username: "bot", Password: pullSecret}
	return s
}

func TestACredentialRidesAPullSecretOfTheWorkloadsOwn(t *testing.T) {
	cfg := testConfig(workload.IsolationStandard)
	cfg.InstancePod.ImagePullSecrets = []string{"host-pull"}
	ctx := context.Background()
	for image, key := range map[string]string{"ghcr.io/acme/server:1": "ghcr.io", "acme/server:1": "https://index.docker.io/v1/"} {
		b, cs := testBackend(t, cfg)
		if _, err := b.Create(ctx, authedSpec(image)); err != nil {
			t.Fatal(err)
		}
		name := "mcp-" + testInstanceID
		sec, err := cs.CoreV1().Secrets(testNamespace).Get(ctx, name+"-pull", metav1.GetOptions{})
		if err != nil || sec.Type != corev1.SecretTypeDockerConfigJson {
			t.Fatalf("%s: pull secret %+v, %v", image, sec, err)
		}
		var cfgJSON struct {
			Auths map[string]map[string]string `json:"auths"`
		}
		if err := json.Unmarshal(sec.Data[corev1.DockerConfigJsonKey], &cfgJSON); err != nil {
			t.Fatal(err)
		}
		entry := cfgJSON.Auths[key]
		if entry["username"] != "bot" || entry["password"] != pullSecret || // pragma: allowlist secret
			entry["auth"] != base64.StdEncoding.EncodeToString([]byte("bot:"+pullSecret)) || len(cfgJSON.Auths) != 1 {
			t.Fatalf("%s: auths %v", image, cfgJSON.Auths)
		}
		d, _ := cs.AppsV1().Deployments(testNamespace).Get(ctx, name, metav1.GetOptions{})
		got := d.Spec.Template.Spec.ImagePullSecrets
		if len(got) != 2 || got[0].Name != "host-pull" || got[1].Name != name+"-pull" {
			t.Fatalf("%s: pod pull secrets %v", image, got)
		}
		env, _ := cs.CoreV1().Secrets(testNamespace).Get(ctx, name, metav1.GetOptions{})
		for k, v := range env.Data {
			if strings.Contains(string(v), pullSecret) {
				t.Fatalf("%s: the credential reached the workload's environment as %s", image, k)
			}
		}
		if err := b.Delete(ctx, testInstanceID); err != nil {
			t.Fatal(err)
		}
		if list, _ := cs.CoreV1().Secrets(testNamespace).List(ctx, metav1.ListOptions{}); len(list.Items) != 0 {
			t.Fatalf("%s: secrets outlived the workload: %d", image, len(list.Items))
		}
	}
}

func TestAWorkloadWithoutACredentialGetsNoPullSecret(t *testing.T) {
	b, cs := testBackend(t, testConfig(workload.IsolationStandard))
	ctx := context.Background()
	if _, err := b.Create(ctx, testSpec()); err != nil {
		t.Fatal(err)
	}
	if list, _ := cs.CoreV1().Secrets(testNamespace).List(ctx, metav1.ListOptions{}); len(list.Items) != 1 {
		t.Fatalf("secrets: %d", len(list.Items))
	}
	d, _ := cs.AppsV1().Deployments(testNamespace).Get(ctx, "mcp-"+testInstanceID, metav1.GetOptions{})
	if len(d.Spec.Template.Spec.ImagePullSecrets) != 0 {
		t.Fatalf("pod pull secrets %v", d.Spec.Template.Spec.ImagePullSecrets)
	}
}

func withImage(image string, pullSecrets ...string) func(*corev1.Pod) {
	return func(p *corev1.Pod) {
		p.Spec.Containers = []corev1.Container{{Name: serverContainerName, Image: image}}
		for _, s := range pullSecrets {
			p.Spec.ImagePullSecrets = append(p.Spec.ImagePullSecrets, corev1.LocalObjectReference{Name: s})
		}
	}
}

func TestARefusedPullStopsTheWorkloadNamingTheRegistry(t *testing.T) {
	refused := `failed to pull and unpack image "ghcr.io/acme/server:1": failed to resolve reference: 401 Unauthorized`
	for name, c := range map[string]corev1.ContainerStatus{
		"first failure": {State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "ErrImagePull", Message: refused}}},
		"backing off":   {State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "ImagePullBackOff", Message: "Back-off pulling image: " + refused}}},
	} {
		st := crashStatus(t, c, nil, withImage("ghcr.io/acme/server:1", "mcp-inst-pull"))
		if st.Status != workload.StatusStopped || !strings.Contains(st.Message, "registry ghcr.io refused the workspace's credential") {
			t.Fatalf("%s: status %q message %q", name, st.Status, st.Message)
		}
	}
	anonymous := crashStatus(t, corev1.ContainerStatus{State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{
		Reason: "ErrImagePull", Message: refused}}}, nil, withImage("ghcr.io/acme/server:1"))
	if anonymous.Status != workload.StatusStopped || !strings.Contains(anonymous.Message, "registry ghcr.io refused to let this host pull") {
		t.Fatalf("anonymous: status %q message %q", anonymous.Status, anonymous.Message)
	}
	slow := crashStatus(t, corev1.ContainerStatus{State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{
		Reason: "ErrImagePull", Message: "dial tcp: i/o timeout"}}}, nil, withImage("ghcr.io/acme/server:1"))
	if slow.Status != workload.StatusStarting {
		t.Fatalf("a pull that may still succeed stopped the workload: %+v", slow)
	}
}
