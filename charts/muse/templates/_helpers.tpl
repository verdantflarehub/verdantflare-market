{{- define "muse.annotations" -}}
station.verdantflare.com/app-id: muse
{{- with .Values.station }}
{{- if .stationId }}
station.verdantflare.com/station-id: {{ .stationId | quote }}
{{- end }}
{{- if .organizationId }}
station.verdantflare.com/organization-id: {{ .organizationId | quote }}
{{- end }}
{{- if .installationId }}
station.verdantflare.com/installation-id: {{ .installationId | quote }}
{{- end }}
{{- if .templateHash }}
station.verdantflare.com/template-hash: {{ .templateHash | quote }}
{{- end }}
{{- end }}
{{- end }}
