{{- define "operator-common.controlDeployment" -}}
apiVersion: apps/v1
kind: Deployment
metadata:
  name: {{ .Chart.Name }}-control
  labels:
    app.kubernetes.io/name: {{ .Chart.Name }}
    app.kubernetes.io/component: control-plane
    apps.verdantflare.com/managed: "true"
  annotations:
    verdantflare.ai/appcenter-service: "true"
spec:
  replicas: 1
  progressDeadlineSeconds: 180
  selector:
    matchLabels:
      app.kubernetes.io/name: {{ .Chart.Name }}
      app.kubernetes.io/component: control-plane
  template:
    metadata:
      labels:
        app.kubernetes.io/name: {{ .Chart.Name }}
        app.kubernetes.io/component: control-plane
        verdantflare.ai/operator-db: "true"
    spec:
      serviceAccountName: {{ .Chart.Name }}
      automountServiceAccountToken: false
      containers:
        - name: control
          image: "{{ .Values.control.image.repository }}:{{ .Values.control.image.tag }}"
          imagePullPolicy: {{ .Values.control.image.pullPolicy | default "IfNotPresent" }}
          ports:
            - name: http
              containerPort: 8080
          env:
            - name: VF_APP_ID
              value: {{ .Chart.Name | quote }}
            - name: STATION_RUNTIME_URL
              value: "http://station-runtime.verdantflare-station.svc:5056"
            - name: OPERATOR_ENGINE_TOKEN_PATH
              value: "/var/run/secrets/verdantflare/operator-engine/token"
          envFrom:
            - secretRef:
                name: "{{ .Chart.Name }}-db-secret"
                optional: true
          livenessProbe:
            httpGet:
              path: /healthz
              port: http
            initialDelaySeconds: 3
            periodSeconds: 15
          readinessProbe:
            httpGet:
              path: /healthz
              port: http
            initialDelaySeconds: 2
            periodSeconds: 10
          resources:
            requests:
              cpu: 10m
              memory: 16Mi
            limits:
              cpu: 200m
              memory: 64Mi
          volumeMounts:
            - name: operator-engine-token
              mountPath: /var/run/secrets/verdantflare/operator-engine
              readOnly: true
      volumes:
        - name: operator-engine-token
          projected:
            sources:
              - serviceAccountToken:
                  audience: verdantflare-operator-engine
                  expirationSeconds: 3600
                  path: token
{{- end -}}

{{- define "operator-common.serviceAccount" -}}
apiVersion: v1
kind: ServiceAccount
metadata:
  name: {{ .Chart.Name }}
  labels:
    app.kubernetes.io/name: {{ .Chart.Name }}
    apps.verdantflare.com/managed: "true"
automountServiceAccountToken: false
{{- end -}}

{{- define "operator-common.inferenceAnnotations" -}}
verdantflare.ai/appcenter-service: "false"
{{- end -}}
