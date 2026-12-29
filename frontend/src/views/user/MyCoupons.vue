<script setup lang="ts">
import {ref,onMounted} from 'vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import {useNewYear} from '@/stores/newYear'
const ny=useNewYear(),error=ref(false),loading=ref(true)
const names:Record<string,string>={available:'可使用',locked:'订单处理中',used:'已核销',expired:'已过期'}
async function load(){try{await ny.loadCoupons();error.value=false}catch{error.value=true}finally{loading.value=false}}
onMounted(load)
</script>
<template>
 <AppLayout><div class="space-y-5">
 <div class="flex justify-between"><h1 class="text-xl font-bold">我的优惠券</h1><button @click="load">刷新 ↻</button></div>
 <p>年度同行者 · 满 ¥50 使用，每单限一张，替代原有阶梯。北京时间 2027 年 1 月 13 日 08:00 前使用。退款不返券。</p>
 <p v-if="error">加载失败，请重试</p><p v-else-if="loading">正在查询…</p>
 <p v-else-if="!ny.coupons.length">暂无优惠券 <RouterLink to="/redeem">领取礼包 ↗</RouterLink></p>
 <div class="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
 <article v-for="c in ny.coupons" :key="c.id" class="voucher">
 <div>HYMODEL ✦ 新岁专属券 #{{c.id}}</div>
 <strong>+{{c.rate}}%</strong> 充值赠额
 <footer>{{names[c.state]}} <RouterLink v-if="c.state==='available'&&ny.canUse" to="/purchase">去充值 ↗</RouterLink>
 <RouterLink v-if="c.order_id" to="/orders">查看订单 #{{c.order_id}} ↗</RouterLink></footer>
 </article></div></div></AppLayout>
</template>
<style scoped>
.voucher{border-radius:20px;padding:24px;background:radial-gradient(circle at 95% 5%,#eb8739,transparent 40%),linear-gradient(135deg,#680b24,#b62726);color:#ffecbb;box-shadow:0 12px 24px #610b1917}
strong{font:bold 52px/1.9 Georgia}footer{padding-top:16px;border-top:1px dashed #ffecbb80}
</style>
