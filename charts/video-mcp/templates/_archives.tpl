{{- define "video.operatorArchives" -}}
{{- $peers := dict
    "lipsync" (dict "port" 8002 "client" "video-lipsync-control")
    "motion" (dict "port" 8003 "client" "video-minimax-h3-motion-transfer-control")
    "charswap" (dict "port" 8004 "client" "video-minimax-h3-character-swap-control") -}}
{{- $enabled := dict -}}
{{- range $name, $on := .Values.operatorArchives -}}
  {{- if or (not (hasKey $peers $name)) (not (kindIs "bool" $on)) -}}
    {{- fail "operatorArchives accepts only boolean lipsync, motion and charswap flags" -}}
  {{- end -}}
  {{- if $on -}}{{- $_ := set $enabled $name (get $peers $name) -}}{{- end -}}
{{- end -}}
{{- toJson $enabled -}}
{{- end -}}
