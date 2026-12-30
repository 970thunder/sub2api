<script setup lang="ts">
import { ref,onMounted,onBeforeUnmount,watch } from 'vue'
import {useRoute} from 'vue-router'
import {useNewYear,eventPath} from '@/stores/newYear'
import {useAuthStore} from '@/stores/auth'
const props=defineProps<{success?:boolean}>()
const store=useNewYear(),route=useRoute(),auth=useAuthStore()
const hidden=ref(sessionStorage.getItem('ny27-dismissed')==='1')
function hide(){hidden.value=true;sessionStorage.setItem('ny27-dismissed','1')}
let timer:number,seconds=0
nyOwner()
function nyOwner(){store.bind(auth.user?.id||0)}
function load(){nyOwner();if(auth.isAuthenticated&&!auth.isAdmin)void store.refresh()}
onMounted(()=>{
 load()
 timer=window.setInterval(()=>{
 store.tick()
 if(++seconds% (store.visible?15:60)===0 && !document.hidden)load()
 },1000)
})
watch(()=>auth.user?.id,()=>{store.clear();load()})
onBeforeUnmount(()=>{clearInterval(timer);if(!auth.isAuthenticated)store.clear()})
</script>
<template>
 <template v-if="store.visible && auth.isAuthenticated && !auth.isAdmin">
 <RouterLink v-if="props.success || ['/dashboard','/purchase'].includes(route.path)" :to="eventPath" class="ny-entry">
 <span>✦ 新岁启程 <span class="hidden sm:inline"> / HyModel 2027 · </span>{{store.live ? (store.info?.count ? '还有 '+store.info.count+' 个红包待拆' : '新年第一份好运，藏在你的红包里') : '活动暂停中'}}</span><b>查看活动 ↗</b></RouterLink>
 <div v-else-if="!hidden && store.live && store.info?.count && route.path!==eventPath" class="ny-float" :class="{ 'ny-inline': route.path === '/coupons' }">
 <RouterLink :to="eventPath">🧧 拆红包 × {{store.info.count}}</RouterLink><button type="button" aria-label="收起红包" @click="hide">×</button>
 </div></template>
</template>
<style scoped>
.ny-entry,.ny-float{display:flex;align-items:center;justify-content:space-between;background:radial-gradient(ellipse at 76% 110%,#e96a38,transparent 45%),linear-gradient(115deg,#550f22,#ac2025,#721020);color:#ffedca!important;border:1px solid #f6ce8990;border-radius:17px;font-size:14px;box-shadow:0 12px 26px #6c10201c}
.ny-entry{padding:15px 21px;margin-bottom:18px;gap:10px}.ny-entry b{white-space:nowrap;color:#ffdc8f}.ny-float{position:fixed;right:18px;bottom:76px;z-index:32;padding-left:14px}.ny-float button{width:44px;height:44px}
.ny-float.ny-inline { position: static; width: fit-content; margin: 0 0 12px auto; }
</style>
