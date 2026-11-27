export interface Session {
  authenticated: boolean
  setupRequired: boolean
  version: string
  demo: boolean
  timeZone: string
}

export type FieldErrors = Record<string, string>

export interface ApiErrorBody {
  error?: string
  code?: string
  fields?: FieldErrors
}

export type UpdateStatus =
  'unknown' | 'up-to-date' | 'available' | 'check-failed' | 'pinned' | 'local'

export type PolicySource = 'ui' | 'label' | 'default'

export interface CheckResult {
  status: UpdateStatus
  remoteDigest?: string
  checkedAt?: string
  error?: string
}

export interface ContainerPort {
  containerPort: number
  hostPort?: number
  hostIp?: string
  protocol: string
}

export interface ContainerMount {
  type: string
  name?: string
  source?: string
  destination: string
  readOnly: boolean
}

export interface Container {
  id: string
  name: string
  image: string
  tag: string
  imageId: string
  repoDigests?: string[]
  state: string
  health: string
  project?: string
  service?: string
  restartPolicy?: string
  created: string
  lastUpdateAt?: string
  networks?: string[]
  ports?: ContainerPort[]
  mounts?: ContainerMount[]
  autoUpdate: boolean
  policySource?: PolicySource
  unsafeReason?: string
  labels?: Record<string, string>
  check: CheckResult
}

export interface ContainersResponse {
  containers: Container[]
}

export interface PolicyResponse {
  autoUpdate: boolean
  source: PolicySource
  updatedAt: string
}

export interface RunSummary {
  checked: number
  updated: number
  upToDate: number
  outdated?: number
  rolledBack: number
  failed: number
  skipped: number
}

export interface RunStep {
  time: string
  container?: string
  step: string
  status: string
  message?: string
}

export type RunKind = 'check' | 'update' | 'check-update'
export type RunState = 'running' | 'finished' | 'failed'

export interface RunSnapshot {
  id: string
  kind: RunKind
  trigger: string
  state: RunState
  startedAt: string
  finishedAt?: string
  steps: RunStep[]
  summary: RunSummary
  error?: string
}

export interface LastRun {
  at: string
  kind: RunKind
  trigger: string
  result: string
  summary: RunSummary
  problems?: string[]
}

export interface Overview {
  version: string
  demo: boolean
  timeZone: string
  now: string
  uptimeSeconds: number
  dataPath?: string
  logPath?: string
  docker: {
    connected: boolean
    version?: string
    apiVersion?: string
    os?: string
    arch?: string
    error?: string
  }
  counts: {
    total: number
    enabled: number
    updatesAvailable: number
    problems: number
  }
  schedule: {
    enabled: boolean
    mode?: string
    nextRunAt?: string
    lastRunAt?: string
    lastResult?: string
    lastSummary?: RunSummary
  }
  lastRun?: LastRun
  notifications: Record<string, unknown>
  dsmAvailable: boolean
}
