<template>
  <div class="hy-sky" aria-hidden="true">
    <div class="hy-day hy-breeze">
      <div class="hy-clouds"></div>
      <div class="hy-mist"></div>
    </div>
    <svg viewBox="0 0 1300 486" preserveAspectRatio="none">
      <g class="hy-day" fill="#344e69">
        <g
          v-for="bird in flock"
          :key="bird.x"
          :transform="`translate(${bird.x} ${bird.y}) scale(${bird.size}) rotate(-9)`"
          :style="{ '--beat': bird.beat + 's', '--phase': bird.phase + 's' }"
        >
          <g class="hy-glide">
            <g class="hy-bird">
              <g
                v-for="side in [-1, 1]"
                :key="side"
                :transform="`scale(${side} 1)`"
              >
                <g class="hy-wing">
                  <path
                    d="M-.3 0 Q3 -3.2 7.5 -3.95 L7.5 -2.48 Q3.3 -1.4 0 2.5Z"
                  />
                  <g transform="translate(7 -3.2)">
                    <path
                      class="hy-feathers"
                      d="M0 -.69 Q3 -1.25 7 -1 Q3.3 -.35 0 .86Z"
                    />
                  </g>
                </g>
              </g>
              <path d="M-1.1 .6 Q0 -1.2 1.1 .6 L.46 2.9 L-.46 2.9Z" />
            </g>
          </g>
        </g>
      </g>
      <g class="hy-night">
        <g transform="rotate(-11 920 172)" fill="none" stroke="#ffbf97">
          <ellipse
            cx="920"
            cy="172"
            rx="485"
            ry="51"
            opacity=".34"
            stroke-width=".75"
          />
          <ellipse
            class="orbit"
            cx="920"
            cy="172"
            rx="462"
            ry="46"
            opacity=".48"
            stroke-width=".8"
            stroke-dasharray="3 6"
          />
          <circle cx="687" cy="217" r="3" fill="#ff5a18" />
          <circle cx="1150" cy="127" r="2" fill="#fff" />
        </g>
      </g>
    </svg>
  </div>
</template>

<script setup lang="ts">
// Positions are in the same 1300 × 486 coordinates as the original skyline.
const flock = [
  { x: 714, y: 122, size: 1, beat: 3.8, phase: -1.4 },
  { x: 754, y: 114, size: 0.7, beat: 3.6, phase: -0.28 },
  { x: 684, y: 140, size: 0.58, beat: 3.7, phase: -2.1 },
  { x: 1047, y: 98, size: 0.6, beat: 4.1, phase: -0.93 },
  { x: 1028, y: 94, size: 0.4, beat: 3.9, phase: -3.2 },
];
</script>

<style scoped>
/* Each strip holds two repeats. The last frame lines up with the first. */
.hy-breeze {
  display: none;
  position: absolute;
  inset: 0 0 auto;
  height: 486px;
}

.hy-clouds,
.hy-mist {
  position: absolute;
  left: 0;
  width: 200%;
  background-size: 50% 100%;
  background-repeat: repeat-x;
}

@media (prefers-reduced-motion: no-preference) {
  html:not(.dark) .hy-breeze {
    display: block;
  }

  .hy-clouds {
    top: 13%;
    height: 22%;
    background-image: url("/hymodel/dawn-clouds.webp");
    animation: drift 106s linear -34s infinite;
  }

  .hy-mist {
    top: 26%;
    height: 33%;
    background-image: url("/hymodel/valley-mist.webp");
    animation: drift 68s linear -49s infinite;
  }

  html:not(.dark) .hy-glide {
    animation: glide 14s ease-in-out calc(var(--phase) * 2) infinite;
  }

  html:not(.dark) .hy-wing,
  html:not(.dark) .hy-feathers {
    /* The mirrored groups put each joint at its own local origin. */
    transform-origin: 0 0;
    animation: flap var(--beat) ease-in-out var(--phase) infinite;
  }

  html:not(.dark) .hy-feathers {
    animation-name: flex-tip;
    animation-delay: calc(var(--phase) + 65ms);
  }
}

@keyframes drift {
  to {
    transform: translate3d(-50%, 0, 0);
  }
}

@keyframes glide {
  0%,
  100% {
    transform: translate(-10px, 0) rotate(-3deg);
  }
  35% {
    transform: translate(4px, -6px) rotate(2deg);
  }
  60% {
    transform: translate(11px, -3px) rotate(4deg);
  }
  78% {
    transform: translate(5px, 1px);
  }
}

/* Three strokes and a longer glide. The tips trail the shoulders. */
@keyframes flap {
  0%,
  65%,
  100% {
    transform: rotate(0);
  }
  7%,
  27%,
  47% {
    transform: rotate(-16deg);
  }
  16%,
  36%,
  56% {
    transform: rotate(34deg);
  }
}

@keyframes flex-tip {
  0%,
  65%,
  100% {
    transform: rotate(0);
  }
  7%,
  27%,
  47% {
    transform: rotate(-8deg);
  }
  16%,
  36%,
  56% {
    transform: rotate(18deg);
  }
}

@media (max-width: 720px) {
  .hy-breeze {
    height: 340px;
  }

  svg > .hy-day {
    transform: translateY(7px);
  }

  .hy-bird {
    transform: scaleX(1.75);
  }
}
</style>
