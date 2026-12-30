<script setup lang="ts">
import { computed } from 'vue'
import type { Coupon } from '@/stores/newYear'
import { couponExpiry } from '@/utils/couponDisplay'

const props = defineProps<{
  modelValue: number
  coupons: Coupon[]
  eligible: boolean
  busy: boolean
  recommendedRate: number
}>()
const emit = defineEmits<{ 'update:modelValue': [id: number] }>()

// Keep the selected instance across refetches and payment redirects.
const groups = computed(() => {
  const rows = new Map<string, { coupon: Coupon; count: number }>()
  for (const coupon of props.coupons) {
    const key = coupon.rate + ':' + Date.parse(coupon.expires_at)
    const row = rows.get(key)
    if (!row) {
      rows.set(key, { coupon, count: 1 })
    } else {
      row.count++
      if (coupon.id === props.modelValue || (row.coupon.id !== props.modelValue && coupon.id < row.coupon.id)) {
        row.coupon = coupon
      }
    }
  }
  return [...rows.values()].sort((a, b) =>
    b.coupon.rate - a.coupon.rate || Date.parse(a.coupon.expires_at) - Date.parse(b.coupon.expires_at))
})
</script>

<template>
  <fieldset class="coupon-picker" :disabled="busy" aria-describedby="coupon-terms">
    <legend class="sr-only">充值优惠</legend>
    <header>
      <strong>充值优惠</strong>
      <span>{{ eligible ? '每单限选一项' : '单笔满 ¥50 可用券' }}</span>
    </header>
    <div class="choices">
      <label class="choice" data-testid="standard-bonus">
        <input class="sr-only" type="radio" name="recharge-offer" :checked="!modelValue" @change="emit('update:modelValue', 0)" />
        <span class="face">
          <svg class="stairs" viewBox="0 0 32 32" fill="none" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="2" aria-hidden="true">
            <path d="M4 26h24M7 21v-4m8 4v-8m8 8V9M5 12l8-6 4 1 9-5" />
          </svg>
          <span class="copy"><b>阶梯优惠 <em v-if="!recommendedRate && eligible">推荐</em></b><small>不使用优惠券</small></span>
          <i aria-hidden="true" />
        </span>
      </label>
      <label v-for="({ coupon, count }, index) in groups" :key="coupon.rate + coupon.expires_at"
        class="choice ticket" data-testid="coupon-offer">
        <input class="sr-only" type="radio" name="recharge-offer" :checked="coupon.id === modelValue"
          :disabled="!eligible" @change="emit('update:modelValue', coupon.id)" />
        <span class="face">
          <strong class="rate">+{{ coupon.rate }}<span>%</span></strong>
          <span class="copy">
            <b>新岁专属券 <em v-if="index === 0 && recommendedRate === coupon.rate && eligible">推荐</em></b>
            <small>共 {{ count }} 张 · {{ couponExpiry(coupon) }} 截止</small>
          </span>
          <i aria-hidden="true" />
        </span>
      </label>
    </div>
    <p id="coupon-terms">用券替代阶梯优惠，退款不返券。时间为北京时间。</p>
  </fieldset>
</template>

<style scoped>
.coupon-picker {
  --ink: #463030;
  --accent: #b23725;
  --muted: #786460;
  --line: #e6d5ca;
  --paper: #fffaf4;
  --selected: #fff0dd;
  min-width: 0;
  margin-top: 20px;
  padding-top: 16px;
  border-top: 1px dashed var(--line);
  color: var(--ink);
}
.dark .coupon-picker {
  --ink: #fff0d9;
  --accent: #ffad76;
  --muted: #d0b9b0;
  --line: #755253;
  --paper: #291f27;
  --selected: #48262b;
}
header, b, .face { display: flex; align-items: center; gap: 8px; }
header { justify-content: space-between; margin-bottom: 10px; font-size: 14px; }
header span, small, p { font-size: 12px; color: var(--muted); }
p { margin-top: 9px; }
.choices { display: grid; grid-template-columns: repeat(auto-fit,minmax(min(100%,278px),1fr)); gap: 10px; }
.choice { position: relative; display: flex; min-width: 0; }
.face {
  width: 100%;
  padding: 14px clamp(10px,1.2vw,18px);
  min-height: 78px;
  border: 1px solid var(--line);
  border-radius: 15px;
  cursor: pointer;
  background: var(--paper);
  transition: background-color .2s, border-color .2s, box-shadow .2s, transform .2s;
}
.ticket .face { background-image: radial-gradient(ellipse at 0 90%, #ec853524, transparent 75%); }
.stairs { width: 32px; margin: 0 8px; color: var(--accent); }
.rate {
  font: 700 clamp(24px,2.3vw,34px)/1.4 Georgia,serif;
  letter-spacing: -.05em;
  color: var(--accent);
  padding-right: clamp(8px,1vw,16px);
  border-right: 1px dashed var(--line);
}
.rate span { font-size: .65em; }
.copy { display: grid; gap: 4px; }
b { font-size: 14px; flex-wrap: wrap; gap: 5px; }
em { font: 600 10px/18px system-ui; padding: 0 6px; color: #813111; background: #ffdfaa; border-radius: 5px; }
i { margin-left: auto; flex: 0 0 18px; height: 18px; border-radius: 50%; border: 1px solid var(--muted); }
input:checked + .face { border-color: var(--accent); background-color: var(--selected); box-shadow: inset 0 0 0 .5px var(--accent),0 4px 12px #8c36170a; }
input:checked + .face i { border-color: var(--accent); background: var(--accent); }
input:checked + .face i::before {
  content: ''; display: block; width: 6px; height: 10px; margin: 2px 5px;
  border: solid var(--paper); border-width: 0 2px 2px 0; transform: rotate(45deg);
}
input:focus-visible + .face { outline: 2px solid var(--accent); outline-offset: 3px; }
input:disabled + .face { cursor: not-allowed; filter: saturate(.45); }
@media (hover:hover) {
  .choice:hover input:enabled + .face { border-color: var(--accent); transform: translateY(-2px); }
}
@media (prefers-reduced-motion: reduce) {
  .choice .face { transition: none; transform: none !important; }
}
</style>
