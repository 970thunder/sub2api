<script setup lang="ts">
import { displayTime, targets, type Content } from './catalog'
defineProps<{ page: Content; preview?: boolean }>()
</script>
<template>
  <article class="poster card">
    <header :class="page.theme">
      <div class="brand">HyModel <span>活动</span></div>
      <h1>{{ page.title || '活动标题' }}</h1>
      <p>{{ page.summary || '活动简介' }}</p>
    </header>
    <section>
      <div class="dates">{{ displayTime(page.opens) }} 至 {{ displayTime(page.closes) }} · 北京时间</div>
      <p class="body">{{ page.body || '活动详情与参与规则' }}</p>
      <template v-if="page.target">
        <span v-if="preview" class="btn btn-primary">{{ targets[page.target] }} →</span>
        <RouterLink v-else class="btn btn-primary" :to="page.target">{{ targets[page.target] }} →</RouterLink>
      </template>
    </section>
  </article>
</template>
<style scoped>
.poster{overflow:hidden;overflow-wrap:anywhere;border-radius:22px}
header{position:relative;isolation:isolate;overflow:hidden;background:linear-gradient(120deg,#092e49,#176883);color:white}
header.iris{background:linear-gradient(120deg,#332651,#7044aa)}
header.sunset{background:linear-gradient(120deg,#6c1c32,#b64b28)}
header:after{content:'';position:absolute;z-index:-1;width:18rem;aspect-ratio:1;border-radius:50%;right:-5rem;bottom:-10rem;background:linear-gradient(145deg,#ffffff5e,transparent 60%);box-shadow:0 0 0 20px #fff1,0 0 0 50px #fff1,0 0 0 95px #fff1}
header,section{padding:clamp(20px,4vw,42px)}
.brand{display:flex;gap:10px;align-items:center;font-weight:700;font-size:15px}
.brand span{font-size:12px;border-left:1px solid #fff6;padding-left:10px}
h1{font-size:clamp(24px,3vw,38px);font-weight:800;line-height:1.3;margin:30px 0 8px}
.dates{font-size:13px;opacity:.78}
.body{white-space:pre-wrap;line-height:1.9;margin:24px 0}
</style>
