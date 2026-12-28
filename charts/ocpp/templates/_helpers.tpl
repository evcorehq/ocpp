{{- /* The name of a part: <release>-<part>. */ -}}
{{- define "ocpp.name" -}}
{{- printf "%s-%s" (.root.Release.Name | trunc 50 | trimSuffix "-") .part -}}
{{- end -}}

{{- define "ocpp.selector" -}}
app.kubernetes.io/name: ocpp
app.kubernetes.io/instance: {{ .root.Release.Name }}
app.kubernetes.io/component: {{ .part }}
{{- end -}}

{{- define "ocpp.labels" -}}
{{ include "ocpp.selector" . }}
app.kubernetes.io/version: {{ .root.Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .root.Release.Service }}
helm.sh/chart: {{ .root.Chart.Name }}-{{ .root.Chart.Version | replace "+" "_" }}
{{- end -}}

{{- define "ocpp.secretName" -}}
{{- .Values.existingSecret | default (include "ocpp.name" (dict "root" . "part" "engine")) -}}
{{- end -}}

{{- /* The settings that the core and the gateway share. */ -}}
{{- define "ocpp.sharedEnv" -}}
- name: OCPP_QUEUE_URL
  valueFrom:
    secretKeyRef:
      name: {{ include "ocpp.secretName" . }}
      key: queue-url
- name: OCPP_LOG_LEVEL
  value: {{ .Values.logLevel | quote }}
{{- with .Values.telemetry.endpoint }}
- name: OCPP_TELEMETRY_ENDPOINT
  value: {{ . | quote }}
{{- end }}
{{- end -}}

{{- /* The programs of the engine run without any right. */ -}}
{{- define "ocpp.podSecurity" -}}
automountServiceAccountToken: false
securityContext:
  runAsNonRoot: true
  runAsUser: 65532
  runAsGroup: 65532
  fsGroup: 65532
  seccompProfile:
    type: RuntimeDefault
{{- with .Values.imagePullSecrets }}
imagePullSecrets:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- end -}}

{{- define "ocpp.containerSecurity" -}}
securityContext:
  allowPrivilegeEscalation: false
  capabilities:
    drop: [ALL]
{{- end -}}

{{- /* The pods start again when the secret of the chart changes. */ -}}
{{- define "ocpp.checksum" -}}
checksum/urls: {{ printf "%s|%s|%s" .Values.existingSecret .Values.database.url .Values.queue.url | sha256sum }}
{{- end -}}
