<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import { apiClient } from '@/api/client'
import { displayTime, managePath, phase, phases, publicPath, type Phase, type Summary } from '../campaigns/catalog'

const items = ref<Summary[]>([])
const status = ref<Phase | 'all'>('all')
const query = ref('')
const loading = ref(false)
const error = ref(false)
const server = ref(0)
const now = ref(0)
let synced = 0
let timer: ReturnType<typeof setInterval>
const priority: Record<Phase,number> = { live:0, scheduled:1, paused:2, draft:3, ended:4, archived:5 }
const list = computed(() => items.value
  .map(row => ({ ...row, phase: phase(row, now.value) }))
  .sort((a, b) => priority[a.phase] - priority[b.phase] ||
    (a.phase === 'scheduled' ? Date.parse(a.opens) - Date.parse(b.opens) : 0)))
const tabs = computed(() => (['all', ...Object.keys(phases)] as ('all' | Phase)[]).map(key => ({
  key, label: key === 'all' ? '全部' : phases[key],
  count: key === 'all' ? list.value.length : list.value.filter(item => item.phase === key).length
})))
const filtered = computed(() => list.value.filter(row =>
  (status.value === 'all' || row.phase === status.value) &&
  (row.title + ' ' + row.summary).toLowerCase().includes(query.value.trim().toLowerCase())
))
async function load() {
  if (loading.value) return
  loading.value = true
  try {
    const { data } = await apiClient.get<{ server: string; items: Summary[] }>('/admin/campaigns')
    server.value = now.value = Date.parse(data.server)
    synced = performance.now()
    items.value = data.items
    error.value = false
  } catch {
    error.value = true
  } finally {
    loading.value = false
  }
}
onMounted(() => {
  load()
  timer = setInterval(() => {
    if (server.value) now.value = server.value + performance.now() - synced
    if (!document.hidden && performance.now() - synced >= 60000) load()
  }, 15000)
})
onUnmounted(() => clearInterval(timer))
</script>

<template>
  <AppLayout>
    <div class="hub">
      <section class="mast">
        <div class="orbit" aria-hidden="true"><i></i><i></i><i></i></div>
        <div class="eyebrow"><Icon name="calendar" size="sm" /> HYMODEL &nbsp; / &nbsp; CAMPAIGNS</div>
        <h1>活动中心</h1>
        <p>安排活动档期，预览用户页面，查看每一次发布记录。</p>
        <RouterLink class="create" to="/admin/campaigns/pages/new"><Icon name="plus" size="sm" />新建活动</RouterLink>
      </section>

      <div class="toolbar">
        <h2>活动列表</h2>
        <label class="search">
          <Icon name="search" size="sm" />
          <input v-model="query" type="search" placeholder="搜索名称或简介" aria-label="搜索活动" />
        </label>
        <button class="refresh" :disabled="loading" aria-label="刷新列表" title="刷新列表" @click="load">
          <Icon name="refresh" :class="{ 'animate-spin': loading }" />
        </button>
      </div>
      <div class="filters" aria-label="活动状态">
        <button v-for="tab in tabs" :key="tab.key" :aria-pressed="status === tab.key" @click="status=tab.key">
          {{ tab.label }} <span>{{ tab.count }}</span>
        </button>
      </div>
      <div v-if="error" role="alert" class="card p-6">活动列表更新失败，<button class="underline" @click="load">重新加载</button></div>
      <div v-if="!server && loading" class="card p-8" role="status">正在加载活动…</div>
      <div v-else-if="!filtered.length && !error" class="empty card">
        <Icon name="calendar" size="xl" />
        <span>没有符合条件的活动</span>
        <button @click="query=''; status='all'">查看全部</button>
      </div>
      <div v-else class="entries">
        <article v-for="row in filtered" :key="row.id" class="entry card">
          <div class="tile" :class="row.theme">
            <Icon :name="row.kind==='special'?'gift':'sparkles'" size="xl" />
            <span>{{ row.kind==='special'?'专属活动':'内容活动' }}</span>
          </div>
          <div class="info">
            <div class="name">
              <RouterLink :to="managePath(row)">{{ row.title }}</RouterLink>
              <span class="phase" :class="row.phase">{{ phases[row.phase] }}</span>
            </div>
            <p>{{ row.summary }}</p>
            <div class="time"><Icon name="clock" size="sm" /> {{ displayTime(row.opens) }} — {{ displayTime(row.closes) }} <span>北京</span></div>
          </div>
          <nav>
            <RouterLink v-if="row.phase==='live'" :to="publicPath(row)" target="_blank" rel="noopener">用户页<Icon name="externalLink" size="sm" /></RouterLink>
            <RouterLink v-if="row.kind==='page'" :to="{path:'/admin/campaigns/pages/new',query:{copy:row.id}}"><Icon name="copy" size="sm" />复制</RouterLink>
            <RouterLink class="open" :to="managePath(row)">管理活动<Icon name="arrowRight" size="sm" /></RouterLink>
          </nav>
        </article>
      </div>
    </div>
  </AppLayout>
</template>
<style scoped>
.hub{--line:#c7d0df73;--weak:#5a6b80;--accent:#116d69;--tint:#e1f4f0;display:grid;grid-template-columns:minmax(0,1fr);gap:16px;max-width:1440px;margin:auto;font-size:14px}
.dark .hub{--line:#839aba38;--weak:#adbdd1;--accent:#8ae4d1;--tint:#154142}
.mast{position:relative;isolation:isolate;overflow:hidden;background:radial-gradient(ellipse at 87% 125%,#50beae 0%,transparent 49%),linear-gradient(106deg,#11253d,#144964);color:white;border-radius:22px;padding:30px 34px}
.orbit,.orbit i{position:absolute;border:1px solid #adfcff45;border-radius:50%;pointer-events:none}
.orbit{z-index:-1;right:3%;top:-90px;width:370px;height:370px;transform:rotate(-28deg) scaleY(.68);box-shadow:0 0 0 44px #c7f6ff09,0 0 0 90px #c7f6ff0c}
.orbit i:first-child{inset:35px;background:linear-gradient(130deg,#d1ffff44,transparent 55%)}
.orbit i:nth-child(2){inset:75px}
.orbit i:last-child{width:14px;height:14px;background:#ffdf9e;box-shadow:0 0 20px #ffdc90;top:112px;left:4px}
.eyebrow,.create,.toolbar,.search,.filters,.filters button,.entry,nav,nav a,.name,.time,.empty,.refresh{display:flex;align-items:center;gap:9px}
.eyebrow{color:#abeeea;font-size:11px;letter-spacing:.15em;font-weight:600}
h1{font-size:29px;line-height:1.3;font-weight:730;margin:12px 0 6px}
.mast p{color:#e1f1f8}
.create{background:white;color:#123451;padding:12px 19px;border-radius:13px;font-weight:650;position:absolute;right:36px;top:calc(50% - 22px);box-shadow:0 6px 22px #06162625}
.create:hover{background:#dffff8}
.toolbar{margin-top:10px}
h2{margin-right:auto;font-size:18px;font-weight:700;white-space:nowrap}
.search,.refresh{border:1px solid var(--line);border-radius:12px;height:42px;padding:0 12px;color:var(--weak)}
.search input{width:180px;background:transparent;border:0;padding:0;font-size:14px;color:inherit;box-shadow:none}
.search:focus-within{outline:2px solid var(--accent)}
.filters{gap:5px;flex-wrap:wrap}
.filters button,.refresh,nav a{min-height:42px;border-radius:12px;padding:0 12px;font-weight:550;transition:background .18s}
.filters button,nav a{color:var(--weak)}
.filters span{font-size:12px;font-variant-numeric:tabular-nums}
.filters button[aria-pressed=true],.filters button:hover,.refresh:hover,nav a:hover,.open{background:var(--tint);color:var(--accent)}
.entries{display:grid;gap:14px;grid-template-columns:minmax(0,1fr)}
.entry{padding:18px;gap:21px;border-radius:18px;flex-wrap:wrap}
.tile{isolation:isolate;position:relative;overflow:hidden;display:grid;place-content:center;justify-items:center;gap:9px;width:114px;height:104px;font-weight:600;font-size:12px;color:white;background:linear-gradient(135deg,#153956,#268586);border-radius:14px}
.tile:before,.tile:after{content:'';position:absolute;z-index:-1;width:90px;height:90px;border-radius:50%;border:1px solid #fff4;top:-48px;right:-30px;box-shadow:0 0 0 10px #fff1,0 0 0 20px #fff1}
.tile:after{top:auto;bottom:-59px;left:-38px}
.tile.sunset{background:linear-gradient(135deg,#822137,#e66b32)}
.tile.iris{background:linear-gradient(135deg,#452962,#8d64ce)}
.info{flex:1 1 340px;min-width:0;overflow-wrap:anywhere}
.name{font-size:18px;font-weight:680;flex-wrap:wrap}
.name a:hover{text-decoration:underline}
.phase{color:var(--weak);font-size:12px;border-radius:20px;padding:4px 10px;background:#71839c19;white-space:nowrap}
.phase.live{color:var(--accent);background:var(--tint)}
.phase.scheduled{color:#3164b1;background:#dfe9ff}
.phase.paused{color:#8c4e16;background:#ffe6c6}
.info p,.time,.empty{color:var(--weak)}
.info p{margin:8px 0 11px}
.time{font-size:12px;gap:6px;flex-wrap:wrap;font-variant-numeric:tabular-nums}
nav{gap:3px;flex-wrap:wrap;margin-left:auto}
nav a{gap:6px}
.open:hover{background:#116d69;color:white}
.empty{flex-direction:column;padding:50px 0}
.empty button{color:var(--accent);text-decoration:underline}
@media(max-width:720px){
 .mast{padding:22px}.create{position:static;width:fit-content;margin-top:18px;padding:10px 14px}
 .orbit{right:-250px}.toolbar{gap:6px}.search{min-width:0}.search input{width:100%;min-width:0}.search svg{flex-shrink:0}
 .filters button,nav a{font-size:13px;padding:0 9px}.entry{gap:12px;padding:16px}
 .tile{width:44px;height:44px}.tile span{display:none}.tile svg{width:23px}.info{flex:1 1 calc(100% - 58px)}
 .name{font-size:16px}.time{display:block}.time svg{display:none}nav{width:100%;justify-content:flex-end;border-top:1px solid var(--line);padding-top:10px}
}
</style>
