<template>
  <div class="brand-sculpture" aria-hidden="true" @pointermove="tilt" @pointerleave="settle">
    <div class="brand-shadow"></div>
    <div v-if="(logo && logo !== '/logo.svg') || name !== DEFAULT_SITE_NAME" class="custom-art">
      <img v-if="logo" :src="logo" alt="" />
      <strong v-else>{{ name }}</strong>
    </div>
    <svg v-else class="hy-prism" viewBox="-46 -36 220 174" fill="none">
      <defs>
        <linearGradient id="hy-face" x1="0" y1="0" x2=".86" y2=".78">
          <stop stop-color="#ff9629" />
          <stop offset=".29" stop-color="#ff6022" />
          <stop offset=".61" stop-color="#ff3817" />
          <stop offset="1" stop-color="#cf1009" />
        </linearGradient>
        <linearGradient id="hy-edge" x2=".2" y2="1">
          <stop stop-color="#ffcb75" />
          <stop offset=".33" stop-color="#ff4a12" />
          <stop offset=".67" stop-color="#bd1307" />
          <stop offset="1" stop-color="#680900" />
        </linearGradient>
        <linearGradient id="hy-base">
          <stop stop-color="#820906" />
          <stop offset=".46" stop-color="#d62105" />
          <stop offset="1" stop-color="#ff5c10" />
        </linearGradient>
        <linearGradient id="hy-light">
          <stop stop-color="#fff6bc" stop-opacity="0" />
          <stop offset=".48" stop-color="#fff6bc" stop-opacity=".55" />
          <stop offset=".54" stop-color="white" stop-opacity=".16" />
          <stop offset="1" stop-color="white" stop-opacity="0" />
        </linearGradient>
        <path id="hy-outline" d="M0 0H27V37H54L37 0H66L78 27 94 0H125L82 60V100H54V62H27V100H0Z" />
        <clipPath id="hy-clip"><use href="#hy-outline" /></clipPath>
        <!-- Each lamina has a projected depth of (6,5) in face coordinates. -->
        <g id="hy-slab" stroke-linejoin="round" stroke-width=".28">
          <use href="#hy-outline" transform="translate(6 5)" fill="#a01b08" />
          <path d="M27 0l6 5v37l-6-5ZM66 0l6 5 12 27-6-5ZM125 0l6 5-43 60v40l-6-5V60ZM27 62l6 5v38l-6-5Z"
            fill="url(#hy-edge)" stroke="#ff7f2b" />
          <path d="M0 100l6 5h27l-6-5ZM54 100l6 5h28l-6-5ZM27 62l6 5h27l-6-5Z"
            fill="url(#hy-base)" stroke="#ff8227" />
          <use href="#hy-outline" fill="url(#hy-face)" stroke="#ffbd71" />
        </g>
      </defs>
      <g transform="rotate(-12) skewX(-22)">
        <g v-for="i in [4, 3, 2, 1, 0]" :key="i" class="hy-layer" :style="{ '--depth': i - 2 }"
          :transform="`translate(${6*i} ${5*i})`">
          <g class="hy-sheet">
            <use href="#hy-slab" />
            <g v-if="i === 0" clip-path="url(#hy-clip)">
              <path d="M0 0H125L0 95Z" fill="#ffac50" opacity=".13" />
              <use href="#hy-outline" stroke="#fff3b5" stroke-width=".85" />
              <path class="hy-reflection" d="M-90 -5H-42L-5 105H-53Z" fill="url(#hy-light)" />
            </g>
          </g>
        </g>
      </g>
    </svg>
  </div>
</template>

<script setup lang="ts">
import { DEFAULT_SITE_NAME } from '@/utils/siteName'

defineProps<{ name: string; logo: string }>()

function tilt(event: PointerEvent) {
  if (event.pointerType === 'touch') return
  const stage = event.currentTarget as HTMLElement
  const rect = stage.getBoundingClientRect()
  stage.style.setProperty('--pitch', `${(0.5 - (event.clientY - rect.top) / rect.height) * 28}deg`)
  stage.style.setProperty('--yaw', `${((event.clientX - rect.left) / rect.width - 0.5) * 32}deg`)
}

function settle(event: PointerEvent) {
  const stage = event.currentTarget as HTMLElement
  stage.style.removeProperty('--pitch')
  stage.style.removeProperty('--yaw')
}
</script>

<style scoped>
.brand-sculpture {
  position: absolute;
  inset: 0;
  display: grid;
  place-items: center;
  perspective: 900px;
  user-select: none;
}
.hy-prism, .custom-art {
  position: absolute;
  width: 100%;
  height: 83%;
  overflow: visible;
  transition: transform .45s cubic-bezier(.2,.77,.15,1);
}
.brand-shadow {
  position: absolute;
  width: 65%;
  height: 13%;
  bottom: 7%;
  transform: rotate(-7deg);
  background: radial-gradient(ellipse, #d333093d, transparent 69%);
  filter: blur(6px);
}
.custom-art { display: grid; place-items: center; text-align: center; }
.custom-art img { position: absolute; width: 54%; height: 60%; object-fit: contain; }
.custom-art strong { max-width: 84%; overflow-wrap: anywhere; font-size: clamp(22px,4vw,58px); }
.hy-sheet { transition: transform .58s cubic-bezier(.16,.84,.23,1); }
@media (prefers-reduced-motion: no-preference) {
  .hy-prism,.custom-art {
    transform: translate(var(--shift-x,0),var(--shift-y,0)) rotateX(var(--pitch,0deg)) rotateY(var(--yaw,0deg));
  }
  .hy-layer { animation: assemble 1.05s cubic-bezier(.18,.84,.18,1) backwards; }
  .hy-reflection { animation: polish 6s 1s ease-in-out infinite; }
  @media (hover: hover) {
    .brand-sculpture:hover .hy-sheet { transform: translate(calc(var(--depth) * 3.7px),calc(var(--depth) * 2.7px)); }
  }
  .brand-sculpture:active .hy-sheet { transform: translate(calc(var(--depth) * 7px),calc(var(--depth) * -4px)); transition-duration: .15s; }
}
@keyframes assemble { from { opacity: 0; transform: translate(calc(var(--depth) * 35px),calc(var(--depth) * 20px)); } }
@keyframes polish { 0% { transform: translateX(0); } 30%,100% { transform: translateX(240px); } }
</style>
