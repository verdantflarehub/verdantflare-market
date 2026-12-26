{{- define "video.archivePorts" -}}
{{- $peers := dict
    "lipsync" (dict "port" 8002 "client" "video-lipsync-control")
    "motion" (dict "port" 8003 "client" "video-minimax-h3-motion-transfer-control")
    "charswap" (dict "port" 8004 "client" "video-minimax-h3-character-swap-control") -}}
{{- $peer := index $peers .name -}}
{{- if not $peer }}{{ required "unknown video operator" "" }}{{ end -}}
{{- index $peer .field -}}
{{- end -}}
