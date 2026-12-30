<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { useNewYear } from '@/stores/newYear'
import { couponExpiry, isExpired } from '@/utils/couponDisplay'

const ny = useNewYear()
const error = ref(false)
const loading = ref(true)
const showHistory = ref(false)
const current = computed(() => ny.coupons
  .filter(c => c.state === 'locked' || (c.state === 'available' && !isExpired(c, ny.now)))
  .sort((a, b) => Number(a.state === 'locked') - Number(b.state === 'locked') ||
    Date.parse(a.expires_at) - Date.parse(b.expires_at)))
const history = computed(() => ny.coupons.filter(c => c.state === 'used' || isExpired(c, ny.now)))

async function load() {
  loading.value = true
  try {
    await ny.loadCoupons()
    error.value = false
  } catch {
    error.value = true
  } finally {
    loading.value = false
  }
}
onMounted(load)
</script>

<template>
  <AppLayout>
    <section class="wallet">
      <header class="toolbar">
        <h1 class="text-xl font-bold">我的优惠券</h1>
        <button type="button" aria-haspopup="dialog" @click="showHistory = true">
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M3 4v6h6M3 10a9 9 0 1 1 1 7M12 7v5l3 2" /></svg>
          历史记录
        </button>
        <button type="button" aria-label="刷新优惠券" :disabled="loading" @click="load">
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M20 4v6h-6M4 20v-6h6M20 10a8.2 8.2 0 0 0-15-3m-1 7a8.2 8.2 0 0 0 15 3" /></svg>
        </button>
      </header>
      <p v-if="error" role="alert">加载失败，请刷新重试</p>
      <p v-else-if="loading" role="status">正在查询…</p>
      <div v-else-if="!current.length" class="empty card">
        <h2>暂无可用优惠券</h2>
        <RouterLink v-if="ny.canUse" to="/redeem">领取礼包 ↗</RouterLink>
      </div>
      <template v-else>
        <div class="vouchers">
          <article v-for="c in current" :key="c.id" class="voucher" :class="c.state">
            <div class="brand">HYMODEL <span>新岁专属券</span></div>
            <div class="amount"><strong>+{{ c.rate }}<small>%</small></strong> 充值赠额</div>
            <p>满 ¥50 可用 · {{ couponExpiry(c) }} 截止</p>
            <footer>
              <span>{{ c.state === 'locked' ? '订单处理中' : ny.canUse ? '可使用' : '暂不可用' }}</span>
              <RouterLink v-if="c.state === 'available' && ny.canUse" to="/purchase">去充值 ↗</RouterLink>
              <RouterLink v-else-if="c.order_id" to="/orders">查看订单 ↗</RouterLink>
            </footer>
          </article>
        </div>
        <p class="hint text-gray-600 dark:text-gray-300">每单限一张，替代阶梯优惠，退款不返券。时间为北京时间。</p>
      </template>
    </section>
    <BaseDialog :show="showHistory" title="历史记录" close-on-click-outside @close="showHistory = false">
      <p v-if="loading" role="status">正在查询…</p>
      <p v-else-if="error" role="alert">加载失败，请关闭后刷新重试</p>
      <p v-else-if="!history.length" class="empty">暂无已核销或已过期的优惠券</p>
      <ul v-else class="archive">
        <li v-for="c in history" :key="c.id">
          <strong>+{{ c.rate }}%</strong>
          <div>
            <b>新岁专属券</b>
            <small class="text-gray-600 dark:text-gray-300">有效期至 {{ couponExpiry(c) }}（北京）</small>
          </div>
          <div class="state">
            <span>{{ c.state === 'used' ? '已核销' : '已过期' }}</span>
            <RouterLink v-if="c.order_id" to="/orders" @click="showHistory = false">查看订单 ↗</RouterLink>
          </div>
        </li>
      </ul>
    </BaseDialog>
  </AppLayout>
</template>

<style scoped>
.toolbar, .toolbar button, footer, .brand, .amount, .archive li {
  display: flex;
  align-items: center;
  gap: 10px;
}
.toolbar { flex-wrap: wrap; gap: 6px; margin-bottom: 20px; }
h1 { margin-right: auto; }
.toolbar button {
  justify-content: center;
  min-width: 44px;
  height: 44px;
  font-size: 14px;
  border-radius: 22px;
  background: #fffbf2c9;
  color: #873b28;
  border: 1px solid #e1ac804d;
  transition: background .2s;
}
.toolbar button:first-of-type { padding: 0 14px; gap: 6px; }
.dark .toolbar button { background: #361e22db; color: #ffdeb7; }
.toolbar button:hover { background: #ffe1bf; color: #722611; }
.toolbar svg { width: 18px; height: 18px; fill: none; stroke: currentColor; stroke-width: 1.8; stroke-linecap: round; stroke-linejoin: round; }
.empty { text-align: center; padding: 48px 12px; }
.empty a { display: inline-block; margin-top: 16px; text-decoration: underline; }
.vouchers { display: grid; grid-template-columns: repeat(auto-fill,minmax(min(100%,310px),1fr)); gap: 18px; }
.voucher {
  position: relative;
  overflow: hidden;
  isolation: isolate;
  padding: 22px 22px 16px;
  border-radius: 21px;
  color: #fff1d6;
  background: radial-gradient(ellipse at 100% 0%,#ffab5f96,transparent 50%),linear-gradient(123deg,#6e1028,#b22b26 75%,#9f211e);
  box-shadow: 0 12px 24px #610b1917, inset 0 1px 0 #fff5c64d;
  font-size: 14px;
}
.voucher::before, .voucher::after {
  content: '';
  position: absolute;
  z-index: -1;
  border-radius: 50%;
  border: 1px solid #ffe4a555;
}
.voucher::before {
  top: -24px; right: -18px; width: 114px; height: 114px;
  background: linear-gradient(135deg,#ffedbc66,#ffda740a 68%);
  box-shadow: 0 0 0 9px #ffe8bc18,0 0 0 21px #fff8da0d;
}
.voucher::after {
  top: 12px; right: -82px; width: 260px; height: 74px;
  transform: rotate(-36deg);
  box-shadow: 0 5px 0 -1px #ffe4a522,0 11px 0 -1px #ffe4a511;
}
.locked { background: linear-gradient(125deg,#352d46,#654253 80%,#73493e); }
.brand { font: 600 11px/1.5 system-ui; letter-spacing: .15em; }
.brand span { border-left: 1px solid #fff2d491; padding-left: 10px; font-size: 13px; letter-spacing: .05em; }
.amount { align-items: baseline; margin: 12px 0 4px; }
.amount strong { font: bold 56px/1.12 Georgia,serif; letter-spacing: -.04em; color: #ffe5a6; }
.amount small { font-size: .62em; }
.voucher p, .hint { font-size: 13px; }
footer { justify-content: space-between; margin-top: 18px; padding-top: 12px; border-top: 1px dashed #ffeac760; min-height: 57px; }
footer a { padding: 12px 18px; background: linear-gradient(120deg,#fff0c6,#ffd292); color: #74231c; font-weight: 600; border-radius: 24px; }
.locked a { background: #fff2d41a; color: inherit; }
footer a:hover { box-shadow: 0 0 20px #fdce6e4d; }
.hint { margin-top: 18px; }
.archive { display: grid; gap: 12px; }
.archive li { padding: 12px; border-radius: 16px; border: 1px solid #cd977e33; background: #d69c740d; font-size: 14px; }
.archive strong { font: 700 21px Georgia,serif; color: #934228; padding-right: 12px; border-right: 1px dashed #cd977e80; }
.archive small { display: block; margin-top: 4px; font-size: 12px; }
.state { margin-left: auto; text-align: right; white-space: nowrap; font-size: 12px; }
.state a { display: block; padding: 12px 0; margin-bottom: -10px; color: #934228; }
.dark .archive strong, .dark .state a { color: #ffca93; }
@media (max-width: 420px) {
  h1 { font-size: 17px; }
  .toolbar button:first-of-type { padding: 0 10px; }
  .archive li { gap: 7px; padding: 10px 8px; }
  .archive strong { padding-right: 7px; font-size: 17px; }
}
</style>
