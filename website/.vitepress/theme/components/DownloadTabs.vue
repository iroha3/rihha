<script setup lang="ts">
import { computed, ref } from 'vue'

interface AltDownload {
  label: string
  file: string
}

interface Platform {
  id: string
  label: string
  file: string
  note: string
  alt?: AltDownload
  cmd?: string
}

const platforms: Platform[] = [
  {
    id: 'windows',
    label: 'Windows',
    file: 'rihha-windows-amd64.exe',
    note: '下载后直接运行；建议重命名为 rihha.exe 并放入 PATH。',
  },
  {
    id: 'macos',
    label: 'macOS',
    file: 'rihha-darwin-arm64',
    note: 'Apple Silicon 选 arm64，Intel 选 amd64。下载后赋予可执行权限并放入 PATH：',
    alt: { label: 'Intel', file: 'rihha-darwin-amd64' },
    cmd: 'chmod +x rihha-darwin-arm64 && sudo mv rihha-darwin-arm64 /usr/local/bin/rihha',
  },
  {
    id: 'linux',
    label: 'Linux',
    file: 'rihha-linux-amd64',
    note: '常规服务器选 amd64，树莓派等 ARM 设备选 arm64。下载后赋予可执行权限并放入 PATH：',
    alt: { label: 'arm64（树莓派等）', file: 'rihha-linux-arm64' },
    cmd: 'chmod +x rihha-linux-amd64 && sudo mv rihha-linux-amd64 /usr/local/bin/rihha',
  },
]

const active = ref('windows')
const copied = ref(false)
let copyTimer: ReturnType<typeof setTimeout> | undefined

const current = computed(() => platforms.find((p) => p.id === active.value) ?? platforms[0])

function downloadUrl(file: string) {
  return `https://github.com/iroha3/rihha/releases/latest/download/${file}`
}

async function copyCommand() {
  const cmd = current.value.cmd
  if (!cmd) return
  try {
    await navigator.clipboard.writeText(cmd)
    copied.value = true
  } catch {
    copied.value = false
  }
  if (copyTimer) clearTimeout(copyTimer)
  copyTimer = setTimeout(() => {
    copied.value = false
  }, 1500)
}
</script>

<template>
  <div class="dl-block">
    <div class="dl-tabs" role="tablist" aria-label="选择平台">
      <button
        v-for="p in platforms"
        :key="p.id"
        type="button"
        role="tab"
        :aria-selected="active === p.id"
        @click="active = p.id"
      >
        {{ p.label }}
      </button>
    </div>
    <div class="dl-pane" role="tabpanel">
      <div class="dl-row">
        <a class="dl-btn" :href="downloadUrl(current.file)" download>
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" />
            <polyline points="7 10 12 15 17 10" />
            <line x1="12" y1="15" x2="12" y2="3" />
          </svg>
          <code>{{ current.file }}</code>
          <span class="dl-tag">直接下载</span>
        </a>
      </div>
      <p class="dl-note">{{ current.note }}</p>
      <p v-if="current.alt" class="dl-alt">
        其他架构：<a :href="downloadUrl(current.alt.file)" download><code>{{ current.alt.file }}</code></a>（{{ current.alt.label }}）
      </p>
      <div v-if="current.cmd" class="dl-cmd">
        <code>{{ current.cmd }}</code>
        <button type="button" @click="copyCommand">{{ copied ? '已复制' : '复制' }}</button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.dl-block {
  width: 100%;
  margin: 18px 0 22px;
}

.dl-tabs {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-bottom: 12px;
}

.dl-tabs button {
  padding: 7px 16px;
  border-radius: 8px;
  border: 1px solid var(--vp-c-divider);
  background: transparent;
  color: var(--vp-c-text-2);
  font: 600 14px var(--vp-font-family-base);
  cursor: pointer;
  transition: all 0.15s;
}

.dl-tabs button:hover {
  color: var(--vp-c-text-1);
  border-color: var(--vp-c-brand-2);
}

.dl-tabs button[aria-selected="true"] {
  background: var(--vp-c-brand-2);
  color: #fff;
  border-color: var(--vp-c-brand-2);
}

.dl-pane {
  padding: 18px 20px;
  border-radius: 12px;
  background: var(--vp-c-bg-soft);
  border: 1px solid var(--vp-c-divider);
  font-size: 15px;
}

.dl-btn {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  padding: 9px 16px;
  border-radius: 10px;
  background: var(--vp-c-bg);
  color: var(--vp-c-text-1);
  font: 700 13.5px var(--vp-font-family-mono);
  text-decoration: none;
  border: 1.5px solid var(--vp-c-divider);
  transition: all 0.15s;
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.03);
}

.dl-btn:hover {
  background: var(--vp-c-brand-2);
  color: #fff;
  border-color: var(--vp-c-brand-2);
  transform: translateY(-2px);
  box-shadow: 0 6px 16px rgba(0, 0, 0, 0.1);
}

.dl-btn svg {
  width: 16px;
  height: 16px;
  flex: none;
}

.dl-btn code {
  font: inherit;
  background: transparent;
  padding: 0;
  color: inherit;
}

.dl-tag {
  font: 700 11.5px var(--vp-font-family-base);
  padding: 2px 8px;
  border-radius: 6px;
  background: var(--vp-c-brand-soft);
  color: var(--vp-c-brand-1);
  margin-left: auto;
}

.dl-btn:hover code {
  color: #fff;
}

.dl-btn:hover .dl-tag {
  background: rgba(255, 255, 255, 0.22);
  color: #fff;
}

.dl-note {
  margin: 12px 0 0;
  color: var(--vp-c-text-2);
  font-size: 14px;
  line-height: 1.65;
}

.dl-alt {
  margin: 6px 0 0;
  color: var(--vp-c-text-2);
  font-size: 13.5px;
}

.dl-alt a {
  color: var(--vp-c-brand-1);
  text-decoration: none;
}

.dl-alt a:hover {
  text-decoration: underline;
}

.dl-alt code {
  font: 13px var(--vp-font-family-mono);
  background: transparent;
  padding: 0;
  color: inherit;
}

.dl-cmd {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
  margin-top: 12px;
  padding: 10px 12px 10px 14px;
  border-radius: 8px;
  background: var(--vp-c-default-soft);
  font: 13px var(--vp-font-family-mono);
  overflow-x: auto;
}

.dl-cmd code {
  white-space: pre;
  background: transparent;
  padding: 0;
  color: var(--vp-c-text-1);
  font: inherit;
}

.dl-cmd button {
  border: 0;
  border-radius: 6px;
  padding: 4px 10px;
  background: var(--vp-c-bg);
  color: var(--vp-c-text-1);
  font: 600 12.5px var(--vp-font-family-base);
  cursor: pointer;
  flex: none;
}
</style>
