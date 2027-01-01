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

{{- /* The database and the queue run as the user of their image, who owns the
files on the volume. */ -}}
{{- define "ocpp.serverSecurity" -}}
automountServiceAccountToken: false
securityContext:
  runAsNonRoot: true
  runAsUser: {{ .user }}
  runAsGroup: {{ .user }}
  fsGroup: {{ .user }}
  fsGroupChangePolicy: OnRootMismatch
  seccompProfile:
    type: RuntimeDefault
{{- end -}}

{{- /* The connections that the clients of the database can open: 40 for each
core, also for the ones that an update runs beside the old ones (maxSurge, 25%
rounded up), 5 for the proxy, and 15 for PostgreSQL itself and for you. */ -}}
{{- define "ocpp.maxConnections" -}}
{{- $cores := int .Values.core.replicas }}
{{- $surge := div (add $cores 3) 4 }}
{{- max 100 (add (mul 40 (add $cores $surge)) 20) }}
{{- end -}}

{{- /* The pods start again when the secret of the chart changes. */ -}}
{{- define "ocpp.checksum" -}}
checksum/urls: {{ printf "%s|%s|%t|%s|%t" .Values.existingSecret .Values.database.url .Values.database.enabled .Values.queue.url .Values.queue.enabled | sha256sum }}
{{- end -}}

{{- /* A policy that opens one port of a part, to the parts in from. Without
from, it opens the port to everyone. */ -}}
{{- define "ocpp.ingress" }}
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: {{ include "ocpp.name" . }}
  labels:
    {{- include "ocpp.labels" . | nindent 4 }}
spec:
  podSelector:
    matchLabels:
      {{- include "ocpp.selector" . | nindent 6 }}
  policyTypes: [Ingress]
  ingress:
    - ports:
        - port: {{ .port }}
      {{- with .from }}
      from:
        {{- range . }}
        - podSelector:
            matchLabels:
              {{- include "ocpp.selector" (dict "root" $.root "part" .) | nindent 14 }}
        {{- end }}
      {{- end }}
{{- end -}}
