{{/*
Expand the name of the chart.
*/}}
{{- define "capali.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Fully qualified app name (used as resource name prefix).
Mirrors the kustomize namePrefix "capali-" behavior.
*/}}
{{- define "capali.fullname" -}}
{{- if .Values.fullnameOverride }}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- $name := default .Chart.Name .Values.nameOverride }}
{{- if contains $name .Release.Name }}
{{- .Release.Name | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" }}
{{- end }}
{{- end }}
{{- end }}

{{/*
Chart label value.
*/}}
{{- define "capali.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Common labels applied to every resource.
*/}}
{{- define "capali.labels" -}}
helm.sh/chart: {{ include "capali.chart" . }}
{{ include "capali.selectorLabels" . }}
{{- if .Chart.AppVersion }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
{{- end }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
cluster.x-k8s.io/provider: infrastructure-alicloud
{{- end }}

{{/*
Selector labels used in Deployment matchLabels and Service selectors.
*/}}
{{- define "capali.selectorLabels" -}}
app.kubernetes.io/name: {{ include "capali.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
control-plane: capali-controller-manager
{{- end }}

{{/*
Controller manager ServiceAccount name.
*/}}
{{- define "capali.serviceAccountName" -}}
{{ include "capali.fullname" . }}-controller-manager
{{- end }}

{{/*
Webhook service name (used by cert-manager DNS names and webhook configs).
*/}}
{{- define "capali.webhookServiceName" -}}
{{ include "capali.fullname" . }}-webhook-service
{{- end }}

{{/*
Webhook TLS certificate secret name.
*/}}
{{- define "capali.webhookCertSecretName" -}}
{{ include "capali.webhookServiceName" . }}-cert
{{- end }}

{{/*
Controller manager image reference.
*/}}
{{- define "capali.image" -}}
{{ .Values.image.repository }}:{{ .Values.image.tag | default .Chart.AppVersion }}
{{- end }}
