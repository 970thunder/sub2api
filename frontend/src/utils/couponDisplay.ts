import type { Coupon } from '@/stores/newYear'

const formatter = new Intl.DateTimeFormat('zh-CN', {
  timeZone: 'Asia/Shanghai', month: 'numeric', day: 'numeric',
  hour: '2-digit', minute: '2-digit', hourCycle: 'h23'
})

export function couponExpiry(coupon: Coupon) {
  return formatter.format(new Date(coupon.expires_at))
}

export function isExpired(coupon: Coupon, now: number) {
  return coupon.state === 'expired' ||
    (coupon.state === 'available' && Date.parse(coupon.expires_at) <= now)
}
