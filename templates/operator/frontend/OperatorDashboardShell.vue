<script setup lang="ts">
import { computed, ref } from 'vue'
import ImageCompareSlider from '../web/ImageCompareSlider.vue'
import AudioComparePlayer from './AudioComparePlayer.vue'
import Model3DCompareStage from './Model3DCompareStage.vue'

export interface OperatorTaskItem {
  taskId: string
  source: 'ui' | 'mcp'
  status: string
  summary?: string
  inputUrl?: string
  outputUrl?: string
  createdAt: string
}

export interface WorkloadRow {
  name: string
  kind: 'single-pod' | 'on-demand-job'
  status: 'running' | 'sleeping' | 'pending' | 'failed'
  statusText: string
  resources: string
  uptime: string
  controllable?: boolean
}

export interface EngineEventItem {
  timestamp: string
  reason: string
  message: string
}

const props = withDefaults(
  defineProps<{
    title: string
    subtitle: string
    mediaKind: 'image' | 'audio' | '3d'
    appStopped?: boolean
    canManage?: boolean
    tasks?: OperatorTaskItem[]
    workloads?: WorkloadRow[]
    events?: EngineEventItem[]
    logContainers?: string[]
    logsByContainer?: Record<string, string>
    replicaSummary?: string
    controlMemorySummary?: string
    leaseSummary?: string
    leaseBudgetSummary?: string
    idlePolicySummary?: string
    idleCountdownSummary?: string
  }>(),
  {
    appStopped: false,
    canManage: false,
    tasks: () => [],
    workloads: () => [],
    events: () => [],
    logContainers: () => [],
    logsByContainer: () => ({}),
    replicaSummary: '0 / 0',
    controlMemorySummary: '控制面 1/1 · 18 MiB',
    leaseSummary: '空闲',
    leaseBudgetSummary: '显存预算按需申请',
    idlePolicySummary: '10 分钟',
    idleCountdownSummary: '已缩零',
  },
)

const emit = defineEmits<{
  (e: 'refresh-tasks'): void
  (e: 'create-task'): void
  (e: 'refresh-engine'): void
  (e: 'warm-workload', name: string): void
  (e: 'reclaim-workload', name: string): void
  (e: 'delete-job', name: string): void
}>()

const activeTab = ref<'tasks' | 'engine'>('tasks')
const searchQuery = ref('')
const sourceFilter = ref<'all' | 'ui' | 'mcp'>('all')
const selectedTaskId = ref('')
const eventPage = ref(1)
const selectedContainer = ref(props.logContainers[0] || 'control')

const filteredTasks = computed(() => {
  const q = searchQuery.value.trim().toLowerCase()
  return props.tasks.filter((t) => {
    if (sourceFilter.value !== 'all' && t.source !== sourceFilter.value) return false
    if (!q) return true
    return t.taskId.toLowerCase().includes(q) || (t.summary || '').toLowerCase().includes(q)
  })
})

const selectedTask = computed(() =>
  filteredTasks.value.find((t) => t.taskId === selectedTaskId.value) || filteredTasks.value[0] || null,
)

const cappedEvents = computed(() => props.events.slice(0, 50))
const totalEventPages = computed(() => Math.max(1, Math.ceil(cappedEvents.value.length / 10)))
const pagedEvents = computed(() => {
  const page = Math.min(Math.max(1, eventPage.value), totalEventPages.value)
  const start = (page - 1) * 10
  return cappedEvents.value.slice(start, start + 10)
})

const displayedLog = computed(() => {
  const raw = props.logsByContainer[selectedContainer.value] || ''
  const encoder = new TextEncoder()
  const bytes = encoder.encode(raw)
  if (bytes.length <= 65536) return raw
  return new TextDecoder().decode(bytes.slice(bytes.length - 65536))
})

function stepEventPage(delta: number) {
  eventPage.value = Math.min(totalEventPages.value, Math.max(1, eventPage.value + delta))
}
</script>

<template>
  <div class="vf-op-shell">
    <header class="vf-op-header">
      <div>
        <h1 class="vf-op-title">{{ title }}</h1>
        <p class="vf-op-sub">{{ subtitle }}</p>
      </div>
      <div class="vf-op-tabs" role="tablist" aria-label="视图切换">
        <button
          type="button"
          role="tab"
          class="vf-tab"
          :class="{ active: activeTab === 'tasks' }"
          :aria-selected="activeTab === 'tasks'"
          @click="activeTab = 'tasks'"
        >
          任务列表
        </button>
        <button
          type="button"
          role="tab"
          class="vf-tab"
          :class="{ active: activeTab === 'engine' }"
          :aria-selected="activeTab === 'engine'"
          @click="activeTab = 'engine'"
        >
          引擎监控
        </button>
      </div>
    </header>

    <div v-if="appStopped" class="vf-stop-banner" role="alert">
      当前应用处于已停止状态，暂停受理新任务与预热请求。
    </div>

    <section v-if="activeTab === 'tasks'" class="vf-op-body">
      <div class="vf-toolbar">
        <input v-model="searchQuery" class="vf-input" type="search" placeholder="搜索任务号或参数摘要" />
        <select v-model="sourceFilter" class="vf-select" aria-label="来源筛选">
          <option value="all">全部来源</option>
          <option value="ui">UI 试跑</option>
          <option value="mcp">MCP 调用</option>
        </select>
        <button type="button" class="vf-btn" @click="emit('refresh-tasks')">刷新</button>
        <button type="button" class="vf-btn primary" :disabled="appStopped" @click="emit('create-task')">
          + 新建任务
        </button>
      </div>

      <div v-if="selectedTask && selectedTask.outputUrl" class="vf-stage-wrap">
        <ImageCompareSlider
          v-if="mediaKind === 'image'"
          :before-src="selectedTask.inputUrl || selectedTask.outputUrl"
          :after-src="selectedTask.outputUrl"
        />
        <AudioComparePlayer
          v-else-if="mediaKind === 'audio'"
          :source-src="selectedTask.inputUrl"
          :result-src="selectedTask.outputUrl"
        />
        <Model3DCompareStage
          v-else
          :reference-preview-src="selectedTask.inputUrl"
          :result-preview-src="selectedTask.outputUrl"
        />
      </div>

      <div class="vf-card-grid">
        <article
          v-for="item in filteredTasks"
          :key="item.taskId"
          class="vf-task-card"
          :class="{ selected: selectedTask?.taskId === item.taskId }"
          @click="selectedTaskId = item.taskId"
        >
          <div class="vf-card-top">
            <span class="vf-source-pill">{{ item.source === 'mcp' ? 'MCP 调用' : 'UI 试跑' }}</span>
            <span class="vf-status-pill">{{ item.status }}</span>
          </div>
          <div class="vf-card-id">{{ item.taskId }}</div>
          <div v-if="item.summary" class="vf-card-sum">{{ item.summary }}</div>
          <div class="vf-card-time">{{ item.createdAt }}</div>
        </article>
      </div>
    </section>

    <section v-else class="vf-op-body">
      <div class="vf-summary-strip">
        <div class="vf-sum-card">
          <div class="vf-sum-label">推理工作负载</div>
          <div class="vf-sum-val">{{ replicaSummary }}</div>
          <div class="vf-sum-sub">{{ controlMemorySummary }}</div>
        </div>
        <div class="vf-sum-card">
          <div class="vf-sum-label">GPU 租约</div>
          <div class="vf-sum-val">{{ leaseSummary }}</div>
          <div class="vf-sum-sub">{{ leaseBudgetSummary }}</div>
        </div>
        <div class="vf-sum-card">
          <div class="vf-sum-label">空闲自动缩零</div>
          <div class="vf-sum-val">{{ idleCountdownSummary }}</div>
          <div class="vf-sum-sub">{{ idlePolicySummary }}</div>
        </div>
      </div>

      <div class="vf-engine-stack">
        <div class="vf-panel">
          <div class="vf-panel-head">
            <span>工作负载</span>
            <button
              type="button"
              class="vf-icon-btn"
              title="刷新"
              aria-label="刷新"
              @click="emit('refresh-engine')"
            >
              ↻
            </button>
          </div>
          <table class="vf-k8s-table">
            <thead>
              <tr>
                <th>名称</th>
                <th>状态</th>
                <th>资源</th>
                <th>运行时长</th>
                <th class="right">操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="row in workloads" :key="row.name">
                <td>{{ row.name }}</td>
                <td>{{ row.statusText }}</td>
                <td>{{ row.resources }}</td>
                <td>{{ row.uptime }}</td>
                <td class="right">
                  <template v-if="row.controllable !== false">
                    <button
                      v-if="row.kind === 'single-pod' && row.status !== 'running'"
                      type="button"
                      class="vf-icon-btn"
                      title="启动"
                      aria-label="启动"
                      :disabled="!canManage || appStopped"
                      @click="emit('warm-workload', row.name)"
                    >
                      ▶
                    </button>
                    <button
                      v-if="row.kind === 'single-pod' && row.status === 'running'"
                      type="button"
                      class="vf-icon-btn danger"
                      title="缩容至 0 并释放显存"
                      aria-label="缩容至 0 并释放显存"
                      :disabled="!canManage"
                      @click="emit('reclaim-workload', row.name)"
                    >
                      ■
                    </button>
                    <button
                      v-if="row.kind === 'on-demand-job' && row.status !== 'running'"
                      type="button"
                      class="vf-icon-btn"
                      title="启动"
                      aria-label="启动"
                      :disabled="!canManage || appStopped"
                      @click="emit('warm-workload', row.name)"
                    >
                      ▶
                    </button>
                    <button
                      v-if="row.kind === 'on-demand-job'"
                      type="button"
                      class="vf-icon-btn danger"
                      title="删除"
                      aria-label="删除"
                      :disabled="!canManage"
                      @click="emit('delete-job', row.name)"
                    >
                      🗑
                    </button>
                  </template>
                </td>
              </tr>
            </tbody>
          </table>
        </div>

        <div class="vf-panel">
          <div class="vf-panel-head">
            <span>最近事件</span>
            <span class="vf-muted">{{ cappedEvents.length }} / 50</span>
          </div>
          <ul class="vf-event-list">
            <li v-for="(ev, idx) in pagedEvents" :key="idx" class="vf-event-row">
              <span class="vf-event-time">{{ ev.timestamp }}</span>
              <strong class="vf-event-reason">{{ ev.reason }}</strong>
              <span class="vf-event-msg">{{ ev.message }}</span>
            </li>
            <li v-if="pagedEvents.length === 0" class="vf-event-empty">暂无事件记录</li>
          </ul>
          <div class="vf-pager">
            <span>第 {{ Math.min(eventPage, totalEventPages) }} / {{ totalEventPages }} 页 · 每页 10 条</span>
            <div class="vf-pager-btns">
              <button type="button" class="vf-btn" :disabled="eventPage <= 1" @click="stepEventPage(-1)">
                上一页
              </button>
              <button type="button" class="vf-btn" :disabled="eventPage >= totalEventPages" @click="stepEventPage(1)">
                下一页
              </button>
            </div>
          </div>
        </div>

        <div class="vf-panel">
          <div class="vf-panel-head">
            <span>日志</span>
            <select v-model="selectedContainer" class="vf-select" aria-label="切换容器">
              <option v-for="c in logContainers" :key="c" :value="c">{{ c }}</option>
            </select>
          </div>
          <pre class="vf-log-box">{{ displayedLog || '当前无日志输出' }}</pre>
        </div>
      </div>
    </section>
  </div>
</template>

<style scoped>
.vf-op-shell {
  display: flex;
  flex-direction: column;
  gap: 16px;
  padding: 20px;
  color: var(--ink, #18241f);
}
.vf-op-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
}
.vf-op-title {
  margin: 0;
  font-size: 18px;
  font-weight: 700;
}
.vf-op-sub {
  margin: 4px 0 0;
  font-size: 12.5px;
  color: var(--muted, #647069);
}
.vf-op-tabs {
  display: inline-flex;
  gap: 4px;
  padding: 3px;
  border-radius: 9px;
  background: var(--subtle, #f4f7f4);
  border: 1px solid var(--line, rgba(21, 35, 30, 0.12));
}
.vf-tab {
  padding: 6px 14px;
  border-radius: 7px;
  border: 0;
  background: transparent;
  font-size: 12.5px;
  font-weight: 600;
  cursor: pointer;
}
.vf-tab.active {
  background: var(--accent, #087e60);
  color: #fff;
}
.vf-stop-banner {
  padding: 10px 14px;
  border-radius: 10px;
  background: rgba(181, 118, 36, 0.14);
  border: 1px solid rgba(181, 118, 36, 0.42);
  font-size: 12.5px;
}
.vf-op-body,
.vf-engine-stack {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.vf-toolbar {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  align-items: center;
}
.vf-input,
.vf-select {
  height: 32px;
  padding: 0 10px;
  border-radius: 8px;
  border: 1px solid var(--line, rgba(21, 35, 30, 0.14));
  background: var(--panel, #fff);
  font-size: 12.5px;
}
.vf-input {
  min-width: 220px;
}
.vf-btn,
.vf-icon-btn {
  height: 32px;
  padding: 0 12px;
  border-radius: 8px;
  border: 1px solid var(--line, rgba(21, 35, 30, 0.14));
  background: var(--panel, #fff);
  font-size: 12.5px;
  cursor: pointer;
}
.vf-btn.primary {
  background: var(--accent, #087e60);
  border-color: var(--accent, #087e60);
  color: #fff;
}
.vf-icon-btn {
  width: 30px;
  height: 30px;
  padding: 0;
  display: inline-grid;
  place-items: center;
}
.vf-icon-btn.danger {
  color: var(--danger, #c95743);
}
.vf-summary-strip {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 12px;
}
.vf-sum-card,
.vf-panel,
.vf-task-card {
  padding: 14px;
  border-radius: 12px;
  background: var(--panel, #fff);
  border: 1px solid var(--line, rgba(21, 35, 30, 0.12));
}
.vf-sum-label {
  font-size: 12px;
  color: var(--muted, #647069);
}
.vf-sum-val {
  margin-top: 6px;
  font-size: 18px;
  font-weight: 700;
  font-variant-numeric: tabular-nums;
}
.vf-sum-sub,
.vf-muted {
  margin-top: 4px;
  font-size: 11.5px;
  color: var(--muted, #647069);
}
.vf-panel-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 10px;
  font-weight: 600;
}
.vf-k8s-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 12.5px;
}
.vf-k8s-table th,
.vf-k8s-table td {
  padding: 9px 8px;
  text-align: left;
  border-bottom: 1px solid var(--line, rgba(21, 35, 30, 0.1));
}
.vf-k8s-table .right {
  text-align: right;
}
.vf-event-list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.vf-event-row {
  display: grid;
  grid-template-columns: 150px 120px minmax(0, 1fr);
  gap: 10px;
  padding: 6px 0;
  border-bottom: 1px solid var(--line, rgba(21, 35, 30, 0.08));
  font-size: 12px;
}
.vf-event-empty {
  padding: 12px 0;
  color: var(--muted, #647069);
  font-size: 12px;
}
.vf-pager {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-top: 10px;
  font-size: 12px;
  color: var(--muted, #647069);
}
.vf-pager-btns {
  display: flex;
  gap: 6px;
}
.vf-log-box {
  margin: 0;
  padding: 12px;
  border-radius: 8px;
  background: #0f1411;
  color: #dbe5de;
  font-size: 11.5px;
  line-height: 1.5;
  max-height: 320px;
  overflow: auto;
  white-space: pre-wrap;
  word-break: break-all;
}
.vf-card-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(240px, 1fr));
  gap: 12px;
}
.vf-task-card {
  cursor: pointer;
}
.vf-task-card.selected {
  border-color: var(--accent, #087e60);
}
.vf-card-top {
  display: flex;
  justify-content: space-between;
  font-size: 11px;
  margin-bottom: 6px;
}
.vf-card-id {
  font-weight: 600;
  font-size: 12.5px;
}
.vf-card-sum,
.vf-card-time {
  margin-top: 4px;
  font-size: 11.5px;
  color: var(--muted, #647069);
}
</style>
