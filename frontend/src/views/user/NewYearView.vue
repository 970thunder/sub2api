<script setup lang="ts">
import {computed,ref,onMounted,onBeforeUnmount} from 'vue'
import {apiClient} from '@/api/client'
import {useAuthStore} from '@/stores/auth'
import {campaign,useNewYear} from '@/stores/newYear'
import AppLayout from '@/components/layout/AppLayout.vue'
import NewYearEnvelope from '@/components/user/NewYearEnvelope.vue'
interface Draw {id:number;amount:number;created_at:string;recovered_at?:string;ticket:number}
interface Feed {id:number;amount:number;nickname:string}
const ny=useNewYear(),auth=useAuthStore()
const envelope=ref<InstanceType<typeof NewYearEnvelope>>(),history=ref<Draw[]>([]),feed=ref<Feed[]>([])
const busy=ref(false),playing=ref(false),message=ref(''),page=ref(0),retry=ref(false)
const key='hy27-pending-'+auth.user?.id
const left=computed(()=>{
 let t=Math.max(0,Math.floor((Date.parse(ny.info?.closes||'')-ny.now)/1000))
 return Math.floor(t/86400)+' 天 '+[Math.floor(t/3600)%24,Math.floor(t/60)%60,t%60].map(v=>String(v).padStart(2,'0')).join(':')
})
const online=computed(()=>ny.now<Date.parse(ny.info?.recharge_end||''))
const spend=computed(()=>ny.now<Date.parse(ny.info?.spend_end||''))
const rest=computed(()=>Number((20-(ny.info?.spent||0)%20).toFixed(8)))
const prizes=computed(()=>[[100,'鸿运至尊',ny.info?.stock?'0.5%':'已抽出'],[20,'大吉大利','3%'],[5,'五福临门','30%'],[2,'好运相伴',ny.info?.stock?'66.5%':'67%']])
let timer:number,polls=0
async function records(){
 try{history.value=(await apiClient.get<Draw[]>(campaign+'/history',{params:{page:page.value}})).data}
 catch{message.value='暂时无法加载中奖记录，请刷新。'}
}
async function ticker(){
 if(!ny.live){feed.value=[];return}
 const after=++polls%3===0?0:(feed.value[0]?.id||0)
 try{const rows=(await apiClient.get<Feed[]>(campaign+'/feed',{params:{after}})).data
 feed.value=after?[...rows,...feed.value].slice(0,30):rows}catch{feed.value=[]}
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
 try{await apiClient.post(campaign+'/consent',{show:!ny.info?.consent});await ny.refresh();polls=2;await ticker()}
 catch{message.value='设置保存失败，请重试。'}
}
onMounted(async()=>{retry.value=!!localStorage.getItem(key);timer=window.setInterval(()=>{if(!document.hidden)void ticker()},15000);await ny.refresh();void records();void ticker()})
onBeforeUnmount(()=>clearInterval(timer))
</script>
<template>
<AppLayout>
 <article class="festival">
  <section v-if="ny.visible && ny.info" class="night">
   <header><span>HYMODEL ✦ 2027 新岁启程</span><div><a href="#rules">活动规则</a><a href="#history">我的奖励</a></div></header>
   <h1>新年第一份好运，<br class="sm:hidden">藏在你的红包里</h1>
   <p class="time">距活动关闭 {{left}} · 100 额度大奖剩余 {{ny.info.stock}} 份</p>
   <NewYearEnvelope ref="envelope" :busy="busy" :disabled="!ny.live||(!retry&&!ny.info.count)" @open="draw" @finish="finish"/>
   <button class="break" :disabled="busy||playing||!ny.live||(!retry&&!ny.info.count)" @click="envelope?.trigger()">{{busy?'正在确认…':playing?'好运揭晓':!ny.live?'活动暂停中':retry?'恢复上次结果':ny.info.count?'拆红包 × '+ny.info.count:'完成任务获取机会'}}</button>
   <div class="ticker"><div v-if="feed.length" :style="{animationDuration:Math.max(18,feed.length*5)+'s'}">
   <span v-for="d in feed" :key="d.id">✦ {{d.nickname}} 拆出 <b :class="'v'+d.amount">{{d.amount}} 额度</b></span>
   </div><span v-else>✦ 新年快乐，愿每一次创造都有回响 ✦</span></div>
  </section>
  <div v-else class="sheet">{{ny.failed?'活动加载失败，请刷新':ny.info?'活动暂未开放或已结束':'正在加载…'}}</div>
  <p v-if="message" role="status" class="sheet">{{message}}</p>
  <template v-if="ny.visible && ny.info">
   <div class="tasks">
    <section class="sheet"><h2>今日在线充值 <b>{{ny.info.online}} / 2 次</b></h2><progress max="2" :value="ny.info.online"/>
    <div>{{online?ny.info.online>=2?'今日机会已领满':'单笔实付满 ¥50 获得一次':'充值任务已结束'}} <RouterLink to="/purchase">去充值 ↗</RouterLink></div></section>
    <section class="sheet"><h2>今日文本消费 <b>{{ny.info.spent}} 额度</b></h2><progress max="20" :value="20-rest"/>
    <div>{{spend?'再消费 '+rest+' 额度获得一次':'消费任务已结束'}} <RouterLink to="/usage">使用记录 ↗</RouterLink></div></section>
   </div>
   <section class="sheet"><h2>新岁奖池 <RouterLink to="/coupons">我的优惠券 ↗</RouterLink></h2>
   <div class="pool"><div v-for="[value,name,odds] in prizes" :key="name"><strong>+{{value}}</strong>{{name}} · {{odds}}</div></div></section>
   <section id="rules" class="sheet">
    <h2>活动规则</h2>
    <p>2027 年 1 月 1 日 08:00 开始，以下均为北京时间，每天 08:00（UTC 00:00）重置。仅普通用户参与，截止时刻不含在内。</p>
    <p>1 月 4 日 08:00 前，人民币在线余额充值按支付确认时间计，优惠后、不含手续费的实付本金满 50 元，每单 1 次，每天 2 次。可用阶梯优惠或专属券。兑换码、赠送、订阅、返佣、管理员加款均不计。退款期间冻结，退款后本金不足 50 元会撤销机会或追回红包，已核销券不退。</p>
    <p>1 月 16 日 08:00 前，每日跨密钥累计余额计费的文本 Token 实扣，每满 20 额度得 1 次，不限次数。含缓存和赠额消费，排除图片、视频、按次、套餐和未扣费请求。进度可能稍有延迟，余数不跨日，机会可累计。最后 10 分钟仅拆红包，08:10 关闭，未使用机会失效。</p>
    <p>每次必得站内余额，不可提现。100 额度初始概率 0.5%，全站仅 1 份，不保证抽出。送出后或并发未取得库存时，该区间改发 2 额度，2 额度概率由 66.5% 变为 67%，其余不变，追回后不补库存。</p>
    <p>年度礼包按 2026 年 9 月 22 日起至开场前的可核实余额消费排名，前五得 10 额度及 3 张满 50 赠 10% 券，第六至十名得 1 张满 50 赠 5% 券。请在 1 月 13 日 08:00 前完成兑换和用券。<RouterLink to="/redeem">兑换礼包 ↗</RouterLink></p>
    <p>客服 {{ny.info.contact}}</p>
   </section>
  </template>
  <section id="history" class="sheet"><h2>我的奖励 <button @click="records">刷新 ↻</button></h2>
   <button v-if="ny.info && (ny.visible||ny.info.consent)" class="privacy" @click="consent">{{ny.info.consent?'已展示脱敏邮箱 · 点击撤回':'当前匿名 · 同意在中奖播报展示脱敏邮箱'}}</button>
   <p v-if="!history.length">暂无中奖记录</p>
   <p v-for="d in history" :key="d.id">{{new Date(d.created_at).toLocaleString('zh-CN',{timeZone:'Asia/Shanghai'})}} 红包 #{{d.ticket}} <b>{{d.recovered_at?'已追回 ':'+'}}{{d.amount}} 额度</b></p>
   <button v-if="page" @click="page--;records()">上一页</button> <button v-if="history.length===50" @click="page++;records()">下一页</button>
  </section>
 </article>
</AppLayout>
</template>
<style scoped>
.festival{max-width:1180px;margin:auto;display:grid;gap:16px;grid-template-columns:minmax(0,1fr);font-size:14px;color:#512b33;--paper:#fffaf2f7;--accent:#a11c24}
.dark .festival{color:#ffead4;--paper:#2a1922fa;--accent:#ffbc79}
.night{border-radius:28px;overflow:hidden;text-align:center;background:radial-gradient(ellipse at 50% 62%,#dc4326,#871326 60%,#3b0a1c);color:#ffe7be;box-shadow:inset 0 0 0 1px #ffdb9644,0 16px 46px #3a031521}
header,.sheet h2,.tasks .sheet div{display:flex;align-items:center;justify-content:space-between;gap:10px;flex-wrap:wrap}
header{padding:18px 26px;letter-spacing:.09em;font:600 12px Georgia,serif}header a{margin-left:15px}
.night h1{font:bold clamp(26px,3.4vw,45px)/1.3 "STKaiti","KaiTi",serif;color:#ffe3ac;letter-spacing:.06em;text-shadow:0 4px 14px #3b000c}
.time{font-size:13px;margin:10px 8px;font-variant-numeric:tabular-nums}
.break{position:relative;min-height:54px;min-width:238px;padding:0 24px;border-radius:40px;color:#80101b;background:linear-gradient(#fff0b8,#ffbe53);border:2px solid #fbe6ab;box-shadow:0 5px #af531f,0 10px 30px #63031466;font-weight:800;font-size:17px;transition:.2s;transform:translateY(-12px)}
.break:enabled:hover{transform:translateY(-16px);filter:brightness(1.1)}.break:disabled{opacity:.78}
.ticker{margin-top:15px;overflow:hidden;padding:15px;background:#35061c88;font-size:13px}.ticker div{white-space:nowrap;width:max-content;animation:scroll 24s linear infinite;padding-left:100%}.ticker:hover div{animation-play-state:paused}.ticker span{margin-right:36px}.v2{color:#fff5de}.v5{color:#ffad50}.v20{color:#f3baff}.v100{color:#ffeb91;animation:shine 1.1s alternate infinite}
.sheet{background:var(--paper);border:1px solid #e8a96255;padding:22px;border-radius:20px;line-height:1.85;overflow-wrap:anywhere}
.sheet h2{font-size:17px;font-weight:700}.sheet b,.sheet a,.sheet button{color:var(--accent)}.sheet button,.sheet a{font-size:14px;padding:8px 0}.sheet p{margin-top:10px}.tasks,.pool{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:14px}
progress{appearance:none;border:none;border-radius:10px;overflow:hidden;width:100%;height:8px;accent-color:#ee6432;margin:14px 0;background:#d79f7733}progress::-webkit-progress-bar{background:transparent}progress::-webkit-progress-value{background:linear-gradient(90deg,#af1e31,#ff9e4a);border-radius:10px}
.pool{grid-template-columns:repeat(4,minmax(0,1fr));margin-top:12px;text-align:center}.pool div{border-radius:16px;padding:14px 2px;background:linear-gradient(120deg,#ef553310,#ffbf6538);font-size:13px}.pool strong{display:block;font:bold 32px Georgia;color:var(--accent)}
@keyframes scroll{to{transform:translateX(-100%)}}@keyframes shine{to{text-shadow:0 0 10px gold}}
@media(max-width:720px){.tasks{grid-template-columns:1fr}.pool{grid-template-columns:1fr 1fr}.sheet{padding:15px}header{justify-content:center;padding:14px 0}.time{font-size:11px}}
@media(prefers-reduced-motion:reduce){.ticker div{animation:none;padding:0;overflow:auto;width:100%}.v100{animation:none}}
</style>
