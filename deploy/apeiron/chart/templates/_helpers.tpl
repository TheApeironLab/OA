{{- define "qzt.image" -}}
{{- $registry := .root.Values.global.imageRegistry -}}
{{- $image := index .root.Values.images .role -}}
{{- $repository := required (printf "images.%s.repository is required" .role) $image.repository -}}
{{- if $registry }}{{ trimSuffix "/" $registry }}/{{ end -}}
{{- $repository -}}
{{- if $image.digest }}@{{ $image.digest }}{{ else }}:{{ required (printf "images.%s.tag is required" .role) $image.tag }}{{ end -}}
{{- end -}}
