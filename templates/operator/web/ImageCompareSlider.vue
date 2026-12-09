<script setup lang="ts">
import { ref } from 'vue'

defineProps<{
  beforeSrc: string
  afterSrc: string
  beforeLabel?: string
  afterLabel?: string
}>()

const position = ref(50)
</script>

<template>
  <div class="vf-compare-stage">
    <div class="vf-compare-frame">
      <img :src="afterSrc" :alt="afterLabel || '处理后'" class="vf-compare-img" />
      <div class="vf-compare-overlay" :style="{ clipPath: `inset(0 ${100 - position}% 0 0)` }">
        <img :src="beforeSrc" :alt="beforeLabel || '原图'" class="vf-compare-img" />
      </div>
      <div class="vf-compare-divider" :style="{ left: `${position}%` }" />
      <span class="vf-compare-badge left">{{ beforeLabel || '原图' }}</span>
      <span class="vf-compare-badge right">{{ afterLabel || '处理后' }}</span>
      <input
        v-model.number="position"
        class="vf-compare-range"
        type="range"
        min="0"
        max="100"
        aria-label="原图与结果对比卷轴"
      />
    </div>
  </div>
</template>

<style scoped>
.vf-compare-stage { width: 100%; }
.vf-compare-frame { position: relative; overflow: hidden; border-radius: 12px; user-select: none; background: var(--panel, #111); }
.vf-compare-img { display: block; width: 100%; height: auto; pointer-events: none; }
.vf-compare-overlay { position: absolute; inset: 0; }
.vf-compare-divider { position: absolute; top: 0; bottom: 0; width: 2px; background: #fff; box-shadow: 0 0 8px rgba(0, 0, 0, 0.45); pointer-events: none; }
.vf-compare-badge { position: absolute; top: 10px; padding: 3px 8px; border-radius: 999px; font-size: 11px; background: rgba(0, 0, 0, 0.55); color: #fff; pointer-events: none; }
.vf-compare-badge.left { left: 10px; }
.vf-compare-badge.right { right: 10px; }
.vf-compare-range { position: absolute; inset: 0; width: 100%; height: 100%; margin: 0; opacity: 0; cursor: ew-resize; }
</style>
