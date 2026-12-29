<script setup lang="ts">
import {ref,computed,onMounted} from 'vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import NewYearEnvelope from '@/components/user/NewYearEnvelope.vue'
import {apiClient} from '@/api/client'
import {campaign} from '@/stores/newYear'
type Row = Record<string,string|number|null>
interface Gift{user_id:number;place:number;username:string;spend:number;mail:string;issued_at:string;claimed_at:string;attempts:number;result:string}
interface Report{server:string;state:string;contact:string;ranked:string;users:number;winners:number;draws:number;issued:number;gift:number;bonus:number;recovered:number;spend:number;charged:number;prizes:{amount:number;issued:number;odds:number;stock:number|null}[];gifts:Gift[]|null}
const endpoint='/admin'+campaign
const report=ref<Report>(),preview=ref<InstanceType<typeof NewYearEnvelope>>(),amount=ref(100),busy=ref(false)
const reason=ref(''),contact=ref(''),confirmed=ref(false),notice=ref(''),email=ref(''),page=ref(0),user=ref('')
const tabs:Record<string,string>={tickets:'资格流水',draws:'中奖记录',coupons:'优惠券管理',alerts:'风险与通知',audit:'管理审计'}
const labels:Record<string,string>={user_id:'用户',id:'编号',day:'UTC 日期',ref:'订单 / 档位',source:'来源',state:'状态',ticket:'机会',created_at:'时间',amount:'奖励',recovered_at:'追回时间',rate:'加赠 %',expires_at:'截止时间',order_id:'订单',topic:'类型',detail:'内容',attempts:'尝试次数',result:'结果',actor:'管理员',action:'操作',reason:'原因'}
const states:Record<string,string>={draft:'草稿 · 未发布',published:'已发布 · 按 UTC 定时',paused:'已暂停',used:'已使用',available:'可用',ready:'可拆',locked:'已锁定',review:'需人工处理',revoked:'已撤销',frozen:'已冻结',expired:'已过期',failed:'失败',queued:'排队中',sent:'已发出',sending:'发送中',online:'在线充值',token:'文本消费'}
const view=ref('tickets'),rows=ref<Row[]>([])
const stats=computed(()=>{
 const r=report.value;if(!r)return {}
 return {'参与人数':r.users,'获奖人数':r.winners,'抽奖次数':r.draws,'红包赠额':r.issued,'礼包赠额':r.gift,'券赠额':r.bonus,'已追回':r.recovered,'符合条件实付 ¥':r.charged,'文本消费':r.spend,'理论红包赠额':(3.44*r.draws+98*(1-.995**r.draws)).toFixed(2)}
})
async function load(){
 try{report.value=(await apiClient.get<Report>(endpoint)).data;contact.value=report.value.contact;await records()}catch{notice.value='活动管理数据不可用'}
}
async function records(){
 rows.value=[]
 try{rows.value=(await apiClient.get<Row[]>(endpoint+'/records',{params:{view:view.value,user:user.value,page:page.value}})).data}
 catch{notice.value='流水查询失败'}
}
async function mail(place:number){
 try{const {data}=await apiClient.get(endpoint+'/preview',{params:{place}});email.value=data.subject+'\n\n'+data.body}
 catch{notice.value='邮件预览失败'}
}
async function manage(action:string,id=0){
 if(busy.value||!reason.value.trim()){notice.value='请填写本次操作原因';return}
 const op:Record<string,string>={publish:'确认发布定时活动',pause:'暂停活动',resume:'恢复活动',issue:'核发并发送邮件给用户 #'+id,resend:'补发原礼包邮件给用户 #'+id}
 if(!confirm(op[action]+'？'))return
 busy.value=true
 try{await apiClient.post(endpoint+'/manage',{action,reason:reason.value,contact:contact.value,authorized:confirmed.value,user:id})
 notice.value='操作完成，已写入审计';reason.value='';confirmed.value=false;await load()}
 catch{notice.value='操作未确认，请刷新并检查状态、授权或邮箱'}finally{busy.value=false}
}
onMounted(load)
</script>
<template>
<AppLayout><div class="manager">
<header><h1>新岁启程 · 2027</h1><button @click="load">刷新 ↻</button></header>
<div v-if="notice" role="status" class="card p-4">{{notice}}</div>
<template v-if="report">
 <div class="metrics"><div v-for="(v,k) in stats" :key="k" class="card p-4">{{k}}<strong>{{v}}</strong></div></div>
 <div class="pair">
 <section class="card p-5"><h2>活动总览 {{states[report.state]}}</h2>
 <p>UTC 1 月 1 日 00:00 开放。1 月 4 日停止充值任务，13 日券码失效，16 日停止消费任务，均为 UTC 00:00。16 日 00:10 关闭。北京时间加 8 小时。</p>
 <p>优惠后本金满 50 每天最多 2 次，余额文本消费每满 20 得 1 次。100 额度仅一份，用尽后概率转给 2 额度。发布后规则锁定，暂停保留权益。赠额不等于人民币成本。</p>
 <label>公示客服联系方式<input v-model="contact" class="input" :disabled="report.state!=='draft'" maxlength="160"></label>
 <label>操作原因<input v-model="reason" class="input" maxlength="240" placeholder="发布、暂停、核发或补发前填写"></label>
 <label><input v-model="confirmed" type="checkbox"> 已核对公示规则、适用要求及本次收件人邮件授权</label>
 <button v-if="report.state==='draft'" :disabled="!confirmed||!contact.trim()||busy" @click="manage('publish')">确认公示并定时发布</button>
 <button v-else-if="report.state==='published'" @click="manage('pause')">紧急暂停</button><button v-else @click="manage('resume')">恢复活动</button>
 </section>
 <section class="demo"><h2>动画预览 · 不发放奖励</h2><NewYearEnvelope ref="preview" preview @open="preview?.show(amount)"/>
 <button v-for="v in [2,5,20,100]" :key="v" @click="amount=v;preview?.show(v)">+{{v}}</button></section>
 </div>
 <section class="card p-5"><h2>奖池分布</h2><div class="metrics"><div v-for="p in report.prizes" :key="p.amount"><strong>{{p.amount}} 额度</strong>初始 {{p.odds/100}}% · 库存 {{p.stock??'不限'}}<br>已发 {{p.issued}} · 实际 {{report.draws?(p.issued*100/report.draws).toFixed(2):0}}%</div></div></section>
 <section class="card p-5"><h2>年度同行者 · 2026-09-22 至 2027-01-01 08:00 北京时间</h2>
 <p>{{report.ranked?'榜单已锁定':'等待跨年及完整日汇总'}} · 仅统计余额实际消费 · 前五名 10 额度和 3 张 10% 券，后五名 1 张 5% 券。补发沿用原码。</p>
 <button @click="mail(1)">前五邮件预览</button><button @click="mail(6)">第六至十邮件预览</button>
 <pre v-if="email" class="whitespace-pre-wrap py-4">{{email}}</pre>
 <div class="overflow-auto"><table><thead><tr><th>排名</th><th>用户</th><th>消费</th><th>邮件</th><th>领取状态</th><th>操作</th></tr></thead><tbody>
 <tr v-for="g in report.gifts||[]" :key="g.user_id"><td>{{g.place}}</td><td>{{g.username}} #{{g.user_id}}</td><td>{{g.spend}}</td><td>{{states[g.mail]||'未发送'}} {{g.result}} {{g.attempts}}</td><td>{{g.claimed_at||'未领取'}}</td><td><button :disabled="!confirmed||!reason.trim()||!!g.claimed_at||busy||report.state!=='published'" @click="manage(g.issued_at?'resend':'issue',g.user_id)">{{g.issued_at?'补发':'核发'}}</button></td></tr>
 </tbody></table></div></section>
 <section class="card p-5">
 <button v-for="(label,k) in tabs" :key="k" :class="{active:view===k}" @click="view=String(k);page=0;records()">{{label}}</button>
 <input v-if="view!=='audit'" v-model="user" class="input max-w-40" placeholder="用户 ID" @change="page=0;records()">
 <div v-if="rows.length" class="overflow-auto"><table><thead><tr><th v-for="(_,k) in rows[0]" :key="k">{{labels[k]||k}}</th></tr></thead>
 <tbody><tr v-for="r in rows" :key="String(r.id)"><td v-for="(v,k) in r" :key="k">{{states[String(v)]||v||'—'}}</td></tr></tbody></table></div><p v-else>暂无记录</p>
 <button :disabled="!page" @click="page--;records()">上一页</button> {{page+1}} <button :disabled="rows.length<50" @click="page++;records()">下一页</button>
 </section>
</template>
</div></AppLayout>
</template>
<style scoped>
.manager{display:grid;gap:18px;font-size:14px;grid-template-columns:minmax(0,1fr);line-height:1.8}.manager header{display:flex;justify-content:space-between;align-items:center}h1{font-size:24px;font-weight:800}h2{font-size:17px;font-weight:700;margin:10px 0}
.metrics,.pair{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,160px),1fr));gap:12px}.pair{grid-template-columns:repeat(auto-fit,minmax(min(100%,390px),1fr))}
strong{font-size:24px;display:block;overflow-wrap:anywhere}
.demo{background:radial-gradient(ellipse,#bf3525,#480822);border-radius:18px;text-align:center;color:#fff0d6;padding:10px 0}
button{padding:9px 14px;font-weight:600;background:#df7b3520;border:1px solid #ce783e60;border-radius:12px;margin:5px 6px 5px 0}button:enabled:hover,.active{background:#b42e28;color:white}button:disabled{opacity:.5}label{display:block;margin-top:12px}th,td{text-align:left;white-space:nowrap;padding:10px;border-bottom:1px solid #82828240}table{width:100%}
</style>
