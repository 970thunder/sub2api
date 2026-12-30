<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute, useRouter } from 'vue-router'
import { apiClient } from '@/api/client'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import CampaignPoster from '../campaigns/CampaignPoster.vue'
import { asUTC, validPageID, beijingInput, displayTime, phase, phases, targets, themes, type Content, type Page } from '../campaigns/catalog'

const pageLink = computed(() => window.location.origin + '/events/pages/' + id.value)
const linkNotice = ref('')
async function copyLink() {
  try {
    await navigator.clipboard.writeText(pageLink.value)
    linkNotice.value = '链接已复制'
  } catch {
    linkNotice.value = '请选中上方链接手动复制'
  }
}
const route = useRoute()
const router = useRouter()
const endpoint = '/admin/campaigns/pages/'
const labels: Record<string,string> = {
  create:'新建草稿', save:'保存修改', publish:'确认发布', pause:'暂停活动', resume:'恢复活动', archive:'归档', restore:'恢复为草稿'
}
const fallback = (): Content => ({ title:'', summary:'', theme:'ocean', body:'', target:'', opens:'', closes:'' })
const page = ref<Page>()
const form = ref<Content>(fallback())
const original = ref('')
const id = ref('')
const reason = ref('')
const busy = ref(false)
const loading = ref(true)
const failure = ref(false)
const message = ref('')
const dirty = computed(() => original.value && original.value !== JSON.stringify(form.value))
const editable = computed(() => !page.value || page.value.state === 'draft')
const now = ref(0)
let sync = 0
let timer: ReturnType<typeof setInterval>
let generation = 0
const current = computed(() => page.value ? phase(page.value,now.value) : 'draft')
const payload = computed(() => ({ ...form.value, opens:asUTC(form.value.opens), closes:asUTC(form.value.closes) }))
const valid = computed(() => {
  const p = payload.value
  return p.title.trim() && p.summary.trim() && p.body.trim() && p.opens && p.closes && Date.parse(p.opens)<Date.parse(p.closes)
})
const allowed = computed(() => {
  if (!page.value) return []
  switch(current.value) {
    case 'draft': return ['publish','archive']
    case 'archived': return ['restore']
    case 'paused': return ['resume','archive']
    case 'ended': return ['archive']
    default: return ['pause']
  }
})
function leave() {
  return !busy.value && (!dirty.value || window.confirm('还有未保存的改动，确认离开？'))
}
onBeforeRouteLeave(leave)
onBeforeRouteUpdate(leave)
async function load() {
  const seq = ++generation
  loading.value = true
  linkNotice.value = message.value = reason.value = original.value = ''
  failure.value = false
  page.value = undefined
  const isNew = route.params.id === 'new'
  const source = isNew ? route.query.copy : route.params.id

  form.value = fallback()
  try {
    if (source && !validPageID(source)) throw new Error('invalid campaign')
    id.value = isNew ? crypto.randomUUID() : String(route.params.id)
    if (source) {
      const {data} = await apiClient.get<Page>(endpoint + encodeURIComponent(String(source)))
      if (seq !== generation) return
      const { title, summary, theme, body, target, opens, closes } = data
      form.value = { title:isNew ? (title.slice(0,58) + ' · 副本') : title, summary, theme, body, target,
        opens:isNew ? '' : beijingInput(opens), closes:isNew ? '' : beijingInput(closes) }
      if (!isNew) {
        page.value = data
        now.value = Date.parse(data.server)
        sync = performance.now()
      }
    }
    original.value = JSON.stringify(form.value)
  } catch {
    if (seq === generation) failure.value = true
  } finally {
    if (seq === generation) loading.value = false
  }
}
watch(() => route.fullPath, load, { immediate:true })
onMounted(() => { timer=setInterval(() => {
  if (page.value) now.value=Date.parse(page.value.server)+performance.now()-sync
}, 10000) })
onUnmounted(() => { generation++; clearInterval(timer) })

async function submit(action:string) {
  if (busy.value || loading.value) return
  const saving = action==='create' || action==='save'
  if (!saving && (dirty.value || !reason.value.trim())) {
    message.value = '请先保存修改并填写操作原因'
    return
  }
  if (!saving && !confirm(labels[action]+'「'+page.value?.title+'」？' +
    (action==='publish'?'\n发布后锁定配置，活动期间登录用户可通过链接访问。':''))) return
  busy.value = true
  message.value = ''
  try {
    await apiClient.post(endpoint+encodeURIComponent(id.value), {
      ...(saving ? payload.value : {}), action, revision:page.value?.revision ?? 0, reason:reason.value.trim() || labels[action]
    })
    original.value = ''
    if (action === 'create') {
      busy.value = false
      await router.replace('/admin/campaigns/pages/'+id.value)
    } else {
      await load()
    }
    message.value = labels[action]+'成功'
  } catch (e) {
    const err = e as { status?: number; message?: string }
    message.value = err.status===409 || err.status===400 ? err.message || '请检查配置' : '保存未确认，请刷新并核对记录'
  } finally { busy.value=false }
}
</script>
<template>
  <AppLayout>
    <div class="editor">
      <RouterLink class="back" to="/admin/campaigns"><Icon name="arrowLeft" size="sm" />全部活动</RouterLink>
      <div v-if="loading" class="card p-8" role="status">正在加载配置…</div>
      <div v-else-if="failure" class="card p-8" role="alert">活动数据不可用，<button class="underline" @click="load">重新加载</button></div>
      <template v-else>
        <header>
          <h1>{{ page ? page.title : '新建内容活动' }}</h1>
          <span class="badge">{{ phases[current] }}</span>
          <RouterLink v-if="page" class="btn btn-secondary" :to="{path:'/admin/campaigns/pages/new',query:{copy:id}}"><Icon name="copy" size="sm" />复制为草稿</RouterLink>
        </header>
        <div class="columns">
          <form class="card panel" @submit.prevent="editable && valid && submit(page?'save':'create')">
            <h2>活动配置</h2>
            <p>可通过站内公告分享活动链接。内容页不发奖、不发信，也不会改变计费。</p>
            <fieldset :disabled="!editable || busy">
              <label>活动名称<input v-model="form.title" required maxlength="64" class="input" placeholder="给活动取个名字"></label>
              <label>一句话简介<textarea v-model="form.summary" required maxlength="160" class="input" rows="2" /></label>
              <div class="pair">
                <label>开始时间 · 北京<input v-model="form.opens" required class="input" type="datetime-local"></label>
                <label>结束时间 · 北京<input v-model="form.closes" required class="input" type="datetime-local"></label>
              </div>
              <p v-if="form.opens && form.closes && form.opens>=form.closes" role="alert">结束时间必须晚于开始时间</p>
              <label>详情与参与规则<textarea v-model="form.body" required maxlength="3000" class="input" rows="6" placeholder="写明参与方式和注意事项，支持换行。" /></label>
              <div class="pair">
                <label>封面配色<select v-model="form.theme" class="input"><option v-for="(text,key) in themes" :key="key" :value="key">{{ text }}</option></select></label>
                <label>行动按钮<select v-model="form.target" class="input"><option v-for="(text,key) in targets" :key="key" :value="key">{{ text }}</option></select></label>
              </div>
            </fieldset>
            <label>操作原因<input v-model="reason" class="input" maxlength="240" :disabled="busy" placeholder="发布、暂停、恢复、归档前必填"></label>
            <p v-if="message" role="status" class="result">{{ message }}</p>
            <div class="actions">
              <button v-if="editable" class="btn btn-primary" :disabled="busy || !valid || (!!page && !dirty)" type="submit">保存草稿</button>
              <button v-for="action in allowed" :key="action" type="button" class="btn" :class="action==='archive'?'btn-secondary':'btn-primary'"
                :disabled="busy || !!dirty || !reason.trim() || (action==='publish' && Date.parse(payload.closes)<=now)"
                @click="submit(action)">{{ labels[action] }}</button>
            </div>
            <p v-if="page && editable && Date.parse(payload.closes)<=now">已过结束时间，请调整档期后再发布。</p>
          </form>
          <aside>
            <h2>用户页预览</h2>
            <CampaignPoster :page="payload" preview />
            <section v-if="page" class="card panel">
              <h2>活动链接</h2>
              <p>仅在活动进行中对登录用户开放。</p>
              <div class="link">{{ pageLink }}</div>
              <button class="btn btn-secondary" type="button" @click="copyLink"><Icon name="copy" size="sm" />复制链接</button>
              <span role="status" class="ml-2 text-sm">{{ linkNotice }}</span>
              <RouterLink v-if="current==='live'" class="back mt-3" target="_blank" rel="noopener" :to="'/events/pages/'+id">打开用户页 <Icon name="externalLink" size="sm" /></RouterLink>
            </section>
            <section v-if="page" class="card panel">
              <h2>操作记录 <small>最近 50 条</small></h2>
              <div v-for="log in page.audit" :key="log.revision" class="log">
                <b>{{ labels[log.action] }}</b> · 管理员 #{{ log.actor }} · {{ displayTime(log.created_at) }}
                <p>{{ log.reason }}</p>
              </div>
            </section>
          </aside>
        </div>
      </template>
    </div>
  </AppLayout>
</template>
<style scoped>
.editor{max-width:1380px;margin:auto;font-size:14px}
.back,.actions,header{display:flex;align-items:center;gap:10px;flex-wrap:wrap}
.back{color:#0b827a;width:fit-content;font-weight:600}
.dark .back{color:#7dded4}
header{margin:16px 0 22px}h1{font-size:24px;font-weight:730;overflow-wrap:anywhere}h2{font-size:17px;font-weight:700}
.badge{background:#588d9c20;border-radius:12px;padding:4px 10px;margin-right:auto}
.columns,.pair{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:22px;align-items:start}
.panel{padding:clamp(16px,2vw,26px);border-radius:18px}
p,small{font-size:13px;opacity:.8;line-height:1.7;margin-top:6px}
label{display:grid;gap:7px;font-weight:600;margin-top:17px;min-width:0}
fieldset{min-width:0}.input{width:100%;min-width:0;font-weight:400;font-size:14px}
textarea{resize:vertical}.pair{gap:12px}.actions{margin-top:20px}
aside{display:grid;grid-template-columns:minmax(0,1fr);gap:14px}
.log,.link,.result{overflow-wrap:anywhere;padding:12px 0;border-top:1px solid #879cad33;margin-top:12px}
.link{user-select:all}.result{font-weight:600;opacity:1}
@media(max-width:1040px){.columns{grid-template-columns:minmax(0,1fr)}}
@media(max-width:580px){.pair{grid-template-columns:minmax(0,1fr);gap:0}}
</style>
