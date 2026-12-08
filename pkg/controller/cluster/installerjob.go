package cluster

import (
	"path"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	clusterv1alpha1 "github.com/openshift/test-harness-operator/pkg/api/cluster/v1alpha1"
)

const (
	finalizer    = "cluster.harness.testharness.io/destroy"
	clusterLabel = "harness.testharness.io/cluster"

	installDir            = "/install"
	installConfigDir      = "/install-config"
	credsDir              = "/credentials"
	installConfigFilename = "install-config.yaml"
	installVolumeSize     = "1Gi"
)

func installConfigName(clusterName string) string {
	return clusterName + "-install-config"
}

func createJobName(clusterName string) string {
	return clusterName + "-create"
}

func destroyJobName(clusterName string) string {
	return clusterName + "-destroy"
}

func installVolumeName(clusterName string) string {
	return clusterName + "-install"
}

func clusterLabels(clusterName string) map[string]string {
	return map[string]string{clusterLabel: clusterName}
}

// installVolume keeps the installer directory for both jobs. metadata.json and the
// rest of the install state have to still be there when destroy runs.
func installVolume(cluster *clusterv1alpha1.Cluster) *corev1.PersistentVolumeClaim {
	return &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{
			Name:      installVolumeName(cluster.Name),
			Namespace: cluster.Namespace,
			Labels:    clusterLabels(cluster.Name),
		},
		Spec: corev1.PersistentVolumeClaimSpec{
			AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
			Resources: corev1.VolumeResourceRequirements{
				Requests: corev1.ResourceList{
					corev1.ResourceStorage: resource.MustParse(installVolumeSize),
				},
			},
		},
	}
}

func createJob(cluster *clusterv1alpha1.Cluster) *batchv1.Job {
	return &batchv1.Job{
		ObjectMeta: jobObjectMeta(cluster, createJobName(cluster.Name)),
		Spec: batchv1.JobSpec{
			BackoffLimit: new(int32(0)),
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: clusterLabels(cluster.Name)},
				Spec: corev1.PodSpec{
					RestartPolicy:                corev1.RestartPolicyNever,
					AutomountServiceAccountToken: new(false),
					InitContainers:               []corev1.Container{copyInstallConfigContainer(cluster.Spec.InstallerImage)},
					Containers:                   []corev1.Container{installerContainer(cluster, "create")},
					Volumes:                      append(installerVolumes(cluster), installConfigVolume(cluster)),
				},
			},
		},
	}
}

func destroyJob(cluster *clusterv1alpha1.Cluster) *batchv1.Job {
	return &batchv1.Job{
		ObjectMeta: jobObjectMeta(cluster, destroyJobName(cluster.Name)),
		Spec: batchv1.JobSpec{
			BackoffLimit: new(int32(5)),
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: clusterLabels(cluster.Name)},
				Spec: corev1.PodSpec{
					RestartPolicy:                corev1.RestartPolicyNever,
					AutomountServiceAccountToken: new(false),
					Containers:                   []corev1.Container{installerContainer(cluster, "destroy")},
					Volumes:                      installerVolumes(cluster),
				},
			},
		},
	}
}

func jobObjectMeta(cluster *clusterv1alpha1.Cluster, name string) metav1.ObjectMeta {
	return metav1.ObjectMeta{
		Name:      name,
		Namespace: cluster.Namespace,
		Labels:    clusterLabels(cluster.Name),
	}
}

func installerContainer(cluster *clusterv1alpha1.Cluster, action string) corev1.Container {
	return corev1.Container{
		Name:    "installer",
		Image:   cluster.Spec.InstallerImage,
		Command: []string{"openshift-install", action, "cluster", "--dir", installDir},
		EnvFrom: []corev1.EnvFromSource{{
			SecretRef: &corev1.SecretEnvSource{
				LocalObjectReference: cluster.Spec.CredentialsSecretRef,
			},
		}},
		VolumeMounts: []corev1.VolumeMount{
			{Name: "install", MountPath: installDir},
			{Name: "credentials", MountPath: credsDir, ReadOnly: true},
		},
	}
}

// copyInstallConfigContainer copies install-config.yaml onto the install volume.
// openshift-install deletes that file after reading it, and a file mount cannot be removed.
func copyInstallConfigContainer(image string) corev1.Container {
	return corev1.Container{
		Name:    "copy-install-config",
		Image:   image,
		Command: []string{"/bin/sh", "-c", "cp " + path.Join(installConfigDir, installConfigFilename) + " " + path.Join(installDir, installConfigFilename)},
		VolumeMounts: []corev1.VolumeMount{
			{Name: "install", MountPath: installDir},
			{Name: "install-config", MountPath: installConfigDir, ReadOnly: true},
		},
	}
}

func installConfigVolume(cluster *clusterv1alpha1.Cluster) corev1.Volume {
	return corev1.Volume{
		Name: "install-config",
		VolumeSource: corev1.VolumeSource{
			ConfigMap: &corev1.ConfigMapVolumeSource{
				LocalObjectReference: corev1.LocalObjectReference{Name: installConfigName(cluster.Name)},
			},
		},
	}
}

func installerVolumes(cluster *clusterv1alpha1.Cluster) []corev1.Volume {
	return []corev1.Volume{
		{
			Name: "install",
			VolumeSource: corev1.VolumeSource{
				PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
					ClaimName: installVolumeName(cluster.Name),
				},
			},
		},
		{
			Name: "credentials",
			VolumeSource: corev1.VolumeSource{
				Secret: &corev1.SecretVolumeSource{
					SecretName: cluster.Spec.CredentialsSecretRef.Name,
				},
			},
		},
	}
}
