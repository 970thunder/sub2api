<template>
  <canvas ref="canvas" class="signal-field" aria-hidden="true" />
</template>

<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'

const canvas = ref<HTMLCanvasElement | null>(null)
type Trace = { x: number; y: number; phase: number; scale: number }

let observer: ResizeObserver | undefined
let frame = 0
let width = 0
let height = 0
let dpr = 1
let pointer = { x: 0.56, y: 0.48, inside: false }
let tearStarted = -Infinity
let traces: Trace[] = []
let context: CanvasRenderingContext2D | null = null
const motionPreference = window.matchMedia('(prefers-reduced-motion: reduce)')
let reducedMotion = motionPreference.matches

function hash(value: number): number {
  const next = Math.sin(value * 91.7 + 19.3) * 48371.13
  return next - Math.floor(next)
}

function resize(): void {
  const element = canvas.value
  if (!element) return
  const bounds = element.getBoundingClientRect()
  width = Math.max(1, bounds.width)
  height = Math.max(1, bounds.height)
  dpr = Math.min(window.devicePixelRatio || 1, 1.7)
  element.width = Math.round(width * dpr)
  element.height = Math.round(height * dpr)
  context = element.getContext('2d', { alpha: true })
  traces = Array.from({ length: 20 }, (_, index) => ({
    x: hash(index + 4),
    y: 0.1 + hash(index + 42) * 0.8,
    phase: hash(index + 125) * Math.PI * 2,
    scale: 0.5 + hash(index + 781) * 0.9,
  }))
  cancelAnimationFrame(frame)
  frame = requestAnimationFrame(draw)
}

function rail(path: number, t: number, now: number): { x: number; y: number } {
  const lane = path - 2.5
  const targetX = width * (0.52 + pointer.x * 0.09)
  const targetY = height * (0.48 + pointer.y * 0.08)
  const direction = path % 2 ? -1 : 1
  const startX = direction < 0 ? width + 22 : -22
  const startY = height * (0.08 + path * 0.17) + Math.sin(now * 0.00028 + path) * 11
  const endX = targetX + direction * width * (0.43 + (path % 3) * 0.055)
  const endY = targetY + lane * height * 0.095
  const bend = Math.sin(now * 0.00022 + path * 1.7) * height * 0.035
  const c1x = width * (direction < 0 ? 0.72 : 0.28)
  const c2x = width * (direction < 0 ? 0.68 : 0.32)
  const c1y = startY + (targetY - startY) * 0.1 + bend
  const c2y = targetY + lane * height * 0.04 - bend * 0.3
  const u = 1 - t
  return {
    x: u ** 3 * startX + 3 * u ** 2 * t * c1x + 3 * u * t ** 2 * c2x + t ** 3 * endX,
    y: u ** 3 * startY + 3 * u ** 2 * t * c1y + 3 * u * t ** 2 * c2y + t ** 3 * endY,
  }
}

function draw(now: number): void {
  const ctx = context
  if (!ctx) return
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0)
  ctx.clearRect(0, 0, width, height)

  const dark = document.documentElement.classList.contains('dark')
  const red = dark ? '#ff543c' : '#e4472e'
  const orange = dark ? '#ffad50' : '#ed8427'
  const ink = dark ? '#f9eddd' : '#221c19'
  const cell = width < 620 ? 56 : 78

  ctx.lineWidth = 1
  ctx.strokeStyle = dark ? 'rgba(255,239,220,.035)' : 'rgba(34,28,25,.047)'
  for (let x = cell; x < width; x += cell) {
    ctx.beginPath(); ctx.moveTo(x, 0); ctx.lineTo(x, height); ctx.stroke()
  }
  for (let y = cell; y < height; y += cell) {
    ctx.beginPath(); ctx.moveTo(0, y); ctx.lineTo(width, y); ctx.stroke()
  }

  ctx.save()
  ctx.globalCompositeOperation = dark ? 'screen' : 'multiply'
  for (let path = 0; path < 6; path++) {
    const color = path % 3 === 1 ? orange : red
    const alpha = dark ? 0.14 : 0.2
    ctx.beginPath()
    for (let index = 0; index <= 64; index++) {
      const t = index / 64
      const point = rail(path, t, now)
      const dx = point.x - pointer.x * width
      const dy = point.y - pointer.y * height
      const reach = pointer.inside ? Math.exp(-((dx * dx) / 13500 + (dy * dy) / 4200)) : 0
      const shear = Math.sin(dy * 0.21 + now * 0.016) * reach * (reducedMotion ? 0 : 24)
      const pulse = now - tearStarted
      const clickShear = pulse >= 0 && pulse < 650
        ? Math.sin((point.y - pointer.y * height) * 0.52 + pulse * 0.05) * (1 - pulse / 650) * 13
        : 0
      const y = point.y + shear + clickShear
      if (index === 0) ctx.moveTo(point.x, y)
      else ctx.lineTo(point.x, y)
    }
    ctx.strokeStyle = color
    ctx.globalAlpha = alpha + Math.sin(now * 0.0007 + path) * 0.025
    ctx.lineWidth = path === 2 || path === 3 ? 1.4 : 0.8
    ctx.stroke()

    if (!reducedMotion) {
      const progress = (now * (0.00007 + path * 0.000009) + path * 0.18) % 1
      const packet = rail(path, progress, now)
      ctx.globalAlpha = 0.82
      ctx.fillStyle = color
      ctx.fillRect(packet.x - 2, packet.y - 2, 4, 4)
      ctx.fillStyle = ink
      ctx.fillRect(packet.x + 4, packet.y - 1, 1.5, 1.5)
    }
  }

  for (let i = 0; i < traces.length; i++) {
    const mark = traces[i]
    const wobble = reducedMotion ? 0 : Math.sin(now * 0.0008 + mark.phase) * 5
    const tear = pointer.inside
      ? Math.sin((mark.y * height - pointer.y * height) * 0.48 + now * 0.013) * Math.exp(-Math.abs(mark.x * width - pointer.x * width) / 165) * 11
      : 0
    const x = mark.x * width + wobble + tear
    const y = mark.y * height + wobble * 0.35
    ctx.globalAlpha = 0.16 + (i % 4) * 0.035
    ctx.fillStyle = i % 4 === 0 ? orange : red
    ctx.fillRect(x, y, 1.5 + mark.scale, 1.5 + mark.scale)
  }
  ctx.restore()

  if (pointer.inside) {
    const px = pointer.x * width
    const py = pointer.y * height
    const pulse = now - tearStarted
    if (pulse >= 0 && pulse < 650) {
      const fade = 1 - pulse / 650
      for (let band = -3; band <= 3; band++) {
        const offset = Math.sin(band * 3.7 + pulse * 0.035) * fade * 21
        const y = py + band * 13 + offset
        ctx.fillStyle = band % 2 ? `rgba(237,132,39,${fade * 0.31})` : `rgba(228,71,46,${fade * 0.27})`
        ctx.fillRect(Math.max(0, px - width * 0.42), y, width * 0.84, 1 + fade * 2.4)
      }
    }
    const cursor = ctx.createLinearGradient(px - 18, py, px + 18, py)
    cursor.addColorStop(0, 'rgba(228,71,46,0)')
    cursor.addColorStop(0.5, dark ? 'rgba(255,84,60,.9)' : 'rgba(228,71,46,.76)')
    cursor.addColorStop(1, 'rgba(237,132,39,0)')
    ctx.fillStyle = cursor
    ctx.fillRect(px - 18, py, 36, 1)
  }

  if (!reducedMotion && document.visibilityState === 'visible') frame = requestAnimationFrame(draw)
}

function pointerMove(event: PointerEvent): void {
  if (reducedMotion || event.pointerType === 'touch') return
  const bounds = canvas.value?.getBoundingClientRect()
  if (!bounds) return
  pointer = {
    x: Math.max(0, Math.min(1, (event.clientX - bounds.left) / bounds.width)),
    y: Math.max(0, Math.min(1, (event.clientY - bounds.top) / bounds.height)),
    inside: event.clientX >= bounds.left && event.clientX <= bounds.right && event.clientY >= bounds.top && event.clientY <= bounds.bottom,
  }
}

function pointerDown(event: PointerEvent): void {
  if (reducedMotion || event.pointerType === 'touch') return
  const bounds = canvas.value?.getBoundingClientRect()
  if (!bounds || event.clientX < bounds.left || event.clientX > bounds.right || event.clientY < bounds.top || event.clientY > bounds.bottom) return
  pointerMove(event)
  tearStarted = performance.now()
}

function visibilityChanged(): void {
  cancelAnimationFrame(frame)
  if (document.visibilityState === 'visible' && !reducedMotion) frame = requestAnimationFrame(draw)
}

function motionChanged() {
  reducedMotion = motionPreference.matches
  pointer.inside = false
  cancelAnimationFrame(frame)
  frame = requestAnimationFrame(draw)
}

onMounted(() => {
  motionPreference.addEventListener('change', motionChanged)
  observer = new ResizeObserver(resize)
  if (canvas.value) observer.observe(canvas.value)
  window.addEventListener('pointermove', pointerMove, { passive: true })
  window.addEventListener('pointerdown', pointerDown, { passive: true })
  document.addEventListener('visibilitychange', visibilityChanged)
  resize()
})

onUnmounted(() => {
  cancelAnimationFrame(frame)
  motionPreference.removeEventListener('change', motionChanged)
  observer?.disconnect()
  window.removeEventListener('pointermove', pointerMove)
  window.removeEventListener('pointerdown', pointerDown)
  document.removeEventListener('visibilitychange', visibilityChanged)
})
</script>

<style scoped>
.signal-field {
  display: block;
  width: 100%;
  height: 100%;
  pointer-events: none;
}
</style>
