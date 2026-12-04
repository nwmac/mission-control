{{- define "workbench.fullname" -}}
{{- .Release.Name | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "workbench.version" -}}
{{- .Values.version | default .Chart.AppVersion -}}
{{- end -}}

{{- define "workbench.labels" -}}
app.kubernetes.io/name: workbench
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ include "workbench.version" . | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end -}}

{{- define "workbench.selectorLabels" -}}
app.kubernetes.io/name: workbench
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end -}}
