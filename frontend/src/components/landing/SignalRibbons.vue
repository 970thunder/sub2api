<template>
  <div class="signal-ribbons" aria-hidden="true">
    <svg
      v-for="band in bands"
      :key="band.id"
      viewBox="0 0 680 480"
      class="ribbon"
      :class="band.id"
      fill="none"
    >
      <defs>
        <linearGradient :id="band.id">
          <stop stop-color="#ffb459" stop-opacity="0" />
          <stop offset=".23" stop-color="#ff8f26" stop-opacity=".83" />
          <stop offset=".53" stop-color="#fa441a" />
          <stop offset=".83" stop-color="#eb2a0a" stop-opacity=".74" />
          <stop offset="1" stop-color="#ffac49" stop-opacity="0" />
        </linearGradient>
        <radialGradient :id="band.id + '-pearl'" cx=".26" cy=".16" r=".89">
          <stop stop-color="#fff" />
          <stop offset=".17" stop-color="#ffc27e" />
          <stop offset=".45" stop-color="#ff7226" />
          <stop offset=".82" stop-color="#ec3200" />
          <stop offset="1" stop-color="#b02804" />
        </radialGradient>
      </defs>
      <g class="filaments" :stroke="`url(#${band.id})`" :stroke-width="band.width" :stroke-opacity="band.opacity">
        <path v-for="d in band.paths" :key="d" :d="d" />
        <path :d="band.paths[12]" pathLength="100" class="pulse" />
      </g>
      <g :fill="`url(#${band.id}-pearl)`" stroke="#ffe2b2" stroke-width=".6">
        <circle v-for="([x,y,r], i) in band.pearls" :key="x" :cx="x" :cy="y" :r="r"
          :style="{ animationDelay: `${-i * 1.75}s` }" />
      </g>
    </svg>
    <slot />
  </div>
</template>

<script setup lang="ts">
// Precompute the curves once. Each ribbon moves as a layer without rebuilding its paths.
const bands = [
  {
    id: 'hy-back',
    width: 1.05,
    opacity: 0.49,
    paths: Array.from({ length: 28 }, (_, i) => {
      const t = i / 27
      return `M-210 ${220 + 133*t} C5 ${230 + 164*t},145 ${446 - 15*t},367 ${181 + 40*t}
              S550 ${104 - 84*t},841 ${165 + 160*t}`
    }),
    pearls: [[81, 350, 9], [489, 24, 7], [628, 141, 15]],
  },
  {
    id: 'hy-front',
    width: 1.24,
    opacity: 0.72,
    paths: Array.from({ length: 26 }, (_, i) => {
      const t = i / 25
      return `M-181 ${25 + 80*t} C130 ${180 + 39*t},148 ${463 - 13*t},424 ${334 + 55*t}
              S675 ${245 + 80*t},826 ${277 - 52*t}`
    }),
    pearls: [[78, 225, 5], [536, 325, 11]],
  },
]
</script>

<style scoped>
/* Both ribbons and the mark share the same 680:480 stage at every aspect ratio. */
.signal-ribbons {
  position: relative;
  width: min(100%, 141.6667cqh);
  aspect-ratio: 680 / 480;
  isolation: isolate;
  background: radial-gradient(ellipse, #ff9a421c, transparent 70%);
}
.ribbon {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  overflow: visible;
  pointer-events: none;
}
.hy-front { z-index: 1; }
.pulse {
  stroke: #fff5cb;
  stroke-width: 2.5;
  stroke-linecap: round;
  stroke-opacity: .95;
  stroke-dasharray: 7 100;
  stroke-dashoffset: 7;
  opacity: 0;
}
@media (prefers-reduced-motion: no-preference) {
  .ribbon { transition: transform .65s cubic-bezier(.15,.8,.2,1); }
  .hy-back {
    transform: translate(calc(-1 * var(--shift-x, 0px)),calc(-1.3 * var(--shift-y, 0px)));
    animation: undulate 8s ease-in-out infinite alternate;
  }
  .hy-front {
    transform: translate(calc(1.8 * var(--shift-x, 0px)),calc(2 * var(--shift-y, 0px)));
    animation: undulate 6s ease-in-out infinite alternate-reverse;
  }
  .ribbon circle { animation: drift 4s ease-in-out infinite alternate; }
  .hy-front circle { animation-direction: alternate-reverse; }
  .signal-ribbons:hover .pulse { animation: transmit 1.2s ease-out; }
  .signal-ribbons.is-sending .pulse { animation: transmit .85s ease-out backwards; }
  .signal-ribbons.is-sending .hy-front .pulse { animation-delay: .12s; }
}
@keyframes transmit {
  0% { stroke-dashoffset: 7; opacity: 0; }
  20%, 75% { opacity: 1; }
  100% { stroke-dashoffset: -100; opacity: 0; }
}
@keyframes drift { from { transform: translate(-3px,-7px); } to { transform: translate(4px,9px); } }
@keyframes undulate { from { translate: 0 -1.6%; rotate: -1.5deg; } to { translate: 0 1.6%; rotate: 1.5deg; } }
</style>
