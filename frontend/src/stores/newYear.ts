import { reactive } from 'vue'
import { ref, computed } from 'vue'

export const eventPath = '/events/new-year-2027'
export const campaign = '/campaigns/new-year-2027'
export interface Coupon { id:number; rate:number; state:string; expires_at:string; order_id:number|null }
interface Info {
 server:string; state:string; opens:string; closes:string; coupon_end:string; recharge_end:string; spend_end:string
 contact:string; count:number; ticket:number|null; stock:number; spent:number; online:number; consent:boolean
}
const state=(()=>{
 const info=ref<Info>(),now=ref(Date.now()),coupons=ref<Coupon[]>([]),failed=ref(false)
 let offset=0,seq=0,owner=0
 const tick=()=>{now.value=Date.now()+offset}
 const visible=computed(()=>!!info.value && info.value.state!=='draft' && now.value>=Date.parse(info.value.opens)&&now.value<Date.parse(info.value.closes))
 const live=computed(()=>visible.value&&info.value?.state==='published')
 const canUse=computed(()=>live.value&&now.value<Date.parse(info.value!.coupon_end))
 async function refresh(){
  const id=++seq
  try{
   const {apiClient}=await import('@/api/client')
   const {data}=await apiClient.get<Info>(campaign)
   if(id!==seq)return
   offset=Date.parse(data.server)-Date.now()
   tick();info.value=data;failed.value=false
  }catch{if(id===seq)failed.value=true}
 }
 async function loadCoupons(){
 const id=owner
 const {apiClient}=await import('@/api/client')
 const result=await apiClient.get<Coupon[]>('/coupons')
 if(id===owner)coupons.value=result.data
 }
 function bind(id:number){if(owner!==id){clear();owner=id}}
 function clear(){seq++;owner=0;failed.value=false;info.value=undefined;coupons.value=[]}
 return reactive({bind,info,now,coupons,live,visible,canUse,refresh,loadCoupons,tick,clear,failed})
})()
export function useNewYear(){return state}
