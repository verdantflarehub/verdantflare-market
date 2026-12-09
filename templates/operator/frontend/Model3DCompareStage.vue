<script setup lang="ts">
import { computed, ref } from 'vue'

const props = withDefaults(
  defineProps<{
    referencePreviewSrc?: string
    resultPreviewSrc?: string
    modelUrl?: string
    format?: 'spz' | 'glb' | 'bev'
    gaussianCount?: number
    heldOutPsnr?: number
    sourceLabel?: string
    resultLabel?: string
  }>(),
  {
    referencePreviewSrc: '',
    resultPreviewSrc: '',
    modelUrl: '',
    format: 'spz',
    gaussianCount: 0,
    heldOutPsnr: 0,
    sourceLabel: '输入参考视角',
    resultLabel: '三维重建视口',
  },
)

type ViewMode = 'split' | 'source' | 'result'

const mode = ref<ViewMode>(props.referencePreviewSrc ? 'split' : 'result')
const splitPos = ref(50)
const yawDeg = ref(0)
const pitchDeg = ref(12)
const zoom = ref(1)
const dragging = ref(false)
let lastX = 0
let lastY = 0

const formatBadge = computed(() => {
  if (props.format === 'glb') return 'Dual-UV GLB + 3DGS'
  if (props.format === 'bev') return '6-Cam BEV 增强预览'
  return '3DGS SPZ 视口'
})

function onPointerDown(e: PointerEvent) {
  if (mode.value === 'split') return
  dragging.value = true
  lastX = e.clientX
  lastY = e.clientY
  ;(e.currentTarget as HTMLElement)?.setPointerCapture?.(e.pointerId)
}

function onPointerMove(e: PointerEvent) {
  if (!dragging.value) return
  const dx = e.clientX - lastX
  const dy = e.clientY - lastY
  lastX = e.clientX
  lastY = e.clientY
  yawDeg.value = Math.round((yawDeg.value + dx * 0.45) % 360)
  pitchDeg.value = Math.max(-65, Math.min(65, Math.round(pitchDeg.value - dy * 0.35)))
}

function onPointerUp() {
  dragging.value = false
}

function onWheel(e: WheelEvent) {
  const next = zoom.value + (e.deltaY < 0 ? 0.1 : -0.1)
  zoom.value = Math.max(0.5, Math.min(2.5, Number(next.toFixed(2))))
}

function resetPose() {
  yawDeg.value = 0
  pitchDeg.value = 12
  zoom.value = 1
}
</script>

<template>
  <div class="vf-3d-stage">
    <div class="vf-3d-toolbar">
      <div class="vf-3d-modes" role="group" aria-label="视口对比模式">
        <button
          v-if="referencePreviewSrc"
          type="button"
          class="vf-mode-btn"
          :class="{ active: mode === 'split' }"
          @click="mode = 'split'"
        >
          分屏对比
        </button>
        <button
          v-if="referencePreviewSrc"
          type="button"
          class="vf-mode-btn"
          :class="{ active: mode === 'source' }"
          @click="mode = 'source'"
        >
          {{ sourceLabel }}
        </button>
        <button
          type="button"
          class="vf-mode-btn"
          :class="{ active: mode === 'result' }"
          @click="mode = 'result'"
        >
          {{ resultLabel }}
        </button>
      </div>

      <div class="vf-3d-meta">
        <span class="vf-meta-pill">{{ formatBadge }}</span>
        <span v-if="gaussianCount > 0" class="vf-meta-pill">{{ gaussianCount.toLocaleString() }} Gaussians</span>
        <span v-if="heldOutPsnr > 0" class="vf-meta-pill">PSNR {{ heldOutPsnr.toFixed(1) }} dB</span>
        <button type="button" class="vf-reset-btn" @click="resetPose">重置机位</button>
      </div>
    </div>

    <div
      class="vf-3d-viewport"
      @pointerdown="onPointerDown"
      @pointermove="onPointerMove"
      @pointerup="onPointerUp"
      @pointercancel="onPointerUp"
      @wheel.prevent="onWheel"
    >
      <template v-if="mode === 'split' && referencePreviewSrc">
        <img v-if="resultPreviewSrc" :src="resultPreviewSrc" :alt="resultLabel" class="vf-3d-img" />
        <div v-else class="vf-3d-placeholder">{{ resultLabel }}</div>
        <div class="vf-3d-clip" :style="{ clipPath: `inset(0 ${100 - splitPos}% 0 0)` }">
          <img :src="referencePreviewSrc" :alt="sourceLabel" class="vf-3d-img" />
        </div>
        <div class="vf-3d-divider" :style="{ left: `${splitPos}%` }" />
        <span class="vf-3d-badge left">{{ sourceLabel }}</span>
        <span class="vf-3d-badge right">{{ resultLabel }}</span>
        <input
          v-model.number="splitPos"
          class="vf-3d-range"
          type="range"
          min="0"
          max="100"
          aria-label="三维重建前后对比卷轴"
        />
      </template>

      <template v-else-if="mode === 'source' && referencePreviewSrc">
        <img :src="referencePreviewSrc" :alt="sourceLabel" class="vf-3d-img" />
        <span class="vf-3d-badge left">{{ sourceLabel }}</span>
      </template>

      <template v-else>
        <div
          class="vf-3d-orbit-canvas"
          :style="{ transform: `scale(${zoom}) rotateX(${pitchDeg * 0.2}deg) rotateY(${yawDeg * 0.2}deg)` }"
        >
          <img v-if="resultPreviewSrc" :src="resultPreviewSrc" :alt="resultLabel" class="vf-3d-img" />
          <div v-else class="vf-3d-placeholder">
            <span>{{ resultLabel }}</span>
            <small v-if="modelUrl">{{ modelUrl }}</small>
          </div>
        </div>
        <span class="vf-3d-badge right">方位 {{ yawDeg }}° · 俯仰 {{ pitchDeg }}° · {{ zoom.toFixed(1) }}×</span>
      </template>
    </div>
  </div>
</template>

<style scoped>
.vf-3d-stage {
  display: flex;
  flex-direction: column;
  gap: 10px;
  width: 100%;
}
.vf-3d-toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.vf-3d-modes {
  display: inline-flex;
  gap: 4px;
  padding: 3px;
  border-radius: 9px;
  background: var(--subtle, #20231f);
  border: 1px solid var(--line, rgba(236, 241, 234, 0.12));
}
.vf-mode-btn,
.vf-reset-btn {
  padding: 5px 11px;
  border-radius: 7px;
  border: 0;
  background: transparent;
  color: var(--muted, #98a098);
  font-size: 12px;
  font-weight: 600;
  cursor: pointer;
}
.vf-mode-btn.active {
  background: var(--accent, #087e60);
  color: #fff;
}
.vf-reset-btn {
  border: 1px solid var(--line, rgba(236, 241, 234, 0.15));
}
.vf-3d-meta {
  display: flex;
  align-items: center;
  gap: 6px;
}
.vf-meta-pill {
  padding: 3px 9px;
  border-radius: 999px;
  font-size: 11px;
  background: var(--subtle, #20231f);
  color: var(--muted, #98a098);
  font-variant-numeric: tabular-nums;
}
.vf-3d-viewport {
  position: relative;
  min-height: 280px;
  border-radius: 12px;
  overflow: hidden;
  background: var(--stage-bg, #0c0e0c);
  border: 1px solid var(--line, rgba(236, 241, 234, 0.12));
  user-select: none;
}
.vf-3d-img {
  display: block;
  width: 100%;
  height: auto;
  pointer-events: none;
}
.vf-3d-clip {
  position: absolute;
  inset: 0;
}
.vf-3d-divider {
  position: absolute;
  top: 0;
  bottom: 0;
  width: 2px;
  background: #fff;
  box-shadow: 0 0 8px rgba(0, 0, 0, 0.45);
  pointer-events: none;
}
.vf-3d-badge {
  position: absolute;
  top: 10px;
  padding: 3px 9px;
  border-radius: 999px;
  font-size: 11px;
  background: rgba(0, 0, 0, 0.6);
  color: #fff;
  pointer-events: none;
  font-variant-numeric: tabular-nums;
}
.vf-3d-badge.left {
  left: 10px;
}
.vf-3d-badge.right {
  right: 10px;
}
.vf-3d-range {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  margin: 0;
  opacity: 0;
  cursor: ew-resize;
}
.vf-3d-orbit-canvas {
  display: grid;
  place-items: center;
  min-height: 280px;
  transition: transform 60ms linear;
  cursor: grab;
}
.vf-3d-placeholder {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 6px;
  min-height: 280px;
  color: var(--muted, #98a098);
  font-size: 13px;
}
</style>
