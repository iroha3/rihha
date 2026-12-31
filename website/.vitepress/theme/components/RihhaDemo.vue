<script setup lang="ts">
import { onBeforeUnmount, onMounted, reactive, ref } from 'vue'

defineProps<{ compact?: boolean }>()

type ColId = 'backlog' | 'rpi' | 'pc' | 'needme'
type DevId = 'rpi' | 'pc'
type ToastTone = 'neutral' | 'pc' | 'rpi' | 'route' | 'brand' | 'done'

interface AbstractCard {
  id: string
  home: DevId // which device owns this task's repo/env
  col: ColId
  state: 'idle' | 'running' | 'rerouting' | 'needme'
  progress: number // 0..100
  rerouted: boolean
  hasComment: boolean
  barW1: string
  barW2: string
}

interface AgentStep {
  tool: string
  label: string
}

interface DeviceRuntime {
  status: 'idle' | 'running' | 'rerouting'
  tool: string
  label: string
  stepIdx: number
}

const COLUMNS: { id: ColId; label: string }[] = [
  { id: 'backlog', label: 'Backlog' },
  { id: 'rpi', label: 'RPi' },
  { id: 'pc', label: 'PC' },
  { id: 'needme', label: 'Need Me' },
]

// Column center X percentages inside the board inner grid (4 equal cols)
const COL_X: Record<ColId, number> = {
  backlog: 12.5,
  rpi: 37.5,
  pc: 62.5,
  needme: 87.5,
}

const AGENT_STEPS: Record<DevId, AgentStep[]> = {
  pc: [
    { tool: 'read', label: '读代码仓' },
    { tool: 'edit', label: '修改实现' },
    { tool: 'test', label: '跑单测 ✓' },
  ],
  rpi: [
    { tool: 'read', label: '读任务' },
    { tool: 'bash', label: '跑巡检' },
    { tool: 'done', label: '写总结 ✓' },
  ],
}

function makeCards(): AbstractCard[] {
  return [
    {
      id: 'c1',
      home: 'pc',
      col: 'backlog',
      state: 'idle',
      progress: 0,
      rerouted: false,
      hasComment: false,
      barW1: '78%',
      barW2: '52%',
    },
    {
      id: 'c2',
      home: 'rpi',
      col: 'backlog',
      state: 'idle',
      progress: 0,
      rerouted: false,
      hasComment: false,
      barW1: '68%',
      barW2: '44%',
    },
  ]
}

const boardRef = ref<HTMLElement | null>(null)
const cards = ref<AbstractCard[]>(makeCards())

const devState = reactive<Record<DevId, DeviceRuntime>>({
  rpi: { status: 'idle', tool: 'idle', label: '待命中', stepIdx: -1 },
  pc: { status: 'idle', tool: 'idle', label: '待命中', stepIdx: -1 },
})

// Virtual cursor + floating dragged card for cinematic auto-pilot
const cursor = reactive({
  visible: false,
  x: 16,
  y: 44,
  grabbing: false,
  instant: false,
})

const ghost = reactive({
  visible: false,
  home: 'pc' as DevId,
  barW1: '78%',
  barW2: '52%',
  x: 16,
  y: 44,
  instant: false,
})

// Progressive-disclosure toast (one concise concept per beat)
const toast = reactive<{
  key: number
  visible: boolean
  tag: string
  text: string
  tone: ToastTone
}>({
  key: 0,
  visible: false,
  tag: '',
  text: '',
  tone: 'neutral',
})

// Story progress dots during auto-pilot (0..2)
const storyStep = ref<number>(0)

const manualDoneOnce = ref<boolean>(false)

const hiddenCardId = ref<string | null>(null)
const manualMode = ref(false)
const hovering = ref(false)
const dragOverCol = ref<ColId | null>(null)
const draggingId = ref<string | null>(null)

let isAuto = true
let loopSeq = 0
let destroyed = false
let toastTimer: ReturnType<typeof setTimeout> | null = null
let resumeTimer: ReturnType<typeof setTimeout> | null = null

const sleep = (ms: number) => new Promise<void>((r) => setTimeout(r, ms))

function cardsIn(col: ColId) {
  return cards.value.filter((c) => c.col === col && c.id !== hiddenCardId.value)
}

function setDeviceIdle(dev: DevId) {
  devState[dev].status = 'idle'
  devState[dev].tool = 'idle'
  devState[dev].label = '待命中'
  devState[dev].stepIdx = -1
}

function showToast(tag: string, text: string, tone: ToastTone = 'neutral', durationMs = 0) {
  if (toastTimer) {
    clearTimeout(toastTimer)
    toastTimer = null
  }
  toast.key++
  toast.tag = tag
  toast.text = text
  toast.tone = tone
  toast.visible = true

  if (durationMs > 0) {
    toastTimer = setTimeout(() => {
      toast.visible = false
    }, durationMs)
  }
}

function hideToast() {
  if (toastTimer) {
    clearTimeout(toastTimer)
    toastTimer = null
  }
  toast.visible = false
}

function resetStage() {
  cards.value = makeCards()
  setDeviceIdle('rpi')
  setDeviceIdle('pc')
  hiddenCardId.value = null
  ghost.visible = false
  cursor.grabbing = false
  hideToast()
}

async function runCardOnDevice(
  card: AbstractCard,
  dev: DevId,
  seq: number,
  narrate: boolean,
  beat = ''
): Promise<void> {
  if (destroyed || seq !== loopSeq) return

  card.col = dev
  card.state = 'running'
  card.progress = 0
  devState[dev].status = 'running'

  const wrongDevice = card.home !== dev && !card.rerouted
  const plan = AGENT_STEPS[dev]

  if (narrate) {
    showToast(
      beat ? `${beat} · 执行` : `pi @ ${dev.toUpperCase()}`,
      dev === 'pc'
        ? '拉起 PC 上的 pi Agent：读代码、修改并跑测试'
        : '唤醒树莓派上的 pi Agent，24h 后台自主执行',
      dev
    )
  } else {
    showToast(`pi @ ${dev.toUpperCase()}`, `${dev.toUpperCase()} 已拉起本地 pi Agent 干活...`, dev)
  }

  // Animate progress synced with pi Agent tool steps
  const ticks = wrongDevice ? 9 : 21
  for (let i = 1; i <= ticks; i++) {
    if (wrongDevice) {
      devState[dev].stepIdx = 0
      devState[dev].tool = 'read'
      devState[dev].label = '检查本地环境'
    } else {
      const sIdx = Math.min(plan.length - 1, Math.floor(((i - 1) / ticks) * plan.length))
      devState[dev].stepIdx = sIdx
      devState[dev].tool = plan[sIdx].tool
      devState[dev].label = plan[sIdx].label
    }
    await sleep(85)
    if (destroyed || seq !== loopSeq) return
    card.progress = wrongDevice ? Math.round((i / ticks) * 40) : Math.round((i / ticks) * 100)
  }

  // Silent same-card reroute if dropped on the wrong device column!
  if (wrongDevice) {
    const target: DevId = card.home
    card.state = 'rerouting'
    devState[dev].status = 'rerouting'
    devState[dev].tool = 'move'
    devState[dev].label = `无此仓 → ${target.toUpperCase()}`
    showToast(
      '静默转单',
      `${dev.toUpperCase()} 的 pi 发现缺少仓库，静默转给 ${target.toUpperCase()}`,
      'route'
    )

    await sleep(1150)
    if (destroyed || seq !== loopSeq) return

    setDeviceIdle(dev)
    card.rerouted = true
    card.state = 'idle'
    card.progress = 0
    card.col = target

    await sleep(360)
    if (destroyed || seq !== loopSeq) return
    await runCardOnDevice(card, target, seq, narrate, beat)
    return
  }

  // Handoff to Need Me
  setDeviceIdle(dev)
  card.progress = 0
  card.hasComment = true
  card.state = 'needme'
  card.col = 'needme'

  if (narrate) {
    storyStep.value = Math.max(storyStep.value, 1)
    showToast(
      beat ? `${beat} · 交付` : 'Need Me',
      beat
        ? dev === 'pc'
          ? '写完验证总结，把卡片移进 Need Me 推送给你'
          : '同样把卡片移进 Need Me，等你有空验收'
        : 'pi 写完验证总结，移进 Need Me 推送给你',
      'brand'
    )
  } else {
    showToast(
      'Need Me',
      manualDoneOnce.value
        ? '已交付到 Need Me · 点卡片验收，或试试故意拖错列'
        : 'pi 干完已交回 Need Me！点击这张卡片打勾验收',
      'brand'
    )
  }
}

async function animateCursorDrag(card: AbstractCard, targetCol: ColId, seq: number) {
  const fromX = COL_X[card.col]
  const slotIdx = cardsIn(card.col).findIndex((c) => c.id === card.id)
  const fromY = slotIdx <= 0 ? 43 : 69
  const toX = COL_X[targetCol]
  const toY = 47

  // Glide to card
  cursor.visible = true
  cursor.instant = false
  cursor.grabbing = false
  cursor.x = fromX
  cursor.y = fromY
  await sleep(660)
  if (!isAuto || destroyed || seq !== loopSeq) return

  // Pick up card
  cursor.grabbing = true
  hiddenCardId.value = card.id
  ghost.home = card.home
  ghost.barW1 = card.barW1
  ghost.barW2 = card.barW2
  ghost.instant = true
  ghost.x = fromX
  ghost.y = fromY
  ghost.visible = true
  await sleep(45)
  if (!isAuto || destroyed || seq !== loopSeq) return

  // Drag smoothly to target column
  ghost.instant = false
  cursor.x = toX
  cursor.y = toY
  ghost.x = toX
  ghost.y = toY
  await sleep(820)
  if (!isAuto || destroyed || seq !== loopSeq) return

  // Drop
  cursor.grabbing = false
  ghost.visible = false
  hiddenCardId.value = null
  card.col = targetCol
  await sleep(170)
}

async function runAutoPilot() {
  const seq = ++loopSeq
  if (typeof window !== 'undefined' && window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
    isAuto = false
    showToast('提示', '把卡片拖进 RPi 或 PC 列，唤醒对应设备的 pi Agent', 'neutral')
    return
  }

  while (isAuto && !destroyed && seq === loopSeq) {
    resetStage()
    storyStep.value = 0
    cursor.instant = true
    cursor.x = 22
    cursor.y = 78
    cursor.visible = true

    // Step 1: Drag into device column
    showToast('1 / 3 · 派发', '把任务卡片拖进 PC 列，交给家里的电脑', 'neutral')
    await sleep(850)
    if (!isAuto || destroyed || seq !== loopSeq) break

    const c1 = cards.value.find((c) => c.id === 'c1')!
    await animateCursorDrag(c1, 'pc', seq)
    if (!isAuto || destroyed || seq !== loopSeq) break

    // Step 2: PC wakes local pi Agent -> Need Me
    storyStep.value = 1
    cursor.x = 76
    cursor.y = 80
    await runCardOnDevice(c1, 'pc', seq, true, '2 / 3')
    if (!isAuto || destroyed || seq !== loopSeq) break
    await sleep(1750)
    if (!isAuto || destroyed || seq !== loopSeq) break

    // Step 3: Multi-device independence (RPi)
    storyStep.value = 2
    showToast('3 / 3 · 多设备', '再拖一张到 RPi 列，唤醒树莓派上的 pi Agent', 'rpi')
    await sleep(650)
    if (!isAuto || destroyed || seq !== loopSeq) break

    const c2 = cards.value.find((c) => c.id === 'c2')!
    await animateCursorDrag(c2, 'rpi', seq)
    if (!isAuto || destroyed || seq !== loopSeq) break
    cursor.x = 24
    cursor.y = 80
    await runCardOnDevice(c2, 'rpi', seq, true, '3 / 3')
    if (!isAuto || destroyed || seq !== loopSeq) break
    await sleep(1700)
    if (!isAuto || destroyed || seq !== loopSeq) break
  }
}

// OneScreen-style interaction: pointer in = manual playground, pointer out = gentle auto resume
function onStageEnter() {
  hovering.value = true
  if (resumeTimer) clearTimeout(resumeTimer)
  if (isAuto) {
    isAuto = false
    loopSeq++
    manualMode.value = true
    cursor.visible = false
    ghost.visible = false
    hiddenCardId.value = null
    hideToast()
    setDeviceIdle('rpi')
    setDeviceIdle('pc')
    for (const c of cards.value) {
      if (c.state === 'running' || c.state === 'rerouting') {
        c.state = 'idle'
        c.progress = 0
        c.col = 'backlog'
      }
    }
    const hasNeedMe = cards.value.some((c) => c.col === 'needme')
    if (hasNeedMe) {
      showToast('Need Me', 'pi 干完已交回 Need Me，点击卡片打勾验收', 'brand')
    } else {
      showToast('动手试试', '把 Backlog 卡片拖进 RPi / PC 列（或轻点卡片）', 'neutral')
    }
  }
}

function onStageLeave() {
  hovering.value = false
  dragOverCol.value = null
  if (resumeTimer) clearTimeout(resumeTimer)
  resumeTimer = setTimeout(() => {
    if (!hovering.value && !isAuto && devState.rpi.status === 'idle' && devState.pc.status === 'idle') {
      manualMode.value = false
      isAuto = true
      runAutoPilot()
    }
  }, 1600)
}

function onDragStart(card: AbstractCard, e: DragEvent) {
  onStageEnter()
  if (card.state === 'running' || card.state === 'rerouting') {
    e.preventDefault()
    return
  }
  draggingId.value = card.id
  if (e.dataTransfer) {
    e.dataTransfer.effectAllowed = 'move'
    e.dataTransfer.setData('text/plain', card.id)
  }
}

function onDragEnd() {
  draggingId.value = null
  dragOverCol.value = null
}

function onDragLeave(col: ColId) {
  if (dragOverCol.value === col) dragOverCol.value = null
}

async function onDrop(col: ColId) {
  const id = draggingId.value
  draggingId.value = null
  dragOverCol.value = null
  if (!id) return
  const card = cards.value.find((c) => c.id === id)
  if (!card || card.col === col) return
  await moveCardManual(card, col)
}

async function moveCardManual(card: AbstractCard, col: ColId) {
  onStageEnter()
  const seq = ++loopSeq
  setDeviceIdle('rpi')
  setDeviceIdle('pc')
  for (const other of cards.value) {
    if (other.id !== card.id && (other.state === 'running' || other.state === 'rerouting')) {
      other.state = 'idle'
      other.progress = 0
    }
  }

  if (col === 'rpi' || col === 'pc') {
    card.rerouted = false
    await runCardOnDevice(card, col, seq, false)
  } else {
    card.col = col
    card.state = col === 'needme' ? 'needme' : 'idle'
    card.progress = 0
    if (col === 'backlog') {
      showToast('Backlog', '已放回草稿安全区，Runner 不会触碰', 'neutral', 2000)
    }
  }
}

function onCardClick(card: AbstractCard, ev: MouseEvent) {
  onStageEnter()
  if (card.state === 'running' || card.state === 'rerouting') return
  if (card.col === 'backlog') {
    moveCardManual(card, card.home)
  } else if (card.col === 'needme') {
    fireConfetti(ev.clientX, ev.clientY)
    manualDoneOnce.value = true
    showToast('完成 ✓', '验收打勾完成！把卡片拖进 RPi 试试静默转单', 'done')
    card.col = 'backlog'
    card.state = 'idle'
    card.hasComment = false
    card.rerouted = false
  }
}

function fireConfetti(cx: number, cy: number) {
  if (typeof document === 'undefined') return
  const box = document.createElement('div')
  box.style.cssText = 'position:fixed;inset:0;pointer-events:none;z-index:9999;overflow:hidden'
  document.body.appendChild(box)
  const colors = ['#ff7a59', '#2a9d8f', '#ffd166', '#4cc9f0', '#d9483b']
  const pts: { el: HTMLDivElement; vx: number; vy: number; rot: number }[] = []
  for (let i = 0; i < 24; i++) {
    const p = document.createElement('div')
    const sz = 5 + Math.random() * 5
    p.style.cssText = `position:absolute;left:${cx}px;top:${cy}px;width:${sz}px;height:${sz * (Math.random() > 0.4 ? 1.5 : 1)}px;background:${colors[i % colors.length]};border-radius:${Math.random() > 0.5 ? '50%' : '2px'}`
    const a = Math.random() * Math.PI * 2
    const spd = 70 + Math.random() * 140
    pts.push({ el: p, vx: Math.cos(a) * spd, vy: Math.sin(a) * spd - 60, rot: (Math.random() - 0.5) * 600 })
    box.appendChild(p)
  }
  let s: number | null = null
  const step = (ts: number) => {
    if (!s) s = ts
    const pr = (ts - s) / 850
    if (pr > 1) {
      box.remove()
      return
    }
    for (const pt of pts) {
      const x = pt.vx * pr
      const y = pt.vy * pr + 260 * pr * pr
      pt.el.style.transform = `translate3d(${x}px,${y}px,0) rotate(${pt.rot * pr}deg)`
      pt.el.style.opacity = String(1 - Math.pow(pr, 1.5))
    }
    requestAnimationFrame(step)
  }
  requestAnimationFrame(step)
}

onMounted(() => {
  runAutoPilot()
})

onBeforeUnmount(() => {
  destroyed = true
  loopSeq++
  if (toastTimer) clearTimeout(toastTimer)
  if (resumeTimer) clearTimeout(resumeTimer)
})
</script>

<template>
  <div
    class="os-stage"
    :class="{ 'is-hero': compact }"
    :data-rpi="devState.rpi.status"
    :data-pc="devState.pc.status"
    @pointerenter="onStageEnter"
    @pointerleave="onStageLeave"
  >
    <!-- Left Device: RPi + embedded pi Agent micro-console -->
    <div class="os-host is-rpi">
      <div class="os-host-top">
        <svg viewBox="0 0 48 48" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <rect x="7" y="12" width="34" height="24" rx="4" />
          <rect x="14" y="18" width="10" height="10" rx="2" />
          <path d="M29 19h6M29 24h6M29 29h4" />
          <path d="M13 12V9M19 12V9M25 12V9M31 12V9" />
        </svg>
        <div class="os-host-id">
          <b>RPi</b>
          <code>arm64</code>
        </div>
      </div>

      <!-- Mini pi Agent screen inside the device -->
      <div class="os-agent-box">
        <div class="os-agent-head">
          <span class="os-pi-badge">π</span>
          <span class="os-agent-title">pi agent</span>
          <span class="os-agent-dot"></span>
        </div>
        <div class="os-agent-line">
          <span class="os-agent-tool">{{ devState.rpi.tool }}</span>
          <span class="os-agent-msg">{{ devState.rpi.label }}</span>
        </div>
        <div class="os-agent-bars" aria-hidden="true">
          <span class="b1"></span>
          <span class="b2"></span>
          <span class="b3"></span>
        </div>
      </div>
    </div>

    <!-- Left Signal Cable -->
    <div class="os-cab is-l" aria-hidden="true"></div>

    <!-- Center Abstract Kanban Board -->
    <div ref="boardRef" class="os-board" :class="{ manual: manualMode }">
      <!-- Minimalist Top Chrome -->
      <div class="os-bar">
        <div class="os-bar-left">
          <img class="os-app-av" src="/avatar.jpg" alt="" />
          <span class="os-app-name">Rihha</span>
        </div>

        <!-- Subtle 3-beat story progress dots in auto mode / Manual badge in interactive mode -->
        <div v-if="!manualMode" class="os-steps" aria-hidden="true">
          <span v-for="idx in 3" :key="idx" :class="{ active: storyStep >= idx - 1, current: storyStep === idx - 1 }"></span>
        </div>
        <span v-else class="os-mode-chip">手动体验中</span>
      </div>

      <!-- Progressive Disclosure Floating Toast -->
      <div class="os-toast-slot" aria-live="polite">
        <transition name="os-toast" mode="out-in">
          <div v-if="toast.visible" :key="toast.key" class="os-toast" :class="`tone-${toast.tone}`">
            <span class="os-toast-tag">{{ toast.tag }}</span>
            <span class="os-toast-text">{{ toast.text }}</span>
          </div>
        </transition>
      </div>

      <!-- 4 Abstract Columns -->
      <div class="os-cols">
        <div
          v-for="col in COLUMNS"
          :key="col.id"
          class="os-col"
          :class="[
            `c-${col.id}`,
            { 'is-over': dragOverCol === col.id },
            { 'is-busy': (col.id === 'rpi' && devState.rpi.status !== 'idle') || (col.id === 'pc' && devState.pc.status !== 'idle') },
          ]"
          @dragover.prevent="dragOverCol = col.id"
          @dragleave="onDragLeave(col.id)"
          @drop.prevent="onDrop(col.id)"
        >
          <div class="os-col-label">{{ col.label }}</div>

          <div class="os-col-body">
            <div
              v-for="card in cardsIn(col.id)"
              :key="card.id"
              class="os-card"
              :class="[
                `home-${card.home}`,
                `st-${card.state}`,
              ]"
              draggable="true"
              @dragstart="onDragStart(card, $event)"
              @dragend="onDragEnd"
              @click="onCardClick(card, $event)"
            >
              <div class="os-card-head">
                <span class="os-chip"></span>
                <span v-if="card.state === 'running'" class="os-av is-bot" title="pi Agent 执行中"></span>
                <span v-else-if="card.state === 'rerouting'" class="os-av is-route" title="静默转单"></span>
                <span v-else-if="card.state === 'needme'" class="os-av is-human" title="待你验收"></span>
              </div>
              <div class="os-skel" :style="{ width: card.barW1 }"></div>
              <div class="os-skel s2" :style="{ width: card.barW2 }"></div>

              <div v-if="card.hasComment" class="os-cm-pill" aria-hidden="true">
                <span></span>
              </div>

              <!-- Running shimmer / progress bar -->
              <div v-if="card.state === 'running' || card.state === 'rerouting'" class="os-prog">
                <span :style="{ width: card.progress + '%' }"></span>
              </div>
            </div>
          </div>
        </div>
      </div>

      <!-- Floating Abstract Card (for auto-pilot drag animation) -->
      <div
        v-if="ghost.visible"
        class="os-ghost"
        :class="[`home-${ghost.home}`, { instant: ghost.instant }]"
        :style="{ left: ghost.x + '%', top: ghost.y + '%' }"
        aria-hidden="true"
      >
        <div class="os-card-head"><span class="os-chip"></span></div>
        <div class="os-skel" :style="{ width: ghost.barW1 }"></div>
        <div class="os-skel s2" :style="{ width: ghost.barW2 }"></div>
      </div>

      <!-- Virtual Cursor (OneScreen style!) -->
      <svg
        class="os-cursor"
        :class="{ show: cursor.visible, grab: cursor.grabbing, instant: cursor.instant }"
        :style="{ left: cursor.x + '%', top: cursor.y + '%' }"
        viewBox="0 0 20 24"
        aria-hidden="true"
      >
        <path d="M2 2l15 9-6.5 1.5L7 19z" fill="#fff" stroke="#14161a" stroke-width="1.6" stroke-linejoin="round" />
      </svg>
    </div>

    <!-- Right Signal Cable -->
    <div class="os-cab is-r" aria-hidden="true"></div>

    <!-- Right Device: PC + embedded pi Agent micro-console -->
    <div class="os-host is-pc">
      <div class="os-host-top">
        <svg viewBox="0 0 48 48" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <rect x="14" y="5" width="20" height="38" rx="3" />
          <circle cx="24" cy="14" r="2" />
          <path d="M19 34h10" />
        </svg>
        <div class="os-host-id">
          <b>PC</b>
          <code>amd64</code>
        </div>
      </div>

      <!-- Mini pi Agent screen inside the device -->
      <div class="os-agent-box">
        <div class="os-agent-head">
          <span class="os-pi-badge">π</span>
          <span class="os-agent-title">pi agent</span>
          <span class="os-agent-dot"></span>
        </div>
        <div class="os-agent-line">
          <span class="os-agent-tool">{{ devState.pc.tool }}</span>
          <span class="os-agent-msg">{{ devState.pc.label }}</span>
        </div>
        <div class="os-agent-bars" aria-hidden="true">
          <span class="b1"></span>
          <span class="b2"></span>
          <span class="b3"></span>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.os-stage {
  --c-rpi: #2a9d8f;
  --c-pc: #e8634c;
  --c-route: #f4a261;

  display: grid;
  grid-template-areas: "a cl m cr b";
  grid-template-columns: auto minmax(18px, 1fr) minmax(0, 3.3fr) minmax(18px, 1fr) auto;
  align-items: center;
  margin: 28px 0 44px;
  user-select: none;
  -webkit-user-select: none;
}

.is-rpi { grid-area: a; --c: var(--c-rpi); }
.is-pc  { grid-area: b; --c: var(--c-pc); }
.os-board { grid-area: m; min-width: 0; }
.os-cab.is-l { grid-area: cl; --c: var(--c-rpi); }
.os-cab.is-r { grid-area: cr; --c: var(--c-pc); }

/* Flanking Hardware Nodes with embedded pi Agent screen */
.os-host {
  width: 158px;
  padding: 12px;
  border: 1.5px solid var(--vp-c-divider);
  border-radius: 16px;
  background: var(--vp-c-bg-soft);
  color: var(--vp-c-text-3);
  transition: border-color 0.3s, color 0.3s, box-shadow 0.3s;
}

.os-host-top {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 10px;
}

.os-host-top svg {
  width: 34px;
  height: 34px;
  flex-shrink: 0;
}

.os-host-id {
  text-align: left;
  line-height: 1.2;
}

.os-host-id b {
  display: block;
  color: var(--vp-c-text-1);
  font-size: 14px;
}

.os-host-id code {
  font-size: 11px;
  color: var(--vp-c-text-3);
  background: transparent;
  padding: 0;
}

/* Mini pi Agent Console inside each device */
.os-agent-box {
  border-radius: 10px;
  padding: 8px 9px;
  background: #14171e;
  border: 1px solid #262b36;
  color: #cbd5e1;
  text-align: left;
  transition: border-color 0.25s, box-shadow 0.25s;
}

.os-agent-head {
  display: flex;
  align-items: center;
  gap: 5px;
  margin-bottom: 6px;
}

.os-pi-badge {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 16px;
  height: 16px;
  border-radius: 4px;
  background: rgba(255, 255, 255, 0.1);
  color: #94a3b8;
  font-family: var(--vp-font-family-mono);
  font-size: 11px;
  font-weight: 800;
  transition: background 0.25s, color 0.25s;
}

.os-agent-title {
  font-family: var(--vp-font-family-mono);
  font-size: 10.5px;
  font-weight: 700;
  color: #94a3b8;
}

.os-agent-dot {
  margin-left: auto;
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: #475569;
  transition: background 0.25s, box-shadow 0.25s;
}

.os-agent-line {
  display: flex;
  align-items: center;
  gap: 5px;
  font-family: var(--vp-font-family-mono);
  font-size: 10.5px;
  line-height: 1.3;
  margin-bottom: 7px;
  min-height: 16px;
}

.os-agent-tool {
  padding: 1px 5px;
  border-radius: 4px;
  background: rgba(255, 255, 255, 0.08);
  color: #94a3b8;
  font-weight: 700;
  flex-shrink: 0;
}

.os-agent-msg {
  font-family: var(--vp-font-family-base);
  font-size: 11px;
  color: #94a3b8;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

/* Abstract live terminal code activity bars inside pi agent */
.os-agent-bars {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.os-agent-bars span {
  display: block;
  height: 3.5px;
  border-radius: 99px;
  background: rgba(255, 255, 255, 0.1);
  transition: width 0.25s, background 0.25s;
}

.os-agent-bars .b1 { width: 72%; }
.os-agent-bars .b2 { width: 48%; }
.os-agent-bars .b3 { width: 60%; }

@keyframes os-code-pulse {
  0%, 100% { opacity: 0.35; transform: scaleX(0.75); }
  50%      { opacity: 1;    transform: scaleX(1); }
}

/* Active host highlights */
.os-stage[data-rpi="running"] .is-rpi,
.os-stage[data-pc="running"] .is-pc {
  border-color: var(--c);
  color: var(--c);
  box-shadow: 0 10px 26px -16px var(--c);
}

.os-stage[data-rpi="running"] .is-rpi .os-agent-box,
.os-stage[data-pc="running"] .is-pc .os-agent-box {
  border-color: color-mix(in srgb, var(--c) 65%, #262b36);
  box-shadow: inset 0 0 18px -12px var(--c);
}

.os-stage[data-rpi="running"] .is-rpi .os-pi-badge,
.os-stage[data-pc="running"] .is-pc .os-pi-badge {
  background: var(--c);
  color: #fff;
}

.os-stage[data-rpi="running"] .is-rpi .os-agent-title,
.os-stage[data-pc="running"] .is-pc .os-agent-title,
.os-stage[data-rpi="running"] .is-rpi .os-agent-msg,
.os-stage[data-pc="running"] .is-pc .os-agent-msg {
  color: #f1f5f9;
}

.os-stage[data-rpi="running"] .is-rpi .os-agent-tool,
.os-stage[data-pc="running"] .is-pc .os-agent-tool {
  background: color-mix(in srgb, var(--c) 26%, transparent);
  color: #fff;
}

.os-stage[data-rpi="running"] .is-rpi .os-agent-dot,
.os-stage[data-pc="running"] .is-pc .os-agent-dot {
  background: var(--c);
  box-shadow: 0 0 9px var(--c);
}

.os-stage[data-rpi="running"] .is-rpi .os-agent-bars span,
.os-stage[data-pc="running"] .is-pc .os-agent-bars span {
  background: var(--c);
  transform-origin: left center;
  animation: os-code-pulse 0.9s ease-in-out infinite;
}

.os-stage[data-rpi="running"] .is-rpi .os-agent-bars .b2,
.os-stage[data-pc="running"] .is-pc .os-agent-bars .b2 {
  animation-delay: 0.2s;
}

.os-stage[data-rpi="running"] .is-rpi .os-agent-bars .b3,
.os-stage[data-pc="running"] .is-pc .os-agent-bars .b3 {
  animation-delay: 0.4s;
}

/* Rerouting state */
.os-stage[data-rpi="rerouting"] .is-rpi,
.os-stage[data-pc="rerouting"] .is-pc {
  border-color: var(--c-route);
  color: var(--c-route);
}

.os-stage[data-rpi="rerouting"] .is-rpi .os-pi-badge,
.os-stage[data-pc="rerouting"] .is-pc .os-pi-badge,
.os-stage[data-rpi="rerouting"] .is-rpi .os-agent-dot,
.os-stage[data-pc="rerouting"] .is-pc .os-agent-dot {
  background: var(--c-route);
  color: #14171e;
}

.os-stage[data-rpi="rerouting"] .is-rpi .os-agent-tool,
.os-stage[data-pc="rerouting"] .is-pc .os-agent-tool {
  background: color-mix(in srgb, var(--c-route) 28%, transparent);
  color: #fde68a;
}

.os-stage[data-rpi="rerouting"] .is-rpi .os-agent-msg,
.os-stage[data-pc="rerouting"] .is-pc .os-agent-msg {
  color: #fde68a;
}

/* Signal Cables */
.os-cab {
  height: 4px;
  border-radius: 2px;
  background: var(--vp-c-divider);
}

@keyframes os-flow {
  to { background-position: 20px 0; }
}

.os-stage[data-rpi="running"] .os-cab.is-l,
.os-stage[data-pc="running"] .os-cab.is-r {
  background: repeating-linear-gradient(90deg, var(--c) 0 10px, transparent 10px 20px);
  animation: os-flow 0.65s linear infinite;
}

.os-stage[data-rpi="rerouting"] .os-cab.is-l,
.os-stage[data-pc="rerouting"] .os-cab.is-r {
  background: repeating-linear-gradient(90deg, var(--c-route) 0 10px, transparent 10px 20px);
  animation: os-flow 0.45s linear infinite;
}

.os-cab.is-r {
  animation-direction: reverse !important;
}

/* Center Framed Abstract Kanban Board */
.os-board {
  position: relative;
  aspect-ratio: 16 / 10;
  min-height: 310px;
  border-radius: 16px;
  border: 6px solid #1d2026;
  outline: 1px solid var(--vp-c-divider);
  background: var(--vp-c-bg-soft);
  overflow: hidden;
  display: flex;
  flex-direction: column;
  box-shadow: 0 22px 44px -26px rgba(0, 0, 0, 0.45);
}

.dark .os-board {
  border-color: #2b303a;
  background: #14171d;
}

/* Top Bar */
.os-bar {
  height: 34px;
  padding: 0 14px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  border-bottom: 1px solid var(--vp-c-divider);
  background: var(--vp-c-bg);
  flex-shrink: 0;
}

.os-bar-left {
  display: flex;
  align-items: center;
  gap: 8px;
}

.os-app-av {
  width: 20px;
  height: 20px;
  border-radius: 6px;
  object-fit: cover;
  display: block;
  box-shadow: 0 0 0 1px rgba(0, 0, 0, 0.06);
}

.os-app-name {
  font-weight: 800;
  font-size: 13px;
  letter-spacing: -0.01em;
  color: var(--vp-c-text-1);
}

/* 3-beat story progress dots */
.os-steps {
  display: flex;
  align-items: center;
  gap: 5px;
}

.os-steps span {
  width: 6px;
  height: 6px;
  border-radius: 99px;
  background: var(--vp-c-divider);
  transition: width 0.25s ease, background-color 0.25s ease;
}

.os-steps span.active {
  background: color-mix(in srgb, var(--vp-c-brand-1) 45%, transparent);
}

.os-steps span.current {
  width: 18px;
  background: var(--vp-c-brand-1);
}

.os-mode-chip {
  font-size: 11px;
  font-weight: 700;
  padding: 1px 8px;
  border-radius: 999px;
  background: var(--vp-c-brand-soft);
  color: var(--vp-c-brand-1);
}

/* Progressive Disclosure Toast Slot */
.os-toast-slot {
  min-height: 36px;
  padding: 8px 12px 0;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.os-toast {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  max-width: 100%;
  padding: 4px 12px 4px 5px;
  border-radius: 999px;
  background: var(--vp-c-bg);
  border: 1px solid var(--vp-c-divider);
  box-shadow: 0 4px 14px -8px rgba(0, 0, 0, 0.22);
  font-size: 12px;
  line-height: 1.3;
  color: var(--vp-c-text-1);
}

.dark .os-toast {
  background: #1d222b;
  border-color: #2f3644;
}

.os-toast-tag {
  flex-shrink: 0;
  padding: 2px 8px;
  border-radius: 999px;
  font-size: 10.5px;
  font-weight: 800;
  letter-spacing: 0.01em;
  background: var(--vp-c-default-soft);
  color: var(--vp-c-text-2);
}

.os-toast.tone-pc .os-toast-tag    { background: color-mix(in srgb, var(--c-pc) 18%, transparent); color: var(--c-pc); }
.os-toast.tone-rpi .os-toast-tag   { background: color-mix(in srgb, var(--c-rpi) 18%, transparent); color: var(--c-rpi); }
.os-toast.tone-route .os-toast-tag { background: color-mix(in srgb, var(--c-route) 22%, transparent); color: #d97706; }
.os-toast.tone-brand .os-toast-tag { background: var(--vp-c-brand-1); color: #fff; }
.os-toast.tone-done .os-toast-tag  { background: #2a9d8f; color: #fff; }

.os-toast-text {
  font-weight: 600;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.os-toast-enter-active,
.os-toast-leave-active {
  transition: opacity 0.22s ease, transform 0.24s cubic-bezier(0.22, 1, 0.36, 1);
}

.os-toast-enter-from {
  opacity: 0;
  transform: translateY(-6px) scale(0.97);
}

.os-toast-leave-to {
  opacity: 0;
  transform: translateY(5px) scale(0.97);
}

/* 4 Abstract Columns */
.os-cols {
  flex: 1;
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 10px;
  padding: 10px 12px 12px;
}

.os-col {
  border-radius: 10px;
  background: var(--vp-c-bg);
  border: 1.5px solid transparent;
  padding: 8px;
  display: flex;
  flex-direction: column;
  gap: 8px;
  transition: border-color 0.2s, background-color 0.2s, box-shadow 0.2s;
}

.dark .os-col {
  background: #1b1f27;
}

.os-col.c-needme {
  background: color-mix(in srgb, var(--vp-c-brand-1) 5%, var(--vp-c-bg));
}

.os-col.is-over {
  border-color: var(--vp-c-brand-1);
  background: var(--vp-c-brand-soft);
}

.os-col.c-rpi.is-busy {
  border-color: color-mix(in srgb, var(--c-rpi) 65%, transparent);
}

.os-col.c-pc.is-busy {
  border-color: color-mix(in srgb, var(--c-pc) 65%, transparent);
}

.os-col-label {
  font-size: 11.5px;
  font-weight: 800;
  letter-spacing: 0.01em;
  color: var(--vp-c-text-2);
  padding: 0 2px 4px;
  border-bottom: 1px dashed var(--vp-c-divider);
}

.os-col.c-rpi .os-col-label { color: var(--c-rpi); }
.os-col.c-pc .os-col-label  { color: var(--c-pc); }
.os-col.c-needme .os-col-label { color: var(--vp-c-brand-1); }

.os-col-body {
  display: flex;
  flex-direction: column;
  gap: 8px;
  flex: 1;
}

/* Abstract Geometric Card */
.os-card,
.os-ghost {
  position: relative;
  border-radius: 9px;
  background: var(--vp-c-bg-soft);
  border: 1.5px solid var(--vp-c-divider);
  padding: 9px 9px 11px;
  overflow: hidden;
  transition: transform 0.16s ease, border-color 0.2s, box-shadow 0.2s;
}

.dark .os-card,
.dark .os-ghost {
  background: #232833;
}

.os-card {
  cursor: grab;
}

.os-card:hover {
  transform: translateY(-2px);
  box-shadow: 0 8px 18px -12px rgba(0, 0, 0, 0.35);
}

.os-card.st-running {
  cursor: default;
}

.os-col.c-pc .os-card.st-running {
  border-color: var(--c-pc);
}

.os-col.c-rpi .os-card.st-running {
  border-color: var(--c-rpi);
}

.os-card.st-rerouting {
  border-color: var(--c-route);
}

.os-card.st-needme {
  border-color: var(--vp-c-brand-1);
  cursor: pointer;
}

.os-card-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 8px;
}

/* Subtle color chip indicating card's native device */
.os-chip {
  width: 22px;
  height: 5px;
  border-radius: 99px;
  background: var(--c-pc);
}

.home-rpi .os-chip {
  background: var(--c-rpi);
}

/* Minimal avatar indicator dot */
.os-av {
  width: 14px;
  height: 14px;
  border-radius: 50%;
  display: inline-block;
  position: relative;
}

.os-av.is-bot {
  background: #2a9d8f;
  animation: os-pulse 1.1s ease-in-out infinite;
}

.os-av.is-bot::after {
  content: "";
  position: absolute;
  inset: 4px;
  border-radius: 50%;
  background: #fff;
}

.os-av.is-route {
  background: var(--c-route);
  animation: os-pulse 0.8s ease-in-out infinite;
}

.os-av.is-human {
  background: var(--vp-c-brand-1);
}

.os-av.is-human::after {
  content: "";
  position: absolute;
  left: 4px;
  top: 4px;
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: #ffe08a;
}

@keyframes os-pulse {
  0%, 100% { box-shadow: 0 0 0 0 rgba(42, 157, 143, 0.55); }
  50% { box-shadow: 0 0 0 6px rgba(42, 157, 143, 0); }
}

/* Abstract skeleton lines inside card (like OneScreen's abstract window!) */
.os-skel {
  height: 6px;
  border-radius: 99px;
  background: var(--vp-c-divider);
  margin-bottom: 5px;
}

.os-skel.s2 {
  height: 5px;
  opacity: 0.65;
  margin-bottom: 0;
}

/* Tiny delivered comment indicator */
.os-cm-pill {
  margin-top: 8px;
  display: flex;
  align-items: center;
}

.os-cm-pill span {
  display: inline-block;
  width: 34%;
  height: 4px;
  border-radius: 99px;
  background: color-mix(in srgb, var(--vp-c-brand-1) 55%, transparent);
}

/* Sleek bottom progress track inside running card */
.os-prog {
  position: absolute;
  left: 0;
  right: 0;
  bottom: 0;
  height: 3px;
  background: var(--vp-c-divider);
}

.os-prog span {
  display: block;
  height: 100%;
  background: linear-gradient(90deg, var(--c-rpi), #52d1c2);
  transition: width 0.08s linear;
}

.os-col.c-pc .os-prog span {
  background: linear-gradient(90deg, var(--c-pc), #ff9f68);
}

.os-card.st-rerouting .os-prog span {
  background: var(--c-route);
}

/* Floating Auto-Pilot Ghost Card */
.os-ghost {
  position: absolute;
  width: 21%;
  z-index: 9;
  pointer-events: none;
  transform: translate(-50%, -50%) rotate(-2.5deg) scale(1.04);
  box-shadow: 0 18px 34px -10px rgba(0, 0, 0, 0.42);
  border-color: var(--vp-c-brand-1);
  transition: left 0.8s cubic-bezier(0.4, 0, 0.2, 1), top 0.8s cubic-bezier(0.4, 0, 0.2, 1);
}

.os-ghost.instant {
  transition: none;
}

/* Virtual Cursor */
.os-cursor {
  position: absolute;
  width: 20px;
  z-index: 12;
  pointer-events: none;
  opacity: 0;
  transform: translate(-3px, -2px);
  filter: drop-shadow(0 2px 4px rgba(0, 0, 0, 0.4));
  transition: left 0.68s cubic-bezier(0.4, 0, 0.2, 1), top 0.68s cubic-bezier(0.4, 0, 0.2, 1), opacity 0.22s, transform 0.15s;
}

.os-cursor.show {
  opacity: 1;
}

.os-cursor.grab {
  transform: translate(-3px, -2px) scale(0.9);
  transition: left 0.8s cubic-bezier(0.4, 0, 0.2, 1), top 0.8s cubic-bezier(0.4, 0, 0.2, 1), opacity 0.22s, transform 0.15s;
}

.os-cursor.instant {
  transition: opacity 0.22s;
}

/* Compact hero variant: devices on top, board below, no cables */
.os-stage.is-hero {
  grid-template-areas: "a b" "m m";
  grid-template-columns: 1fr 1fr;
  gap: 12px 14px;
  margin: 0;
}

.os-stage.is-hero .os-cab {
  display: none;
}

.os-stage.is-hero .os-host {
  width: auto;
  padding: 9px 11px;
}

.os-stage.is-hero .os-host-top {
  margin-bottom: 6px;
}

.os-stage.is-hero .os-host-top svg {
  width: 26px;
  height: 26px;
}

.os-stage.is-hero .os-agent-box {
  padding: 5px 8px;
}

.os-stage.is-hero .os-agent-head {
  margin-bottom: 4px;
}

.os-stage.is-hero .os-agent-line {
  margin-bottom: 5px;
}

.os-stage.is-hero .os-agent-bars {
  gap: 3px;
}

/* Fixed-height board in the hero: height stays steady as the page width changes */
.os-stage.is-hero .os-board {
  aspect-ratio: auto;
  height: 320px;
  min-height: 0;
}

.os-stage.is-hero .os-toast-text {
  white-space: normal;
}

@media (max-width: 920px) {
  .os-stage {
    grid-template-areas: "a b" "m m";
    grid-template-columns: 1fr 1fr;
    gap: 14px;
  }
  .os-host {
    width: auto;
    padding: 12px;
  }
  .os-cab {
    display: none;
  }
  .os-board {
    aspect-ratio: auto;
    min-height: 290px;
  }
  .os-stage.is-hero .os-board {
    height: auto;
  }
  .os-cols {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .os-toast-text {
    white-space: normal;
  }
}

@media (prefers-reduced-motion: reduce) {
  * {
    animation: none !important;
    transition: none !important;
  }
}
</style>
