<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'

const props = withDefaults(
  defineProps<{
    sourceSrc?: string
    resultSrc: string
    sourceLabel?: string
    resultLabel?: string
    sampleRateHz?: number
    channels?: number
  }>(),
  {
    sourceSrc: '',
    sourceLabel: '源音频 (A)',
    resultLabel: '生成结果 (B)',
    sampleRateHz: 48000,
    channels: 2,
  },
)

type TrackKey = 'A' | 'B'

const audioA = ref<HTMLAudioElement | null>(null)
const audioB = ref<HTMLAudioElement | null>(null)
const activeTrack = ref<TrackKey>(props.sourceSrc ? 'B' : 'B')
const playing = ref(false)
const currentTime = ref(0)
const duration = ref(0)
const volume = ref(1)

const hasSource = computed(() => Boolean(props.sourceSrc && props.sourceSrc.trim()))

function currentEl(): HTMLAudioElement | null {
  if (activeTrack.value === 'A' && hasSource.value) {
    return audioA.value
  }
  return audioB.value
}

function otherEl(): HTMLAudioElement | null {
  if (activeTrack.value === 'A' && hasSource.value) {
    return audioB.value
  }
  return audioA.value
}

function syncMetadata() {
  const el = currentEl() || audioB.value
  if (el && Number.isFinite(el.duration) && el.duration > 0) {
    duration.value = el.duration
  }
}

function onTimeUpdate() {
  const el = currentEl()
  if (el) {
    currentTime.value = el.currentTime
    if (Number.isFinite(el.duration) && el.duration > 0) {
      duration.value = el.duration
    }
  }
}

function onEnded() {
  playing.value = false
}

async function togglePlay() {
  const el = currentEl()
  if (!el) return
  if (playing.value) {
    audioA.value?.pause()
    audioB.value?.pause()
    playing.value = false
    return
  }
  el.volume = volume.value
  try {
    await el.play()
    playing.value = true
  } catch {
    playing.value = false
  }
}

async function switchTrack(next: TrackKey) {
  if (next === 'A' && !hasSource.value) return
  if (activeTrack.value === next) return
  const prev = currentEl()
  const targetTime = prev ? prev.currentTime : currentTime.value
  const wasPlaying = playing.value
  prev?.pause()
  activeTrack.value = next
  const target = currentEl()
  if (!target) return
  target.volume = volume.value
  if (Number.isFinite(targetTime)) {
    try {
      target.currentTime = Math.min(targetTime, Number.isFinite(target.duration) && target.duration > 0 ? target.duration : targetTime)
    } catch {
      // Ignore seek before metadata ready
    }
  }
  const inactive = otherEl()
  if (inactive) inactive.pause()
  if (wasPlaying) {
    try {
      await target.play()
      playing.value = true
    } catch {
      playing.value = false
    }
  }
}

function onScrub(event: Event) {
  const val = Number((event.target as HTMLInputElement).value)
  if (!Number.isFinite(val)) return
  currentTime.value = val
  if (audioA.value) {
    try {
      audioA.value.currentTime = val
    } catch {
      // ignore
    }
  }
  if (audioB.value) {
    try {
      audioB.value.currentTime = val
    } catch {
      // ignore
    }
  }
}

watch(volume, (v) => {
  if (audioA.value) audioA.value.volume = v
  if (audioB.value) audioB.value.volume = v
})

watch(
  () => [props.sourceSrc, props.resultSrc],
  () => {
    audioA.value?.pause()
    audioB.value?.pause()
    playing.value = false
    currentTime.value = 0
    duration.value = 0
    activeTrack.value = 'B'
  },
)

onBeforeUnmount(() => {
  audioA.value?.pause()
  audioB.value?.pause()
})

function formatClock(sec: number): string {
  if (!Number.isFinite(sec) || sec < 0) return '00:00'
  const m = Math.floor(sec / 60)
  const s = Math.floor(sec % 60)
  return `${String(m).padStart(2, '0')}:${String(s).padStart(2, '0')}`
}
</script>

<template>
  <div class="vf-audio-compare">
    <audio
      v-if="hasSource"
      ref="audioA"
      :src="sourceSrc"
      preload="metadata"
      @loadedmetadata="syncMetadata"
      @timeupdate="activeTrack === 'A' && onTimeUpdate()"
      @ended="activeTrack === 'A' && onEnded()"
    />
    <audio
      ref="audioB"
      :src="resultSrc"
      preload="metadata"
      @loadedmetadata="syncMetadata"
      @timeupdate="activeTrack === 'B' && onTimeUpdate()"
      @ended="activeTrack === 'B' && onEnded()"
    />

    <div class="vf-audio-head">
      <div class="vf-ab-switch" role="group" aria-label="双轨音频对比切换">
        <button
          v-if="hasSource"
          type="button"
          class="vf-ab-btn"
          :class="{ active: activeTrack === 'A' }"
          @click="switchTrack('A')"
        >
          {{ sourceLabel }}
        </button>
        <button
          type="button"
          class="vf-ab-btn"
          :class="{ active: activeTrack === 'B' }"
          @click="switchTrack('B')"
        >
          {{ resultLabel }}
        </button>
      </div>
      <span class="vf-audio-spec">{{ Math.round(sampleRateHz / 1000) }} kHz · {{ channels === 1 ? '单声道' : '立体声' }}</span>
    </div>

    <div class="vf-audio-transport">
      <button
        type="button"
        class="vf-play-btn"
        :aria-label="playing ? '暂停' : '播放'"
        @click="togglePlay"
      >
        {{ playing ? '❚❚' : '▶' }}
      </button>
      <span class="vf-time">{{ formatClock(currentTime) }}</span>
      <input
        class="vf-scrub"
        type="range"
        min="0"
        :max="duration || 1"
        step="0.05"
        :value="currentTime"
        aria-label="播放进度"
        @input="onScrub"
      />
      <span class="vf-time">{{ formatClock(duration) }}</span>
      <input
        v-model.number="volume"
        class="vf-volume"
        type="range"
        min="0"
        max="1"
        step="0.05"
        aria-label="音量"
      />
    </div>
  </div>
</template>

<style scoped>
.vf-audio-compare {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 16px;
  border-radius: 12px;
  background: var(--panel, #1a1c19);
  border: 1px solid var(--line, rgba(236, 241, 234, 0.12));
}
.vf-audio-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}
.vf-ab-switch {
  display: inline-flex;
  padding: 3px;
  border-radius: 9px;
  background: var(--subtle, #20231f);
  border: 1px solid var(--line, rgba(236, 241, 234, 0.12));
  gap: 4px;
}
.vf-ab-btn {
  padding: 5px 12px;
  border-radius: 7px;
  border: 0;
  background: transparent;
  color: var(--muted, #98a098);
  font-size: 12px;
  font-weight: 600;
  cursor: pointer;
}
.vf-ab-btn.active {
  background: var(--accent, #087e60);
  color: #fff;
}
.vf-audio-spec {
  font-size: 11.5px;
  color: var(--muted, #98a098);
  font-variant-numeric: tabular-nums;
}
.vf-audio-transport {
  display: grid;
  grid-template-columns: 34px 44px minmax(0, 1fr) 44px 76px;
  align-items: center;
  gap: 10px;
}
.vf-play-btn {
  width: 34px;
  height: 34px;
  border-radius: 50%;
  border: 0;
  background: var(--accent, #087e60);
  color: #fff;
  font-size: 12px;
  cursor: pointer;
}
.vf-time {
  font-size: 12px;
  color: var(--muted, #98a098);
  font-variant-numeric: tabular-nums;
  text-align: center;
}
.vf-scrub,
.vf-volume {
  width: 100%;
  accent-color: var(--accent, #087e60);
  cursor: pointer;
}
</style>
