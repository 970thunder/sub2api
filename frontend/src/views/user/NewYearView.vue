<script setup lang="ts">
import {computed,ref,onMounted,onBeforeUnmount,nextTick} from 'vue'
import {apiClient} from '@/api/client'
import {useAuthStore} from '@/stores/auth'
import {campaign,useNewYear} from '@/stores/newYear'
import {displayTime} from '@/views/campaigns/catalog'
import AppLayout from '@/components/layout/AppLayout.vue'
import NewYearEnvelope from '@/components/user/NewYearEnvelope.vue'
interface Draw {id:number;amount:number;created_at:string;recovered_at?:string;ticket:number}
interface Feed {id:number;amount:number;nickname:string}
const ny=useNewYear(),auth=useAuthStore()
const envelope=ref<InstanceType<typeof NewYearEnvelope>>(),history=ref<Draw[]>([]),feed=ref<Feed[]>([])
const busy=ref(false),playing=ref(false),message=ref(''),page=ref(0),retry=ref(false)
const panel=ref<HTMLDialogElement>()
const activePanel=ref<'rules'|'history'|null>(null)
async function openPanel(name:'rules'|'history'){
 activePanel.value=name
 await nextTick()
 panel.value?.showModal()
}
const key='hy27-pending-'+auth.user?.id
const left=computed(()=>{
 let t=Math.max(0,Math.floor((Date.parse(ny.info?.closes||'')-ny.now)/1000))
 return Math.floor(t/86400)+' 天 '+[Math.floor(t/3600)%24,Math.floor(t/60)%60,t%60].map(v=>String(v).padStart(2,'0')).join(':')
})
const online=computed(()=>ny.now<Date.parse(ny.info?.recharge_end||''))
const spend=computed(()=>ny.now<Date.parse(ny.info?.spend_end||''))
const rest=computed(()=>Number((20-(ny.info?.spent||0)%20).toFixed(8)))
const fmt=(v:number)=>v.toLocaleString('zh-CN',{maximumFractionDigits:8})
const status=computed(()=>{
 if(ny.failed)return '活动暂时无法加载，请重试'
 if(!ny.info)return '正在加载…'
 if(ny.info.state==='draft')return '活动尚未发布'
 if(ny.now<Date.parse(ny.info.opens))return '新岁启程将于北京时间 '+displayTime(ny.info.opens)+' 开启'
 return '活动已结束，感谢参与。已到账的奖励仍可使用。'
})
const prizes=computed(()=>[[100,'鸿运至尊',ny.info?.stock?'0.5%':'已抽出'],[20,'大吉大利','3%'],[5,'五福临门','30%'],[2,'好运相伴',ny.info?.stock?'66.5%':'67%']])
let timer:number,feedRequest=0
const savingConsent=ref(false)
const maskedEmail=/^[A-Za-z0-9]?\*{3}@(?:qq\.com|gmail\.com|163\.com|outlook\.com|126\.com|hotmail\.com|\*{3})$/
async function records(){
 try{history.value=(await apiClient.get<Draw[]>(campaign+'/history',{params:{page:page.value}})).data}
 catch{message.value='暂时无法加载中奖记录，请刷新。'}
}
async function ticker(){
 const request=++feedRequest
 if(!ny.live){feed.value=[];return}
 // Replace the small snapshot so withdrawals and recovered prizes disappear on the next poll.
 try{
  const {data}=await apiClient.get<Feed[]>(campaign+'/feed')
  if(request===feedRequest)feed.value=ny.live?data.filter(row=>maskedEmail.test(row.nickname)):[]
 }catch{if(request===feedRequest)feed.value=[]}
}
function onVisibilityChange(){
 if(document.hidden){feedRequest++;feed.value=[]}
 else void ticker()
}
async function draw(){
 if(busy.value||playing.value)return
 busy.value=true;message.value=''
 try{
 const saved=localStorage.getItem(key)
 const payload=saved?JSON.parse(saved):{ticket:ny.info?.ticket,key:crypto.randomUUID()}
 if(!payload.ticket)return
 localStorage.setItem(key,JSON.stringify(payload))
 const {data}=await apiClient.post<{amount:number}>(campaign+'/draw',payload)
 localStorage.removeItem(key);retry.value=false;playing.value=true
 envelope.value?.show(data.amount)
 void ny.refresh()
 }catch(e){
 const err=e as {status?:number;response?:{status?:number}}
 if((err.status||err.response?.status)===409){localStorage.removeItem(key);retry.value=false;message.value='机会状态已变更，请检查我的奖励。'}
 else{retry.value=true;message.value='结果尚未确认，请重试同一红包或查看我的奖励。'}
 void records();void ny.refresh()
 }finally{busy.value=false}
}
function finish(){playing.value=false;page.value=0;void records();void ticker();void auth.refreshUser().catch(()=>{message.value='余额刷新暂时失败，可稍后查看我的奖励。'})}
async function consent(){
 if(!ny.info||savingConsent.value)return
 savingConsent.value=true
 try{
  const {data}=await apiClient.post<boolean>(campaign+'/consent',{show:!ny.info.consent})
  if(ny.info)ny.info.consent=data
  feed.value=[]
  await ticker()
 }
 catch{message.value='设置保存失败，请重试。'}
 finally{savingConsent.value=false}
}
onMounted(async()=>{retry.value=!!localStorage.getItem(key);document.addEventListener('visibilitychange',onVisibilityChange);timer=window.setInterval(()=>{if(!document.hidden)void ticker()},15000);await ny.refresh();void records();void ticker()})
onBeforeUnmount(()=>{feedRequest++;clearInterval(timer);document.removeEventListener('visibilitychange',onVisibilityChange)})
</script>
<template>
<AppLayout>
 <article class="festival">
  <section v-if="ny.visible && ny.info" class="night">
   <header>
    <span>HYMODEL ✦ 2027</span>
    <nav aria-label="活动详情">
     <button type="button" aria-haspopup="dialog" @click="openPanel('rules')">活动规则</button>
     <button type="button" aria-haspopup="dialog" @click="openPanel('history')">我的奖励</button>
    </nav>
   </header>
   <h1>新年第一份好运，<br class="sm:hidden">藏在你的红包里</h1>
   <p class="time"><span>{{ !ny.live?'暂停中 · 机会保留':!spend?'仅可拆红包':!online?'消费送红包':'活动倒计时' }}&emsp;{{left}}</span><span>{{ny.info.stock?'100 额度大奖 · 剩余 1 份':'100 额度大奖已送出'}}</span></p>
   <NewYearEnvelope ref="envelope" :busy="busy" :disabled="!ny.live||(!retry&&!ny.info.count)" @open="draw" @finish="finish"/>
   <button class="break" :disabled="busy||playing||!ny.live||(!retry&&!ny.info.count)" @click="envelope?.trigger()">{{busy?'正在确认…':playing?'好运揭晓':!ny.live?'活动暂停中':retry?'恢复上次结果':ny.info.count?'拆红包 × '+ny.info.count:spend?'完成任务获取机会':'暂无可拆红包'}}</button>
   <div class="broadcast">
   <div class="ticker"><div v-if="ny.live && feed.length" :style="{animationDuration:Math.max(18,feed.length*5)+'s'}">
   <template v-for="pass in 2" :key="pass"><span v-for="d in feed" :key="d.id" :aria-hidden="pass===2">✦ {{d.nickname}} 拆出 <b :class="'v'+d.amount">{{d.amount}} 额度</b></span></template>
   </div><span v-else>✦ 新年快乐，愿每一次创造都有回响 ✦</span></div>
   <button v-if="ny.live || ny.info.consent" class="broadcast-toggle" type="button" :disabled="savingConsent" :aria-pressed="ny.info.consent" @click="consent">{{ny.info.consent?'撤回我的播报':'同意播报我的脱敏邮箱'}}</button>
   </div>
  </section>
  <div v-else class="sheet">
   {{status}}
   <button v-if="ny.failed" @click="ny.refresh()">重新加载</button>
   <button v-if="ny.info" type="button" aria-haspopup="dialog" @click="openPanel('history')">我的奖励</button>
  </div>
  <p v-if="message" role="status" class="sheet">{{message}}</p>
  <template v-if="ny.visible && ny.info">
   <div class="tasks">
    <section class="sheet"><h2>今日在线充值 <b>{{ny.info.online}} / 2 次</b></h2><progress max="2" :value="ny.info.online"/>
    <div>{{online?ny.info.online>=2?'今日机会已领满':'单笔满 ¥50 得 1 次':'充值任务已结束'}} <RouterLink to="/purchase">去充值 ↗</RouterLink></div></section>
    <section class="sheet"><h2>今日文本消费 <b>{{fmt(ny.info.spent)}} 额度</b></h2><progress max="20" :value="20-rest"/>
    <div>{{spend?'再消费 '+fmt(rest)+' 额度得 1 次':'消费任务已结束'}} <RouterLink to="/usage">使用记录 ↗</RouterLink></div></section>
   </div>
   <section class="sheet"><h2>新岁奖池 <RouterLink to="/coupons">我的优惠券 ↗</RouterLink></h2>
   <div class="pool"><div v-for="[value,name,odds] in prizes" :key="name"><strong>+{{value}}</strong>{{name}} · {{odds}}</div></div></section>
  </template>
  <Teleport to="body">
   <dialog ref="panel" class="festival-panel" aria-labelledby="festival-title"
           @click.self="panel?.close()" @close="activePanel=null">
    <div class="panel-frame">
     <div class="panel-head">
      <h2 id="festival-title">{{activePanel==='rules'?'活动规则':'我的奖励'}}</h2>
      <button type="button" aria-label="关闭" autofocus @click="panel?.close()">
       <svg aria-hidden="true" width="18" height="18" viewBox="0 0 20 20" fill="none">
        <path d="m4 4 12 12M16 4 4 16" stroke="currentColor" stroke-linecap="round" stroke-width="1.8"/>
       </svg>
      </button>
     </div>
     <div v-if="activePanel==='rules'" class="panel-body rules">
      <p v-if="ny.info" class="dates">{{displayTime(ny.info.opens)}} — {{displayTime(ny.info.closes)}}</p>
      <p>以下均为北京时间。首个任务周期为 1 月 1 日 00:00 至 08:00，之后每天 08:00 重置。站点充值限额不在开场额外重置。仅普通用户可参与，截止时刻不计入活动。</p>
      <details open>
       <summary>如何获得红包</summary>
       <p><b>充值</b> · 1 月 4 日 08:00 前，人民币在线余额充值单笔实付本金满 ¥50 得 1 次，每日最多 2 次。以支付确认时间为准，按优惠后金额计算，不含手续费。可选阶梯优惠或专属券。</p>
       <p>兑换码、赠送、订阅、返佣和管理员加款不计入充值任务。</p>
       <p><b>消费</b> · 1 月 16 日 08:00 前，余额计费的文本 Token 每日实扣每满 20 额度得 1 次，不限次数。多个密钥合计，含缓存费用和赠额消费。图片、视频、按次计费、套餐和未扣费请求不计入。</p>
       <p>进度更新可能稍有延迟。消费余数不跨日，已获机会可累计。最后 10 分钟仅可拆红包，活动关闭后剩余机会失效。</p>
      </details>
      <details>
       <summary>奖项与概率</summary>
       <p>每次必得站内余额，不可提现。下表为当前奖池。</p>
       <dl>
        <div v-for="[value,name,odds] in prizes" :key="name">
         <dt>{{name}} · {{value}} 额度</dt><dd>{{odds}}</dd>
        </div>
       </dl>
       <p>100 额度大奖全站仅 1 份，初始概率 0.5%，不保证抽出。送出后或并发未取得库存时，该区间改发 2 额度。2 额度概率从 66.5% 变为 67%，其余不变。追回大奖不补库存。</p>
      </details>
      <details>
       <summary>年度礼包与充值券</summary>
       <p>按 2026 年 9 月 22 日起至开场前可核实的余额实际消费排名，前五名得 10 额度及 3 张满 ¥50 赠 10% 券，第六至十名得 1 张满 ¥50 赠 5% 券。</p>
       <p>专属码仅限本人领取。1 月 13 日 08:00 前完成兑换和用券。每单限 1 张，不与阶梯优惠叠加。已领取的余额长期有效。</p>
       <RouterLink to="/redeem">兑换礼包 ↗</RouterLink>
      </details>
      <details>
       <summary>退款与客服</summary>
       <p>退款期间冻结对应机会。退款后有效本金不足 ¥50 会撤销机会或追回红包。已核销的券不退还。</p>
       <p v-if="ny.info?.contact"><b>客服</b> · {{ny.info.contact}}</p>
      </details>
     </div>
     <div v-else-if="activePanel==='history'" class="panel-body rewards">
      <div class="rewards-bar">
       <span>红包记录 · 北京时间</span>
       <button type="button" @click="records">刷新 ↻</button>
      </div>
      <p v-if="!history.length">暂无中奖记录</p>
      <ul v-else>
       <li v-for="d in history" :key="d.id">
        <div>红包 #{{d.ticket}}<time :datetime="d.created_at">{{new Date(d.created_at).toLocaleString('zh-CN',{timeZone:'Asia/Shanghai'})}}</time></div>
        <b :class="{recovered:d.recovered_at}">{{d.recovered_at?'已追回 ':'+'}}{{d.amount}} 额度</b>
       </li>
      </ul>
      <div v-if="page || history.length===50" class="rewards-bar">
       <button :disabled="!page" @click="page--;records()">上一页</button>
       <span>{{page+1}}</span>
       <button :disabled="history.length<50" @click="page++;records()">下一页</button>
      </div>
      <p v-if="message" role="status">{{message}}</p>
      <button v-if="ny.info && (ny.visible||ny.info.consent)" class="privacy" :disabled="savingConsent" @click="consent">{{ny.info.consent?'已同意展示脱敏邮箱 · 点击撤回':'同意在中奖播报展示我的脱敏邮箱'}}</button>
     </div>
    </div>
   </dialog>
  </Teleport>
 </article>
</AppLayout>
</template>
<style scoped>
.festival{max-width:1180px;margin:auto;display:grid;gap:16px;grid-template-columns:minmax(0,1fr);font-size:14px;color:#512b33;--paper:#fffaf2f7;--accent:#a11c24}
.dark .festival{color:#ffead4;--paper:#2a1922fa;--accent:#ffbc79}
.night{border-radius:28px;overflow:hidden;text-align:center;background:radial-gradient(ellipse at 50% 62%,#dc4326,#871326 60%,#3b0a1c);color:#ffe7be;box-shadow:inset 0 0 0 1px #ffdb9644,0 16px 46px #3a031521}
header,.sheet h2,.tasks .sheet div{display:flex;align-items:center;justify-content:space-between;gap:10px;flex-wrap:wrap}
header{letter-spacing:.09em;font:600 12px Georgia,serif}
.night h1{font:bold clamp(26px,3.4vw,45px)/1.3 "STKaiti","KaiTi",serif;color:#ffe3ac;letter-spacing:.06em;text-shadow:0 4px 14px #3b000c}
.time{display:flex;justify-content:center;align-items:center;gap:12px;font-size:13px;margin:10px 8px;font-variant-numeric:tabular-nums;flex-wrap:wrap}
.time span{border:1px solid #ffcd7d47;border-radius:24px;padding:6px 14px;background:#4b041f50}
.night{isolation:isolate;position:relative}
.night:before{content:"";position:absolute;inset:7px;border:1px solid #ffc07842;border-radius:22px;pointer-events:none;z-index:-1}
.night a:focus-visible,.night button:focus-visible{outline:3px solid #fff7b6;outline-offset:3px}
.broadcast{display:flex;align-items:center;gap:12px;padding:0 16px;background:#35061c88}
.broadcast .ticker{min-width:0;flex:1;margin:0;padding:14px 0;background:none}
.broadcast-toggle{flex:none;color:#ffda8e;min-height:44px;font-size:12px;text-decoration:underline;text-underline-offset:4px}
.broadcast-toggle:hover{color:#fff5ca}
.broadcast .ticker>span{margin:0}
@media(max-width:520px){.broadcast{display:block}.broadcast .ticker{padding:12px 0 0}}
.ticker>div{min-width:200%;display:flex;justify-content:space-around}
.sheet{font-variant-numeric:tabular-nums}
.tasks h2 b{font-size:16px}
.break{position:relative;min-height:54px;min-width:238px;padding:0 24px;border-radius:40px;color:#80101b;background:linear-gradient(#fff0b8,#ffbe53);border:2px solid #fbe6ab;box-shadow:0 5px #af531f,0 10px 30px #63031466;font-weight:800;font-size:17px;transition:.2s;transform:translateY(-12px)}
.break:enabled:hover{transform:translateY(-16px);filter:brightness(1.1)}.break:disabled{opacity:.78}
.ticker{margin-top:15px;overflow:hidden;padding:15px;background:#35061c88;font-size:13px}.ticker div{white-space:nowrap;width:max-content;animation:scroll 24s linear infinite;padding-left:0}.ticker:hover div{animation-play-state:paused}.ticker span{margin-right:36px}.v2{color:#fff5de}.v5{color:#ffad50}.v20{color:#f3baff}.v100{color:#ffeb91;animation:shine 1.1s alternate infinite}
.sheet{background:var(--paper);border:1px solid #e8a96255;padding:22px;border-radius:20px;line-height:1.85;overflow-wrap:anywhere}
.sheet h2{font-size:17px;font-weight:700}.sheet b,.sheet a,.sheet button{color:var(--accent)}.sheet button,.sheet a{font-size:14px;padding:8px 0}.sheet p{margin-top:10px}.tasks,.pool{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:14px}
progress{appearance:none;border:none;border-radius:10px;overflow:hidden;width:100%;height:8px;accent-color:#ee6432;margin:14px 0;background:#d79f7733}progress::-webkit-progress-bar{background:transparent}progress::-webkit-progress-value{background:linear-gradient(90deg,#af1e31,#ff9e4a);border-radius:10px}
.pool{grid-template-columns:repeat(4,minmax(0,1fr));margin-top:12px;text-align:center}.pool div{border-radius:16px;padding:14px 2px;background:linear-gradient(120deg,#ef553310,#ffbf6538);font-size:13px}.pool strong{display:block;font:bold 32px Georgia;color:var(--accent)}
@keyframes scroll{to{transform:translateX(-50%)}}@keyframes shine{to{text-shadow:0 0 10px gold}}
@media(max-width:720px){.tasks{grid-template-columns:1fr}.pool{grid-template-columns:1fr 1fr}.sheet{padding:15px}.time{font-size:11px}}
@media(max-width:580px){header{font:600 11px system-ui;letter-spacing:0}.time{gap:4px;margin:8px 3px}.time span{padding:4px 6px;font-size:10px}.night h1{font-size:24px}.break{min-height:47px;min-width:208px}.ticker{margin-top:5px;padding:12px}}
@media(max-height:800px) and (min-width:581px){.night h1{font-size:34px}.ticker{margin-top:0;padding:11px}.time{margin:5px}.break{min-height:46px}}
@media(prefers-reduced-motion:reduce){.ticker div{min-width:0;animation:none;padding:0;overflow:auto;width:100%}.v100{animation:none}}

.night header{padding:10px 22px;gap:4px}
.night nav{display:flex;align-items:center}
.night nav::before{content:"";order:1;width:1px;height:12px;background:#ffe6b766}
.night nav button:last-child{order:2}
.night nav button{min-height:44px;padding:0 12px;font:500 14px system-ui;letter-spacing:.04em;border-radius:24px;transition:background .18s,color .18s}
.night nav button:hover{background:#ffe1a219;color:#fff8de}
:global(html:has(.festival-panel[open])){overflow:hidden}
.festival-panel{
 --ink:#553234;--highlight:#a62328;--line:#c789553d;--paper:#fff9ef;--soft:#ed9d5020;
 margin:auto;width:min(540px,calc(100vw - 28px));max-width:none;max-height:none;
 padding:0;border:1px solid #f3c6818c;border-radius:24px;
 color:var(--ink);background:var(--paper);box-shadow:0 24px 90px #20000c66;
 font:14px/1.75 system-ui,sans-serif;overflow:hidden;
}
.dark .festival-panel{--ink:#ffebd6;--highlight:#ffc681;--line:#e9b17436;--paper:#29181f;--soft:#ffb65a12}
.festival-panel::backdrop{background:#18081199;backdrop-filter:blur(7px)}
.panel-frame{display:flex;flex-direction:column;max-height:84vh;max-height:min(84dvh,720px)}
.panel-head,.rewards-bar,.rewards li,.rules dl div,.rules summary{display:flex;justify-content:space-between;align-items:center;gap:12px}
.panel-head{
 flex:none;padding:14px 16px 14px 26px;color:#ffe7b3;
 background:radial-gradient(circle at 72% 155%,#ffaf4a55 0 19%,#ffc67770 19.4%,transparent 20% 24%,#ffd69955 24.4%,transparent 25% 29%,#ffd69944 29.4%,transparent 30%),linear-gradient(115deg,#640e24,#af2423 74%,#8c1221);
}
.panel-head h2{font:700 24px/1.3 STKaiti,KaiTi,serif;letter-spacing:.1em}
.panel-head button{display:grid;place-items:center;width:44px;height:44px;border-radius:50%;background:#fff4ca16}
.panel-head button:hover{background:#fff4ca38}
.panel-body{overflow-y:auto;overscroll-behavior:contain;padding:18px 26px 22px;overflow-wrap:anywhere}
.panel-body :is(a,b,button),.dates{color:var(--highlight)}
.panel-body a,.panel-body button{display:inline-flex;align-items:center;min-height:44px}
.panel-body :is(button,a,summary):focus-visible,.panel-head button:focus-visible{outline:2px solid currentColor;outline-offset:2px}
.dates{font-weight:650;font-size:16px;font-variant-numeric:tabular-nums;margin-bottom:4px}
.rules details{border-top:1px solid var(--line)}
.rules details:first-of-type{margin-top:16px}
.rules summary{min-height:52px;font-size:16px;font-weight:650;cursor:pointer;list-style:none}
.rules summary::-webkit-details-marker{display:none}
.rules summary::after{content:'';width:8px;height:8px;border:solid currentColor;border-width:0 1.5px 1.5px 0;transform:rotate(45deg);margin-right:6px}
.rules details[open] summary::after{transform:rotate(225deg)}
.rules details[open] summary,.rules summary:hover{color:var(--highlight)}
.rules details p{margin:0 0 12px}
.rules dl{padding:10px 14px;border-radius:14px;background:var(--soft);margin-bottom:14px}
.rules dd{font-weight:bold;color:var(--highlight)}
.rewards-bar{font-weight:600}
.rewards li{border-top:1px solid var(--line);padding:12px 0}
.rewards time{display:block;font-size:12px;opacity:.8}
.rewards li b{font-size:17px}
.rewards .recovered{color:inherit;font-size:14px}
.rewards button:disabled{opacity:.48}
.privacy{font-size:13px;line-height:1.5;text-align:left;border-top:1px solid var(--line);width:100%;padding-top:10px}
@media(max-width:580px){
 .night header{padding:6px 12px 4px 16px;justify-content:space-between}
 .night nav button{padding:0 8px;font-size:12px}
 .panel-head{padding:8px 8px 8px 18px}
 .panel-body{padding:14px 18px 16px}
 .panel-frame{max-height:88dvh}
 .panel-head h2{font-size:21px}
}
@media(max-width:360px){.night header span{font-size:0}.night header span::after{content:"新岁启程";font-size:12px}}
@media(prefers-reduced-motion:no-preference){
 .festival-panel[open]{animation:enter-panel .22s ease-out}
 @keyframes enter-panel{from{opacity:0;transform:translateY(12px) scale(.98)}}
}
</style>
